# CampusEV 索引、校验与过期设计

- 基线：`74e3661`。索引现状以 `database.md` 和 `internal/db/migrate.go` 为准。
- `_id` 与业务编号、证件号重复，以 `database.md` 第 11 节设计前补查为准。
- 本文只设计。不删除任何现有索引。
- 路径相对 `CampusEV-Backend/`。

部分索引的 `partialFilterExpression` 按 MongoDB 8.0 可写的运算符来写。可以使用等值、`$in`、`$gt`、`$gte`、`$lt`、`$lte`、`$exists`、`$type`。不使用 `$ne`。查询要使用某个部分索引，查询条件必须包含该索引的过滤条件。只写一个更宽的条件，数据库不会选用这个部分索引。

---

## 1. 查询与索引的对应关系

补查确认：有独立业务主键的非 legacy 集合，`_id` 全部等于业务编号。按业务编号查找仍先补业务字段唯一索引，因为现有查询写的是业务字段，而且这些查询目前是 COLLSCAN。`ev_sms_code` 当前 0 条，`_id` 类型待确认。

| 查询 | 代码位置 | 现状 | 设计 |
| --- | --- | --- | --- |
| `sys_user` `{user_id}` | `wallet.go`，`auth_handlers.go` | COLLSCAN | 唯一索引 `uk_user_id` `{user_id:1}` |
| `ev_vehicle` `{car_id}` | 多处按车读取 | COLLSCAN | 唯一索引 `uk_car_id` `{car_id:1}` |
| `ev_station` `{station_id}` | 站点读取 | COLLSCAN | 唯一索引 `uk_station_id` `{station_id:1}` |
| `ev_campus` `{id}` | 校区读取 | COLLSCAN | 唯一索引 `uk_campus_id` `{id:1}` |
| `ev_school` `{id}` | 学校列表 | COLLSCAN | 唯一索引 `uk_school_id` `{id:1}` |
| `ev_ride_order` `{ride_id}` | `ride_handlers.go` | COLLSCAN | 唯一索引 `uk_ride_id` `{ride_id:1}` |
| `ev_charging_order` `{order_id}` | `order_handlers.go` | COLLSCAN | 唯一索引 `uk_order_id` `{order_id:1}` |
| `ev_battery` `{battery_id}` | `swap.go` | 待补 explain | 唯一索引 `uk_battery_id` `{battery_id:1}` |
| `ev_user_pass` `{id}` | 还车核销 | 待补 explain | 唯一索引 `uk_user_pass_id` `{id:1}` |
| `ev_rfid_pass` `{id}` | 通行证读取 | 待补 explain | 唯一索引 `uk_rfid_pass_id` `{id:1}` |
| `ev_rfid_pass` `{user_id}` 排序 `id:-1` | `rfid_handlers.go` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_rfid_pass` `{private_vehicle.id}` | 私人车反查 | COLLSCAN | 部分唯一索引，见第 3 节 |
| `ev_rfid_access_log` `{pass_id}` 排序 `id:-1` | `rfid_handlers.go` | COLLSCAN | `{pass_id:1, id:-1}` |
| `ev_fault_report` `{user_id}` 排序 `id:-1` | `fault_handlers.go` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_fault_report` `{car_id}` | 引用检查 | 待补 explain | `{car_id:1}` |
| `ev_maintenance_appointment` `{user_id}` 排序 `id:-1` | `maintenance_handlers.go` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_credit_log` `{user_id}` 排序 `id:-1` | `credit_handlers.go` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_tire_pressure` `{car_id}` | `health.go` | COLLSCAN | `{car_id:1, id:-1}` |
| `ev_swap_cabinet` `{campus_id}` | `ops_handlers.go` | COLLSCAN | `{campus_id:1, id:1}` |
| `ev_swap_cabinet` `{station_id, status}` | 换电选柜 | COLLSCAN | `{station_id:1, status:1}` |
| `ev_home_pile` `{user_id}` | 家用桩查询 | COLLSCAN | `{user_id:1}` |
| `ev_learning_record` `{user_id, video_id, create_time}` | `credit.go` 的 `learnedToday` | 现有索引只有 `{user_id, create_time}` | `{user_id:1, video_id:1, create_time:1}` |
| `ev_battery_swap` `{user_id}` 排序 `swap_id:-1` | `ops_handlers.go` | 待补 explain | `{user_id:1, swap_id:-1}` |
| `ev_order_lock` `{order_type, order_id, status}` | `locks.go` | 未稳定用到订单号 | `{order_type:1, order_id:1, status:1}` |
| `sys_user` 实名占用 | `realname_handlers.go:103-108` | COLLSCAN，条件含 `$ne` | 改写查询，见第 3 节 |
| 进行中骑行、进行中充电 | `ride_handlers.go:124`，`order_handlers.go:145` | 先 count 再插入 | 部分唯一索引，见第 3 节 |
| `ev_wallet_txn` `{idempotency_key}` | 支付和充值幂等 | 字段尚未存在 | 部分唯一索引，见第 3 节 |
| `ev_ride_order` `{pass_usage.user_pass_id}` | 对账汇总 | 尚无此索引 | 部分索引，见第 3 节 |

