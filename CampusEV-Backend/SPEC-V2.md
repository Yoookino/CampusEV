# CampusEV 后端 V2 需求规格（在现有代码基础上改造）

> 现有项目：`/Users/yoookino/Documents/期末作业/CampusEV-Backend`（Go + MySQL，已实现 SPEC.md 中的 V1 功能）。
> 本轮为「阳光学院校园共享电动车系统」V2 改造，**保留全部 V1 接口与行为**，新增下列功能。
> 环境：Go 在 `$HOME/tools/go/bin`，`GOPROXY=https://goproxy.cn,direct`；MySQL 库 `campus_ev`（`ev_app` / `EvApp@2026`）；端口 `:8088`。
> 改造完成后会**清空重建数据库**（DROP DATABASE campus_ev → CREATE），直接修改 `migrations/schema.sql` 与种子即可，不必写兼容旧表的 ALTER。

---

## 1. 业务总览（V2 新增）

1. **学校与校区**：阳光学院（校本部、滨海校区），用户注册/切换校区，车辆/站点/订单归属校区。
2. **钱包余额**：充值余额（微信 / 支付宝 / 校园卡，模拟支付）、消费流水；骑行/充电/购卡/月租都从余额扣款；余额不足时骑行断电。
3. **卡券与月租**：
   - 次卡（月卡不绑定车辆）：10 次 / 30 次 / 60 次（30 天有效）、7 日卡 10 次（7 天有效）
   - 月租：绑定指定车辆，450–900 元/月（按车况定价），租期内不限时长
   - 按次扫码：3 元含 20 分钟，超出每 10 分钟 1 元（不足 10 分钟按 10 分钟）
4. **信用安全分**：100 分制，危险行为/违约行为扣分；学习视频加分（每天上限 5 分、每月上限 20 分，视频 1–2 分）；<60 限速 15 km/h；<40 禁用骑行相关功能（充电、维保、通行证私人车不受影响）；每学年 9 月 1 日重置为 100。
5. **实名认证**：身份证/护照 + 学生证（学号）；提交 10 秒后自动通过（测试 relay），后台仍可人工审核。
6. **驾驶证**：上传 D/E/F 准驾车型驾照，10 秒后自动通过；有效驾照 → 限速 40 km/h，否则 25 km/h。
7. **时段限速**：下课时段全员限速 20 km/h（后台可配置时段），与驾照/信用限速取最小值。
8. **福州车牌**：车辆号牌 `福州·XXXXX`（其他城市同理 `大连·XXXXX`），营运 7 成 / 私人 3 成；营运黄白渐变、私人蓝白渐变（样式在客户端实现，后端返回字段）。
9. **校园通行证（RFID）与私人车**：用户申请 RFID 通行证（10 秒自动通过，无费用），凭生效通行证可添加私人车（牌照为私人样式）；App 可管理通行证（申请、挂失/解挂、注销、绑定车辆、进出记录）。

---

## 2. 数据库改造（`migrations/schema.sql`）

### 2.1 现有表新增字段

| 表 | 新增字段 |
|---|---|
| `sys_user` | `school_id BIGINT NOT NULL DEFAULT 1`, `campus_id BIGINT NOT NULL DEFAULT 1` |
| `ev_station` | `campus_id BIGINT NOT NULL DEFAULT 1` |
| `ev_vehicle` | `campus_id BIGINT NOT NULL DEFAULT 1`, `plate_city VARCHAR(32) NOT NULL DEFAULT '福州'`, `plate_nature TINYINT NOT NULL DEFAULT 1`(1营运 2私人), `monthly_rent_price DECIMAL(10,2) NOT NULL DEFAULT 600`, `condition_label VARCHAR(32) NOT NULL DEFAULT '良好'`, `rent_user_id BIGINT NULL`, `rent_expire_time DATETIME NULL`, `owner_user_id BIGINT NULL` |
| `ev_ride_order` | `campus_id BIGINT NOT NULL DEFAULT 1`, `fee_mode VARCHAR(16) NOT NULL DEFAULT 'BALANCE'`(BALANCE/CARD/RENT), `payment_method VARCHAR(32) NOT NULL DEFAULT ''`, `user_pass_id BIGINT NULL` |

