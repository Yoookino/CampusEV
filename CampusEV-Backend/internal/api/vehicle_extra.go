package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"database/sql"
	"time"
)

func (a *API) vehicleHealthMap(carID int64) map[string]any {
	d, _ := biz.RecalcVehicleHealth(a.DB, carID)
	return map[string]any{
		"healthScore": d.Score, "healthLabel": d.Label, "brakeScore": d.BrakeScore,
		"batterySoc": d.BatterySOC, "suggestSwap": d.BatterySOC > 0 && d.BatterySOC < 40,
		"offlineReason": d.OfflineReason,
	}
}

func (a *API) vehicleV2Map(carID int, uid int64, plateCity string, plateNature int, rentPrice float64, cond string, campusID int64, rentUID sql.NullInt64, rentExp sql.NullTime) map[string]any {
	rented := false
	var retExp any = nil
	now := time.Now()
	if rentUID.Valid && rentExp.Valid && rentUID.Int64 == uid && rentExp.Time.After(now) {
		rented = true
		retExp = timefmt.Format(rentExp.Time)
	}
	var lon, lat float64
	_ = a.DB.QueryRow(`SELECT longitude, latitude FROM ev_vehicle WHERE car_id=?`, carID).Scan(&lon, &lat)
	return map[string]any{
		"plateCity": plateCity, "plateNature": plateNature, "plateNatureLabel": labels.PlateNature(plateNature),
		"monthlyRentPrice": rentPrice, "conditionLabel": cond, "campusId": campusID,
		"rentedByMe": rented, "rentExpireTime": retExp,
		"longitude": lon, "latitude": lat,
	}
}
