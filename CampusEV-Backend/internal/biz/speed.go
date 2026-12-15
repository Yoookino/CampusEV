package biz

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

type SpeedLimitResult struct {
	SpeedLimit  int
	BaseLimit   int
	LicenseLim  int
	CreditLimit int
	PeriodLimit int
	PeriodName  string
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
	if until.Valid && until.Time.Before(time.Now().Truncate(24*time.Hour)) {
		return false
	}
	return true
}