### 2.2 新增表（字段类型可按需调整，字段名需保持一致）

```sql
ev_school(id BIGINT PK AI, name VARCHAR(64), code VARCHAR(32), create_time DATETIME)
ev_campus(id BIGINT PK AI, school_id BIGINT, name VARCHAR(64), address VARCHAR(256), longitude DECIMAL(10,6), latitude DECIMAL(10,6), create_time DATETIME)

ev_wallet(user_id BIGINT PK, balance DECIMAL(12,2) NOT NULL DEFAULT 0, updated_at DATETIME)
ev_wallet_txn(id BIGINT PK AI, txn_no VARCHAR(64) UNIQUE, user_id BIGINT, txn_type TINYINT, amount DECIMAL(12,2),
  balance_before DECIMAL(12,2), balance_after DECIMAL(12,2), channel VARCHAR(32), ref_type VARCHAR(32), ref_id BIGINT NULL,
  remark VARCHAR(255), create_time DATETIME, KEY idx_user(user_id))
-- txn_type: 1充值 2消费 3退款 4调整
-- channel: WECHAT / ALIPAY / CAMPUS_CARD / SYSTEM

ev_pass_product(id BIGINT PK AI, name VARCHAR(64), count INT, valid_days INT, price DECIMAL(10,2), description VARCHAR(255),
  active TINYINT NOT NULL DEFAULT 1, sort INT NOT NULL DEFAULT 0, create_time DATETIME)
ev_user_pass(id BIGINT PK AI, user_id BIGINT, product_id BIGINT NULL, name VARCHAR(64), kind TINYINT,
  vehicle_id BIGINT NULL, total_count INT NOT NULL DEFAULT 0, remaining_count INT NOT NULL DEFAULT 0,
  start_time DATETIME, expire_time DATETIME, status TINYINT NOT NULL DEFAULT 1, create_time DATETIME, KEY idx_user(user_id))
-- kind: 1次卡 2月租; status: 1生效中 2已用完 3已过期
ev_pass_usage(id BIGINT PK AI, user_id BIGINT, user_pass_id BIGINT, ride_id BIGINT, used_at DATETIME, KEY idx_user(user_id))

ev_credit_account(user_id BIGINT PK, score INT NOT NULL DEFAULT 100, academic_year VARCHAR(16), updated_at DATETIME)
ev_credit_log(id BIGINT PK AI, user_id BIGINT, change_amount INT, before_score INT, after_score INT, type TINYINT,
  reason VARCHAR(255), ref_type VARCHAR(32), ref_id BIGINT NULL, operator VARCHAR(64), create_time DATETIME, KEY idx_user(user_id))
-- type: 1扣分 2学习加分 3学年重置 4管理员调整
ev_credit_rule(id BIGINT PK AI, code VARCHAR(64) UNIQUE, name VARCHAR(128), category TINYINT, points INT,
  description VARCHAR(255), enabled TINYINT NOT NULL DEFAULT 1, create_time DATETIME)
-- category: 1危险行为 2违约行为; points 为正整数（实际扣分取负）
ev_learning_video(id BIGINT PK AI, title VARCHAR(128), description VARCHAR(512), duration_sec INT, points INT,
  cover VARCHAR(512), video_url VARCHAR(512), enabled TINYINT NOT NULL DEFAULT 1, sort INT NOT NULL DEFAULT 0, create_time DATETIME)
ev_learning_record(id BIGINT PK AI, user_id BIGINT, video_id BIGINT, points INT, create_time DATETIME, KEY idx_user_time(user_id, create_time))

ev_realname(id BIGINT PK AI, user_id BIGINT UNIQUE, id_type TINYINT, real_name VARCHAR(64), id_number VARCHAR(64),
  id_front_img VARCHAR(512), id_back_img VARCHAR(512), student_no VARCHAR(64), school_id BIGINT, campus_id BIGINT,
  student_card_img VARCHAR(512), status TINYINT NOT NULL DEFAULT 0, reject_reason VARCHAR(255), reviewer VARCHAR(64),
  reviewed_at DATETIME NULL, create_time DATETIME, update_time DATETIME, KEY idx_student_no(student_no))
-- id_type: 1身份证 2护照; status: 0待审核 1通过 2驳回
ev_driver_license(id BIGINT PK AI, user_id BIGINT, license_no VARCHAR(64), license_class CHAR(1), valid_from DATE,
  valid_until DATE, image_path VARCHAR(512), status TINYINT NOT NULL DEFAULT 0, reject_reason VARCHAR(255),
  reviewer VARCHAR(64), reviewed_at DATETIME NULL, create_time DATETIME, update_time DATETIME, KEY idx_user(user_id))
-- license_class: D/E/F; status: 0待审核 1通过 2驳回 3已过期

ev_rfid_pass(id BIGINT PK AI, pass_no VARCHAR(64) UNIQUE, user_id BIGINT, status TINYINT NOT NULL DEFAULT 0,
  remark VARCHAR(255), issued_at DATETIME NULL, create_time DATETIME, update_time DATETIME, KEY idx_user(user_id))
-- status: 0待审核 1生效 2已挂失 3已注销
ev_private_vehicle(id BIGINT PK AI, user_id BIGINT, plate_city VARCHAR(32) NOT NULL DEFAULT '福州', plate_no VARCHAR(32),
  brand VARCHAR(64), model VARCHAR(64), color VARCHAR(32), vin VARCHAR(64), rfid_pass_id BIGINT UNIQUE,
  status TINYINT NOT NULL DEFAULT 1, create_time DATETIME, KEY idx_user(user_id))
ev_rfid_access_log(id BIGINT PK AI, pass_id BIGINT, campus_id BIGINT, gate_name VARCHAR(64), direction TINYINT,
  access_time DATETIME, KEY idx_pass(pass_id))
-- direction: 1进 2出

ev_speed_period(id BIGINT PK AI, campus_id BIGINT NULL, name VARCHAR(64), days_of_week VARCHAR(32) NOT NULL DEFAULT '1,2,3,4,5',
  start_time TIME NOT NULL, end_time TIME NOT NULL, max_speed INT NOT NULL DEFAULT 20, enabled TINYINT NOT NULL DEFAULT 1, create_time DATETIME)
-- campus_id NULL 表示所有校区；days_of_week 1=周一 … 7=周日，逗号分隔
```

