package store

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
)

// RefRule 描述跨文档的逻辑引用。文档模型把 1:1 / 1:N 子数据嵌入父文档后，
// 这些关系天然一致，不再需要逻辑外键；这里只保留独立聚合之间的引用校验。
type RefRule struct {
	Coll        string
	Field       string
	Parent      string
	ParentField string
	Optional    bool
}

var parentKeys = map[string]string{
	"ev_school": "id", "ev_campus": "id", "sys_user": "user_id", "ev_admin": "id",
	"ev_station": "station_id", "ev_vehicle": "car_id", "ev_swap_cabinet": "id",
	"ev_battery": "battery_id", "ev_battery_swap": "swap_id", "ev_charging_order": "order_id",
	"ev_ride_order": "ride_id", "ev_wallet_txn": "id", "ev_pass_product": "id",
	"ev_user_pass": "id", "ev_credit_log": "id", "ev_learning_video": "id",
	"ev_learning_record": "id", "ev_rfid_pass": "id", "ev_maintenance_station": "id",
	"ev_home_pile": "id", "ev_order_lock": "id", "ev_fault_report": "id",
}

// RefRules 只覆盖独立聚合之间的引用；嵌入关系（钱包、信用、实名、驾照、私人车、
// 通行证使用记录、充电桩、限速时段、维保方案、分享、刹车评分）已随父文档保存。
var RefRules = []RefRule{
	{"ev_campus", "school_id", "ev_school", "id", false},
	{"sys_user", "school_id", "ev_school", "id", false},
	{"sys_user", "campus_id", "ev_campus", "id", false},
	{"ev_station", "campus_id", "ev_campus", "id", false},
	{"ev_vehicle", "campus_id", "ev_campus", "id", false},
	{"ev_vehicle", "current_station_id", "ev_station", "station_id", true},
	{"ev_vehicle", "rent_user_id", "sys_user", "user_id", true},
	{"ev_vehicle", "owner_user_id", "sys_user", "user_id", true},
	{"ev_swap_cabinet", "campus_id", "ev_campus", "id", false},
	{"ev_swap_cabinet", "station_id", "ev_station", "station_id", true},
	{"ev_battery", "vehicle_id", "ev_vehicle", "car_id", true},
	{"ev_battery", "station_id", "ev_station", "station_id", true},
	{"ev_battery", "cabinet_id", "ev_swap_cabinet", "id", true},
	{"ev_battery_swap", "user_id", "sys_user", "user_id", false},
	{"ev_battery_swap", "vehicle_id", "ev_vehicle", "car_id", false},
	{"ev_battery_swap", "old_battery_id", "ev_battery", "battery_id", false},
	{"ev_battery_swap", "new_battery_id", "ev_battery", "battery_id", false},
	{"ev_battery_swap", "station_id", "ev_station", "station_id", false},
	{"ev_battery_swap", "cabinet_id", "ev_swap_cabinet", "id", true},
	{"ev_charging_order", "user_id", "sys_user", "user_id", false},
	{"ev_charging_order", "car_id", "ev_vehicle", "car_id", false},
	{"ev_charging_order", "station_id", "ev_station", "station_id", false},
	{"ev_ride_order", "user_id", "sys_user", "user_id", false},
	{"ev_ride_order", "car_id", "ev_vehicle", "car_id", false},
	{"ev_ride_order", "campus_id", "ev_campus", "id", false},
	{"ev_ride_order", "start_station_id", "ev_station", "station_id", true},
	{"ev_ride_order", "end_station_id", "ev_station", "station_id", true},
	{"ev_ride_order", "user_pass_id", "ev_user_pass", "id", true},
	{"ev_wallet_txn", "user_id", "sys_user", "user_id", false},
	{"ev_user_pass", "user_id", "sys_user", "user_id", false},
	{"ev_user_pass", "product_id", "ev_pass_product", "id", true},
	{"ev_user_pass", "vehicle_id", "ev_vehicle", "car_id", true},
	{"ev_credit_log", "user_id", "sys_user", "user_id", false},
	{"ev_learning_record", "user_id", "sys_user", "user_id", false},
	{"ev_learning_record", "video_id", "ev_learning_video", "id", false},
	{"ev_rfid_pass", "user_id", "sys_user", "user_id", false},
	{"ev_rfid_access_log", "pass_id", "ev_rfid_pass", "id", false},
	{"ev_rfid_access_log", "campus_id", "ev_campus", "id", false},
	{"ev_car_mileage", "car_id", "ev_vehicle", "car_id", false},
	{"ev_maintenance_appointment", "user_id", "sys_user", "user_id", false},
	{"ev_maintenance_appointment", "car_id", "ev_vehicle", "car_id", false},
	{"ev_maintenance_appointment", "station_id", "ev_maintenance_station", "id", false},
	{"ev_tire_pressure", "car_id", "ev_vehicle", "car_id", false},
	{"ev_home_pile", "user_id", "sys_user", "user_id", false},
	{"ev_order_lock", "user_id", "sys_user", "user_id", false},
	{"ev_order_lock", "vehicle_id", "ev_vehicle", "car_id", false},
	{"ev_fault_report", "user_id", "sys_user", "user_id", false},
	{"ev_fault_report", "car_id", "ev_vehicle", "car_id", false},
}

