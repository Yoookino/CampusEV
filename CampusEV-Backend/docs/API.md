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
| POST | `/register` | Body: `{ "phone", "password", "captcha" }` |
| POST | `/login` | Body: `{ "username", "password" }` → `token` |
| GET | `/getInfo` | 用户 + `roles`/`permissions`；额外顶层：`schoolId`,`campusId`,`campusName`,`realNameStatus`,`licenseStatus`,`creditScore`,`balance` |
| POST | `/logout` | 退出 |

---

## 校区

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/common/school/list` | 学校列表 |
| GET | `/common/campus/list?schoolId=` | 校区列表 |
| POST | `/user/campus/switch` | Body: `{ "campusId" }` |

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
| GET | `/bs-car/car/list?pageNum=&pageSize=&carName=` | 车辆分页列表 |
| GET | `/bs-car/pressureDetection/list?carId=` | 胎压检测列表 |

---

## 充电站 / 充电桩

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/bs-smart-charger/station/alllist` | 全部充电站（含桩列表） |
| GET | `/bs-smart-charger/pile/alllist` | 全部充电桩 |
| GET | `/bs-smart-charger/orders/check` | 是否有进行中充电订单 |
| GET | `/bs-smart-charger/orders/list` | 当前用户充电订单 |
| POST | `/bs-smart-charger/orders` | 开始充电 |
| PUT | `/bs-smart-charger/orders` | 结束充电（待支付） |
| PUT | `/bs-smart-charger/orders/payment` | 钱包扣款支付（`payment_method=BALANCE`） |
| GET | `/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/{carId}` | 实时充电（含 `powerCut`,`balance`） |

---

## 里程与维保

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/bs-vehicle-owner/vehicle-mileage/list` | Body: `{ "carId" }` |
| POST | `/bs-vehicle-owner/maintenance-service-station/list` | 维保站列表 |
| POST | `/bs-vehicle-owner/maintenance-appointment` | 创建维保预约 |
| GET | `/bs-vehicle-owner/maintenance-appointment/list` | 我的预约 |

---

## 骑行（共享电单车）

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/ride/limit` | 当前有效限速（驾照/信用/时段取最小） |
| GET | `/ride/nearby?stationId=&campusId=` | 本校营运空闲车（排除他人月租） |
| POST | `/ride/start` | 开锁（返回 `speedLimit`,`feeMode`,`balance` 等） |
| GET | `/ride/active` | 进行中（`powerCut`、按次预估费用） |
| POST | `/ride/end` | 还车结算（余额/次卡/月租） |
| POST | `/ride/pay` | 待支付订单钱包扣款 |
| GET | `/ride/orders` | 骑行订单列表 |

---

## 公共

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/bs-weather-report/weather/getCurrentDayData/{city}` | 当日天气 |
| GET | `/common/city/list` | 城市列表 |
| GET | `/common/province/list` | 省份列表 |

---

## 管理后台（HTML）

前缀 `/admin`，Cookie 会话登录。

| 路径 | 说明 |
|------|------|
| GET/POST `/admin/login` | 登录 |
| GET `/admin` | 数据看板 |
| GET `/admin/vehicles` | 车辆 CRUD |
| GET `/admin/stations` | 充电站 |
| GET `/admin/piles` | 充电桩 |
| GET `/admin/charging-orders` | 充电订单 |
| GET `/admin/ride-orders` | 骑行订单 |
| GET `/admin/users` | 用户 |
| GET `/admin/maintenance` | 维保 |
| GET `/admin/batteries` | 电池换电 |
| GET `/admin/tire-pressure` | 胎压 |
| GET `/admin/campuses` | 校区 |
| GET `/admin/realname` | 实名审核 |
| GET `/admin/license` | 驾照审核 |
| GET `/admin/wallet` | 钱包 |
| GET `/admin/pass-products` | 卡券产品 |
| GET `/admin/credit` | 信用分 |
| GET `/admin/rfid` | 通行证 |
| GET `/admin/speed-periods` | 时段限速 |

---

## 其他

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz`（根路径，无 `/dev-api` 前缀） | 健康检查 |