---

## 3. 种子数据（首次启动自动写入，必须满足）

- `ev_school`：1 条 `阳光学院`（code `YGU`）。
- `ev_campus`（坐标已通过高德 POI 查询核实）：
  1. `阳光学院（校本部）`，地址 `福州市马尾区登龙路99号`，经度 `119.447887`，纬度 `26.005046`
  2. `阳光学院（滨海校区）`，地址 `福州市长乐区古槐镇屿头村金滨路999号`，经度 `119.563298`，纬度 `25.898735`
- 用户 10 个：全部 `school_id=1`；`13812340721`（昵称「同学」）`campus_id=1`；部分用户 `campus_id=2`。
- 钱包：每个用户 `ev_wallet` 一条，`13812340721` 余额 `200.00`，其他用户 50~300 随机；并各写一条充值流水。
- 充电站 4 个，每校区 2 个（福州坐标、靠近校区）：
  - 校本部：`阳光学院东门充电站`(119.449500, 26.005500)、`图书馆充电站`(119.446500, 26.004500)
  - 滨海校区：`滨海教学楼充电站`(119.564500, 25.899500)、`学生公寓充电站`(119.562000, 25.897500)
  - 电价 1.00~1.50；`campus_id` 对应 1 / 2；充电桩 42 个按原比例分布到 4 个站（campus_id 随站点）。
- 车辆 60 辆：30 辆 campus_id=1、30 辆 campus_id=2；`plate_city='福州'`；`license_tag` 形如 `福州·A1B23`（福州 + 间隔号 `·` + 5 位数字/大写字母混合，全库唯一）；`plate_nature` 严格 42 辆营运(1)、18 辆私人(2)（7:3）；私人车填 `owner_user_id`（用户 id 2~10 循环）；
  `monthly_rent_price` 在 450~900 之间浮动（三档：经济 450~520 / 标准 600~680 / 高端 800~900，`condition_label` 经济型 / 标准型 / 豪华型），保证每辆车都有值；
  其余字段（品牌、型号、电池、续航等）沿用原种子逻辑，状态分布基本不变。
