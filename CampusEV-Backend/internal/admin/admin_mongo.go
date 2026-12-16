package admin

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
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
	return raw
}
