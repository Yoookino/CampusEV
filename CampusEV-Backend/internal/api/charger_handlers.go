package api

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/labels"
	"campus-ev/internal/response"
	"campus-ev/internal/store"
	"fmt"
	"net/http"
	"sort"
	"strconv"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func pileMap(p bson.M, st bson.M) map[string]any {
	stationID := store.Int64(p, "station_id")
	if stationID == 0 {
		stationID = store.Int64(st, "station_id")
	}
	rate := int(store.Int64(p, "rate"))
	cap := store.Float(p, "capacity")
	state := int(store.Int64(p, "pile_state"))
	volt := int(store.Int64(p, "voltage"))
	return map[string]any{
		"chargingPileId": store.Int64(p, "pile_id"), "chargingStationId": stationID,
		"chargingPileName": store.Str(p, "pile_name"), "chargingPileNo": store.Str(p, "pile_no"),
		"chargingPileState": state, "chargingPileStateLable": labels.PileState(state),
		"chargingPileRateLable": labels.PileRate(rate), "chargingVoltageLable": labels.PileVoltage(volt),
		"chargingPileCapacity": cap, "chargingPileAddr": store.Str(p, "addr"),
		"chargingPileType": store.Str(p, "pile_type"), "chargingPileFranchisees": store.Str(p, "franchisees"),
		"chargingStationName": store.Str(st, "station_name"),
		"chargingDuration":    fmt.Sprintf("%.0f", biz.RemainingChargeMinutes(0, biz.DefaultBatteryKWh, biz.PilePowerKW(rate, cap))),
		"licenseTag":          store.Str(p, "license_tag"), "campusId": store.Int64(st, "campus_id"),
	}
}

func stationPileDTO(st bson.M) []map[string]any {
	piles := store.SubList(st, "piles")
	list := make([]map[string]any, 0, len(piles))
	for _, p := range piles {
		list = append(list, pileMap(p, st))
	}
	sort.SliceStable(list, func(i, j int) bool {
		return store.Int64(list[i], "chargingPileId") < store.Int64(list[j], "chargingPileId")
	})
	return list
}

func (a *API) queryPiles(campusID int64, stationID int64, state int) ([]map[string]any, error) {
	filter := bson.M{}
	if campusID > 0 {
		filter["campus_id"] = campusID
	}
	if stationID > 0 {
		filter["station_id"] = stationID
	}
	docs, err := a.DB.Find("ev_station", filter, bson.D{{Key: "station_id", Value: 1}}, 0, 0)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, st := range docs {
		for _, p := range store.SubList(st, "piles") {
			if state > 0 && int(store.Int64(p, "pile_state")) != state {
				continue
			}
			list = append(list, pileMap(p, st))
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		return store.Int64(list[i], "chargingPileId") < store.Int64(list[j], "chargingPileId")
	})
	return list, nil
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
	stationIDs := make([]int64, 0, len(docs))
	for _, st := range docs {
		stationIDs = append(stationIDs, store.Int64(st, "station_id"))
	}
	idleMap := map[int64]int64{}
	if len(stationIDs) > 0 {
		rows, _ := a.DB.Aggregate("ev_vehicle", mongo.Pipeline{
			{{Key: "$match", Value: bson.M{"status": 1, "plate_nature": 1, "current_station_id": bson.M{"$in": stationIDs}}}},
			{{Key: "$group", Value: bson.M{"_id": "$current_station_id", "count": bson.M{"$sum": 1}}}},
		})
		for _, row := range rows {
			idleMap[store.Int64(row, "_id")] = store.Int64(row, "count")
		}
	}
	data := []map[string]any{}
	for _, st := range docs {
		id := store.Int64(st, "station_id")
		piles := stationPileDTO(st)
		data = append(data, map[string]any{
			"chargingStationId": id, "chargingStationName": store.Str(st, "station_name"), "chargingStationAddr": store.Str(st, "address"),
			"longitude": store.Float(st, "longitude"), "latitude": store.Float(st, "latitude"),
			"electricityPrice": biz.PriceJSON(st["electricity_price"]), "picPath": store.Str(st, "pic_path"),
			"distance": 0, "campusId": store.Int64(st, "campus_id"), "bsChargingPileList": piles,
			"covered": store.Int64(st, "covered") == 1, "idleCount": idleMap[id],
		})
	}
	response.OK(w, "", data)
}

func (a *API) PileAllList(w http.ResponseWriter, r *http.Request) {
	var campusID int64
	if cid := r.URL.Query().Get("campusId"); cid != "" {
		if v, err := strconv.ParseInt(cid, 10, 64); err == nil {
			campusID = v
		}
	}
	piles, err := a.queryPiles(campusID, 0, 0)
	if err != nil {
		response.BizErr(w, "查询失败")
		return
	}
	response.OK(w, "", piles)
}
