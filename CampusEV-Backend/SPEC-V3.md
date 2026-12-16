# CampusEV 后端 V3 规格：F1–F5 + 逻辑修复 + 数据库安全

> 现有项目：`/Users/yoookino/Documents/期末作业/CampusEV-Backend`（V2 已完成，SPEC.md / SPEC-V2.md）。
> 环境：Go `$HOME/tools/go/bin`，`GOPROXY=https://goproxy.cn,direct`；MySQL 库 `campus_ev`；端口 `:8088`。
> 本轮实现：**F1 待支付上锁/释放、F2 维保仅月租、F3 故障申报、F4 私人车可见性、F5 注册模块、逻辑修复、数据库安全增强**。
> 改造后会 DROP/CREATE 数据库重建，直接改 `migrations/schema.sql` 即可（仍需保留 `CREATE TABLE IF NOT EXISTS`）。
> 不要修改 `/Users/yoookino/Documents/期末作业/CampusEV`（iOS 工程由另一任务处理）。

---

## 一、F1 待支付订单上锁 / 超时或手动取消释放

### 1.1 数据模型
- 新表 `ev_order_lock`：
  - `id BIGINT PK AI`
  - `user_id BIGINT NOT NULL`
  - `vehicle_id BIGINT NOT NULL`
  - `order_type VARCHAR(16) NOT NULL`（'ride' / 'charging'）
  - `order_id BIGINT NOT NULL`
  - `locked_at DATETIME NOT NULL`
  - `expire_at DATETIME NOT NULL`
  - `status TINYINT NOT NULL DEFAULT 1`（1锁定 0已释放）
  - `release_reason VARCHAR(16) NOT NULL DEFAULT ''`（paid / cancelled / timeout / admin）
  - `release_time DATETIME NULL`
  - 索引：`KEY idx_vehicle_status(vehicle_id,status)`、`KEY idx_user_status(user_id,status)`、`KEY idx_status_expire(status,expire_at)`
- `ev_ride_order` 增加：`cancel_time DATETIME NULL`、`cancel_reason VARCHAR(32) NOT NULL DEFAULT ''`
- `ev_charging_order` 增加：`cancel_time DATETIME NULL`、`cancel_reason VARCHAR(32) NOT NULL DEFAULT ''`
- 锁定时长：默认 **30 分钟**，支持环境变量 `EV_PAY_LOCK_MINUTES`（默认 30）。

### 1.2 业务逻辑（`internal/biz/locks.go` 新增）
- `PayLockMinutes()` 读取 env。
- `LockVehicleForOrder(db, uid, vehicleID, orderType, orderID)`：插入 `ev_order_lock`（expire_at = now + N 分钟）。
- `ReleaseLockByOrder(db, orderType, orderID, reason)`：把该订单有效锁置 `status=0, release_reason=?, release_time=now`。
- `ReleaseExpiredLocks(db)`：查找 `status=1 AND expire_at <= NOW()` 的锁：
  - 把锁置为已释放（reason='timeout'）；
  - 对应订单若仍为待支付（ride `status=2` 或 charging `order_type=2`）→ 置为 `4 已取消`、`cancel_time=now`、`cancel_reason='timeout'`；
  - 不修改已完成/已支付订单。
- `ActiveLockForVehicle(db, vehicleID)`、`HasActiveLock(db, vehicleID)`；
- `HasPendingOrder(db, uid)`：`ev_ride_order WHERE user_id=? AND status=2` 或 `ev_charging_order WHERE user_id=? AND order_type=2`（在检查前先 `ReleaseExpiredLocks` 把超时的取消）。
- `CancelPendingRide(db, uid, rideID)` / `CancelPendingCharging(db, uid, orderID)`（见接口）。

### 1.3 流程接入
- `POST /ride/end` 余额不足 → 订单 `status=2 待支付`，同时 `LockVehicleForOrder(uid, carID, "ride", rideID)`；订单金额/时长/费用逻辑保持不变；`ev_vehicle.status` 保持 1（可归还），但锁存在期间该车不可被使用。
- `PUT /bs-smart-charger/orders`（结束充电）→ 原逻辑生成 `order_type=2 待支付`，同时 `LockVehicleForOrder(uid, carID, "charging", orderID)`。
- `POST /ride/start`：
  - 先 `ReleaseExpiredLocks(db)`；
  - 若 `HasPendingOrder(db, uid)` → `code=500, msg="您有待支付订单，请先支付或取消"`；
  - 若目标车辆有有效锁 → `code=500, msg="车辆待支付锁定中，暂不可用"`；
  - 其余校验保持 V2。
