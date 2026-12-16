package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"fmt"
	"net/http"
	"strconv"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) pileDTO(docs []bson.M) []map[string]any {
	list := []map[string]any{}
	for _, p := range docs {
		st, _ := a.one("ev_station", bson.M{"station_id": store.Int64(p, "station_id")})
		rate := int(store.Int64(p, "rate"))
		cap := store.Float(p, "capacity")
		state := int(store.Int64(p, "pile_state"))
		volt := int(store.Int64(p, "voltage"))
		list = append(list, map[string]any{
			"chargingPileId": store.Int64(p, "pile_id"), "chargingStationId": store.Int64(p, "station_id"),
			"chargingPileName": store.Str(p, "pile_name"), "chargingPileNo": store.Str(p, "pile_no"),
			"chargingPileState": state, "chargingPileStateLable": labels.PileState(state),
			"chargingPileRateLable": labels.PileRate(rate), "chargingVoltageLable": labels.PileVoltage(volt),
			"chargingPileCapacity": cap, "chargingPileAddr": store.Str(p, "addr"),
			"chargingPileType": store.Str(p, "pile_type"), "chargingPileFranchisees": store.Str(p, "franchisees"),
			"chargingStationName": store.Str(st, "station_name"),
			"chargingDuration":    fmt.Sprintf("%.0f", biz.RemainingChargeMinutes(0, biz.DefaultBatteryKWh, biz.PilePowerKW(rate, cap))),
			"licenseTag":          store.Str(p, "license_tag"), "campusId": store.Int64(st, "campus_id"),
		})
	}
	return list
}

func (a *API) queryPiles(filter bson.M) ([]map[string]any, error) {
	docs, err := a.DB.Find("ev_pile", filter, bson.D{{Key: "pile_id", Value: 1}}, 0, 0)
	if err != nil {
		return nil, err
	}
	return a.pileDTO(docs), nil
}

func (a *API) StationAllList(w http.ResponseWriter, r *http.Request) {
	filter := bson.M{}
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			filter["campus_id"] = v
		}
	}
	docs, err := a.DB.Find("ev_station", filter, bson.D{{Key: "station_id", Value: 1}}, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	data := []map[string]any{}
	for _, st := range docs {
		id := store.Int64(st, "station_id")
		piles, _ := a.queryPiles(bson.M{"station_id": id})
		idle := a.count("ev_vehicle", bson.M{"current_station_id": id, "status": 1, "plate_nature": 1})
		data = append(data, map[string]any{
			"chargingStationId": id, "chargingStationName": store.Str(st, "station_name"), "chargingStationAddr": store.Str(st, "address"),
			"longitude": store.Float(st, "longitude"), "latitude": store.Float(st, "latitude"),
			"electricityPrice": store.Float(st, "electricity_price"), "picPath": store.Str(st, "pic_path"),
			"distance": 0, "campusId": store.Int64(st, "campus_id"), "bsChargingPileList": piles,
			"covered": store.Int64(st, "covered") == 1, "idleCount": idle,
		})
	}
	response.OK(w, "", data)
}

func (a *API) PileAllList(w http.ResponseWriter, r *http.Request) {
	filter := bson.M{}
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			stations, _ := a.DB.Find("ev_station", bson.M{"campus_id": v}, nil, 0, 0)
			ids := []int64{}
			for _, st := range stations {
				ids = append(ids, store.Int64(st, "station_id"))
			}
			filter["station_id"] = bson.M{"$in": ids}
		}
	}
	piles, err := a.queryPiles(filter)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", piles)
}
