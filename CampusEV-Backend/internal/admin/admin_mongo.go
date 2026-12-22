package admin

import (
	"campus-ev/internal/biz"
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *Admin) docs(coll string, filter bson.M, sort bson.D, limit int64) []bson.M {
	if filter == nil {
		filter = bson.M{}
	}
	docs, err := a.DB.Find(coll, filter, sort, 0, limit)
	if err != nil {
		return []bson.M{}
	}
	return docs
}

func (a *Admin) one(coll string, filter bson.M) bson.M {
	doc, err := a.DB.FindOne(coll, filter)
	if err != nil {
		return nil
	}
	return doc
}

func (a *Admin) count(coll string, filter bson.M) int64 {
	n, _ := a.DB.Count(coll, filter)
	return n
}

func ds(doc bson.M, key string) string { return store.Str(doc, key) }
func di(doc bson.M, key string) int64  { return store.Int64(doc, key) }
func df(doc bson.M, key string) float64 {
	return store.Float(doc, key)
}

func dYuan(doc bson.M, key string) float64 {
	return biz.Yuan(doc, key)
}

func dPrice(doc bson.M, key string) float64 {
	if doc == nil {
		return 0
	}
	return biz.PriceJSON(doc[key])
}

func id64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func formNull(s string) any {
	n := formInt64(s)
	if !n.Valid {
		return nil
	}
	return n.Int64
}

func timeAny(nt anyValidTime) any {
	if !nt.Valid {
		return nil
	}
	return nt.Time
}

type anyValidTime struct {
	Time  time.Time
	Valid bool
}

func formTime(s string) any {
	nt := dtFromForm(s)
	return timeAny(anyValidTime{Time: nt.Time, Valid: nt.Valid})
}

func docTime(doc bson.M, key string) string {
	t, ok := store.TimeVal(doc, key)
	if !ok {
		return ""
	}
	return timefmt.Format(t)
}

func docDate(doc bson.M, key string) string {
	t, ok := store.TimeVal(doc, key)
	if ok {
		return t.Format("2006-01-02")
	}
	return ds(doc, key)
}

func docClock(doc bson.M, key string) string {
	if s := ds(doc, key); s != "" {
		if len(s) >= 5 {
			return s[:5]
		}
		return s
	}
	if t, ok := store.TimeVal(doc, key); ok {
		return t.Format("15:04")
	}
	return ""
}

func dtDoc(doc bson.M, key string) string {
	t, ok := store.TimeVal(doc, key)
	if !ok {
		return ""
	}
	return dtLocal(t)
}

func idStr(doc bson.M, key string) string {
	if !store.Has(doc, key) {
		return ""
	}
	return strconv.FormatInt(di(doc, key), 10)
}

func (a *Admin) nameOf(coll, key string, id int64, nameKey string) string {
	return store.NameOf(a.DB, coll, key, id, nameKey)
}

func (a *Admin) phoneOf(uid int64) string {
	return a.nameOf("sys_user", "user_id", uid, "phonenumber")
}

func (a *Admin) plateOf(carID int64) string {
	return a.nameOf("ev_vehicle", "car_id", carID, "license_tag")
}

func (a *Admin) lockExpire(kind string, orderID int64) string {
	docs := a.docs("ev_order_lock", bson.M{"order_type": kind, "order_id": orderID, "status": 1}, bson.D{{Key: "id", Value: -1}}, 1)
	if len(docs) == 0 {
		return ""
	}
	return docTime(docs[0], "expire_at")
}

func matchQ(q string, vals ...string) bool {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		return true
	}
	for _, v := range vals {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

func imageJSON(doc bson.M) string {
	imgs := store.Strings(doc, "image_paths")
	if len(imgs) > 0 {
		b := "["
		for i, s := range imgs {
			if i > 0 {
				b += ","
			}
			b += strconv.Quote(s)
		}
		return b + "]"
	}
	if s := ds(doc, "image_paths"); s != "" {
		return s
	}
	return "[]"
}

func imagesField(raw string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		if arr == nil {
			arr = []string{}
		}
		return arr
	}
	var generic []any
	if err := json.Unmarshal([]byte(raw), &generic); err == nil {
		out := make([]any, 0, len(generic))
		for _, item := range generic {
			if item != nil {
				out = append(out, item)
			}
		}
		return out
	}
	return []string{raw}
}