- `POST /bs-smart-charger/orders`（开始充电）：
  - 先 `ReleaseExpiredLocks(db)`；
  - 若 `HasPendingOrder(db, uid)` → `code=500, msg="您有待支付订单，请先支付或取消"`；
  - 若目标车辆有有效锁 → `code=500, msg="车辆待支付锁定中，暂不可用"`；
  - 其余校验保持 V2（余额>0、桩非报警、车存在）。
- `GET /ride/nearby`：先 `ReleaseExpiredLocks(db)`；排除存在有效锁的车辆（`NOT EXISTS (SELECT 1 FROM ev_order_lock l WHERE l.vehicle_id=v.car_id AND l.status=1)`）。
- `PUT /ride/pay`、`PUT /bs-smart-charger/orders/payment`：成功后调用 `ReleaseLockByOrder(db, type, id, "paid")`。
- 查询接口（`/ride/orders`、`/bs-smart-charger/orders/list`、`/ride/active` 等）进入时先 `ReleaseExpiredLocks(db)`。
- **新接口（需登录）**：
  - `POST /dev-api/ride/orders/{rideId}/cancel`：仅本人 + `status=2` → `status=4, cancel_time=now, cancel_reason='user'`，释放锁；返回 `{code:200,msg:"订单已取消",data:1}`。
  - `POST /dev-api/bs-smart-charger/orders/{orderId}/cancel`：仅本人 + `order_type=2` → `order_type=4, cancel_time=now, cancel_reason='user'`，释放锁；返回同样。
  - 已支付/进行中/已取消订单调用 → `code=500, msg="订单状态错误"`。
- 订单列表/详情响应新增字段：
  - 骑行订单：`lockExpireTime`（存在有效锁时的 `yyyy-MM-dd HH:mm:ss`，否则 null/""）、`locked`（bool）
  - 充电订单：同样增加 `lockExpireTime`、`locked`
  - `ride/end` 响应在 `paid=false` 时也返回 `lockExpireTime`（可选，加字段 `lockExpireTime` 即可）
- 管理后台：
  - `/admin/order-locks`：列出有效锁（用户手机号、车牌、订单类型/编号、锁定时间、到期时间、剩余分钟）+ 已释放记录可选；每行按钮「手动释放」→ `POST /admin/order-locks/{id}/release`：释放锁 + 将对应待支付订单置 4 已取消（reason='admin'）。
  - 侧边栏加入口。

### 1.4 验收
- 余额不足还车 → `ev_order_lock` 新增 active 锁；`/ride/nearby` 不含该车；同用户 `/ride/start` 返回待支付提示；他人访问该车 `/ride/start` 返回锁定提示。
- 支付成功后锁 `status=0, release_reason='paid'`，车辆恢复。
- 手动取消后订单 status/order_type=4，锁释放，车辆恢复。
- 用 SQL 把 `expire_at` 改到过去后调用 `/ride/nearby` 或 `/ride/orders`，锁自动释放且订单改 4 已取消。
- `scripts/smoke.sh` 覆盖：待支付锁定拦截、支付释放、手动取消、超时释放（可 SQL 改 expire_at）。

---

## 二、F2 维保预约仅限月租用户

- `internal/biz` 新增 `HasActiveMonthlyRent(db, uid) (bool, vehicleID int64)`：查 `ev_user_pass WHERE user_id=? AND kind=2 AND status=1 AND expire_time>NOW()`（可只取一条最新有效）。
- `POST /dev-api/bs-vehicle-owner/maintenance-appointment`：入口校验无有效月租 → `code=500, msg="仅月租用户可预约维保"`。
- `GET /getInfo` 顶层新增字段：`hasMonthlyRent` (bool)、`monthlyRentVehicleId` (int64 或 null)。其余字段不变。
- 维修服务站列表接口保持可访问（不拦截）。
- 后台维保页不变。

---

## 三、F3 故障申报（普通扫码 / 月卡用户）

