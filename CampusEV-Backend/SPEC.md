# 校园电动车管理系统 · 后端实现规格（CampusEV-Backend）

## 0. 背景与目标

课程设计项目「校园电驴 CampusEV」配套后端。参考了一套在线电动车管理系统的接口思想（RuoYi 风格 `/dev-api`），
**全新实现一套 Go + MySQL 的电动车管理后端**，包含：

1. 面向 iOS App 的 REST API（路径、字段与现有 Swift 客户端完全兼容）
2. 共享电单车「骑行」业务（扫码开锁 → 骑行订单 → 还车计费）
3. 电动车「充电」业务（充电站 / 充电桩 / 充电订单 / 实时充电数据）
4. 换电记录、车辆里程、维保预约、胎压、天气等周边模块
5. Web 管理后台（服务端模板渲染，登录后管理所有数据）

现有 Swift 客户端在 `/Users/yoookino/Documents/期末作业/CampusEV`，只改 `AppConfig.baseURL` 即应可对接本后端。

## 1. 运行环境（已就绪）

- Go 1.27.5：`~/tools/go/bin/go`，**导出** `PATH="$HOME/tools/go/bin:$PATH"` 和 `GOPROXY=https://goproxy.cn,direct`
- MySQL 26.10：库 `campus_ev`，账号 `ev_app` / `EvApp@2026`，地址 `127.0.0.1:3306`
  - DSN 默认：`ev_app:EvApp@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local`
- 服务监听端口：**`:8088`**（8080 被占用，不要用）
- 工作目录：`/Users/yoookino/Documents/期末作业/CampusEV-Backend`

## 2. 技术要求

- 仅使用 Go 标准库 + 少量成熟依赖：`github.com/go-sql-driver/mysql`、`github.com/golang-jwt/jwt/v5`、`golang.org/x/crypto/bcrypt`
  （路由用 Go 1.22+ 的 `http.ServeMux` 方法路由即可，不要引入重型框架）
- 静态资源与模板用 `embed` 打进二进制；**不要引用任何外网 CDN**（CSS/JS 全部内联或本地文件）
- 启动时自动执行建表（`CREATE TABLE IF NOT EXISTS`）与首次种子数据（表为空时）
- 支持环境变量：`EV_PORT`（默认 8088）、`EV_DSN`、`EV_JWT_SECRET`（默认开发密钥）
- 代码结构清晰：`cmd/server`、`internal/...`、`migrations/schema.sql`、`web/templates`、`web/static`、`README.md`、`docs/API.md`、`scripts/smoke.sh`
- 中文注释、中文界面文案

## 3. 响应约定

统一响应壳：

```json
{ "code": 200, "msg": "接口调用成功", "data": ... }
```

分页列表：

```json
{ "code": 200, "msg": "查询成功", "total": 517, "rows": [ ... ] }
```

- 业务成功 `code=200`；未登录/Token 失效 `code=401`；业务错误 `code=500` 且 `msg` 为中文原因
- 鉴权：请求头 `Authorization: Bearer <JWT>`；JWT HS256，payload 含 `user_id`、`exp`（7 天）
- 时间格式统一 `"yyyy-MM-dd HH:mm:ss"` 字符串

## 4. 数据库表（MySQL 8+，utf8mb4）

所有表 InnoDB、含主键；金额 `DECIMAL(10,2)`；时间 `DATETIME`。

