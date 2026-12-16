# CampusEV API 文档

基础路径：`http://127.0.0.1:8088/dev-api`  
鉴权：需登录接口在请求头携带 `Authorization: Bearer <JWT>`。

## 响应约定

- 通用：`{ "code": 200, "msg": "...", "data": ... }`
- 分页：`{ "code": 200, "msg": "查询成功", "total": n, "rows": [...] }`
- `code=401` 未登录；`code=500` 业务错误（`msg` 为中文）

---

## 认证

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/sms/captcha?phoneNumber=` | 已注册用户获取验证码（`data` 为 6 位数字） |
| GET | `/sms/captchaNoReg?phoneNumber=` | 注册用验证码 |
| POST | `/sms/login` | Body: `{ "mobile", "smsCode" }` → `token` |
| POST | `/register` | Body: `{ phone, password, captcha, nickName?, schoolId?, campusId? }`；验证码必填；成功 `data`: `{ userId, phone, token }` |
| POST | `/login` | Body: `{ "username", "password" }` → `token` |
| GET | `/getInfo` | 用户 + `roles`/`permissions`；顶层：`schoolId`,`campusId`,`campusName`,`realNameStatus`,`licenseStatus`,`creditScore`,`balance`,`hasMonthlyRent`,`monthlyRentVehicleId` |
| POST | `/user/avatar` | 更新当前用户头像，Body: `{ "avatar": "/uploads/..." }` |
| POST | `/logout` | 退出 |

---

## 校区

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/common/school/list` | 学校列表 |
| GET | `/common/campus/list?schoolId=` | 校区列表 |
| POST | `/user/campus/switch` | Body: `{ "campusId" }`；骑行中（`status=1`）不可切换 |

---

## 故障申报（V3）

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/fault/report` | 非月租用户报障；Body: `{ carId, orderId?, faultType(1-6), description, images?, locationText?, latitude?, longitude? }` |
| GET | `/fault/reports` | 我的申报列表 |
| GET | `/fault/reports/{id}` | 详情（本人） |

---

## 钱包

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/wallet` | 余额与累计充值/消费 |
| GET | `/wallet/transactions` | 流水（倒序） |
| POST | `/wallet/recharge` | Body: `{ "amount", "channel" }`（WECHAT/ALIPAY/CAMPUS_CARD，模拟到账） |

---

## 卡券与月租

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/pass/products` | 次卡产品 |
| POST | `/pass/buy` | 购买次卡（扣余额） |
| GET | `/pass/mine` | 我的卡券/月租 |
| POST | `/rent/monthly` | Body: `{ "vehicleId", "months?" }` |

---

## 信用分

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/credit/me` | 分数、状态、学习上限、下次重置日 |
| GET | `/credit/logs` | 变更记录 |
| GET | `/credit/rules` | 扣分规则 |
| GET | `/credit/learning/videos` | 学习视频 |
| POST | `/credit/learning/complete` | Body: `{ "videoId" }` |

---

## 实名 / 驾照 / 上传

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/common/upload` | multipart `file` → `{ "url" }` |
| POST | `/user/avatar` | 登录用户更新头像；Body: `{ "avatar": "/uploads/..." }`，须为已上传文件路径 |
| GET/POST | `/realname/me`, `/realname/submit` | 实名查询/提交 |
| GET/POST | `/license/me`, `/license/submit` | 驾照查询/提交 |

---

## RFID 与私人车

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/rfid/passes` | 我的通行证 |
| POST | `/rfid/passes/apply` | 申请 |
| POST | `/rfid/passes/{id}/lost` \| `unlost` \| `cancel` | 挂失/解挂/注销 |
| GET | `/rfid/passes/{id}/logs` | 进出记录 |
| GET/POST/DELETE | `/private-vehicles`, `/private-vehicles/{id}` | 私人车 CRUD |

---

## 车辆

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/bs-car/car/list?pageNum=&pageSize=&carName=&campusId=` | 车辆分页；**未登录仅营运车**；登录可见本人私人车；**租约内月租车对其他用户隐藏**，租用用户仍可见；管理后台不受此过滤。车辆含 `longitude`、`latitude`；`currentStationId` 为空表示停在站点外 |
| GET | `/vehicle/mine` | 我的车辆：本人私人车（校园私人牌 + RFID 私人车）+ 有效月租车辆 |
| GET | `/bs-car/pressureDetection/list?carId=` | 胎压检测列表 |

---

## 充电站 / 充电桩

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/bs-smart-charger/station/alllist` | 全部充电站（含桩列表） |
| GET | `/bs-smart-charger/pile/alllist` | 全部充电桩 |
| GET | `/bs-smart-charger/orders/check` | 是否有进行中充电订单 |
| GET | `/bs-smart-charger/orders/list` | 当前用户充电订单 |
| POST | `/bs-smart-charger/orders` | 开始充电。仅本人私人车辆或租期内月租车辆；扫码骑行车、月卡用户不能选车。充电桩必须空闲且属于所选充电站。另拦截待支付订单、车辆锁、他人月租 |
| PUT | `/bs-smart-charger/orders` | 结束充电（待支付 + 车辆锁） |
| PUT | `/bs-smart-charger/orders/payment` | 钱包扣款支付；释放锁 |
| POST | `/bs-smart-charger/orders/{orderId}/cancel` | 取消待支付充电订单 |
| GET | `/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/{carId}` | 实时充电（含 `powerCut`,`balance`）。电量按电瓶车桩功率累计：快充 0.48 kW、慢充 0.24 kW，单次不超过车辆电池容量 |