### 3.1 表 `ev_fault_report`
```
id BIGINT PK AI
report_no VARCHAR(64) NOT NULL UNIQUE
user_id BIGINT NOT NULL
car_id BIGINT NOT NULL
order_id BIGINT NULL
source VARCHAR(16) NOT NULL DEFAULT 'scan'      -- scan / card
fault_type TINYINT NOT NULL                     -- 1刹车 2车灯 3轮胎 4电池 5车架 6其他
description VARCHAR(512) NOT NULL
images TEXT                                     -- JSON 字符串数组（可空）
location_text VARCHAR(256) NOT NULL DEFAULT ''
latitude DECIMAL(10,6) NULL
longitude DECIMAL(10,6) NULL
status TINYINT NOT NULL DEFAULT 0               -- 0待处理 1处理中 2已完成 3已驳回
handler VARCHAR(64) NOT NULL DEFAULT ''
handle_remark VARCHAR(255) NOT NULL DEFAULT ''
create_time DATETIME NOT NULL
update_time DATETIME NOT NULL
KEY idx_user(user_id), KEY idx_status(status)
```

### 3.2 接口（均需登录）
- `POST /dev-api/fault/report` body `{carId, orderId?, faultType, description, images?, locationText?, latitude?, longitude?}`
  - 校验：用户无有效月租（`HasActiveMonthlyRent` 为 true → `code=500, msg="月租用户请使用维保预约"`）；`carId>0` 且车辆存在；`faultType` 1..6；`description` 去空格后非空（≤500 字）。
  - `source`：用户若有生效次卡记录 `card`，否则 `scan`（可简单取用户是否有有效 `ev_user_pass kind=1`）。
  - `report_no = "FR" + UnixNano`；`images` 存 JSON 数组字符串（空则 `[]`）。
  - 返回 `{code:200,msg:"申报成功",data:{id,reportNo}}`。
- `GET /dev-api/fault/reports`：返回本人申报倒序数组，字段：
  `{id, reportNo, carId, carName, licenseTag, orderId, source, faultType, faultTypeLabel, description, images:[...], locationText, latitude, longitude, status, statusLabel, handler, handleRemark, createTime, updateTime}`
  - 标签：faultTypeLabel 刹车/车灯/轮胎/电池/车架/其他；statusLabel 待处理/处理中/已完成/已驳回。
- `GET /dev-api/fault/reports/{id}`：仅本人（或管理员）可查，同上对象。
- 管理后台：
  - `GET /admin/fault-reports`：列表（可 `?status=` 筛选；显示 id/编号/用户手机号/车牌/类型/描述/状态/时间/处理备注）。
  - `POST /admin/fault-reports/{id}/handle`：表单 `status`(1/2/3) + `remark`；更新 `status, handle_remark, handler='管理员', update_time`。
  - 侧边栏加入口。
- 种子：写 3 条示例（其中 1 条属于 `13812340721`，状态 2 已完成；1 条待处理属于其他用户；1 条处理中），车辆用现有营运车。

---

## 四、F4 私人车辆仅拥有者与管理员可见

- `GET /dev-api/bs-car/car/list`：
  - 解析可选 token（`a.userID(r)`）得到 `uid`；匿名无 uid。
  - 基础条件 `1=1` + 搜索 `car_name LIKE ?`；
  - 可见性过滤：未登录 → `plate_nature=1`；登录 → `(plate_nature=1 OR (plate_nature=2 AND owner_user_id=?))`；
  - `total` 的 `COUNT(*)` 必须使用同一 where 与参数。
  - 返回字段保持不变（`licenseTag, plateCity, plateNature, plateNatureLabel, ...`）。
- 其他接口：`/ride/nearby` 已限定 `plate_nature=1`；`/private-vehicles` 已限本人；管理后台 `/admin/vehicles` 仍查全部并展示 owner 信息（可为列表加车主手机号列，若有 owner_user_id 关联）。
- 种子：确保 `13812340721`（user_id=1）拥有至少 1 辆 `plate_nature=2` 的车（把某一辆私人车的 `owner_user_id` 设为 1），便于「拥有者可见」验收；其余私人车均匀分给其他用户。

---

## 五、F5 注册模块

### 5.1 后端 `POST /dev-api/register`
- 请求体：`{phone, password, captcha, nickName?, schoolId?, campusId?}`
- 校验：
  - phone 去空格，必须 11 位数字（`^1[3-9]\d{9}$`），否则 `msg="手机号格式不正确"`；
  - password 长度 6–20，否则 `msg="密码长度需为6-20位"`；
  - captcha **必填**且必须匹配 `ev_sms_code` 中该 phone 最近一条 `used=0 AND expire_time>NOW()` 的 code，验证失败 `msg="验证码错误或已过期"`；通过后置 `used=1`；
  - phone 已存在 → `msg="该手机号已注册"`；
  - schoolId 默认 1；campusId 默认 1；若提供则校验学校存在、校区属于该学校，否则 `msg="校区不存在"`。