| 表名 | 说明 | 关键字段 |
|---|---|---|
| `sys_user` | 用户 | `user_id` PK AI, `user_name`, `nick_name`, `phonenumber` UNIQUE, `password`(bcrypt), `avatar`, `sex`, `status`, `create_time` |
| `ev_admin` | 后台管理员 | `id`, `username` UNIQUE, `password`(bcrypt), `nickname`, `create_time` |
| `ev_station` | 充电站 | `station_id` PK, `station_name`, `address`, `longitude`, `latitude`, `electricity_price`, `pic_path`, `status`, `create_time` |
| `ev_pile` | 充电桩 | `pile_id` PK, `station_id`, `pile_name`, `pile_no`, `pile_type`('1'直流/'2'交流), `pile_state`(1报警/2运行中/3空闲/5连接中), `voltage`(1=48V/2=60V), `rate`(1快/2慢), `capacity`, `addr`, `franchisees`, `create_time` |
| `ev_vehicle` | 车辆 | `car_id` PK, `car_name`(品牌), `car_models`, `license_tag`, `frame_number`, `total_power`, `total_torque`, `battery_capacity`, `battery_brand`, `consume_electricity`, `standard_total_mileage`, `drive_type`, `conductor`(车长mm), `wheelbase`, `curb_weight`, `trunk_volume`, `the_brand_of_the_vehicle`, `unique_identification_of_the_vehicle`, `image_paths`(JSON 数组), `status`(1空闲/2骑行中/3充电中/4维修/5停用), `current_station_id`, `create_time`, `update_time` |
| `ev_battery` | 电池 | `battery_id` PK, `battery_no` UNIQUE, `capacity`, `soc`(0-100), `status`(1在库/2装车/3充电/4故障), `vehicle_id`, `station_id` |
| `ev_battery_swap` | 换电记录 | `swap_id` PK, `swap_no`, `user_id`, `vehicle_id`, `old_battery_id`, `new_battery_id`, `station_id`, `swap_time` |
| `ev_charging_order` | 充电订单 | `order_id` PK, `order_no` UNIQUE, `user_id`, `car_id`, `station_id`, `pile_id`, `order_type`(1进行中/2待支付/3已完成/4已取消), `charged_quantity`(kWh), `charging_duration`(分钟), `estimated_remaining_duration`(分钟), `electricity_cost`, `service_fee`, `total_amount`, `payment_amount`, `payment_method`, `begin_time`, `end_time`, `payment_time`, `create_time` |
| `ev_ride_order` | 骑行订单 | `ride_id` PK, `ride_no` UNIQUE, `user_id`, `car_id`, `start_station_id`, `end_station_id`, `start_time`, `end_time`, `duration_min`, `distance_km`, `amount`, `status`(1骑行中/2待支付/3已完成/4已取消), `payment_time`, `create_time` |
| `ev_car_mileage` | 行驶里程 | `mileage_id` PK, `car_id`, `car_mileage`, `record_month`(如 202611), `create_time` |
| `ev_maintenance_station` | 维保服务站 | `id` PK, `service_station_name`, `city`, `address`, `phone`, `create_time` |
| `ev_maintenance_plan` | 维保方案 | `id` PK, `station_id`, `plan_name`, `maintenance_type`(0常规保养/1车辆维修), `price`, `duration`(天), `create_time` |
| `ev_maintenance_appointment` | 维保预约 | `id` PK, `appoint_no`, `user_id`, `car_id`, `station_id`, `station_name`, `customer_name`, `customer_phone`, `maintenance_time`, `status`(0待支付/1维保中/2已完成/3取消), `total_price`, `create_time` |
| `ev_tire_pressure` | 胎压检测 | `id` PK, `car_id`, `tire_position`, `pressure`, `temperature`, `warning_level`(0正常/1注意/2警告), `create_time` |
| `ev_weather` | 天气 | `id` PK, `city`, `weather_date`, `weather`, `temperature`, `wind`, `humidity` |
| `ev_city` | 城市 | `id` PK, `code`, `name`, `province` |
| `ev_sms_code` | 短信验证码 | `id` PK, `phone`, `code`, `expire_time`, `used` |
| `ev_home_pile` | 家用充电桩 | `id` PK, `user_id`, `pile_no`, `name`, `power`, `status`(0停用/1可用), `create_time` |
| `ev_home_pile_share` | 家用桩分享 | `id` PK, `home_pile_id`, `owner_user_id`, `address`, `price`, `available`(0/1), `create_time` |

外键可加可不加（用普通索引即可，便于种子数据与删除）；给高频查询列建索引（如 `ev_charging_order(user_id)`、`ev_ride_order(user_id)`、`ev_pile(station_id)`、`ev_vehicle(car_id)`）。

## 5. App API（前缀 `/dev-api`，路径与字段名必须与现有 Swift 模型一致）

