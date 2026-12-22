package biz

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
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

func RecalcVehicleHealth(db *store.DB, carID int64) (HealthDetail, error) {
	return RecalcVehicleHealthCtx(db.Ctx(), db, carID)
}

func RecalcVehicleHealthCtx(ctx context.Context, db *store.DB, carID int64) (HealthDetail, error) {
	d := HealthDetail{CarID: carID, TireScore: 90, BatteryScore: 80, BrakeScore: 80, BatterySOC: 80, BatteryHealth: 100}
	tires, err := db.FindCtx(ctx, "ev_tire_pressure", bson.M{"car_id": carID}, bson.D{{Key: "id", Value: -1}}, 0, 0)
	if err != nil {
		return d, err
	}
	seen := map[string]bool{}
	latestWarn := 0
	tireSum, tireN := 0, 0
	for _, doc := range tires {
		pos := store.Str(doc, "tire_position")
		if seen[pos] {
			continue
		}
		seen[pos] = true
		warn := int(store.Int64(doc, "warning_level"))
		pressure := store.Float(doc, "pressure")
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
		ct, _ := store.TimeVal(doc, "create_time")
		d.Tires = append(d.Tires, map[string]any{
			"tirePosition": pos, "pressure": pressure, "temperature": store.Float(doc, "temperature"),
			"warningLevel": warn, "createTime": timefmt.Format(ct),
		})
	}
	if tireN > 0 {
		d.TireScore = tireSum / tireN
	}
	d.TireWarning = latestWarn

	if bats, err := db.FindCtx(ctx, "ev_battery", bson.M{"vehicle_id": carID}, bson.D{{Key: "battery_id", Value: -1}}, 0, 1); err == nil && len(bats) > 0 {
		soc := int(store.Int64(bats[0], "soc"))
		health := int(store.Int64(bats[0], "health"))
		if !store.Has(bats[0], "health") {
			health = 100
		}
		bst := int(store.Int64(bats[0], "status"))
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

	cnt := 0
	sum := 0.0
	for _, coll := range []string{"ev_ride_order", "ev_maintenance_appointment"} {
		rows, err := db.AggregateCtx(ctx, coll, mongo.Pipeline{
			{{Key: "$match", Value: bson.M{"car_id": carID, "brake_rating": bson.M{"$exists": true}}}},
			{{Key: "$group", Value: bson.M{"_id": nil, "cnt": bson.M{"$sum": 1}, "avg": bson.M{"$avg": "$brake_rating.score"}}}},
		})
		if err == nil && len(rows) > 0 {
			c := int(store.Int64(rows[0], "cnt"))
			if c > 0 {
				cnt += c
				sum += store.Float(rows[0], "avg") * float64(c)
			}
		}
	}
	d.BrakeCount = cnt
	if cnt > 0 {
		d.BrakeScore = brakeScoreFromStars(sum/float64(cnt), cnt)
	}

	d.Score = (d.TireScore*35 + d.BatteryScore*35 + d.BrakeScore*30) / 100
	d.Label = HealthLabel(d.Score)
	d.Offline, d.OfflineReason = healthShouldOfflineCtx(ctx, db, carID, d)
	_, _ = db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": carID}, bson.M{
		"health": bson.M{
			"score": d.Score, "label": d.Label, "tire_score": d.TireScore, "battery_score": d.BatteryScore,
			"brake_score": d.BrakeScore, "battery_soc": d.BatterySOC, "battery_health": d.BatteryHealth,
			"battery_status": d.BatteryStatus, "tire_warning": d.TireWarning, "brake_count": d.BrakeCount,
			"offline": d.Offline, "offline_reason": d.OfflineReason, "updated_at": timefmt.Now(),
		},
	})
	return d, nil
}

func healthShouldOffline(db *store.DB, carID int64, d HealthDetail) (bool, string) {
	return healthShouldOfflineCtx(db.Ctx(), db, carID, d)
}

func healthShouldOfflineCtx(ctx context.Context, db *store.DB, carID int64, d HealthDetail) (bool, string) {
	openFault, _ := db.CountCtx(ctx, "ev_fault_report", bson.M{"car_id": carID, "status": bson.M{"$in": []int{0, 1}}})
	if openFault > 0 {
		return true, "存在未处理故障"
	}
	openMaint, _ := db.CountCtx(ctx, "ev_maintenance_appointment", bson.M{"car_id": carID, "status": bson.M{"$in": []int{0, 1, 2}}})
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

func SyncVehicleOpsStatus(db *store.DB, carID int64) {
	_ = SyncVehicleOpsStatusCtx(db.Ctx(), db, carID)
}

func SyncVehicleOpsStatusCtx(ctx context.Context, db *store.DB, carID int64) error {
	d, err := RecalcVehicleHealthCtx(ctx, db, carID)
	if err != nil {
		return err
	}
	doc, err := db.FindOneCtx(ctx, "ev_vehicle", bson.M{"car_id": carID})
	if err != nil {
		return err
	}
	status := int(store.Int64(doc, "status"))
	if status == 2 || status == 3 || status == 5 {
		return nil
	}
	if d.Offline {
		_, err = db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": carID, "status": bson.M{"$in": []int{1, 4}}}, bson.M{"status": 4})
		return err
	}
	_, err = db.SetCtx(ctx, "ev_vehicle", bson.M{"car_id": carID, "status": 4}, bson.M{"status": 1})
	return err
}

func RideBrakeRated(db *store.DB, rideID int64) bool {
	ride, err := db.FindOne("ev_ride_order", bson.M{"ride_id": rideID})
	if err != nil {
		return false
	}
	return store.Sub(ride, "brake_rating") != nil || store.Has(ride, "brake_rating")
}

func RecalcAllVehicleHealth(db *store.DB) {
	docs, err := db.Find("ev_vehicle", bson.M{}, nil, 0, 0)
	if err != nil {
		return
	}
	for _, doc := range docs {
		SyncVehicleOpsStatus(db, store.Int64(doc, "car_id"))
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
