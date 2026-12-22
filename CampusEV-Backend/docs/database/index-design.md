# CampusEV 索引、校验与过期设计

- 基线：`74e3661`。索引现状以 `database.md` 第 4 节和 `internal/db/migrate.go:220-289` 为准。
- 本文只设计。不删除任何现有索引。重复或疑似冗余的索引先列出，等新查询计划验证后再决定。
- `$indexStats` 的 ops=0 只说明统计窗口内没被用到，不能单独作为删除依据。
- 路径相对 `CampusEV-Backend/`。

MySQL 读者可以这样理解：索引用来避免整表扫描。唯一索引相当于唯一约束。部分索引只收录满足条件的行。TTL 索引会在时间字段到期后由数据库后台删除文档，删除不是准时发生的。

---

## 1. 查询与索引的对应关系

线上 explain 显示，按业务编号等值查找多为 COLLSCAN，因为查询用的是 `user_id`、`car_id`、`ride_id`、`order_id`，而这些字段没有自己的索引（`database.md` 第 10.6 节）。`_id` 索引存在，但业务查询没有走它。在确认 `_id` 等于业务编号之前，先给业务编号补唯一索引。

| 查询 | 代码位置 | 现状 | 设计 |
| --- | --- | --- | --- |
| `sys_user` `{user_id}` | `wallet.go:15`，`auth_handlers.go:193` | COLLSCAN | 唯一索引 `uk_user_id` `{user_id:1}` |
| `ev_vehicle` `{car_id}` | 多处按车读取 | COLLSCAN | 唯一索引 `uk_car_id` `{car_id:1}` |
| `ev_station` `{station_id}` | 站点读取 | COLLSCAN | 唯一索引 `uk_station_id` `{station_id:1}` |
| `ev_campus` `{id}` | 校区读取 | COLLSCAN | 唯一索引 `uk_campus_id` `{id:1}` |
| `ev_school` `{id}` | 学校列表按 `id` 排序 | COLLSCAN | 唯一索引 `uk_school_id` `{id:1}` |
| `ev_ride_order` `{ride_id}` | `ride_handlers.go:312` | COLLSCAN | 唯一索引 `uk_ride_id` `{ride_id:1}` |
| `ev_charging_order` `{order_id}` | `order_handlers.go:341` | COLLSCAN | 唯一索引 `uk_order_id` `{order_id:1}` |
| `ev_battery` `{battery_id}` | `swap.go` | 待补 explain | 唯一索引 `uk_battery_id` `{battery_id:1}` |
| `ev_user_pass` `{id}` | `ride_handlers.go:333` | 待补 explain | 唯一索引 `uk_user_pass_id` `{id:1}` |
| `ev_rfid_pass` `{id}` | 通行证读取 | 待补 explain | 唯一索引 `uk_rfid_pass_id` `{id:1}` |
| `ev_rfid_pass` `{user_id}` 排序 `id:-1` | `rfid_handlers.go:26` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_rfid_pass` `{private_vehicle.id}` | `admin_v4_misc.go:528`，`rfid_handlers.go:254` | COLLSCAN | 唯一部分索引，仅当 `private_vehicle.id` 存在 |
| `ev_rfid_access_log` `{pass_id}` 排序 `id:-1` | `rfid_handlers.go:135` | COLLSCAN | `{pass_id:1, id:-1}` |
| `ev_fault_report` `{user_id}` 排序 `id:-1` | `fault_handlers.go:154` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_fault_report` `{car_id}` | 引用检查 | 待补 explain | `{car_id:1}` |
| `ev_maintenance_appointment` `{user_id}` 排序 `id:-1` | `maintenance_handlers.go:167` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_credit_log` `{user_id}` 排序 `id:-1` | `credit_handlers.go:38` | COLLSCAN | `{user_id:1, id:-1}` |
| `ev_tire_pressure` `{car_id}` | `health.go:54` | COLLSCAN | `{car_id:1, id:-1}` |
| `ev_swap_cabinet` `{campus_id}` | `ops_handlers.go:59` | COLLSCAN | `{campus_id:1, id:1}` |
| `ev_swap_cabinet` `{station_id, status}` | 换电选柜 | COLLSCAN | `{station_id:1, status:1}` |
| `ev_home_pile` `{user_id}` | 家用桩查询 | COLLSCAN | `{user_id:1}` |
| `ev_learning_record` `{user_id, video_id, create_time}` | `credit.go:79` | 现有索引只有 `{user_id, create_time}` | `{user_id:1, video_id:1, create_time:1}` |
| `ev_battery_swap` `{user_id}` 排序 `swap_id:-1` | `ops_handlers.go:158` | 待补 explain | `{user_id:1, swap_id:-1}` |
| `ev_order_lock` `{order_type, order_id, status}` | `locks.go:44` | 现有计划未稳定用到订单号 | `{order_type:1, order_id:1, status:1}` |
| `sys_user` 实名占用 | `realname_handlers.go:103-108` | COLLSCAN | 见第 3 节部分唯一索引 |
| `ev_wallet_txn` `{user_id}` 排序 `create_time:-1` | `wallet_handlers.go:30` | 已走 `idx_user_time` | 保持 |
| `ev_ride_order` `{user_id}` 排序 `ride_id:-1` | `ride_handlers.go:455` | 已走 `idx_user_ride` | 保持 |
| `ev_charging_order` `{user_id}` 排序 `order_id:-1` | `order_handlers.go:45` | 已走 `idx_user_order` | 保持 |
| `ev_station` `{piles.pile_id}` | `embed.go:76` | 已走 `idx_piles_pile_id` | 保持唯一索引；重复的非唯一索引先留着 |
| `ev_user_pass` `{usages.ride_id}` | 核销核对 | 已走 `idx_usages_ride` | 保持 |
| `ev_ride_order` `{pass_usage.user_pass_id}` | 对账汇总 | 尚无此查询索引 | `{ "pass_usage.user_pass_id": 1 }`，仅当字段存在 |
| `ev_wallet_txn` `{idempotency_key}` | 支付幂等 | 字段尚未存在 | 部分唯一索引，仅当键为非空字符串 |
| `ev_vehicle` 列表 `{campus_id, status, plate_nature}` | `car_handlers.go` | 已走复合索引 | 保持 |
| `ev_user_pass` 选卡 `{user_id, kind, status}` | `ride_handlers.go` 开锁选卡 | 已走 `idx_user_kind_status` | 保持 |

建索引前，每个唯一索引都要先查重复值。发现重复则停止该索引，写入异常日志，不自动删文档。

---

## 2. 现有索引：保留、观察、暂不删除

下列索引继续保留。

| 集合 | 索引 | 原因 |
| --- | --- | --- |
| 各集合 | `_id_` | 主键索引 |
| `sys_user` | `uk_phone`、`idx_user_name` | 登录和用户名查询 |
| `ev_school` | `uk_school_code` | 学校编码唯一 |
| `ev_admin` | `uk_username` | 管理员登录 |
| `ev_station` | `idx_campus`、`uk_piles_pile_id`、`idx_piles_state` | 按校区列站、按桩号查找、按桩状态 |
| `ev_vehicle` | `idx_status`、`idx_plate`、`idx_campus_status_nature`、`idx_search_terms` | 列表、车牌、检索 |
| `ev_swap_cabinet` | `uk_cabinet_no` | 柜号唯一 |
| `ev_battery` | `uk_battery_no`、`idx_vehicle`、`idx_cabinet` | 电池号、按车、按柜 |
| `ev_charging_order` | `uk_order_no`、`idx_user_time`、`idx_user_type`、`idx_user_order` | 订单号和用户订单列表 |
| `ev_ride_order` | `uk_ride_no`、`idx_user_status`、`idx_user_ride` | 骑行号和用户列表 |
| `ev_wallet_txn` | `uk_txn_no`、`idx_user_time` | 流水号和用户流水 |
| `ev_credit_rule` | `uk_code` | 规则编码 |
| `ev_learning_record` | `idx_user_time` | 按用户和时间统计积分 |
| `ev_rfid_pass` | `uk_pass_no` | 通行号唯一 |
| `ev_weather` | `idx_city_date` | 按城市和日期取天气 |
| `ev_sms_code` | `idx_phone`、`ttl_sms_expire` | 按手机查验证码，到期删除 |
| `ev_order_lock` | `idx_vehicle_status`、`idx_user_status`、`idx_status_expire` | 查有效锁和过期锁 |
| `ev_fault_report` | `uk_report_no`、`idx_status` | 报修号和按状态列表 |
| `ev_car_mileage` | `idx_car_month` | 按车和月份 |
| `ev_user_pass` | `idx_user_kind_status`、`idx_usages_ride` | 选卡和按骑行号查近期核销 |
| `ev_config` | `idx_periods_id` | 按时段编号修改 |
| `ev_weather` | `ttl_weather_expire` | 到期删除，前提是文档有 Date 类型的 `expire_at` |
| `ev_rfid_access_log` | `ttl_access_time` | 180 天删除 |

暂不删除、先观察：

| 集合 | 索引 | 观察原因 |
| --- | --- | --- |
| `ev_station` | `idx_piles_pile_id` | 与 `uk_piles_pile_id` 键相同。唯一索引带部分条件 `{piles.0: {$exists:true}}`。线上按桩号查询实际走的是非唯一的 `idx_piles_pile_id`（ops=28），唯一索引 ops=0。两者语义不同，不能只因键相同就删。等按桩号查询的 explain 确认唯一索引能承担查找后，再决定是否删除非唯一索引。 |
| `ev_vehicle` | `idx_campus` | 它是 `idx_campus_status_nature` 的前缀。前缀索引有时仍会被只按 `campus_id` 的查询使用。删除前要对比这两种查询的 explain。 |
| `ev_user_pass` | `idx_user_status` `{user_id, status}` | 这是 V6 之前留下的索引，不在当前 `ensureIndexes` 清单里。`{user_id}` 排序 `id` 的查询曾用到它。它不是 `{user_id, kind, status}` 的前缀。保留到确认 `idx_user_kind_status` 或新的 `{user_id, id}` 能覆盖该查询。 |

---

## 3. 唯一约束与部分索引

| 名称 | 集合 | 键 | 条件 | 用途 |
| --- | --- | --- | --- | --- |
| `uk_user_id` | `sys_user` | `{user_id:1}` | 无 | 按用户编号读取 |
| `uk_realname_id_number` | `sys_user` | `{realname.id_number:1}` | `realname.status` 为 0 或 1，且证件号为非空字符串 | 审核中和已通过的证件号不能重复。驳回后释放 |
| `uk_realname_student_no` | `sys_user` | `{realname.student_no:1}` | 同上，学号非空 | 学号同样处理 |
| `uk_private_vehicle_id` | `ev_rfid_pass` | `{private_vehicle.id:1}` | `private_vehicle.id` 存在 | 按私人车编号反查，并防止编号重复 |
| `uk_active_vehicle_lock` | `ev_order_lock` | `{vehicle_id:1}` | `status=1` | 一辆车同时只有一把有效锁 |
| `uk_wallet_idempotency` | `ev_wallet_txn` | `{idempotency_key:1}` | 键为非空字符串 | 同一业务单只扣一次款 |
| `uk_pass_usage_ride` | `ev_ride_order` | `{ride_id:1}` | 已有 `uk_ride_id` 即可保证一单一条 `pass_usage` | 不另建 |

实名部分唯一索引的注意点：

- 线上 21 个用户都有实名子文档。建索引前统计 `status` 为 0 或 1 时，证件号、学号是否重复，以及是否有空字符串。
- 若已有重复，先输出名单，不建索引，不自动改用户资料。
- 驳回记录不进入索引，所以驳回后的证件号可以给另一个账号使用。

锁的部分唯一索引上线前，先确认没有同一车辆两条 `status=1` 的锁。线上审计时 21 条锁都是 `status=0`，当时没有有效锁。上线时要重新查。

---

## 4. TTL

| 集合 | 字段 | 现状 | 设计 |
| --- | --- | --- | --- |
| `ev_sms_code` | `expire_time` | TTL，`expireAfterSeconds=0` | 保持。TTL 只负责过期后删除，核销仍靠条件更新。 |
| `ev_weather` | `expire_at` | TTL 已建，但 25 条里 21 条没有 `expire_at` | 保持 TTL。另用迁移命令给缺失文档回填 Date 类型的 `expire_at`。回填规则统一为：能解析 `weather_date` 时，取该日期加 365 天；不能解析则写入异常日志。实时同步目前写的是“写入时刻加 365 天”（`weather_live.go:137-149`），与种子的“日期加一年”不一致。新写入也改为按 `weather_date` 加 365 天。 |
| `ev_rfid_access_log` | `access_time` | 180 天 | 保持。接口仍按“返回该证日志”编写，超过 180 天的记录会被删。是否符合产品要求，待确认。 |
| `ev_order_lock` | 无 TTL | 过期靠请求清理 | 继续不建 TTL。锁释放必须同时处理待支付订单，不能靠自动删文档完成。 |

TTL 字段必须是 BSON Date。缺字段或类型不对的文档不会被删除。

---

## 5. 校验器

现有 11 个集合已是 `validationLevel=strict`、`validationAction=error`（`database.md` 第 2 节）。金额改成分、以及新增字段之后，校验器要一起改。

渐进步骤：

1. 迁移金额和补字段期间，把相关集合临时改为 `validationLevel=moderate`。这样尚未改完的旧文档仍可更新。
2. 金额全部改为整数、抽查通过后，再改回 `strict`。
3. 新校验要求金额字段为 int 或 long，且余额 `>= 0`。
4. `sys_user` 增加可选的 `driver_license_history` 数组校验：元素为对象，含 `id`、`status`。
5. `ev_ride_order` 的 `pass_usage` 若存在，必须含 `user_pass_id` 和 `used_at`。
6. `ev_wallet_txn` 目前没有校验器。补上：必填 `txn_no`、`user_id`、`txn_type`、`amount`；金额为整数。
7. `ev_order_lock` 增加可选 `holder_token` 为字符串。

历史数据里已有的类型混用，先记录再决定是否清洗：

- `sys_user.campus_id` / `school_id`：long 与 int 混用。
- `ev_vehicle.campus_id`：long 与 int 混用。
- `ev_vehicle.image_paths`：1 条是字符串，其余是数组。
- 订单快照里的 `plate_nature` 为 long，车辆上的为 int。

这些不阻塞金额迁移。清洗命令单独做，且只在统计确认后执行。

---

## 6. 聚合

适合继续用聚合的地方：

- 管理端看板的计数和分组。
- 车辆健康分从骑行单和维保预约上的 `brake_rating.score` 汇总。
- 钱包累计充值和累计消费：改为按 `user_id` 匹配后 `$group` 求和，不再把该用户全部流水读进内存（`wallet.go:144-162`）。

不适合为了少一次查询而加 `$lookup` 的地方：

- 订单列表已经有名称快照，继续读快照。
- 用户余额、信用分、实名状态继续读用户文档上的嵌入字段。

---

## 7. 上线后的 explain 验收

对第 1 节每一条“设计”中的查询执行 `explain("executionStats")`，记录：

- 是否出现 COLLSCAN
- 使用的索引名
- `totalKeysExamined`
- `totalDocsExamined`
- `executionTimeMillis`

通过标准：

- 按业务编号的等值查找走 IXSCAN，`totalDocsExamined` 等于返回条数。
- 用户列表类查询走对应复合索引，不再为排序做整集扫描。
- 实名占用检查走证件号或学号索引。
- 不把当前小数据量下的 0 ms 当成性能提升结论。没有可靠的旧基准时，不写提升百分比。

重复索引是否删除，以这次 explain 为准，另开变更，不和建索引放在同一不可回退步骤里。
