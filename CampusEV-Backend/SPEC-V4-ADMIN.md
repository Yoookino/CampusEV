# CampusEV 管理后台 CRUD 完整化规格（SPEC-V4-ADMIN）

> 现有后端：`/Users/yoookino/Documents/期末作业/CampusEV-Backend`（Go + MySQL，V3 完成）。
> 启动：`cd CampusEV-Backend && set -a && source .env && set +a && go run ./cmd/server`（`:8088`，`.env` 含双 DSN，迁移用 `ev_migrator`）。
> 目标：把 `/admin` 从「只读列表为主」改造成**每个模块都有完整增删改查（CRUD）+ 搜索 + 状态操作 + 操作反馈**的管理后台。
> 不要修改 `/Users/yoookino/Documents/期末作业/CampusEV`（iOS 工程）。

---

## 0. 通用要求（所有模块适用）

1. **列表页**：搜索框（关键词）、可选状态/筛选、`新增` 按钮、每行 `编辑` / `删除`（删除需 `onsubmit="return confirm('确定删除？')"`）+ 模块特有操作按钮（如审核/释放/改状态）。列表默认按 id 倒序，`LIMIT 200`；空数据显示「暂无数据」。
2. **表单**：新增页与编辑页共用表单；保存后 `http.Redirect` 回列表并带 `?msg=` 提示（如「保存成功」「已删除」「操作失败：...」），布局顶部展示 flash 消息（在 `layout.html` 显示 `.Message`，样式美观）。表单必须有「保存」「返回列表」按钮，返回链接指向当前模块列表（不要像现在 `form.html` 写死 `/admin/vehicles`）。
3. **统一表单渲染**：扩展现有 `PageData`/`FormField`（或新建模板）支持 `text / number / textarea / select(带选项) / checkbox / date / datetime-local / time / hidden`；`select` 选项由 handler 从数据库拉取（如校区、用户、车辆、站点、桩、电池等）。
   - 可选方案：为每个模块写专用模板（如 `admin_form.html` 动态渲染）；但必须保证所有字段可编辑、有当前值回显、select 有选中态。
4. **错误处理与转义**：
   - 所有 SQL 必须参数化 `?`；禁止把用户输入拼进 SQL；
   - 数据库错误要捕获并 `?msg=保存失败：...`（或返回错误提示），不能静默失败或 500 崩溃；数字字段用 `strconv.ParseFloat/ParseInt` 校验，非法输入回显提示或回列表；
   - 列表单元格中来自数据库的文本需 `html.EscapeString` 后再转 `template.HTML`（避免 XSS）；表单 value 由模板自动转义；
   - 删除/更新不存在 id 时回列表带提示。
5. **保留现有路由与行为**（`/admin/vehicles/save|delete|toggle`、`/admin/stations/save|delete`、`/admin/piles/state`、`/admin/users/toggle`、`/admin/maintenance/status`、`/admin/realname/{id}/review`、`/admin/license/{id}/review`、`/admin/pass-products/save|delete`、`/admin/credit/deduct|rule|video|video/delete`、`/admin/rfid/review`、`/admin/campuses/save`、`/admin/speed-periods/save|delete`、`/admin/order-locks/{id}/release`、`/admin/fault-reports/{id}/handle`），不要破坏 `scripts/smoke.sh` 现有断言；可扩展字段但保持兼容。
6. 侧边栏保持现有入口并适当分组/补新入口（维保子页、电池换电、城市/天气等），所有页面必须登录后 200 且渲染完整。

---

## 1. 车辆管理 `/admin/vehicles`

