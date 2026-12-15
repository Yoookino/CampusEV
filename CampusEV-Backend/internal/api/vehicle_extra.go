package api

import (
	"campus-ev/internal/labels"
	"campus-ev/internal/timefmt"
	"database/sql"
	"time"
)

func (a *API) vehicleV2Map(carID int, uid int64, plateCity string, plateNature int, rentPrice float64, cond string, campusID int64, rentUID sql.NullInt64, rentExp sql.NullTime) map[string]any {
	rented := false
	var retExp any = nil
	now := time.Now()
	if rentUID.Valid && rentExp.Valid && rentUID.Int64 == uid && rentExp.Time.After(now) {
		rented = true
		retExp = timefmt.Format(rentExp.Time)
	}
	return map[string]any{
		"plateCity": plateCity, "plateNature": plateNature, "plateNatureLabel": labels.PlateNature(plateNature),
		"monthlyRentPrice": rentPrice, "conditionLabel": cond, "campusId": campusID,
		"rentedByMe": rented, "rentExpireTime": retExp,
	}
}