### 5.1 认证

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/dev-api/sms/captcha?phoneNumber=` | 生成 6 位验证码入库；用户存在返回 `{code:200,data:112233}`；不存在返回 `code:500,msg:"用户不存在"` |
| GET | `/dev-api/sms/captchaNoReg?phoneNumber=` | 不校验用户是否存在，直接返回验证码（用于注册） |
| POST | `/dev-api/sms/login` | body `{mobile, smsCode}` → `{code:200,msg:"操作成功",token:"..."}`；校验验证码（5 分钟有效、用后失效）；用户不存在返回 500 |
| POST | `/dev-api/register` | body `{phone, password, captcha}` → 创建用户（用户已存在报错） |
| POST | `/dev-api/login` | body `{username, password}` 用户名密码登录（phone 或 userName 均可） |
| GET | `/dev-api/getInfo` | 需登录。返回 `{code:200,user:{...},roles:["common"],permissions:["*:*:*"]}` **注意 roles 是字符串数组** |
| POST | `/dev-api/logout` | 返回 200 即可 |

`SysUser` 字段：`userId, userName, nickName, phonenumber, avatar, email, sex, createTime`。

### 5.2 车辆

`GET /dev-api/bs-car/car/list?pageNum=1&pageSize=100&carName=` （免登录，也可带 token）
分页返回 `rows`，每个元素字段：
`carId, carName, carModels, licenseTag, frameNumber, totalPower, totalTorque, batteryCapacity, batteryBrand, consumeElectricity, standardTotalMileage, driveType, imagePaths:[...], theBrandOfTheVehicle, uniqueIdentificationOfTheVehicle, conductor, wheelbase, curbWeight, trunkVolume, createTime, remark, status, currentStationId`。
`carName` 参数做模糊匹配；`pageSize` 默认 10，测试会传 100。

### 5.3 充电站与充电桩

`GET /dev-api/bs-smart-charger/station/alllist` → `{code:200,msg:"接口调用成功",data:[...]}`
站点对象：`chargingStationId, chargingStationName, chargingStationAddr, longitude, latitude, electricityPrice, picPath, distance, bsChargingPileList:[桩对象...]`

`GET /dev-api/bs-smart-charger/pile/alllist` → `data:[桩对象...]`
桩对象：`chargingPileId, chargingStationId, chargingPileName, chargingPileNo, chargingPileState, chargingPileStateLable, chargingPileRateLable, chargingVoltageLable, chargingPileCapacity, chargingPileAddr, chargingPileType, chargingPileFranchisees, chargingStationName, chargingDuration(String), licenseTag`
状态中文：1 报警 / 2 运行中 / 3 空闲 / 5 连接中；`chargingPileRateLable`：快充/慢充；`chargingVoltageLable`：48V/60V；`chargingPileCapacity` 为电瓶车功率，快充 0.48 kW、慢充 0.24 kW。

### 5.4 充电订单（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/dev-api/bs-smart-charger/orders/list` | 当前用户订单数组（`data:[...]`），按 `chargingOrdersId` 倒序。订单对象字段见下 |
| POST | `/dev-api/bs-smart-charger/orders` | body `{chargingStationId, chargingPileId, carId}`。校验桩存在且空闲、车辆存在；车辆必须是本人私人车辆或租期内月租车辆，扫码骑行车和月卡用户不能选共享车。校验该用户没有进行中订单。创建订单：`order_type=1`，`order_no` 唯一字符串，`begin_time=now`；更新桩状态为 2 运行中、车辆状态为 3 充电中。返回 `{code:200,msg:"接口调用成功",data:<orderId>}` |
| PUT | `/dev-api/bs-smart-charger/orders` | body `{chargingStationId, chargingPileId, carId}`。结束当前用户进行中的订单：按 `begin_time` 到当前时间计算时长（分钟）与充电量（快充 0.48 kW、慢充 0.24 kW，单次不超过车辆电池容量，保留 2 位），电费 = 充电量 × 站点电价，服务费 = 充电量 × 0.2，总额 = 电费 + 服务费；`order_type=2` 待支付；更新桩回 3 空闲、车辆回 1 空闲。返回 `{code:200,msg:"接口调用成功",data:1}` |
| PUT | `/dev-api/bs-smart-charger/orders/payment` | body `{chargingOrdersId}`。把该用户 `order_type=2` 的订单改为 3 已完成，写 `payment_method="WECHAT"`、`payment_time=now`、`payment_amount=total_amount` |
| GET | `/dev-api/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/{carId}` | 返回该车当前进行中订单的实时数据对象：`homeChargingOrdersId, carId, homeChargingPileId, beginTime, endTime, chargedQuantity, chargingDuration, estimatedRemainingDuration`；无进行中订单时 `data:null`（HTTP 200） |