- **列表**：搜索 `q`（品牌/型号/车牌/车主手机号/车架号）；列：ID、品牌、型号、车牌（含性质）、性质、校区、车主、月租价、车况、状态、操作。
- **新增/编辑表单**（编辑路由 `/admin/vehicles/edit?id=`，新增 `/admin/vehicles/new`）：
  `car_name`(必填)、`car_models`、`license_tag`(必填，唯一性由业务保证)、`plate_city`(默认 福州)、`plate_nature`(select 1营运/2私人)、`campus_id`(select 校区)、`frame_number`、`unique_identification_of_the_vehicle`、`the_brand_of_the_vehicle`、`total_power`(number)、`total_torque`(number)、`battery_capacity`(number)、`battery_brand`、`consume_electricity`(number)、`standard_total_mileage`(number)、`drive_type`、`conductor`(number)、`wheelbase`(number)、`curb_weight`(number)、`trunk_volume`(number)、`condition_label`(text/select 经济型/标准型/豪华型)、`monthly_rent_price`(number, 450–900，默认 600)、`status`(select 1空闲/2骑行中/3充电中/4维修/5停用)、`owner_user_id`(select 用户，可空)、`current_station_id`(select 站点，可空)、`image_paths`(text，默认 `[]`)、`remark`(textarea)。
- **保存**（`POST /admin/vehicles/save`）：id 为空 INSERT、否则 UPDATE；设置 create_time/update_time；校验必填与数值；重定向 `/admin/vehicles?msg=...`。
- 保留 `toggle`（空闲↔停用）与 `delete`。

## 2. 充电站管理 `/admin/stations`

- **列表**：列 ID、名称、地址、校区、经度、纬度、电价、状态、桩数量、操作（编辑/删除）。
- **新增/编辑表单**：`station_name`(必填)、`address`、`campus_id`(select 校区)、`longitude`(number，默认 119.447887)、`latitude`(number，默认 26.005046)、`electricity_price`(number，默认 1.20)、`pic_path`、`status`(select 0营业/1停用)。
- **保存**（`POST /admin/stations/save`，id 为空 INSERT，否则 UPDATE；**修复现在硬编码 121.52/38.95 且只能新增的问题**）；`/admin/stations/new`、`/admin/stations/edit?id=`；删除保留 `/admin/stations/delete`。

## 3. 充电桩管理 `/admin/piles`

- **列表**：搜索 `q`（名称/编号/站点名），筛选 `state`、`station_id`；列 ID、名称、编号、站点、类型、状态、电压、功率/容量、快慢、加盟商、操作（编辑/删除/快速改状态）。
- **新增/编辑表单**：`station_id`(select 站点)、`pile_name`(必填)、`pile_no`(必填)、`pile_type`(select '1'直流/'2'交流)、`pile_state`(select 1报警/2运行中/3空闲/5连接中)、`voltage`(select 1=220V/2=380V)、`rate`(select 1快/2慢)、`capacity`(number，默认 7)、`addr`、`franchisees`、`license_tag`。
- 路由：`/admin/piles/new`、`/admin/piles/edit?id=`、`POST /admin/piles/save`、`POST /admin/piles/delete`；保留 `POST /admin/piles/state`。

## 4. 充电订单 `/admin/charging-orders`

- **列表**：筛选 `status`(1-4)、`q`(订单号/用户手机号)；列 ID、订单号、用户（手机号）、车牌、站点/桩、电量、时长、金额、状态、锁定(到期时间)、创建时间、操作（详情/编辑/删除）。
- **详情页** `/admin/charging-orders/detail?id=`：展示全部字段（订单号、用户、车辆、站点/桩、状态、电量、时长、电费、服务费、总额、实付、支付方式、各时间、lock 信息、remark）。
- **新增/编辑表单**：`id`(hidden)、`order_no`(空则自动 `CO<UnixNano>`)、`user_id`(select 用户)、`car_id`(select 车辆)、`station_id`(select 站点)、`pile_id`(select 桩)、`order_type`(select 1进行中/2待支付/3已完成/4已取消)、`charged_quantity`、`charging_duration`、`estimated_remaining_duration`、`electricity_cost`、`service_fee`、`total_amount`、`payment_amount`、`payment_method`、`begin_time`/`end_time`/`payment_time`（datetime-local，可空）、`cancel_time`、`cancel_reason`、`remark`。
- **路由**：GET `/admin/charging-orders/new`、`/admin/charging-orders/edit?id=`、POST `/admin/charging-orders/save`、`/admin/charging-orders/delete`；保存/删除后返回列表带 msg。保留现有 GET 列表路径 `/admin/charging-orders` 与 status 过滤。