func refMissing(doc bson.M, field string) bool {
	if doc == nil || !Has(doc, field) {
		return true
	}
	return Int64(doc, field) == 0
}

func (d *DB) parentExists(ctx context.Context, parent, field string, id int64) (bool, error) {
	n, err := d.C(parent).CountDocuments(ctx, bson.M{field: id})
	return n > 0, err
}

// CheckRefs 在写入前确认跨文档引用能连到父文档；嵌入关系由文档结构自身保证。
func (d *DB) CheckRefs(ctx context.Context, coll string, doc bson.M) error {
	for _, rule := range RefRules {
		if rule.Coll != coll {
			continue
		}
		if refMissing(doc, rule.Field) {
			if rule.Optional {
				continue
			}
			return fmt.Errorf("参照完整性：%s.%s 不能为空", coll, rule.Field)
		}
		id := Int64(doc, rule.Field)
		ok, err := d.parentExists(ctx, rule.Parent, rule.ParentField, id)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("参照完整性：%s.%s=%d 在 %s.%s 中不存在", coll, rule.Field, id, rule.Parent, rule.ParentField)
		}
	}
	return d.checkSpecialRefs(ctx, coll, doc)
}

func (d *DB) checkSpecialRefs(ctx context.Context, coll string, doc bson.M) error {
	switch coll {
	case "ev_order_lock":
		if refMissing(doc, "order_id") {
			return fmt.Errorf("参照完整性：ev_order_lock.order_id 不能为空")
		}
		id := Int64(doc, "order_id")
		switch Str(doc, "order_type") {
		case "ride":
			ok, err := d.parentExists(ctx, "ev_ride_order", "ride_id", id)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("参照完整性：ev_order_lock.order_id=%d 在 ev_ride_order.ride_id 中不存在", id)
			}
		case "charging":
			ok, err := d.parentExists(ctx, "ev_charging_order", "order_id", id)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("参照完整性：ev_order_lock.order_id=%d 在 ev_charging_order.order_id 中不存在", id)
			}
		default:
			return fmt.Errorf("参照完整性：ev_order_lock.order_type 无法对应订单")
		}
	case "ev_fault_report":
		if refMissing(doc, "order_id") {
			return nil
		}
		id := Int64(doc, "order_id")
		ride, err := d.parentExists(ctx, "ev_ride_order", "ride_id", id)
		if err != nil {
			return err
		}
		charge, err := d.parentExists(ctx, "ev_charging_order", "order_id", id)
		if err != nil {
			return err
		}
		if !ride && !charge {
			return fmt.Errorf("参照完整性：ev_fault_report.order_id=%d 没有对应的骑行或充电订单", id)
		}
	case "ev_charging_order":
		// 充电桩已嵌入站点文档，校验 station_id 对应站点下确实存在 pile_id。
		if refMissing(doc, "pile_id") {
			return nil
		}
		stID := Int64(doc, "station_id")
		pileID := Int64(doc, "pile_id")
		st, err := d.FindOneCtx(ctx, "ev_station", bson.M{"station_id": stID})
		if err != nil {
			return err
		}
		for _, p := range SubList(st, "piles") {
			if Int64(p, "pile_id") == pileID {
				return nil
			}
		}
		return fmt.Errorf("参照完整性：ev_station %d 下不存在充电桩 %d", stID, pileID)
	case "ev_maintenance_appointment":
		// 维保方案已嵌入服务站文档。
		if refMissing(doc, "plan_id") {
			return nil
		}
		stID := Int64(doc, "station_id")
		planID := Int64(doc, "plan_id")
		st, err := d.FindOneCtx(ctx, "ev_maintenance_station", bson.M{"id": stID})
		if err != nil {
			return err
		}
		for _, p := range SubList(st, "plans") {
			if Int64(p, "id") == planID {
				return nil
			}
		}
		return fmt.Errorf("参照完整性：ev_maintenance_station %d 下不存在维保方案 %d", stID, planID)
	}
	return nil
}

