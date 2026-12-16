package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) vehicleHealthMap(carID int64) map[string]any {
	d, _ := biz.RecalcVehicleHealth(a.DB, carID)
	return map[string]any{
		"healthScore": d.Score, "healthLabel": d.Label, "brakeScore": d.BrakeScore,
		"batterySoc": d.BatterySOC, "suggestSwap": d.BatterySOC > 0 && d.BatterySOC < 40,
		"offlineReason": d.OfflineReason,
	}
}

func (a *API) vehicleV2Map(doc bson.M, uid int64) map[string]any {
	rented := false
	var retExp any
	now := time.Now()
	if store.Has(doc, "rent_user_id") && store.Int64(doc, "rent_user_id") == uid {
		if exp, ok := store.TimeVal(doc, "rent_expire_time"); ok && exp.After(now) {
			rented = true
			retExp = timefmt.Format(exp)
		}
	}
	return map[string]any{
		"plateCity": store.Str(doc, "plate_city"), "plateNature": store.Int64(doc, "plate_nature"),
		"plateNatureLabel": labels.PlateNature(int(store.Int64(doc, "plate_nature"))),
		"monthlyRentPrice": store.Float(doc, "monthly_rent_price"), "conditionLabel": store.Str(doc, "condition_label"),
		"campusId": store.Int64(doc, "campus_id"), "rentedByMe": rented, "rentExpireTime": retExp,
		"longitude": store.Float(doc, "longitude"), "latitude": store.Float(doc, "latitude"),
	}
}