## 5. 骑行订单 `/admin/ride-orders`

- **列表**：筛选 `status`(1-4)、`q`(订单号/用户/车牌)；列 ID、订单号、用户、车牌、校区、起点站、终点站、时长、里程、金额、状态、计费模式、支付方式、锁定、开始时间、操作（详情/编辑/删除）。
- **详情页** `/admin/ride-orders/detail?id=`：全部字段（含 user_pass_id、cancel_time、cancel_reason）。
- **新增/编辑表单**：`id`、`ride_no`(空则自动 `RD<UnixNano>`)、`user_id`(select)、`car_id`(select)、`campus_id`(select)、`start_station_id`(select 可空)、`end_station_id`(select 可空)、`start_time`/`end_time`(datetime-local)、`duration_min`、`distance_km`、`amount`、`status`(select 1骑行中/2待支付/3已完成/4已取消)、`fee_mode`(select BALANCE/CARD/RENT)、`payment_method`(text：BALANCE/CARD/RENT)、`payment_time`、`user_pass_id`(number 可空)、`cancel_time`、`cancel_reason`。
- **路由**：GET `/admin/ride-orders/new`、`/admin/ride-orders/edit?id=`、POST `/admin/ride-orders/save`、`/admin/ride-orders/delete`。

## 6. 用户管理 `/admin/users`

- **列表**：搜索 `q`(手机号/昵称/账号)；列 ID、账号、昵称、手机号、校区、角色、余额、信用分、状态、注册时间、操作（编辑/重置密码/启用停用/删除）。
- **新增/编辑表单**：`phone`(必填，11 位)、`nick_name`、`user_name`(默认=phone)、`password`(新增必填 ≥6；编辑留空不改)、`email`、`sex`(select 0男/1女/2未知)、`school_id`(select 学校)、`campus_id`(select 校区)、`status`(select 0正常/1停用)、`avatar`。
- **保存**：新增时创建 `sys_user`（bcrypt 密码）+ 初始化 `ev_wallet`（0）与 `ev_credit_account`（100，当前学年）；编辑时若 password 非空则更新 bcrypt 密码；更新 phone 时同步 user_name 可不变。
- **删除**：删除 `sys_user` 及关联 `ev_wallet`/`ev_credit_account`/`ev_sms_code`（按 phone）等；若存在进行中订单/骑行则拒绝并提示（可选，至少提示「该用户存在订单，请先处理」或直接删除均可，但不得 500）；保留 toggle。
- **重置密码**：`POST /admin/users/reset-pwd`（id + new_password，≥6 位，bcrypt 更新，回列表 msg）。
- **路由**：`/admin/users/new`、`/admin/users/edit?id=`、POST `/admin/users/save`、`/admin/users/delete`、`/admin/users/reset-pwd`；保留 `/admin/users/toggle`。

## 7. 维保模块（拆分/补全 CRUD）

- `/admin/maintenance`（预约列表）：搜索、status 过滤；列 ID、预约号、用户、车辆/车牌、服务站、联系人、电话、预约时间、状态、金额、操作（编辑/删除/改状态）。保留 `POST /admin/maintenance/status`（id + status）。
  - 新增/编辑：`/admin/maintenance/new`、`/admin/maintenance/edit?id=`、POST `/admin/maintenance/save`、`/admin/maintenance/delete`；字段：`appoint_no`(空自动 `MA<UnixNano>`)、`user_id`(select)、`car_id`(select)、`station_id`(select 服务站)、`station_name`、`customer_name`、`customer_phone`、`maintenance_time`(datetime-local)、`status`(0待支付/1维保中/2已完成/3取消)、`total_price`。