建索引前，每个唯一索引都要先查重复值。发现重复则停止该索引，写入异常日志，不自动删文档。

---

## 2. 现有索引：保留、观察、暂不删除

下列索引继续保留：各集合 `_id_`；`sys_user` 的 `uk_phone`、`idx_user_name`；`ev_school.uk_school_code`；`ev_admin.uk_username`；`ev_station` 的 `idx_campus`、`uk_piles_pile_id`、`idx_piles_state`；`ev_vehicle` 的列表和检索索引；`ev_swap_cabinet.uk_cabinet_no`；`ev_battery` 的电池号、按车、按柜索引；充电单和骑行单的订单号与用户列表索引；`ev_wallet_txn` 的 `uk_txn_no`、`idx_user_time`；`ev_credit_rule.uk_code`；`ev_learning_record.idx_user_time`；`ev_rfid_pass.uk_pass_no`；`ev_weather.idx_city_date`；`ev_sms_code` 的 `idx_phone`、`ttl_sms_expire`；`ev_order_lock` 的现有查询索引；`ev_fault_report` 的报修号和状态索引；`ev_car_mileage.idx_car_month`；`ev_user_pass` 的 `idx_user_kind_status`、`idx_usages_ride`；`ev_config.idx_periods_id`；`ev_weather.ttl_weather_expire`；`ev_rfid_access_log.ttl_access_time`。

暂不删除、先观察：

| 集合 | 索引 | 观察原因 |
| --- | --- | --- |
| `ev_station` | `idx_piles_pile_id` | 与 `uk_piles_pile_id` 键相同，但唯一索引带部分条件。等 explain 确认唯一索引能承担按桩号查找后，再决定是否删除非唯一索引。 |
| `ev_vehicle` | `idx_campus` | 它是 `idx_campus_status_nature` 的前缀。删除前对比 explain。 |
| `ev_user_pass` | `idx_user_status` | V6 之前留下的索引。保留到确认新索引能覆盖原查询。 |

---

## 3. 部分索引的准确条件

### 3.1 实名证件号

```javascript
{
  key: { "realname.id_number": 1 },
  name: "uk_realname_id_number",
  unique: true,
  partialFilterExpression: {
    "realname.status": { $in: [0, 1] },
    "realname.id_number": { $gt: "" }
  }
}
```

### 3.2 实名学号

```javascript
{
  key: { "realname.student_no": 1 },
  name: "uk_realname_student_no",
  unique: true,
  partialFilterExpression: {
    "realname.status": { $in: [0, 1] },
    "realname.student_no": { $gt: "" }
  }
}
```

补查第 11.2 节：21 个用户都有实名，`status` 全部为 1，已驳回 0；证件号和学号的空值都是 0，重复组都是 0。建索引前由迁移命令再统计一次。

现有占用查询是：

```javascript
{
  user_id: { $ne: uid },
  "realname.status": { $ne: 2 },
  $or: [
    { "realname.id_number": idNumber },
    { "realname.student_no": studentNo }
  ]
}
```

这条查询不能使用上面两个部分索引，原因有两个：过滤条件不是索引所要求的 `$in: [0, 1]` 和 `$gt: ""`；`$or` 两侧分别对应两个索引。

改写为两次查询，任意一次命中即视为已占用：

```javascript
{
  user_id: { $ne: uid },
  "realname.status": { $in: [0, 1] },
  "realname.id_number": { $gt: "", $eq: idNumber }
}
```

```javascript
{
  user_id: { $ne: uid },
  "realname.status": { $in: [0, 1] },
  "realname.student_no": { $gt: "", $eq: studentNo }
}
```

`$eq` 可以和 `$gt` 写在同一字段上。若提交的证件号或学号本身是空字符串，不走这两个索引，直接按现有参数错误拒绝。

驳回（`status=2`）的记录不进入索引，证件号和学号可以再被使用。这与现有规则一致。

### 3.3 其他部分索引

私人车编号：

```javascript
{
  key: { "private_vehicle.id": 1 },
  name: "uk_private_vehicle_id",
  unique: true,
  partialFilterExpression: { "private_vehicle.id": { $gt: 0 } }
}
```

按私人车编号反查时，查询必须带 `"private_vehicle.id": { $gt: 0 }`，并写上要查的编号。

有效订单锁：

```javascript
{
  key: { vehicle_id: 1 },
  name: "uk_active_vehicle_lock",
  unique: true,
  partialFilterExpression: { status: 1 }
}
```