- 卡券产品 4 个：
  - `月卡·10次` count 10 valid_days 30 price 15.00
  - `月卡·30次` count 30 valid_days 30 price 39.00
  - `月卡·60次` count 60 valid_days 30 price 69.00
  - `7日卡·10次` count 10 valid_days 7 price 9.90
- 信用：`ev_credit_account` 全部用户默认 100（`academic_year` 按当前日期计算，如 2026-2027）；示例：`张伟`(13800000001) 55 分、`王芳`(13800000003) 35 分，并写对应的 `ev_credit_log`；
  `ev_credit_rule` 写入 10 条默认扣分项：
  | code | name | category | points |
  |---|---|---|---|
  | overspeed | 超速行驶 | 1 | 10 |
  | passenger | 违规载人 | 1 | 10 |
  | red_light | 逆行/闯红灯 | 1 | 15 |
  | restricted_area | 进入禁行区 | 1 | 5 |
  | illegal_park | 未按规定停放 | 2 | 5 |
  | overtime | 超时未还车 | 2 | 10 |
  | property_damage | 恶意破坏车辆 | 2 | 20 |
  | account_lend | 转借账号 | 2 | 10 |
  | false_info | 虚假实名/证件 | 2 | 20 |
  | unpaid | 欠费不支付 | 2 | 10 |
- 学习视频 3 条（enabled=1）：
  - 安全骑行第一课：duration_sec 90，points 1
  - 校园电动车规范骑行：duration_sec 180，points 2
  - 事故预防与应急处理：duration_sec 300，points 2
- 时段限速 2 条（campus_id NULL，days `1,2,3,4,5`，max_speed 20）：
  - `下课时段（上午）` 11:40:00 ~ 12:10:00
  - `下课时段（傍晚）` 17:20:00 ~ 17:50:00
- 通行证：给 `13812340721` 种子一条生效通行证 `pass_no='E2A1B3C4D5'`（status=1，issued_at=now），并写 2 条进出记录；可再给另一个用户一条。`ev_private_vehicle` 可为空。
- 原有充电/骑行订单种子保留（骑行订单补上 fee_mode/payment_method 合理值）。

---

## 4. 新增 / 修改的 API（都在 `/dev-api` 下，保持统一响应壳）

### 4.1 校区 / 用户

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/common/school/list` | 免登录；`data:[{id,name,code}]` |
| GET | `/common/campus/list?schoolId=1` | 免登录；`data:[{id,schoolId,name,address,longitude,latitude}]` |
| POST | `/user/campus/switch` | 需登录，body `{campusId}`；必须与用户同校；更新 `sys_user.campus_id`；返回 `{campusId,campusName}` |

`GET /getInfo` 需登录，保留原有 `user/roles/permissions`，**额外顶层字段**：
`schoolId, campusId, campusName, realNameStatus, licenseStatus, creditScore, balance`
- `realNameStatus`：0未提交 1待审 2通过 3驳回
- `licenseStatus`：0未提交 1待审 2通过 3驳回 4已过期

### 4.2 钱包（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/wallet` | `data:{balance, totalRecharge, totalSpend}` |
| GET | `/wallet/transactions` | `data:[{id,txnNo,txnType,txnTypeLabel,amount,balanceBefore,balanceAfter,channel,channelLabel,remark,createTime}]` 倒序 |
| POST | `/wallet/recharge` | body `{amount, channel}`；`channel` ∈ `WECHAT`/`ALIPAY`/`CAMPUS_CARD`；`amount>0 && <=10000`；加余额、写流水（type=1）；`data:{balance, txnNo}` |

标签：txnTypeLabel `充值/消费/退款/调整`；channelLabel `微信支付/支付宝/校园卡/系统`。消费流水 `amount` 用负数或正数均可，但 `balanceAfter=balanceBefore+amount` 逻辑自洽（建议消费时 amount 存负数）。