- `/admin/maintenance-stations`（维保服务站 CRUD）：列 ID/名称/城市/地址/电话/操作；表单字段 `service_station_name`、`city`、`address`、`phone`；路由 new/edit/save/delete。
- `/admin/maintenance-plans`（维保方案 CRUD）：列 ID/服务站/方案名/类型(0常规保养/1车辆维修)/价格/时长(天)/操作；表单字段 `station_id`(select 维保站)、`plan_name`、`maintenance_type`、`price`、`duration`；路由 new/edit/save/delete。
- 侧边栏可把三项都列出（维保预约 / 维保服务站 / 维保方案），或维保页顶部 tab 链接到两个子页。

## 8. 电池与换电 `/admin/batteries` + `/admin/battery-swaps`

- **电池** `/admin/batteries` CRUD：列 ID、编号、容量、电量 SOC、状态、车辆、站点、操作；表单 `battery_no`、`capacity`、`soc`(0-100)、`status`(select 1在库/2装车/3充电/4故障)、`vehicle_id`(select 可空)、`station_id`(select 可空)；路由 new/edit/save/delete。
- **换电记录** `/admin/battery-swaps` CRUD：列 ID、编号、用户、车辆、旧电池、新电池、站点、时间、操作；表单 `swap_no`(空自动 `SW<UnixNano>`)、`user_id`、`vehicle_id`、`old_battery_id`、`new_battery_id`、`station_id`、`swap_time`(datetime-local)；路由 new/edit/save/delete。侧边栏补「换电记录」入口。

## 9. 胎压检测 `/admin/tire-pressure`

- 列表 + 搜索/筛选 `car_id`；列 ID、车辆(车牌/车型)、位置、胎压、胎温、警告级别、时间、操作。
- 表单字段：`car_id`(select 车辆)、`tire_position`(select 左前/右前/左后/右后)、`pressure`、`temperature`、`warning_level`(select 0正常/1注意/2警告)、`create_time`(datetime-local，可空则 now)。
- 路由：`/admin/tire-pressure/new`、`/admin/tire-pressure/edit?id=`、POST `/admin/tire-pressure/save`、`/admin/tire-pressure/delete`。

## 10. 故障申报 `/admin/fault-reports`

- 列表：搜索 `q`(编号/描述/车牌/用户手机号)，筛选 `status`；列 ID、编号、用户、车牌、类型、描述、状态、处理备注、时间、操作（编辑/删除 + 快捷处理表单）。
- 编辑表单 `/admin/fault-reports/edit?id=` + POST `/admin/fault-reports/save`：`car_id`(select)、`user_id`(select)、`order_id`(number 可空)、`fault_type`(select 1-6)、`description`(textarea)、`location_text`、`status`(select 0-3)、`handle_remark`、`handler`、`images`(text JSON)。
- 删除 `POST /admin/fault-reports/delete`；保留 `POST /admin/fault-reports/{id}/handle`。

## 11. 卡券产品 `/admin/pass-products`

- 列表：列 ID、名称、次数、有效天数、价格、描述、启用、排序、操作（编辑/删除）。
- 新增/编辑表单 `/admin/pass-products/new`、`/admin/pass-products/edit?id=` + POST `/admin/pass-products/save`：`name`、`count`(>0)、`valid_days`(>0)、`price`(>0)、`description`、`active`(checkbox/select 1/0)、`sort`(number)。保留现有 save 路由兼容（id 为空/非空都 upsert）；保留 delete。

## 12. 信用分 `/admin/credit`