func refsTouched(coll string, fields bson.M) bool {
	if coll == "ev_order_lock" && (Has(fields, "order_id") || Has(fields, "order_type")) {
		return true
	}
	if coll == "ev_fault_report" && Has(fields, "order_id") {
		return true
	}
	if (coll == "ev_charging_order" && (Has(fields, "station_id") || Has(fields, "pile_id"))) ||
		(coll == "ev_maintenance_appointment" && (Has(fields, "station_id") || Has(fields, "plan_id"))) {
		return true
	}
	for _, rule := range RefRules {
		if rule.Coll == coll && Has(fields, rule.Field) {
			return true
		}
	}
	return false
}

func (d *DB) checkUpdatedRefs(ctx context.Context, coll string, filter, fields bson.M) error {
	if !refsTouched(coll, fields) {
		return nil
	}
	cur, err := d.C(coll).Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			return err
		}
		for k, v := range fields {
			doc[k] = v
		}
		if err := d.CheckRefs(ctx, coll, doc); err != nil {
			return err
		}
	}
	return cur.Err()
}

func (d *DB) checkDeleteRefs(ctx context.Context, coll string, filter bson.M) error {
	key := parentKeys[coll]
	if key == "" && coll != "ev_ride_order" && coll != "ev_charging_order" {
		return nil
	}
	cur, err := d.C(coll).Find(ctx, filter)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			return err
		}
		id := Int64(doc, key)
		if id == 0 {
			id = Int64(doc, "_id")
		}
		for _, rule := range RefRules {
			if rule.Parent != coll {
				continue
			}
			n, err := d.C(rule.Coll).CountDocuments(ctx, bson.M{rule.Field: id})
			if err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("参照完整性：%s.%s=%d 仍被 %s.%s 引用，不能删除", coll, key, id, rule.Coll, rule.Field)
			}
		}
		if coll == "ev_ride_order" || coll == "ev_charging_order" {
			orderID := Int64(doc, key)
			lockType := "ride"
			if coll == "ev_charging_order" {
				lockType = "charging"
			}
			n, err := d.C("ev_order_lock").CountDocuments(ctx, bson.M{"order_type": lockType, "order_id": orderID})
			if err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("参照完整性：%s.%s=%d 仍被 ev_order_lock.order_id 引用，不能删除", coll, key, orderID)
			}
			n, err = d.C("ev_fault_report").CountDocuments(ctx, bson.M{"order_id": orderID})
			if err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("参照完整性：%s.%s=%d 仍被 ev_fault_report.order_id 引用，不能删除", coll, key, orderID)
			}
		}
	}
	return cur.Err()
}

// AuditRefs 扫描全部跨文档引用。嵌入关系不再需要扫描。
func (d *DB) AuditRefs() error {
	ctx := d.Ctx()
	for _, rule := range RefRules {
		cur, err := d.C(rule.Coll).Find(ctx, bson.M{})
		if err != nil {
			return err
		}
		for cur.Next(ctx) {
			var doc bson.M
			if err := cur.Decode(&doc); err != nil {
				_ = cur.Close(ctx)
				return err
			}
			if err := d.checkOneRule(ctx, rule, doc); err != nil {
				_ = cur.Close(ctx)
				return err
			}
		}
		if err := cur.Err(); err != nil {
			return err
		}
		_ = cur.Close(ctx)
	}
	for _, coll := range []string{"ev_order_lock", "ev_fault_report", "ev_charging_order", "ev_maintenance_appointment"} {
		cur, err := d.C(coll).Find(ctx, bson.M{})
		if err != nil {
			return err
		}
		for cur.Next(ctx) {
			var doc bson.M
			if err := cur.Decode(&doc); err != nil {
				_ = cur.Close(ctx)
				return err
			}
			if err := d.checkSpecialRefs(ctx, coll, doc); err != nil {
				_ = cur.Close(ctx)
				return err
			}
		}
		if err := cur.Err(); err != nil {
			return err
		}
		_ = cur.Close(ctx)
	}
	return nil
}

func (d *DB) checkOneRule(ctx context.Context, rule RefRule, doc bson.M) error {
	if refMissing(doc, rule.Field) {
		if rule.Optional {
			return nil
		}
		return fmt.Errorf("参照完整性：%s.%s 不能为空", rule.Coll, rule.Field)
	}
	id := Int64(doc, rule.Field)
	ok, err := d.parentExists(ctx, rule.Parent, rule.ParentField, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("参照完整性：%s.%s=%d 在 %s.%s 中不存在", rule.Coll, rule.Field, id, rule.Parent, rule.ParentField)
	}
	return nil
}