---

## 里程与维保

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/bs-vehicle-owner/vehicle-mileage/list` | Body: `{ "carId" }` |
| POST | `/bs-vehicle-owner/maintenance-service-station/list` | 维保站列表 |
| POST | `/bs-vehicle-owner/maintenance-appointment` | 创建维保预约（**需有效月租**）；Body 可含 `planId`。成功后车辆进入维保下架 |
| GET | `/bs-vehicle-owner/maintenance-appointment/list` | 我的预约；状态：`0` 已预约 / `1` 维修中 / `2` 待支付 / `3` 已完成 / `4` 已取消 |
| GET | `/bs-vehicle-owner/maintenance-plan/list?stationId=` | 维保方案（价格、类型） |
| POST | `/bs-vehicle-owner/maintenance-appointment/{id}/start` | 已预约 → 维修中 |
| POST | `/bs-vehicle-owner/maintenance-appointment/{id}/finish` | 维修中 → 待支付 |
| POST | `/bs-vehicle-owner/maintenance-appointment/{id}/pay` | 余额支付；完成后恢复车辆，复位胎压并提升电池健康 |
| POST | `/bs-vehicle-owner/maintenance-appointment/{id}/cancel` | 取消已预约或维修中的单据 |

---

## 骑行（共享电单车）

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/ride/limit` | 当前有效限速（驾照/信用/时段/天气取最小）；含 `weatherLimit`,`weatherName`,`rainy`,`weatherAdvice`,`dispatchStations` |
| GET | `/ride/nearby?stationId=&campusId=` | 本校营运空闲车（排除锁定车、下架车、他人月租；租用用户可见自己的月租车）。传入 `stationId` 时返回该站点车辆和站点外空闲车。含 `longitude`,`latitude`,`healthScore`,`batterySoc`,`suggestSwap` |
| GET | `/ride/scan?code=` | 扫码识别车辆。`code` 支持 `CAMPUSEV:{carId}`、纯数字车号、车牌、车架号、车辆 UID；校验校区/空闲/锁定/他人月租 |
| POST | `/ride/start` | 开锁；有待支付/车辆锁时 500。车辆在站点内时必须匹配该站点；站点外空闲车可在本校任一站点开锁 |
| GET | `/ride/active` | 进行中（`powerCut`、按次预估费用） |
| POST | `/ride/end` | 还车；余额不足待支付时加锁，响应可含 `locked`,`lockExpireTime`,`needsBrakeRating` |
| POST | `/ride/pay` | 待支付钱包扣款；释放锁 |
| POST | `/ride/orders/{rideId}/cancel` | 取消待支付骑行订单 |
| GET | `/ride/orders` | 列表含 `locked`,`lockExpireTime`,`brakeRated` |
| POST | `/ride/brake-rating` | 已还车订单评价刹车。Body: `{ rideId, score(1-5), comment? }`；计入车辆健康分 |

---

## 换电 / 调度 / 健康（V5）

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/map/amap` | 需登录。返回高德地图配置的 AES-256-GCM 密文，`data` 含 `alg`、`nonce`、`ciphertext`。密钥来自环境变量 `AMAP_JS_KEY`、`AMAP_SECURITY_JS_CODE` |
| GET | `/ops/dispatch?campusId=` | 福州实时天气、综合限速、站点雨棚/空闲车/可换电电池与推荐 |
| GET | `/swap/cabinets?campusId=` | 换电柜及可用满电电池数 |
| GET | `/swap/vehicles` | 本人可换电车辆（私人车 / 月租车 / 骑行中）及费用 |
| POST | `/swap/execute` | Body: `{ carId, cabinetId }`。月租该车免费，其余余额扣 2 元 |
| GET | `/swap/records` | 我的换电记录 |
| GET | `/vehicle/health?carId=` | 健康分、胎压/电池/刹车分项、下架原因、胎压明细 |

车辆列表额外字段：`healthScore`,`healthLabel`,`brakeScore`,`batterySoc`,`suggestSwap`,`offlineReason`。  
充电站额外字段：`covered`,`idleCount`。  
未处理故障、维保进行中、电池故障、胎压警告或健康分 `<50` 时车辆下架（`status=4`），处理完成后恢复空闲。

---

## 公共

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/bs-weather-report/weather/getCurrentDayData/{city}` | 当日天气。福州读取 Open-Meteo 实时观测并回写 `ev_weather`；其他城市仍读库 |
| GET | `/common/city/list` | 城市列表 |
| GET | `/common/province/list` | 省份列表 |
| GET | `/common/media` | 种子图片目录：`banner`、`avatarDefault`、车辆/站点/学习封面路径 |