- 信用账户列表：搜索 `q`(手机号/昵称)；列 ID/用户/手机号/当前分数/学年/操作；保留「扣分」表单（用户 select/手机号、规则 select、备注）`POST /admin/credit/deduct`；可加「手动调分/重置为100」按钮（可选）。
- **扣分规则 CRUD**（同页或子页 `/admin/credit/rules`）：列表 + 新增/编辑/删除（`code`, `name`, `category` select 1危险行为/2违约行为, `points`（正数，扣分取负）, `description`, `enabled`）。保留旧 `POST /admin/credit/rule`（更新）；新增 `rules/save`（upsert）、`rules/delete`。
- **学习视频 CRUD** `/admin/credit/videos`：列表 + 新增/编辑/删除（`title`, `description`, `duration_sec`, `points`(1或2), `cover`, `video_url`, `enabled`, `sort`）；保留旧 `credit/video` add / `credit/video/delete`；新增 `videos/save`（upsert）与删除。

## 13. RFID 通行证 `/admin/rfid`

- **通行证列表**：列 ID、卡号、用户、状态、备注、签发时间、绑定车辆、操作（编辑/删除/通过/驳回/挂失）。新增表单 `pass_no`、`user_id`(select)、`status`(0待审核/1生效/2已挂失/3已注销)、`remark`；路由 `/admin/rfid/new`、`/admin/rfid/edit?id=`、POST `/admin/rfid/save`、`/admin/rfid/delete`；保留 `POST /admin/rfid/review`（action approve/reject）。
- **私人车列表**（同页或 `/admin/private-vehicles`）：列 ID、用户、车牌、品牌、型号、颜色、VIN、通行证号、时间、操作（编辑/删除）；表单 `user_id`、`plate_city`、`plate_no`、`brand`、`model`、`color`、`vin`、`rfid_pass_id`(select 生效且未绑定或当前绑定的通行证)；路由 new/edit/save/delete。

## 14. 校区管理 `/admin/campuses`

- 列表 + 新增/编辑/删除：字段 `school_id`(select 学校，默认 1)、`name`、`address`、`longitude`、`latitude`；保留 `/admin/campuses/save` 兼容（id 为空 INSERT）；删除前若存在关联车辆/站点/用户则拒绝并 msg「该校区仍有车辆/站点/用户，无法删除」。
- 路由：`/admin/campuses/new`、`/admin/campuses/edit?id=`、POST `/admin/campuses/save`、`/admin/campuses/delete`。

## 15. 时段限速 `/admin/speed-periods`

- 列表：列 ID、名称、校区(全部/校区名)、星期、开始、结束、限速值、启用、操作（编辑/删除）。
- 新增/编辑表单：`campus_id`(select：空=全部校区/各校区)、`name`、`days_of_week`(text 如 `1,2,3,4,5`)、`start_time`(type=time)、`end_time`(type=time)、`max_speed`(number 默认 20)、`enabled`(select 1启用/0停用)。
- 路由：`/admin/speed-periods/new`、`/admin/speed-periods/edit?id=`、POST `/admin/speed-periods/save`（id 空 insert / 非空 update；保留原字段名 `name/days/start/end/max` 兼容）、POST `/admin/speed-periods/delete`。

## 16. 钱包管理 `/admin/wallet`

- 用户余额列表：搜索 `q`(手机号/昵称)，列 用户、手机号、余额、累计充值、累计消费、操作（查看流水）。
- 查看流水：`/admin/wallet?user_id=X` 或 `/admin/wallet/transactions?user_id=X`：显示该用户 `ev_wallet_txn`（单号/类型/金额/变更前/变更后/渠道/备注/时间），并支持搜索 `q`。
- 管理员调整余额表单：`POST /admin/wallet/adjust`（user_id select、amount 正数=充值/负数=扣减、channel 固定 ADMIN 或 SYSTEM、remark）；用事务更新 `ev_wallet.balance`（检查余额不得为负）并写 `ev_wallet_txn`（type=4 调整，balance_before/after，txn_no `WA<UnixNano>`）；回列表 msg。

## 17. 实名审核 `/admin/realname` 与 驾照审核 `/admin/license`

