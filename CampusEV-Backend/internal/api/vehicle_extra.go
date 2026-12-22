package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) vehicleHealthMapFromDoc(doc bson.M) map[string]any {
	h := store.Sub(doc, "health")
	score := int(store.Int64(h, "score"))
	label := store.Str(h, "label")
	brakeScore := int(store.Int64(h, "brake_score"))
	batterySoc := int(store.Int64(h, "battery_soc"))
	return map[string]any{
		"healthScore": score, "healthLabel": label, "brakeScore": brakeScore,
		"batterySoc": batterySoc, "suggestSwap": batterySoc > 0 && batterySoc < 40,
		"offlineReason": store.Str(h, "offline_reason"),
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
		"monthlyRentPrice": biz.Yuan(doc, "monthly_rent_price"), "conditionLabel": store.Str(doc, "condition_label"),
		"campusId": store.Int64(doc, "campus_id"), "rentedByMe": rented, "rentExpireTime": retExp,
		"longitude": store.Float(doc, "longitude"), "latitude": store.Float(doc, "latitude"),
	}
}