func imagesJSON(doc bson.M) string {
	if doc == nil {
		return "[]"
	}
	if arr := store.Strings(doc, "images"); len(arr) > 0 {
		if b, err := json.Marshal(arr); err == nil {
			return string(b)
		}
	}
	if raw, ok := doc["images"].(string); ok && strings.TrimSpace(raw) != "" {
		return raw
	}
	return "[]"
}

// ---- 文档模型 v6 快照构建辅助 ----

func (a *Admin) userSnap(uid int64) bson.M {
	if uid <= 0 {
		return nil
	}
	u := a.one("sys_user", bson.M{"user_id": uid})
	if u == nil {
		return nil
	}
	return bson.M{
		"user_id": uid, "nick_name": ds(u, "nick_name"), "phonenumber": ds(u, "phonenumber"),
	}
}

func (a *Admin) carSnap(carID int64, withBattery bool) bson.M {
	if carID <= 0 {
		return nil
	}
	v := a.one("ev_vehicle", bson.M{"car_id": carID})
	if v == nil {
		return nil
	}
	out := bson.M{
		"car_id": carID, "car_name": ds(v, "car_name"), "license_tag": ds(v, "license_tag"),
		"car_models": ds(v, "car_models"), "plate_city": ds(v, "plate_city"), "plate_nature": di(v, "plate_nature"),
	}
	if withBattery {
		out["battery_capacity"] = df(v, "battery_capacity")
	}
	return out
}

func (a *Admin) carBriefSnap(carID int64) bson.M {
	if carID <= 0 {
		return nil
	}
	v := a.one("ev_vehicle", bson.M{"car_id": carID})
	if v == nil {
		return nil
	}
	return bson.M{"car_id": carID, "car_name": ds(v, "car_name"), "license_tag": ds(v, "license_tag")}
}

func (a *Admin) stationSnap(stationID int64) bson.M {
	if stationID <= 0 {
		return nil
	}
	st := a.one("ev_station", bson.M{"station_id": stationID})
	if st == nil {
		return nil
	}
	return bson.M{
		"station_id": stationID, "station_name": ds(st, "station_name"),
		"electricity_price": biz.CopyPrice(st["electricity_price"]),
	}
}

func (a *Admin) stationBriefSnap(stationID int64) bson.M {
	if stationID <= 0 {
		return nil
	}
	st := a.one("ev_station", bson.M{"station_id": stationID})
	if st == nil {
		return nil
	}
	return bson.M{"station_id": stationID, "station_name": ds(st, "station_name")}
}

func (a *Admin) pileSnap(pileID int64) bson.M {
	if pileID <= 0 {
		return nil
	}
	_, pile, err := store.FindPile(a.DB, pileID)
	if err != nil || pile == nil {
		return nil
	}
	return bson.M{
		"pile_id": pileID, "pile_name": ds(pile, "pile_name"), "pile_no": ds(pile, "pile_no"),
		"rate": di(pile, "rate"), "capacity": df(pile, "capacity"),
	}
}

func (a *Admin) batterySnap(batteryID int64) bson.M {
	if batteryID <= 0 {
		return nil
	}
	b := a.one("ev_battery", bson.M{"battery_id": batteryID})
	if b == nil {
		return nil
	}
	return bson.M{
		"battery_id": batteryID, "battery_no": ds(b, "battery_no"),
		"soc": di(b, "soc"), "health": df(b, "health"),
	}
}

func (a *Admin) maintStationSnap(stationID int64) bson.M {
	if stationID <= 0 {
		return nil
	}
	st := a.one("ev_maintenance_station", bson.M{"id": stationID})
	if st == nil {
		return nil
	}
	return bson.M{"id": stationID, "service_station_name": ds(st, "service_station_name")}
}

func (a *Admin) maintPlanSnap(planID int64) bson.M {
	if planID <= 0 {
		return nil
	}
	st := a.one("ev_maintenance_station", bson.M{"plans.id": planID})
	if st == nil {
		return nil
	}
	for _, p := range store.SubList(st, "plans") {
		if di(p, "id") == planID {
			return bson.M{
				"id": planID, "plan_name": ds(p, "plan_name"), "maintenance_type": di(p, "maintenance_type"),
				"price": biz.Fen(p, "price"), "duration": di(p, "duration"),
			}
		}
	}
	return nil
}

func (a *Admin) pileNoOf(pileID int64) string {
	if pileID <= 0 {
		return ""
	}
	_, pile, err := store.FindPile(a.DB, pileID)
	if err != nil || pile == nil {
		return ""
	}
	return ds(pile, "pile_no")
}
