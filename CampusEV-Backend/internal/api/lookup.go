package api

import (
	"campus-ev/internal/store"
	"campus-ev/internal/timefmt"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func (a *API) one(coll string, filter bson.M) (bson.M, bool) {
	doc, err := a.DB.FindOne(coll, filter)
	return doc, err == nil
}

func (a *API) count(coll string, filter bson.M) int64 {
	n, _ := a.DB.Count(coll, filter)
	return n
}

func fmtDocTime(doc bson.M, key string) string {
	t, ok := store.TimeVal(doc, key)
	if !ok {
		return ""
	}
	return timefmt.Format(t)
}

func anyID(doc bson.M, key string) any {
	if !store.Has(doc, key) {
		return nil
	}
	return store.Int64(doc, key)
}

func imagePaths(doc bson.M, brand string) []string {
	imgs := store.Strings(doc, "image_paths")
	if len(imgs) == 0 {
		raw := store.Str(doc, "image_paths")
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &imgs)
		}
	}
	if len(imgs) == 0 {
		if brand == "" {
			brand = store.Str(doc, "the_brand_of_the_vehicle")
		}
		if brand == "" {
			brand = store.Str(doc, "car_name")
		}
	}
	if len(imgs) == 0 && brand != "" {
		return nil
	}
	return imgs
}

func snap(doc bson.M, key string) bson.M {
	return store.Sub(doc, key)
}

func snapName(doc bson.M, key string) string {
	return store.SubStr(doc, key, "name")
}

// activeLockMap 一次查询预加载用户所有生效中的订单锁，返回 "order_type:order_id" -> 过期时间字符串。
func (a *API) activeLockMap(uid int64) map[string]string {
	out := map[string]string{}
	docs, err := a.DB.Find("ev_order_lock", bson.M{"user_id": uid, "status": 1}, nil, 0, 0)
	if err != nil {
		return out
	}
	for _, d := range docs {
		exp, ok := store.TimeVal(d, "expire_at")
		if !ok {
			continue
		}
		key := store.Str(d, "order_type") + ":" + strconv.FormatInt(store.Int64(d, "order_id"), 10)
		out[key] = timefmt.Format(exp)
	}
	return out
}

func lockKey(orderType string, orderID int64) string {
	return orderType + ":" + strconv.FormatInt(orderID, 10)
}

func compactPlate(s string) string {
	s = strings.ReplaceAll(s, "·", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func later(a, b time.Time) bool {
	return a.After(b)
}
