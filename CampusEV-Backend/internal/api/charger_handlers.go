package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
)

func (a *API) pileDTO(rows *sql.Rows) ([]map[string]any, error) {
	list := []map[string]any{}
	for rows.Next() {
		var pid, sid int
		var campusID int64
		var name, no, addr, fran, lic, stName string
		var ptype string
		var state, volt, rate int
		var cap float64
		if err := rows.Scan(&pid, &sid, &name, &no, &ptype, &state, &volt, &rate, &cap, &addr, &fran, &lic, &stName, &campusID); err != nil {
			return nil, err
		}
		list = append(list, map[string]any{
			"chargingPileId": pid, "chargingStationId": sid, "chargingPileName": name,
			"chargingPileNo": no, "chargingPileState": state,
			"chargingPileStateLable": labels.PileState(state),
			"chargingPileRateLable":  labels.PileRate(rate),
			"chargingVoltageLable":   labels.PileVoltage(volt),
			"chargingPileCapacity": cap, "chargingPileAddr": addr,
			"chargingPileType": ptype, "chargingPileFranchisees": fran,
			"chargingStationName": stName, "chargingDuration": fmt.Sprintf("%.0f", biz.RemainingChargeMinutes(0, biz.DefaultBatteryKWh, biz.PilePowerKW(rate, cap))),
			"licenseTag": lic, "campusId": campusID,
		})
	}
	return list, nil
}

func (a *API) queryPiles(where string, args ...any) ([]map[string]any, error) {
	q := `SELECT p.pile_id,p.station_id,p.pile_name,p.pile_no,p.pile_type,p.pile_state,p.voltage,p.rate,p.capacity,p.addr,p.franchisees,p.license_tag,s.station_name,s.campus_id
		FROM ev_pile p JOIN ev_station s ON p.station_id=s.station_id`
	if where != "" {
		q += " WHERE " + where
	}
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return a.pileDTO(rows)
}

func (a *API) StationAllList(w http.ResponseWriter, r *http.Request) {
	stQ := `SELECT station_id,station_name,address,longitude,latitude,electricity_price,pic_path,campus_id,COALESCE(covered,0) FROM ev_station`
	var stArgs []any
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			stQ += ` WHERE campus_id=?`
			stArgs = append(stArgs, v)
		}
	}
	stQ += ` ORDER BY station_id`
	stRows, err := a.DB.Query(stQ, stArgs...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	defer stRows.Close()
	data := []map[string]any{}
	for stRows.Next() {
		var id int
		var campusID int64
		var name, addr, pic string
		var lon, lat, price float64
		var covered int
		_ = stRows.Scan(&id, &name, &addr, &lon, &lat, &price, &pic, &campusID, &covered)
		piles, _ := a.queryPiles("p.station_id=?", id)
		var idle int
		_ = a.DB.QueryRow(`SELECT COUNT(*) FROM ev_vehicle WHERE current_station_id=? AND status=1 AND plate_nature=1`, id).Scan(&idle)
		data = append(data, map[string]any{
			"chargingStationId": id, "chargingStationName": name, "chargingStationAddr": addr,
			"longitude": lon, "latitude": lat, "electricityPrice": price, "picPath": pic,
			"distance": 0, "campusId": campusID, "bsChargingPileList": piles,
			"covered": covered == 1, "idleCount": idle,
		})
	}
	response.OK(w, "", data)
}

func (a *API) PileAllList(w http.ResponseWriter, r *http.Request) {
	where := "1=1"
	var args []any
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			where = "s.campus_id=?"
			args = append(args, v)
		}
	}
	piles, err := a.queryPiles(where, args...)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", piles)
}