- 保留列表 + 通过/驳回；补充：
  - 列表显示图片链接（`idFrontImg`/`idBackImg`/`studentCardImg` 或 `imagePath` 为 `/uploads/...` 时渲染可点击 `<a target=_blank>`）；
  - 每条可删除 `POST /admin/realname/delete`、`POST /admin/license/delete`（confirm）；
  - 可加备注/驳回原因表单（驳回保留 reason 输入，已有）；列表状态筛选可选。

## 18. 城市 / 天气 / 家用桩（补充侧边栏入口与 CRUD）

- `/admin/cities`（`ev_city`）：列表 + 新增/编辑/删除：`code`、`name`、`province`。
- `/admin/weather`（`ev_weather`）：列表 + 新增/编辑/删除：`city`、`weather_date`(date)、`weather`、`temperature`、`wind`、`humidity`。
- `/admin/home-piles`（可选）：`ev_home_pile`（user_id, pile_no, name, power, status）与 `ev_home_pile_share`（home_pile_id, owner_user_id, address, price, available）简单 CRUD；如时间不足可只做电池/城市/天气，但请在 README 列明。

## 19. 管理后台 UI 体验

- 侧边栏（`layout.html`）按模块分组：
  - 概览：数据看板
  - 运营：车辆管理、充电站、充电桩、充电订单、骑行订单、订单锁、故障申报
  - 用户：用户管理、实名审核、驾照审核、钱包管理、信用分、卡券产品、校园通行证
  - 车辆资产：维保预约、维保服务站、维保方案、电池、换电记录、胎压检测
  - 系统：校区管理、时段限速、城市、天气
- `layout.html` 顶部/内容区显示 flash `消息`（`.Message`，绿色成功 / 红色失败可用 query `ok=0` 区分或统一提示）；
- 为所有列表/表单补充基本 CSS（表单字段间距、select/textarea 样式、flash 提示、按钮间距），保持现有视觉风格。
- 保留 `admin.css` embed 方式，无外网资源。

---

## 20. 验证要求（必须实际执行）

1. `go build ./... && go vet ./...` 通过。
2. 更新 `scripts/smoke.sh`（或新增 admin CRUD 测试脚本并接入 smoke）：
   - 逐模块测试「新增 → 列表可见 → 编辑 → 值变化 → 删除 → 列表不可见」：
     - vehicles（用完整字段新增、编辑、删除）
     - stations（新增含自定义坐标、编辑、删除）
     - piles（新增、编辑、删除）
     - charging-orders（新增、编辑、删除、详情页 200）
     - ride-orders（新增、编辑、删除、详情页 200）
     - users（新增后能登录、编辑、重置密码后可登录、删除）
     - maintenance（预约新增/改状态/删除）、maintenance-stations、maintenance-plans
     - batteries、battery-swaps、tire-pressure
     - fault-reports（新增/编辑/删除）
     - pass-products（新增/编辑/删除）
     - credit rules（新增/编辑/删除）、credit videos（新增/编辑/删除）
     - rfid passes（新增/编辑/删除）、private-vehicles（新增/编辑/删除）
     - campuses（新增/编辑、尝试删除被引用校区应被拒）、speed-periods（新增/编辑/删除）
     - wallet adjust（充值/扣减余额变化正确、余额不足扣减失败）
     - cities、weather
   - 所有后台 GET 页面返回 200 且无空页面（包含新页面）。
   - 注意 smoke 测试用 root 重置库（DROP/CREATE），重置后重新执行 `scripts/db_security.sql`；启动服务 source `.env`；测试后不留 8088 进程。
3. 用浏览器/curl 验证一次视觉无大问题（至少 `curl` 确认关键页面包含表单/按钮 HTML）。
4. 更新 `README.md` 与 `docs/API.md` 中管理后台说明（列出全部页面与 CRUD 路由）。
5. 完成后汇报：修改/新增文件、smoke 结果、各模块完成清单、遗留问题。