订单对象（列表与详情通用）字段：
`chargingOrdersId, chargingOrdersNo, chargingOrdersType, chargingOrdersTypeLable, chargingStationId, chargingStationName, chargingPileId, chargingPileName, chargingPileNo, carId, licenseTag, carModels, chargedQuantity, chargingDuration, estimatedRemainingDuration, totalOrderAmount, electricityCost, serviceFee, paymentAmount, pendingPaymentAmount, paidAmount, actualPaymentAmount, beginTime, endTime, paymentMethod, paymentTime, createTime`
- `chargingOrdersTypeLable`：进行中 / 待支付 / 已完成 / 已取消
- 进行中订单：`chargedQuantity`、`chargingDuration` 用实时计算值返回；`estimatedRemainingDuration` 按电池剩余电量和桩功率估算
- 待支付：`pendingPaymentAmount = totalOrderAmount`

### 5.5 里程

`POST /dev-api/bs-vehicle-owner/vehicle-mileage/list` body `{carId}`（需登录）→ `{code:200,msg:"接口调用成功",data:[{bsCarMileageId, carId, carMileage, createTime}]}`，按时间升序返回最近 12 条即可（或全量，客户端会裁）。

### 5.6 维保（需登录）

- `POST /dev-api/bs-vehicle-owner/maintenance-service-station/list` body `{}` → `data:[{id, serviceStationName, city, address, phone, remark}]`
- `POST /dev-api/bs-vehicle-owner/maintenance-appointment` body `{type, maintenanceServiceStationId, maintenanceServiceStationName, maintenanceTime, deliveryTime, appointTime, carId, customerName, customerPhone}` → 入库 `ev_maintenance_appointment`，返回 `{code:200,msg:"接口调用成功",data:{id, paymentAmount, paymentId}}`（返回新建预约 id，金额可为 0）
- `GET /dev-api/bs-vehicle-owner/maintenance-appointment/list` （补充，供后台/扩展）返回我的预约 `data:[...]`

### 5.7 骑行（新增，需登录，共享电单车）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/dev-api/ride/nearby?stationId=` | 返回 `data:[车辆对象...]`：`status=1` 空闲的车辆（可选按站点过滤） |
| POST | `/dev-api/ride/start` | body `{carId, stationId}`。校验车辆存在且 `status=1`；校验用户无进行中骑行。创建 `ev_ride_order`（status=1，status 1 骑行中，start_time=now，start_station_id）；更新车辆 `status=2`、`current_station_id=null`。返回 `{code:200,msg:"开锁成功",data:{rideId, rideNo}}` |
| GET | `/dev-api/ride/active` | 返回当前用户 status=1 的骑行订单（含 `rideId, rideNo, carId, carName, licenseTag, startStationName, startTime, durationMin, distanceKm, amount`），无则 `data:null` |
| POST | `/dev-api/ride/end` | body `{rideId, stationId}`。结束骑行：时长 = now - start_time（分钟，保留 2 位），距离 = 时长 × 0.25（km，保留 2 位），金额 = 1.5 + max(0, 时长-10) × 0.15（保留 2 位）；`status=2 待支付`，`end_time=now`，`end_station_id=stationId`；车辆 `status=1`、`current_station_id=stationId`。返回 `{code:200,data:{rideId, amount, durationMin, distanceKm}}` |
| POST | `/dev-api/ride/pay` | body `{rideId}`。把该用户 status=2 的骑行订单改为 3 已完成，写 `payment_time` |
| GET | `/dev-api/ride/orders` | 当前用户骑行订单列表 `data:[...]`，倒序。元素含：`rideId, rideNo, carId, carName, licenseTag, startStationId, startStationName, endStationId, endStationName, startTime, endTime, durationMin, distanceKm, amount, status, statusLabel, createTime`（`statusLabel`：骑行中/待支付/已完成/已取消） |

### 5.8 其他（可选加分，尽量实现）

- `GET /dev-api/bs-car/pressureDetection/list?carId=` → 胎压列表
- `GET /dev-api/bs-weather-report/weather/getCurrentDayData/{city}` → 当天天气
- `GET /dev-api/common/city/list`、`GET /dev-api/common/province/list` → 城市/省份
- `GET /dev-api/bs-smart-charger/orders/check` → `{code:200,data:<是否有进行中订单 bool/int>}`

## 6. Web 管理后台（`/admin`）

