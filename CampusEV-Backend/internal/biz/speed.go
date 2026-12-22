package biz

import (
	"campus-ev/internal/store"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

type SpeedLimitResult struct {
	SpeedLimit   int
	BaseLimit    int
	LicenseLim   int
	CreditLimit  int
	PeriodLimit  int
	PeriodName   string
	WeatherLimit int
	WeatherName  string
}

func EffectiveSpeedLimit(db *store.DB, uid int64, campusID int64) (SpeedLimitResult, error) {
	score, _ := EnsureCreditAccount(db, uid)
	res := SpeedLimitResult{LicenseLim: 25, BaseLimit: 25}
	if hasValidLicense(db, uid) {
		res.LicenseLim = 40
	}
	res.BaseLimit = res.LicenseLim
	res.SpeedLimit = res.BaseLimit

	if score < 60 {
		res.CreditLimit = 15
		if res.SpeedLimit > 15 {
			res.SpeedLimit = 15
		}
	}

	now := time.Now().In(time.Local)
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	cfg, err := db.FindOne("ev_config", bson.M{"_id": "speed_periods"})
	if err != nil && err != store.ErrNoDocuments {
		return res, err
	}
	cur := now.Format("15:04:05")
	for _, doc := range store.SubList(cfg, "periods") {
		if store.Int64(doc, "enabled") != 1 {
			continue
		}
		if store.Has(doc, "campus_id") && store.Int64(doc, "campus_id") != campusID {
			continue
		}
		name := store.Str(doc, "name")
		max := int(store.Int64(doc, "max_speed"))
		days := store.Str(doc, "days_of_week")
		st := periodClock(doc, "start_time")
		et := periodClock(doc, "end_time")
		if !dayInList(days, weekday) {
			continue
		}
		if cur >= st && cur < et {
			if res.PeriodLimit == 0 || max < res.PeriodLimit {
				res.PeriodLimit = max
				res.PeriodName = name
			}
			if max < res.SpeedLimit {
				res.SpeedLimit = max
			}
		}
	}

	weather := CurrentWeather(db, "福州")
	if weather.SpeedLimit > 0 {
		res.WeatherLimit = weather.SpeedLimit
		res.WeatherName = weather.Weather
		if weather.SpeedLimit < res.SpeedLimit {
			res.SpeedLimit = weather.SpeedLimit
		}
	}
	return res, nil
}

func periodClock(doc bson.M, key string) string {
	if s := store.Str(doc, key); s != "" {
		if len(s) >= 8 {
			return s[len(s)-8:]
		}
		return s
	}
	if t, ok := store.TimeVal(doc, key); ok {
		return t.Format("15:04:05")
	}
	return ""
}

func dayInList(days string, wd int) bool {
	for _, p := range strings.Split(days, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var d int
		_, _ = fmt.Sscanf(p, "%d", &d)
		if d == wd {
			return true
		}
	}
	return false
}

func hasValidLicense(db *store.DB, uid int64) bool {
	user, err := db.FindOne("sys_user", bson.M{"user_id": uid})
	if err != nil {
		return false
	}
	dl := store.Sub(user, "driver_license")
	if dl == nil || store.Int64(dl, "status") != 1 {
		return false
	}
	if until, ok := store.TimeVal(dl, "valid_until"); ok && LicenseDateExpired(until, time.Now()) {
		return false
	}
	return true
}

func LocalDay(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func LicenseDateExpired(until, now time.Time) bool {
	return LocalDay(until).Before(LocalDay(now))
}
