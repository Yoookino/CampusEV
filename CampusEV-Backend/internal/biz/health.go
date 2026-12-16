package biz

import (
	"campus-ev/internal/timefmt"
	"database/sql"
)

type HealthDetail struct {
	CarID         int64
	Score         int
	Label         string
	TireScore     int
	BatteryScore  int
	BrakeScore    int
	BatterySOC    int
	BatteryHealth int
	BatteryStatus int
	TireWarning   int
	BrakeCount    int
	Offline       bool
	OfflineReason string
	Tires         []map[string]any
}

func HealthLabel(score int) string {
	if score >= 80 {
		return "良好"
	}
	if score >= 60 {
		return "注意"
	}
	return "较差"
}

func brakeScoreFromStars(avg float64, count int) int {
	if count == 0 {
		return 80
	}
	score := int(avg*20 + 0.5)
	if score < 20 {
		score = 20
	}
	if score > 100 {
		score = 100
	}
	return score
}

func RecalcVehicleHealth(db *sql.DB, carID int64) (HealthDetail, error) {
	d := HealthDetail{CarID: carID, TireScore: 90, BatteryScore: 80, BrakeScore: 80, BatterySOC: 80, BatteryHealth: 100}
	rows, err := db.Query(`SELECT tire_position,pressure,temperature,warning_level,create_time FROM ev_tire_pressure WHERE car_id=? ORDER BY id DESC`, carID)
	if err != nil {
		return d, err
	}
	seen := map[string]bool{}
	latestWarn := 0
	tireSum, tireN := 0, 0
	for rows.Next() {
		var pos string
		var pressure, temp float64
		var warn int
		var ct sql.NullTime
		_ = rows.Scan(&pos, &pressure, &temp, &warn, &ct)
		if seen[pos] {
			continue
		}
		seen[pos] = true
		if warn > latestWarn {
			latestWarn = warn
		}
		part := 100
		if warn == 1 {
			part = 70
		} else if warn >= 2 {
			part = 35
		}
		if pressure < 2.0 || pressure > 3.2 {
			if part > 50 {
				part = 50
			}
		}
		tireSum += part
		tireN++
		d.Tires = append(d.Tires, map[string]any{
			"tirePosition": pos, "pressure": pressure, "temperature": temp,
			"warningLevel": warn, "createTime": timefmt.Format(ct.Time),
		})
	}
	_ = rows.Close()
	if tireN > 0 {
		d.TireScore = tireSum / tireN
	}
	d.TireWarning = latestWarn

	var soc, health, bst int
	err = db.QueryRow(`SELECT soc, COALESCE(health,100), status FROM ev_battery WHERE vehicle_id=? ORDER BY battery_id DESC LIMIT 1`, carID).
		Scan(&soc, &health, &bst)
	if err == nil {
		d.BatterySOC = soc
		d.BatteryHealth = health
		d.BatteryStatus = bst
		d.BatteryScore = health
		if soc < 20 {
			if d.BatteryScore > 30 {
				d.BatteryScore = 30
			}
		} else if soc < 40 {
			if d.BatteryScore > 55 {
				d.BatteryScore = 55
			}
		} else if soc < 60 {
			if d.BatteryScore > 75 {
				d.BatteryScore = 75
			}
		}
		if bst == 4 {
			d.BatteryScore = 15
		}
	}

	var avg sql.NullFloat64
	var cnt int
	_ = db.QueryRow(`SELECT AVG(score), COUNT(*) FROM ev_brake_rating WHERE car_id=?`, carID).Scan(&avg, &cnt)
	d.BrakeCount = cnt
	if avg.Valid {
		d.BrakeScore = brakeScoreFromStars(avg.Float64, cnt)
	}

	d.Score = (d.TireScore*35 + d.BatteryScore*35 + d.BrakeScore*30) / 100
	d.Label = HealthLabel(d.Score)
	d.Offline, d.OfflineReason = healthShouldOffline(db, carID, d)
	_, _ = db.Exec(`UPDATE ev_vehicle SET health_score=?, health_label=?, brake_score=?, battery_soc=? WHERE car_id=?`,
		d.Score, d.Label, d.BrakeScore, d.BatterySOC, carID)
	return d, nil
}

func healthShouldOffline(db *sql.DB, carID int64, d HealthDetail) (bool, string) {
	var openFault int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_fault_report WHERE car_id=? AND status IN (0,1)`, carID).Scan(&openFault)
	if openFault > 0 {
		return true, "存在未处理故障"
	}
	var openMaint int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_maintenance_appointment WHERE car_id=? AND status IN (0,1,2)`, carID).Scan(&openMaint)
	if openMaint > 0 {
		return true, "车辆维保进行中"
	}
	if d.BatteryStatus == 4 {
		return true, "电池故障"
	}
	if d.TireWarning >= 2 {
		return true, "胎压警告"
	}
	if d.Score < 50 {
		return true, "健康分过低"
	}
	return false, ""
}

func SyncVehicleOpsStatus(db *sql.DB, carID int64) {
	d, _ := RecalcVehicleHealth(db, carID)
	var status int
	_ = db.QueryRow(`SELECT status FROM ev_vehicle WHERE car_id=?`, carID).Scan(&status)
	if status == 2 || status == 3 || status == 5 {
		return
	}
	if d.Offline {
		_, _ = db.Exec(`UPDATE ev_vehicle SET status=4 WHERE car_id=? AND status IN (1,4)`, carID)
		return
	}
	_, _ = db.Exec(`UPDATE ev_vehicle SET status=1 WHERE car_id=? AND status=4`, carID)
}

func RideBrakeRated(db *sql.DB, rideID int64) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM ev_brake_rating WHERE ride_id=?`, rideID).Scan(&n)
	return n > 0
}

func RecalcAllVehicleHealth(db *sql.DB) {
	rows, err := db.Query(`SELECT car_id FROM ev_vehicle`)
	if err != nil {
		return
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	for _, id := range ids {
		SyncVehicleOpsStatus(db, id)
	}
}

func HealthMap(d HealthDetail) map[string]any {
	return map[string]any{
		"carId": d.CarID, "healthScore": d.Score, "healthLabel": d.Label,
		"tireScore": d.TireScore, "batteryScore": d.BatteryScore, "brakeScore": d.BrakeScore,
		"batterySoc": d.BatterySOC, "batteryHealth": d.BatteryHealth, "batteryStatus": d.BatteryStatus,
		"tireWarning": d.TireWarning, "brakeCount": d.BrakeCount,
		"offline": d.Offline, "offlineReason": d.OfflineReason, "tires": d.Tires,
		"suggestSwap": d.BatterySOC > 0 && d.BatterySOC < 40,
	}
}