### 4.3 卡券与月租（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/pass/products` | `data:[{id,name,count,validDays,price,description}]` |
| POST | `/pass/buy` | body `{productId, quantity?}`（默认 1）；按 `price*quantity` 扣余额，余额不足返回 `code=500,msg="余额不足，请先充值"`；写消费流水（refType `PASS`）；创建 `ev_user_pass`（kind=1，status=1，start=now，expire=now+valid_days）；`data:{passId,name,remainingCount,expireTime,balance}` |
| GET | `/pass/mine` | `data:[{passId,name,kind,kindLabel,vehicleId,totalCount,remainingCount,startTime,expireTime,status,statusLabel}]`；`kindLabel` `次卡/月租`；`statusLabel` `生效中/已用完/已过期`；读取时把已过期(status=1 且 expire<now) 的懒更新为 3 |
| POST | `/rent/monthly` | body `{vehicleId, months?}`（默认 1）；仅 `plate_nature=1` 可租；若该车已被他人有效月租 → `code=500,msg="车辆已被月租，暂时不可用"`；价格 = `monthly_rent_price * months`；扣余额（不足报错）；设置 `ev_vehicle.rent_user_id=当前用户, rent_expire_time`（同一用户续租从原到期时间顺延）；写 `ev_user_pass`（kind=2，vehicle_id，name=`月租·<carName>`，start=now，expire=到期时间，status=1）；`data:{price, expireTime, balance}` |

`GET /bs-car/car/list` 每行新增字段：
`plateCity, plateNature, plateNatureLabel(营运/私人), monthlyRentPrice, conditionLabel, campusId, rentedByMe(bool), rentExpireTime`
（现有字段保持不变，如 `licenseTag` 即为 `福州·XXXXX`。）

### 4.4 信用分（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/credit/me` | `data:{score, status, statusLabel, academicYear, todayLearnPoints, monthLearnPoints, dailyLimit:5, monthlyLimit:20, nextResetDate:"YYYY-MM-DD"}`；`status`：`normal`(≥60)/`limited`(40~59)/`banned`(<40)；`statusLabel`：`正常/限速/禁用`；`nextResetDate` 下一个 9 月 1 日 |
| GET | `/credit/logs` | `data:[{id,changeAmount,beforeScore,afterScore,type,typeLabel,reason,createTime}]` 倒序 |
| GET | `/credit/rules` | `data:[{id,code,name,category,categoryLabel,points,description}]` 仅 enabled |
| GET | `/credit/learning/videos` | `data:[{id,title,description,durationSec,points,cover,learnedToday}]` |
| POST | `/credit/learning/complete` | body `{videoId}`；校验存在；计算今日/本月已得学习积分（按 `ev_learning_record.create_time` 自然日/自然月汇总）；今日≥5 → `code=500,msg="今日学习积分已达上限（5分）"`；本月≥20 → `msg="本月学习积分已达上限（20分）"`；实际得分 = min(video.points, 5-今日, 20-本月, 100-score)，若 ≤0 返回 `msg="当前无需加分"`；加信用分并写 `ev_credit_log`(type=2, reason=`完成学习：<title>`) 与 `ev_learning_record`；`data:{points, score, todayLearnPoints, monthLearnPoints}` |

公共逻辑：
- `currentAcademicYear()`：>=9 月为 `2026-2027`，否则 `2025-2026` 形式。
- 任何读取信用/调用信用校验前先 `ensureCreditAccount`：账号不存在则建 score=100；若 `academic_year != 当前学年` 则重置 score=100 并写 type=3 日志 `新学年学分重置`。

