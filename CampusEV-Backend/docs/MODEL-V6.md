# CampusEV 文档模型 v6（MongoDB 非关系化改造）

> 对外 `/dev-api` 与管理后台字段保持不变；变化只在存储文档结构。
> 所有业务数字 id（user_id / car_id / station_id / pile_id / ride_id / order_id ...）继续保留。
> 子文档里的 id 仍是数字业务键；跨聚合引用继续用 `store.RefRules` 校验，嵌入关系不再校验。

## 1. 集合变化（41 业务集合 → 30）

移除的顶层集合（改为嵌入子文档）：
- `ev_wallet` → `sys_user.wallet`
- `ev_credit_account` → `sys_user.credit`
- `ev_realname` → `sys_user.realname`
- `ev_driver_license` → `sys_user.driver_license`
- `ev_private_vehicle` → `ev_rfid_pass.private_vehicle`
- `ev_pass_usage` → `ev_user_pass.usages[]`
- `ev_pile` → `ev_station.piles[]`
- `ev_speed_period` → `ev_config`（`_id: "speed_periods"` 单文档的 `periods[]`）
- `ev_home_pile_share` → `ev_home_pile.shares[]`
- `ev_maintenance_plan` → `ev_maintenance_station.plans[]`
- `ev_brake_rating` → `ev_ride_order.brake_rating`（骑行评价）或 `ev_maintenance_appointment.brake_rating`（维保复检）

保留为独立集合：counters, ev_schema_flag, ev_config, ev_school, ev_campus, sys_user, ev_admin,
ev_station, ev_vehicle, ev_swap_cabinet, ev_battery, ev_battery_swap, ev_charging_order,
ev_ride_order, ev_wallet_txn, ev_pass_product, ev_user_pass, ev_credit_log, ev_credit_rule,
ev_learning_video, ev_learning_record, ev_rfid_pass, ev_rfid_access_log, ev_car_mileage,
ev_maintenance_station, ev_maintenance_appointment, ev_tire_pressure, ev_weather, ev_city,
ev_sms_code, ev_home_pile, ev_order_lock, ev_fault_report。

## 2. 嵌入结构与快照字段

### sys_user（新增内嵌子文档，字段名沿用旧表列名）
```
wallet:         { balance, updated_at }
credit:         { score, academic_year, updated_at }
realname:       { id, id_type, real_name, id_number, id_front_img, id_back_img, student_no,
                  school_id, campus_id, student_card_img, status, reject_reason, reviewer,
                  reviewed_at, create_time, update_time }
driver_license: { id, license_no, license_class, valid_from, valid_until, image_path,
                  status, reject_reason, reviewer, reviewed_at, create_time, update_time }
campus:         { id, name }   // 校区快照，切换校区/后台改校区时同步
```
`realname` / `driver_license` 是 1:1 子文档；`driver_license` 只保留最新一条（重提覆盖，id 取 counter `ev_driver_license`）。
`realname` 唯一性检查改为跨 `sys_user` 查询：`{"user_id": {"$ne": uid}, "realname.status": {"$ne": 2}, "$or": [{"realname.id_number": ...}, {"realname.student_no": ...}]}`。
`EnsureWallet` 写 `sys_user.wallet`；`EnsureCreditAccount` 写 `sys_user.credit`。

### ev_station
```
campus: { id, name }
piles: [ { pile_id, station_id, pile_name, pile_no, pile_type, pile_state, voltage, rate,
           capacity, addr, franchisees, license_tag, create_time } ]
```
唯一索引 `{"piles.pile_id": 1}`；普通索引 `{"piles.pile_state": 1}`。
按桩 id 查找用 `store.FindPile(db, pileID) (station bson.M, pile bson.M, err error)`；
改桩状态用 `store.SetPileState(db, pileID, state)` / `store.CompareSetPileState(db, pileID, from, to)`。

### ev_config（新集合）
```
{ _id: "speed_periods", periods: [ { id, campus_id, name, days_of_week, start_time,
    end_time, max_speed, enabled, create_time } ] }
```
限速时段 id 仍用 counter `ev_speed_period`。修改/删除用 arrayFilters / `$pull`。

### ev_vehicle
```
campus:  { id, name }
station: { station_id, station_name, longitude, latitude } | nil
health:  { score, label, tire_score, battery_score, brake_score, battery_soc, battery_health,
           battery_status, tire_warning, brake_count, offline, offline_reason, updated_at }
search_terms: [ "雅迪", "冠能", "t7", ... ]   // 2-gram 多键索引，替代正则全表扫描
```
删除旧的平铺 health_score / health_label / brake_score / battery_soc 字段，统一读 `vehicle.health.*`。
`store.VehicleSearchTerms(doc)` 生成检索词；`CarList` 的 `carName` 过滤改为 `{"search_terms": {"$all": store.SearchTerms(carName)}}`。

### ev_ride_order
```
user:          { user_id, nick_name, phonenumber }
car:           { car_id, car_name, license_tag, plate_city, plate_nature, car_models }
campus:        { id, name }
start_station: { station_id, station_name } | nil
end_station:   { station_id, station_name } | nil
brake_rating:  { id, user_id, car_id, ride_id, score, comment, create_time } | 缺省
pass_usage:    { user_pass_id, used_at } | 缺省
```
`ev_ride_order` 仍保留平铺的 `car_id/user_id/campus_id/start_station_id/end_station_id/user_pass_id/status/...`。
`RideBrakeRated` 改为判断骑行订单文档是否存在 `brake_rating` 子文档。

