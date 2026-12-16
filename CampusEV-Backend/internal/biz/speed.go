package biz

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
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

func EffectiveSpeedLimit(db *sql.DB, uid int64, campusID int64) (SpeedLimitResult, error) {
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
	rows, err := db.Query(`SELECT name, max_speed, days_of_week, start_time, end_time FROM ev_speed_period WHERE enabled=1 AND (campus_id IS NULL OR campus_id=?)`, campusID)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	cur := now.Format("15:04:05")
	for rows.Next() {
		var name, days string
		var max int
		var st, et string
		if err := rows.Scan(&name, &max, &days, &st, &et); err != nil {
			continue
		}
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

func hasValidLicense(db *sql.DB, uid int64) bool {
	var status int
	var until sql.NullTime
	err := db.QueryRow(`SELECT status, valid_until FROM ev_driver_license WHERE user_id=? ORDER BY id DESC LIMIT 1`, uid).Scan(&status, &until)
	if err != nil || status != 1 {
		return false
	}
	if until.Valid && LicenseDateExpired(until.Time, time.Now()) {
		return false
	}
	return true
}

func LocalDay(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// LicenseDateExpired 驾照在有效期当天仍有效，按本地日期比较。
func LicenseDateExpired(until, now time.Time) bool {
	return LocalDay(until).Before(LocalDay(now))
}