- 创建：
  - `sys_user`：`user_name=phone, nick_name=昵称或"同学"+手机尾号4位, phonenumber=phone, password=bcrypt, school_id, campus_id, status='0', create_time=now`；
  - 新用户 `ev_wallet` 余额 0.00；`ev_credit_account` score=100、当前学年（`currentAcademicYear()`）；
  - 其他表不预置。
- 返回：`{code:200,msg:"注册成功",data:{userId,phone,token}}`（token 为该用户 JWT，可直接登录）。
- 同时确保 `/sms/captchaNoReg?phoneNumber=` 仍返回验证码且写入 `ev_sms_code`（现状已做）。

### 5.2 管理后台
- 用户管理页已有；无需大改（如显示校区名称可顺手加）。

---

## 六、逻辑修复 / 排查清单（在现有代码中一起改）

1. **骑行中禁止切换校区**：`POST /user/campus/switch` 若用户存在 `ev_ride_order status=1` → `code=500, msg="骑行中不能切换校区"`。
2. **待支付订单拦截**：见 F1（`ride/start`、充电下单均检查 `HasPendingOrder`）。
3. **客户端重复请求优化**：见 iOS 规格（后端无需）。
4. **管理后台自动审核可见性**：在后台实名/驾照/通行证列表与审核入口前调用 `ProcessAllPendingAutoReviews(db)`（或遍历把创建≥10s 的 pending 记录置为通过），确保后台看到的状态与 App 一致（不能出现「App 已通过、后台显示待审」）。
5. **私人车列表口径**：见 F4。
6. **未实名/低信用拦截**：保持 V2；确认 `ride/start` 校验顺序合理，错误信息清晰。
7. **SQL 注入复查**：全项目所有 SQL 必须参数化（禁止把用户输入拼接进 SQL 字符串）；管理后台 `q` 搜索等若存在拼接必须修复。
8. **订单/钱包一致性**：骑行/充电支付、取消、超时取消必须使用事务或条件更新，避免重复释放/重复扣款（例如 `UPDATE ... WHERE id=? AND status=?` 检查 `RowsAffected`）。
9. **登录/注册验证码**：注册验证码必填并一次性消费；登录验证码逻辑不变。
10. **种子数据**：确保 60 车 42 营运 / 18 私人、私人车 owner 分配、测试账号 13812340721 拥有 1 辆私人车、种子密码/流水/信用等与 V2 一致。

---

## 七、数据库安全增强（必须实现并实际执行）

1. **最小权限账号拆分**（用 root 执行；提供 `scripts/db_security.sql` 并实际运行）：
   - `ev_app`@`localhost` 与 `ev_app`@`127.0.0.1`（运行时）：**只保留 `SELECT, INSERT, UPDATE, DELETE` ON `campus_ev.*`**（先 `REVOKE ALL PRIVILEGES, GRANT OPTION` 再授权；确认 `SHOW GRANTS` 不含 DDL/DROP/FILE/GRANT）。
   - 新增 `ev_migrator`@`localhost` / `127.0.0.1`（迁移账户，密码 `EvMigrate@2026`）：`SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, DROP, REFERENCES` ON `campus_ev.*`。
   - 脚本需可重复执行（`CREATE USER IF NOT EXISTS` + `REVOKE` + `GRANT`）。
2. **配置与凭据外置**：
   - `internal/config/config.go` 移除硬编码的 DSN 密码 与 JWT secret 默认值；
   - 支持从当前目录 `.env` 文件加载（简单 `KEY=VALUE` 解析，环境变量优先）；必需 `EV_DSN`（运行时账户）与 `EV_JWT_SECRET`，缺失则 `log.Fatal` 给出清晰错误；
   - 新增 `EV_MIGRATE_DSN`（迁移账户，默认若未设置则回退 `EV_DSN`）；`EV_PAY_LOCK_MINUTES`（默认 30）；`EV_PORT` 默认 8088；
   - `cmd/server/main.go`：用 `EV_MIGRATE_DSN` 打开迁移连接执行 `db.Migrate` 后关闭；再用 `EV_DSN` 打开运行时连接执行 `db.Seed` 并服务请求；
   - 项目根新增 `.env.example`（模板）和 `.env`（真实值，`chmod 600`，加入 `.gitignore`）：`EV_DSN=ev_app:EvApp@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local&multiStatements=true`、`EV_MIGRATE_DSN=ev_migrator:EvMigrate@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local&multiStatements=true`、`EV_JWT_SECRET=<随机长字符串>`、`EV_PAY_LOCK_MINUTES=30`。
   - 注意：`README.md` 更新启动说明（`cp .env.example .env` / 已生成 .env）。
