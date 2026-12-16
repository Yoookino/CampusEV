package db

import (
	"fmt"

	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

// repairRefs 把对不上父记录的刹车评分改挂到尚未评分的骑行订单，保证评分能连回订单。
func repairRefs(db *store.DB) error {
	rides, err := db.Find("ev_ride_order", bson.M{}, bson.D{{Key: "ride_id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	rideByID := map[int64]bson.M{}
	for _, ride := range rides {
		rideByID[store.Int64(ride, "ride_id")] = ride
	}
	ratings, err := db.Find("ev_brake_rating", bson.M{}, bson.D{{Key: "id", Value: 1}}, 0, 0)
	if err != nil {
		return err
	}
	used := map[int64]bool{}
	var orphans []bson.M
	for _, rating := range ratings {
		rideID := store.Int64(rating, "ride_id")
		if _, ok := rideByID[rideID]; ok && rideID > 0 {
			used[rideID] = true
			continue
		}
		orphans = append(orphans, rating)
	}
	for _, rating := range orphans {
		var chosen bson.M
		for _, ride := range rides {
			id := store.Int64(ride, "ride_id")
			if !used[id] {
				chosen = ride
				break
			}
		}
		if chosen == nil {
			return fmt.Errorf("刹车评分 %d 找不到可关联的骑行订单", store.Int64(rating, "id"))
		}
		rideID := store.Int64(chosen, "ride_id")
		if _, err := db.Set("ev_brake_rating", bson.M{"id": store.Int64(rating, "id")}, bson.M{
			"ride_id": rideID,
			"user_id": store.Int64(chosen, "user_id"),
			"car_id":  store.Int64(chosen, "car_id"),
		}); err != nil {
			return err
		}
		used[rideID] = true
	}
	return nil
}