### 4.5 实名认证 / 驾驶证（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/common/upload` | multipart 表单字段 `file`；保存到 `./uploads/YYYYMMDD/<random>.<ext>`；返回 `data:{url:"/uploads/YYYYMMDD/xxx.jpg"}`；服务需把 `/uploads/` 静态映射出来 |
| GET | `/realname/me` | 无记录 `data:null`；有记录返回 `{id,idType,realName,idNumber(脱敏，如 350***********1234),idFrontImg,idBackImg,studentNo,schoolId,campusId,studentCardImg,status,statusLabel,rejectReason,createTime,reviewedAt}`；**懒自动审核**：若 status=0 且 `now - create_time >= 10s` → 更新 status=1、reviewer=`自动审核`、reviewed_at=now |
| POST | `/realname/submit` | body `{idType,realName,idNumber,idFrontImg,idBackImg,studentNo,schoolId,campusId,studentCardImg}`；必填：idType(1/2)、realName、idNumber、studentNo；图片可空；若已有通过记录 → `msg="已完成实名认证"`；已有待审记录 → `msg="审核中，请稍候"`；证件号/学号在其他人未驳回记录中重复 → `msg="该证件或学号已被其他账号绑定"`；写入/更新为 status=0、create_time=now；`data:{id,status}` |
| GET | `/license/me` | 无记录 `data:null`；有记录 `{id,licenseNo,licenseClass,validFrom,validUntil,imagePath,status,statusLabel,rejectReason,createTime,reviewedAt}`；懒自动审核同上（≥10s → status=1）；若 status=1 且 valid_until 早于今天 → 更新 status=3（已过期）；statusLabel：待审核/已通过/已驳回/已过期 |
| POST | `/license/submit` | body `{licenseNo,licenseClass,validFrom,validUntil,imagePath}`；`licenseClass` 仅接受 `D/E/F`（转大写）；`validUntil` >= 今天；已有待审记录报错；已通过记录若需修改也允许重新提交覆盖为待审；写入/更新 status=0、create_time=now；`data:{id,status}` |

实名与驾照的 10 秒自动通过必须在 `getInfo`、`ride/start`、`license/me`、`realname/me` 等入口都能生效（统一 helper）。

### 4.6 校园通行证 RFID 与私人车（需登录）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/rfid/passes` | `data:[{id,passNo,status,statusLabel,remark,issuedAt,createTime,boundVehicleId,boundPlate}]`；懒自动审核：status=0 且创建 ≥10s → status=1、issued_at=now |
| POST | `/rfid/passes/apply` | body `{passNo, remark}`；passNo 去空格转大写，长度 4~32，仅字母数字；全局唯一；重复 `msg="该通行证编号已被登记"`；创建 status=0；`data:{id,status}` |
| POST | `/rfid/passes/{id}/lost` | 仅本人；status 1→2 |
| POST | `/rfid/passes/{id}/unlost` | 仅本人；status 2→1 |
| POST | `/rfid/passes/{id}/cancel` | 仅本人；若已绑定私人车 → `msg="请先解绑车辆"`；status→3 |
| GET | `/rfid/passes/{id}/logs` | 仅本人；`data:[{id,gateName,direction,directionLabel,accessTime}]` |
| GET | `/private-vehicles` | 本人私人车：`data:[{id,plateCity,plateNo,plateNature:2,plateNatureLabel:"私人",brand,model,color,vin,rfidPassId,rfidPassNo,status,createTime}]` |
| POST | `/private-vehicles` | body `{rfidPassId,brand,model,color,plateCity,plateNo,vin}`；校验：用户已实名通过、通行证属于本人且 status=1 且未被任何私人车绑定、plateCity 默认 `福州`、plateNo 非空（可自动生成 5 位大写字母数字）、品牌型号必填；创建 `ev_private_vehicle`；`data:{id}` |
| DELETE | `/private-vehicles/{id}` | 仅本人；删除后释放通行证绑定 |

### 4.7 骑行逻辑改造（需登录）