3. **数据库约束（`schema.sql`）**：
   - 在合适表添加 CHECK 约束（MySQL 8 支持）：
     - `ev_wallet`: `CHECK (balance >= 0)`
     - `ev_credit_account`: `CHECK (score >= 0 AND score <= 100)`
     - `ev_vehicle`: `CHECK (plate_nature IN (1,2))`、`CHECK (monthly_rent_price >= 0)`
     - `ev_charging_order`: `CHECK (order_type IN (1,2,3,4))`
     - `ev_ride_order`: `CHECK (status IN (1,2,3,4))`
     - `ev_user_pass`: `CHECK (kind IN (1,2))`、`CHECK (remaining_count >= 0)`
     - `ev_pass_product`: `CHECK (price >= 0 AND count > 0 AND valid_days > 0)`
     - `ev_realname`: `CHECK (id_type IN (1,2))`
     - `ev_driver_license`: `CHECK (status IN (0,1,2,3))`
     - `ev_rfid_pass`: `CHECK (status IN (0,1,2,3))`
     - `ev_order_lock`: `CHECK (status IN (0,1))`
     - `ev_fault_report`: `CHECK (status IN (0,1,2,3))`、`CHECK (fault_type BETWEEN 1 AND 6)`
   - 注意种子数据必须满足上述约束；若 MySQL 版本对 CHECK 有兼容问题则调整或降级为等价应用层校验并在 README 说明。
4. **SQL 注入审计**：grep 复查 `fmt.Sprintf`/字符串拼接 SQL；全部使用 `?` 占位符；修复发现的问题。
5. **敏感数据**：
   - `/realname/me` 返回的 `idNumber` 保持脱敏（如 `350***********1234`）；确认管理后台列表不显示完整证件号（或也脱敏）。
   - 确认 `getInfo.user` 不返回 password 字段（已做，回归确认）。
6. **备份脚本（加分项）**：新增 `scripts/backup.sh`：用 `mysqldump --single-transaction --routines --triggers --defaults-file=$HOME/.my.cnf campus_ev | gzip > backups/campus_ev_YYYYmmdd_HHMMSS.sql.gz`，执行一次验证生成文件，并更新 `.gitignore` 忽略 `backups/`。

---

## 八、验证要求

1. 执行 `scripts/db_security.sql`，`SHOW GRANTS` 核对 `ev_app` 只有 DML。
2. `go build ./... && go vet ./...` 通过。
3. 更新 `scripts/smoke.sh`：
   - 启动前 `source .env`（或显式 export `EV_DSN`/`EV_MIGRATE_DSN`/`EV_JWT_SECRET`）并重置数据库（`DROP/CREATE campus_ev` 用 root；重置后确认 `ev_app`/`ev_migrator` 授权仍保留，因为 GRANT 是库级模式授权，不受 DROP 影响；若受影响则重新执行 `scripts/db_security.sql`）；
   - 覆盖新老接口 + 新功能 F1–F5：注册流程（captchaNoReg → register → 返回 token → getInfo 校验校区/余额/信用）、实名/驾照 10 秒自动审核、F2 非月租预约维保被拒 / 月租后成功、F3 故障申报（非月租提交成功、月租被拒、我的列表、后台处理）、F4 私人车可见性（匿名/他人不含私人车，车主含自己的）、F1 待支付锁定/拦截/支付释放/手动取消/超时释放（SQL 改 expire_at）、后台新页面 `/admin/order-locks`、`/admin/fault-reports` 200；
   - 测试后确保不留下占用 8088 的进程。
4. 更新 `README.md`、`docs/API.md`（新增接口与安全说明）。
5. 完成后汇报：修改/新增文件清单、smoke 结果、安全加固执行结果（SHOW GRANTS 摘要）、遗留问题。