- 服务端渲染（`html/template` + `embed`），清爽现代风格，左侧导航 + 顶部栏，移动端可用
- 登录：`/admin/login`，账号 **admin / admin123**（`ev_admin` 表，bcrypt）；会话用 HttpOnly Cookie（随机 token 存内存 map 或表，带过期）
- 页面：
  1. `/admin` 数据看板：统计卡片（车辆总数 / 空闲车辆 / 充电站 / 充电桩 / 空闲桩 / 注册用户 / 今日订单 / 累计营收）、最近 10 条充电订单、最近 10 条骑行订单、各站点桩位状态分布（纯 CSS 条形图即可）
  2. `/admin/vehicles` 车辆管理：列表（分页/搜索）、新增、编辑、删除、状态切换
  3. `/admin/stations` 充电站管理：列表、新增、编辑、删除（含桩位状态一览）
  4. `/admin/piles` 充电桩管理：列表、筛选状态、修改状态
  5. `/admin/charging-orders` 充电订单：列表、状态筛选、查看详情
  6. `/admin/ride-orders` 骑行订单：列表、状态筛选
  7. `/admin/users` 用户管理：列表、启用/停用
  8. `/admin/maintenance` 维保：服务站列表 + 预约列表 + 状态修改
  9. `/admin/batteries` 电池与换电记录：列表
  10. `/admin/tire-pressure` 胎压检测：列表
- 所有表单带 CSRF 可省略（课程演示），但需校验登录

## 7. 种子数据（首次启动自动写入，必须丰富到能演示）

- 用户：`13812340721`（昵称「同学」，password 123456 的 bcrypt）、`admin`（普通用户）、再加 8 个用户「张伟、李娜、王芳、刘洋、陈静、赵磊、孙悦、周涛」等，手机号 13800000001~08
- 管理员：admin / admin123
- 充电站 4 个（围绕大连甘井子区某校园，经纬度在 38.94~38.99, 121.49~121.56 范围内；名称如「校园东门充电站」「图书馆充电站」「学生公寓充电站」「体育馆充电站」），电价 1.0~1.5
- 充电桩 40 个左右：每站 8~12 个，其中约 40% `pile_state=3 空闲`、45% `2 运行中`、10% `5 连接中`、5% `1 报警`；名称「1号充电桩」…；编号如 `CD-A001`
- 车辆 60 辆：品牌 雅迪、爱玛、台铃、九号、小牛、绿源；型号如「冠能 T7」「爱玛 N110」「台铃 超能版」「九号 F90」「小牛 UQi+」；车牌 辽B+5位；`status` 大多 1 空闲，少量 2 骑行中 / 3 充电中 / 4 维修；`image_paths` 可为 `[]` 或空数组（图片前端有占位）；`standard_total_mileage` 60~120 km；`battery_capacity` 1~2 kWh 左右；`total_power` 400~1200 W
- 里程记录：每辆车 6~12 个月的历史（2026 年 1~12 月），`record_month` 形如 `202611`，里程随机 80~400
- 电池 30 个（状态分布），换电记录 20 条
- 充电订单 30 条：含已完成/待支付/进行中等（注意进行中订单关联的桩状态=2、车辆状态=3，并且只给 2~3 个用户）
- 骑行订单 25 条：已完成为主，1~2 条进行中
- 维保服务站 4 个、维保方案 8 个、预约 6 条
- 胎压记录 20 条、天气 7 天、城市 10 个（大连、沈阳、北京、上海、广州、深圳、杭州、成都、武汉、西安）

## 8. 验证要求（必须自己执行通过）

```bash
export PATH="$HOME/tools/go/bin:$PATH" GOPROXY=https://goproxy.cn,direct
cd /Users/yoookino/Documents/期末作业/CampusEV-Backend
go build ./... && go vet ./...
go run ./cmd/server &          # 监听 :8088
curl -s localhost:8088/healthz
# 必测：sms/captcha → sms/login → getInfo → car/list → station/alllist → pile/alllist
#      → 开始充电 → orders/list → 实时数据 → 结束充电 → payment → 里程 → 维保站 → 维保预约
#      → ride/nearby → ride/start → ride/active → ride/end → ride/pay → ride/orders
#      → /admin/login 登录后访问 /admin 各页面返回 200
```

把上述流程写成 `scripts/smoke.sh` 并执行通过；`docs/API.md` 列出全部接口；`README.md` 写清启动方式、账号、目录结构。

## 9. 注意事项

- 不要修改 `/Users/yoookino/Documents/期末作业/CampusEV`（iOS 工程），那是另一个任务的产物
- 服务端口必须是 8088
- 种子数据插入要幂等（重复启动不重复插入）
- 所有金额、里程等浮点输出为 JSON number（保留两位小数即可）
- 时间用本地时区 `time.Local`（Asia/Shanghai）