限速计算 helper `effectiveSpeedLimit(uid)`：
- 基础限速：有效已通过驾照（status=1 且 valid_until≥今天，准驾车型 D/E/F）→ 40；否则 25。
- 信用限速：信用分 <60 → 15。
- 时段限速：查 `ev_speed_period`（enabled=1 且 (campus_id IS NULL 或 = 用户 campus_id)），当前星期（1-7）在 `days_of_week` 中，且当前时间在 `[start_time, end_time)` 内 → 取该时段 `max_speed`（若多个取最小）。
- 最终 = min(基础, 信用限速若有, 时段限速若有)；返回 `{speedLimit, baseLimit, periodName, periodLimit, creditLimit}`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/ride/limit` | `data:{speedLimit, baseLimit, licenseLimit(40或25), creditLimit(15或0), periodLimit(0或20), periodName}` |
| GET | `/ride/nearby?stationId=&campusId=` | 默认用户当前校区；只返回 `plate_nature=1 且 status=1 且 campus_id=用户校区` 的车辆，排除被他人有效月租的车（`rent_user_id IS NOT NULL AND rent_user_id<>uid AND rent_expire_time>NOW()`）；行字段新增 `plateCity, plateNature, plateNatureLabel, monthlyRentPrice, conditionLabel, rentedByMe` |
| POST | `/ride/start` | body `{carId, stationId}`。校验顺序：① 实名通过（未通过/待审/驳回 → `msg="请先完成实名认证"`）② 信用分 ≥40（否则 `msg="信用分低于40，骑行功能已禁用，请通过学习恢复"`）③ 无进行中骑行 ④ 车辆存在、`plate_nature=1`、`status=1`、`campus_id == 用户当前校区`（否则 `msg="只能骑行当前校区的车辆"`）⑤ 站点存在且同校区 ⑥ 月租判断：若被他人有效月租 → `msg="车辆已被月租，暂时不可用"`；若当前用户有效月租该车 → `feeMode="RENT"`；否则若有有效次卡（status=1, remaining_count>0, expire_time>now，取最早到期的一张）→ `feeMode="CARD"` 并在订单记 `user_pass_id`；否则 `feeMode="BALANCE"` 且要求钱包余额 ≥3 元，不足 → `msg="余额不足，请先充值"` ⑦ 创建 `ev_ride_order`（campus_id=用户校区、fee_mode、user_pass_id、start_station_id、start_time=now、status=1）；更新车辆 `status=2, current_station_id=NULL`。响应 `data:{rideId, rideNo, speedLimit, feeMode, feeModeLabel, balance}`；`msg="开锁成功"` |
| GET | `/ride/active` | 新增返回字段：`plateCity, plateNature, plateNatureLabel, speedLimit, feeMode, feeModeLabel, powerCut(bool), balance`。计费估算 `calcScanFee(mins)`：`mins<=20 → 3.00`；否则 `3 + ceil((mins-20)/10) * 1.00`（保留两位）。`feeMode=BALANCE` 时 `amount=calcScanFee(mins)`，若 `amount > balance` → `powerCut=true`；`CARD`/`RENT` 时 `amount=0, powerCut=false` |
| POST | `/ride/end` | body `{rideId, stationId}`。校验订单属于本人且 status=1；站点存在且 `station.campus_id == order.campus_id`，否则 `msg="不允许跨校区还车"`（允许骑出校园，仅还车站点限制同校区）。计算 mins（round2, ≥0）、dist=round2(mins*0.25)、baseFee=calcScanFee(mins)。结算：<br>• `fee_mode=RENT`（且该车当前仍为此用户有效月租）→ amount=0，`payment_method="RENT"`，status=3；<br>• `fee_mode=CARD` 且订单绑定的次卡仍有效（status=1, remaining>0, expire>now）→ 次数 -1（为 0 时置 status=2）、写 `ev_pass_usage`、amount=0、`payment_method="CARD"`、status=3；若次卡失效则按 BALANCE 处理；<br>• BALANCE：若 `balance >= baseFee` → 扣款（写消费流水 refType `RIDE`, refId rideId, remark `骑行订单支付`），amount=baseFee，status=3，`payment_method="BALANCE"`，payment_time=now；否则 status=2（待支付），amount=baseFee，`payment_method="BALANCE"`，不扣款。<br>更新订单 `end_station_id, end_time, duration_min, distance_km, amount, status, payment_method, payment_time, fee_mode`（若 CARD 回退为 BALANCE 要同步改 fee_mode）；车辆 `status=1, current_station_id=stationId`。响应 `data:{rideId, amount, durationMin, distanceKm, paymentMethod, paymentMethodLabel, balance, paid(bool), status}`，`msg="还车成功"` |
| POST | `/ride/pay` | body `{rideId}`；订单属于本人且 status=2；若 `balance >= amount` → 扣款写流水、status=3、payment_method=`BALANCE`、payment_time=now；不足 → `msg="余额不足，请先充值"` |
| GET | `/ride/orders` | 行新增 `plateCity, plateNature, plateNatureLabel, paymentMethod, paymentMethodLabel, feeMode, feeModeLabel` |

`paymentMethodLabel`：`BALANCE→余额`、`CARD→次卡`、`RENT→月租`、空→`未支付`；`feeModeLabel` 同上。

### 4.8 充电订单与钱包打通

- `POST /bs-smart-charger/orders`（开始充电）：保留原校验；额外要求钱包余额 >0，否则 `msg="余额不足，请先充值"`。
- `PUT /bs-smart-charger/orders`（结束充电）：保持原逻辑，订单变 `order_type=2` 待支付。
- `PUT /bs-smart-charger/orders/payment`（支付）：改为从钱包扣款：`balance >= total_amount` 才能成功（扣款 + 写消费流水 refType `CHARGING`），否则 `msg="余额不足，请先充值"`；成功后 `order_type=3, payment_method='BALANCE', payment_time=now, payment_amount=total`。
- `GET /bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/{carId}`：响应新增 `powerCut(bool)` 与 `balance`；预估当前费用 = 实时充电量 × (电价 + 0.2)，若 `> balance` → `powerCut=true`。

### 4.9 管理后台新增页面（`/admin`，样式沿用现有 layout）

新增侧边栏入口与页面（全部要求登录可访问返回 200 且有内容）：

| 路径 | 页面 | 功能 |
|---|---|---|
| `/admin/realname` | 实名审核 | 列表（手机号、姓名、证件类型/号、学号、校区、状态、时间）+ 按钮「通过」「驳回」（POST `/admin/realname/{id}/review`，`action=approve/reject&reason=`） |
| `/admin/license` | 驾照审核 | 列表（手机号、准驾车型、驾照号、有效期、状态）+ 通过/驳回 |
| `/admin/wallet` | 钱包管理 | 用户余额列表 + 最近流水（可只读） |
| `/admin/pass-products` | 卡券产品 | 列表 + 新增/编辑/删除（名称、次数、有效天数、价格、启用） |
| `/admin/credit` | 信用分管理 | 用户信用列表 + 扣分表单（用户、规则、备注）+ 规则列表（可改分值/启用）+ 学习视频列表（可添加/删除） |
| `/admin/rfid` | 通行证管理 | RFID 通行证列表（可审核通过/驳回/挂失）+ 私人车列表 |
| `/admin/campuses` | 校区管理 | 校区列表 + 编辑（名称、地址、经纬度） |
| `/admin/speed-periods` | 时段限速 | 列表 + 新增/编辑/删除（名称、适用校区(可空)、星期、开始、结束、限速值、启用） |

车辆管理页显示车牌与营运/私人、月租价格；侧边栏导航补上新入口。

---

## 5. 交付与验证

1. 更新 `scripts/smoke.sh` 覆盖全部新老接口（含：
   校区列表/切换、钱包查询/充值/流水、卡券产品/购买/我的卡券、月租下单、
   实名提交 → 等 11 秒 → 自动通过、驾照提交 → 等 11 秒 → 自动通过、
   信用查询/规则/视频/学习完成、骑行 nearby/start/active（含 speedLimit）/end/pay、余额不足拦截、
   RFID 申请 → 等待自动通过 → 添加私人车/列表/删除、充电开始/实时(powerCut)/结束/支付余额扣款、
   管理后台全部页面 200）。
   测试提示：脚本中等待 10 秒自动审核时可用 `sleep 11`，总耗时可控。
2. `go build ./... && go vet ./...` 通过。
3. 测试时请先重置数据库（`DROP DATABASE campus_ev; CREATE DATABASE ...`）让新种子生效；测试后确保 **不要留下占用 8088 端口的进程**。
4. 更新 `README.md` 与 `docs/API.md`（补充所有新接口、新表、新账号说明与模拟支付说明）。
5. 不要修改 `/Users/yoookino/Documents/期末作业/CampusEV`（iOS 工程），它由另一个任务处理。