### ev_charging_order
```
user:    { user_id, nick_name, phonenumber }
car:     { car_id, car_name, license_tag, car_models, plate_city, plate_nature, battery_capacity }
station: { station_id, station_name, electricity_price }
pile:    { pile_id, pile_name, pile_no, rate, capacity }
```

### ev_fault_report
```
car:      { car_id, car_name, license_tag }
user:     { user_id, nick_name, phonenumber }
images:   [ ... ]           // 统一为数组
timeline: [ { status, handler, remark, time } ]   // 处理轨迹，有界
```
状态变更时 `$push` 一条 timeline。

### ev_battery_swap
```
user:        { user_id, nick_name, phonenumber }
car:         { car_id, car_name, license_tag }
station:     { station_id, station_name }
cabinet:     { id, name, cabinet_no } | nil
old_battery: { battery_id, battery_no, soc, health }
new_battery: { battery_id, battery_no, soc, health }
```

### ev_maintenance_appointment
```
user:         { user_id, nick_name, phonenumber }
car:          { car_id, car_name, license_tag }
station:      { id, service_station_name }
plan:         { id, plan_name, maintenance_type, price, duration } | nil
brake_rating: { id, user_id, car_id, ride_id(-appointID), score, comment, create_time } | 缺省
```

### ev_rfid_pass
```
private_vehicle: { id, user_id, plate_city, plate_no, brand, model, color, vin,
                   rfid_pass_id, status, create_time } | 缺省
```
按私人车 id 反查：`db.FindOne("ev_rfid_pass", bson.M{"private_vehicle.id": pvID})`。

### ev_user_pass
```
usages: [ { ride_id, used_at } ]   // 最多保留最近 100 条（$slice: -100）
```
核销时用 `findOneAndUpdate` 原子完成：`remaining_count` 减 1、条件置 status=2、`$push` usage。

### ev_home_pile
```
shares: [ { id, home_pile_id, owner_user_id, address, price, available, create_time } ]
```

### ev_maintenance_station
```
plans: [ { id, station_id, plan_name, maintenance_type, price, duration, create_time } ]
```

## 3. store 新增辅助函数（internal/store/embed.go / query.go）

```go
store.Sub(doc, "wallet")                 // 嵌套子文档 bson.M
store.SubList(doc, "piles")              // 嵌入数组 []bson.M
store.SubInt/SubStr/SubFloat/SubTime(doc, key, field)
store.FindPile(db, pileID) (station, pile, err)
store.SetPileState(db, pileID, state) (int64, error)
store.CompareSetPileState(db, pileID, from, to) (int64, error)
store.SearchTerms(s) []string
store.VehicleSearchTerms(doc) []string
db.FindOneProjected(coll, filter, projection)
db.Aggregate(coll, mongo.Pipeline) ([]bson.M, error)
db.UpdateReturning(coll, filter, update) (bson.M, error)          // findOneAndUpdate After
db.UpdateReturningOpts(coll, filter, update, opts) (bson.M, error)
db.SetIfMissing(coll, filter, field, value) (int64, error)
db.PushArray(coll, filter, field, elem, slice)
```

## 4. 原生特性约定

- TTL 索引：`ev_sms_code.expire_time`（expireAfterSeconds=0）、`ev_weather.expire_at`（0，写入时设 weather_date+365 天）、`ev_rfid_access_log.access_time`（180 天）。
- 多键索引：`ev_station.piles.pile_id`（unique）、`ev_station.piles.pile_state`、`ev_vehicle.search_terms`、`ev_user_pass.usages.ride_id`。
- 复合索引：`ev_ride_order {user_id:1, status:1}`、`{user_id:1, ride_id:-1}`；`ev_charging_order {user_id:1, order_type:1}`、`{user_id:1, order_id:-1}`；`ev_vehicle {campus_id:1, status:1, plate_nature:1}`；`ev_station {campus_id:1}`；`ev_user_pass {user_id:1, kind:1, status:1}`。
- 嵌套 JSON Schema 校验器：`sys_user.wallet.balance>=0`、`sys_user.credit.score 0..100`、`ev_ride_order.brake_rating.score 1..5`、`ev_station.piles[].pile_state/rate` 等。
- 原子操作：钱包 `$inc`（`sys_user.wallet.balance` 条件 `$gte`）、通行证核销 pipeline 更新、桩状态 `CompareSetPileState`、刹车评分 `findOneAndUpdate` 仅当 `brake_rating` 不存在。
- 聚合管道：后台 Dashboard 用 `$facet` / `$group`；车辆健康分从 `ev_ride_order.brake_rating` + `ev_maintenance_appointment.brake_rating` 聚合。
- 迁移：`internal/db/schema_v6.go` 的 `EnsureDocModelV6` 幂等迁移旧集合数据、回填快照、把旧集合改名为 `legacy_<name>`，写 `ev_schema_flag {k:"doc_model_v6", v:"1"}`。
