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
	docs, err := db.Find("ev_speed_period", bson.M{
		"enabled": 1,
		"$or":     []bson.M{{"campus_id": nil}, {"campus_id": campusID}},
	}, nil, 0, 0)
	if err != nil {
		return res, err
	}
	cur := now.Format("15:04:05")
	for _, doc := range docs {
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
	docs, err := db.Find("ev_driver_license", bson.M{"user_id": uid}, bson.D{{Key: "id", Value: -1}}, 0, 1)
	if err != nil || len(docs) == 0 || store.Int64(docs[0], "status") != 1 {
		return false
	}
	if until, ok := store.TimeVal(docs[0], "valid_until"); ok && LicenseDateExpired(until, time.Now()) {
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