静态图片由服务端存储并返回：
- `GET /uploads/seed/{file}`
- `GET /dev-api/uploads/seed/{file}`（兼容把资源主机写成 `/dev-api` 的客户端）
车辆 `imagePaths`、站点 `picPath`、用户 `avatar`、学习视频 `cover` 均返回上述路径。种子图为 Wikimedia Commons 真实照片，来源见 `docs/MEDIA-CREDITS.md`。用户上传仍走 `POST /common/upload`，文件写入 `uploads/日期/`。

---

## 管理后台（HTML，V4）

前缀 `/admin`，Cookie 会话（`admin` / `password`）。列表默认 `LIMIT 200`，写操作成功后 `302` 回列表并带 `?msg=`（失败时 `ok=0`）。

**通用 CRUD 模式**（各业务表）：`GET /模块`、`GET /模块/new`、`GET /模块/edit?id=`、`POST /模块/save`、`POST /模块/delete`。

| 模块 | 列表 | 保存/删除 | 其他 |
|------|------|-----------|------|
| 登录/看板 | `GET/POST /login`，`GET /` | | `GET /logout` |
| 车辆 | `/vehicles` | `/vehicles/save`，`/vehicles/delete` | `POST /vehicles/toggle` |
| 充电站 | `/stations` | `/stations/save`，`/stations/delete` | |
| 充电桩 | `/piles` | `/piles/save`，`/piles/delete` | `POST /piles/state` |
| 充电订单 | `/charging-orders` | `/charging-orders/save`，`/charging-orders/delete` | `GET .../detail?id=` |
| 骑行订单 | `/ride-orders` | `/ride-orders/save`，`/ride-orders/delete` | `GET .../detail?id=` |
| 用户 | `/users` | `/users/save`，`/users/delete` | `POST /users/toggle`，`/users/reset-pwd` |
| 维保预约 | `/maintenance` | `/maintenance/save`，`/maintenance/delete` | `POST /maintenance/status` |
| 维保服务站 | `/maintenance-stations` | `.../save`，`.../delete` | |
| 维保方案 | `/maintenance-plans` | `.../save`，`.../delete` | |
| 电池 | `/batteries` | `.../save`，`.../delete` | |
| 换电记录 | `/battery-swaps` | `.../save`，`.../delete` | |
| 换电柜 | `/swap-cabinets` | `.../save`，`.../delete` | |
| 刹车评分 | `/brake-ratings` | | 只读列表 |
| 胎压 | `/tire-pressure` | `.../save`，`.../delete` | |
| 故障申报 | `/fault-reports` | `.../save`，`.../delete` | `POST /fault-reports/{id}/handle` |
| 卡券产品 | `/pass-products` | `/pass-products/save`，`.../delete` | |
| 信用 | `/credit` | | `POST /credit/deduct`；`GET /credit/rules`，`POST /credit/rules/save|delete`；`GET /credit/videos`，`POST /credit/videos/save`；兼容 `POST /credit/rule`、`/credit/video`、`/credit/video/delete` |
| 通行证 | `/rfid` | `/rfid/save`，`/rfid/delete` | `POST /rfid/review` |
| 私人车 | `/private-vehicles` | `.../save`，`.../delete` | |
| 校区 | `/campuses` | `/campuses/save`，`/campuses/delete` | |
| 时段限速 | `/speed-periods` | `/speed-periods/save`，`/speed-periods/delete` | |
| 钱包 | `/wallet` | `POST /wallet/adjust` | `GET /wallet/transactions?user_id=` |
| 实名/驾照 | `/realname`，`/license` | `POST /realname/delete`，`/license/delete` | `POST /realname/{id}/review`，`/license/{id}/review` |
| 订单锁 | `/order-locks` | | `POST /order-locks/{id}/release` |
| 城市/天气/家用桩 | `/cities`，`/weather`，`/home-piles` | 各 `save`/`delete` | |

完整字段与交互见仓库内 `SPEC-V4-ADMIN.md`。

---

## 安全与运维（V3）

- 运行时账号 `ev_app`：`campus_ev` 读写；`ev_migrator`：库管理；`ev_reader`：只读（见 `scripts/mongo_users.js`）。
- 配置：项目根 `.env`（`EV_MONGO_URI` / `EV_REDIS_ADDR` / `EV_JWT_SECRET` 等），勿提交仓库。
- 备份：`scripts/backup.sh` → `backups/campus_ev_*.tar.gz`，恢复用 `scripts/restore.sh`。
- 付款锁：Redis `pay:wallet:{uid}`；最终余额仍写入 MongoDB。

---

## 其他

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz`（根路径，无 `/dev-api` 前缀） | 健康检查 |