判断有效锁的查询必须包含 `status: 1`。过期但仍为 `status: 1` 的锁仍在这个索引里，所以插入新锁前必须先把它们改成 `status: 0`。

流水幂等键：

```javascript
{
  key: { idempotency_key: 1 },
  name: "uk_wallet_idempotency",
  unique: true,
  partialFilterExpression: { idempotency_key: { $gt: "" } }
}
```

按幂等键查找时，查询必须包含 `idempotency_key: { $gt: "" }`。

骑行核销对账：

```javascript
{
  key: { "pass_usage.user_pass_id": 1 },
  name: "idx_pass_usage_pass",
  partialFilterExpression: { "pass_usage.user_pass_id": { $gt: 0 } }
}
```

进行中的骑行，按用户：

```javascript
{
  key: { user_id: 1 },
  name: "uk_active_ride_user",
  unique: true,
  partialFilterExpression: { status: 1 }
}
```

进行中的骑行，按车辆：

```javascript
{
  key: { car_id: 1 },
  name: "uk_active_ride_car",
  unique: true,
  partialFilterExpression: { status: 1 }
}
```

进行中的充电，按用户：

```javascript
{
  key: { user_id: 1 },
  name: "uk_active_charge_user",
  unique: true,
  partialFilterExpression: { order_type: 1 }
}
```

进行中的充电，按车辆：

```javascript
{
  key: { car_id: 1 },
  name: "uk_active_charge_car",
  unique: true,
  partialFilterExpression: { order_type: 1 }
}
```

进行中的充电，按桩：

```javascript
{
  key: { pile_id: 1 },
  name: "uk_active_charge_pile",
  unique: true,
  partialFilterExpression: { order_type: 1 }
}
```

开锁和开始充电时，检查进行中订单的查询必须分别包含 `status: 1` 或 `order_type: 1`。现有 count 已经使用这两个等值条件，建索引后可以继续用，但并发正确性以唯一索引和事务为准。

上线前检查：

- 同一用户是否已有两张进行中骑行单或充电单。
- 同一车辆是否已有两张进行中骑行单或充电单。
- 同一充电桩是否已有两张进行中充电单。
- 同一车辆是否已有两条 `status=1` 的锁。

发现重复则不建对应索引，先列出单据，不自动取消订单。

---

## 4. TTL

| 集合 | 字段 | 设计 |
| --- | --- | --- |
| `ev_sms_code` | `expire_time` | 保持。TTL 只负责过期删除，核销仍靠条件更新。 |
| `ev_weather` | `expire_at` | 保持 TTL。迁移命令给缺失文档回填 Date。能解析 `weather_date` 时，取该日期加 365 天。新写入也按这个规则。 |
| `ev_rfid_access_log` | `access_time` | 保持 180 天。 |
| `ev_order_lock` | 无 TTL | 继续不建 TTL。 |

---

## 5. 校验器

1. 金额迁移期间，相关集合临时改为 `validationLevel=moderate`。
2. 已结算金额全部改为整数、电价改为 Decimal128、抽查通过后，改回 `strict`。
3. 已结算金额字段为 int 或 long，余额 `>= 0`。
4. `electricity_price` 为 Decimal128。
5. `sys_user` 增加可选的 `driver_license_history`。
6. `ev_ride_order.pass_usage` 若存在，必须含 `user_pass_id` 和 `used_at`。
7. `ev_wallet_txn` 补校验器：必填 `txn_no`、`user_id`、`txn_type`、`amount`；金额为整数。
8. `ev_order_lock` 增加可选 `holder_token`。

int 与 long 混用、以及 `image_paths` 的字符串，由单独的清洗版本处理，规则见 `data-model.md` 第 12.3 节。清洗完成前，校验器不把这些字段收成单一 BSON 类型，避免旧文档无法更新。

---

## 6. 聚合

- 管理端看板继续用聚合。
- 车辆健康分继续从订单和预约上的刹车评分汇总。
- 钱包累计充值和累计消费改为按 `user_id` 匹配后 `$group` 求和，不再把该用户全部流水读进内存。
- 订单列表继续读快照，不为了显示名称再 `$lookup`。

---

## 7. 上线后的 explain 验收

对第 1 节和第 3 节的查询执行 `explain("executionStats")`，记录是否 COLLSCAN、索引名、`totalKeysExamined`、`totalDocsExamined`。

通过标准：

- 按业务编号的等值查找走 IXSCAN。
- 实名占用的两条改写查询分别走 `uk_realname_id_number` 和 `uk_realname_student_no`。
- 用旧的 `$ne: 2` 查询做对照：它不应被当作已经用上部分索引的证据。
- 进行中订单、有效锁、幂等键的查询都带上对应的部分过滤条件，并走第 3 节的索引。
- 不把当前小数据量下的 0 ms 当成性能提升结论。

这些 explain 在本地副本集的集成测试里执行，不连接真实库。测试名见 `migration-plan.md`。
