# CampusEV iOS V3 改造规格（交给 Cursor Agent 执行）

> 项目路径：`/Users/yoookino/Documents/期末作业/CampusEV`（SwiftUI，iOS 17+，`CampusEV.xcodeproj`）。
> 后端：本机 `http://127.0.0.1:8088/dev-api`（Go + MySQL，已实现 V3，**不要修改后端项目**）。
> 后端契约参考：`../CampusEV-Backend/SPEC-V3.md`、`../CampusEV-Backend/docs/API.md`。
> 编译命令（必须通过）：
> ```bash
> xcodebuild -project /Users/yoookino/Documents/期末作业/CampusEV/CampusEV.xcodeproj -scheme CampusEV \
>   -sdk iphonesimulator -destination 'platform=iOS Simulator,id=02573CB8-DC9A-48D0-BF86-F00DE30BB140' \
>   -configuration Debug build CODE_SIGNING_ALLOWED=NO
> ```

## 0. 现有工程（先读）

- `Core/APIClient.swift`、`Core/AppState.swift`、`Models/Models.swift`、`Core/Theme.swift`
- `Components/PlateView.swift`、`Components/SimPaymentSheet.swift`、`Components/Components.swift`
- `Features/...`：Auth（LoginView/RealNameView/LicenseView）、Home、Ride、Wallet、Pass、Credit、Rfid、Vehicles、Charging（AMapView）、Orders、Maintenance、Profile
- 现有 DEBUG 环境变量：`CAMPUS_TOKEN`、`CAMPUS_TAB`、`CAMPUS_OPEN=wallet|pass|credit|realname|license|rfid|ride`、`CAMPUS_SHOW_RIDE`、`CAMPUS_DEMO`

## 1. 本轮范围

实现 V3 的客户端部分：
- **F1** 待支付订单锁定/取消：订单模型字段、取消接口、待支付倒计时与取消按钮（骑行 + 充电）
- **F2** 维保仅限月租用户：`hasMonthlyRent` 状态、入口控制、维保页锁定提示
- **F3** 故障申报：新页面 `FaultReportView`（普通扫码/月卡用户）
- **F4** 私人车可见性：客户端无需额外过滤（后端只返回营运车 + 本人私人车），确保列表能正常显示自己的私人车（蓝色车牌）
- **F5** 注册模块：新页面 `RegisterView` + 登录页入口 + 后端 `/register`
- 逻辑优化：`AppState.refreshProfile()` 去掉重复的 `wallet()` / `creditInfo()` 请求（`getInfo` 已返回 balance/creditScore 等字段）；切换校区失败（如骑行中）正确 toast 提示

---

## 2. 模型改动（Models.swift）

### 2.1 扩展现有模型（新字段用可选，保证兼容）
- `UserInfoResponse` 顶层增加：`hasMonthlyRent: Bool?`、`monthlyRentVehicleId: Int?`
- `RideOrder` 增加：`lockExpireTime: String?`、`locked: Bool?`、`cancelTime: String?`、`cancelReason: String?`
- `ChargingOrder` 增加：`lockExpireTime: String?`、`locked: Bool?`、`cancelTime: String?`、`cancelReason: String?`
- `RideEndResult` 增加：`lockExpireTime: String?`
- 其他现有模型保持不变（如 `RideOrder.statusText` 已支持「已取消」；后端 `statusLabel` 会返回中文）

### 2.2 新模型
```swift
struct RegisterResult: Decodable {
    let userId: Int?
    let phone: String?
    let token: String?
}

struct FaultReport: Decodable, Identifiable {
    let id: Int
    let reportNo: String?
    let carId: Int?
    let carName: String?
    let licenseTag: String?
    let orderId: Int?
    let source: String?
    let faultType: Int?
    let faultTypeLabel: String?
    let description: String?
    let images: [String]?
    let locationText: String?
    let latitude: Double?
    let longitude: Double?
    let status: Int?
    let statusLabel: String?
    let handler: String?
    let handleRemark: String?
    let createTime: String?
    let updateTime: String?
}
```

---

## 3. APIClient 新增方法

- `cancelRideOrder(rideId: Int) async throws` → POST `/ride/orders/\(rideId)/cancel`（`DataIntResponse`）
- `cancelChargingOrder(orderId: Int) async throws` → POST `/bs-smart-charger/orders/\(orderId)/cancel`
- `register(phone: String, password: String, captcha: String, nickName: String?, schoolId: Int, campusId: Int) async throws -> RegisterResult` → POST `/register` body `{phone,password,captcha,nickName,schoolId,campusId}`，解析 `ObjectResponse<RegisterResult>.data`（`code!=200` 时 `APIError.server(msg)` 已处理）
- `registerCaptcha(phone: String) async throws -> Int` → GET `/sms/captchaNoReg?phoneNumber=`（`DataIntResponse.data`）
- `faultReports() async throws -> [FaultReport]` → GET `/fault/reports`
- `submitFaultReport(carId: Int, faultType: Int, description: String, images: [String]?, locationText: String?, orderId: Int?) async throws -> Int` → POST `/fault/report`，返回 `data.id`（可用 `ObjectResponse<FaultReportCreateResult>` 或 `DataIntResponse`，按后端实际响应为准；后端返回 `data:{id,reportNo}`）
- 保留已有 `uploadImage(data:filename:)` 可复用于故障图片上传（可选）

> 提示：后端启动后可用 curl 看真实响应，确保字段名一致。

---

## 4. AppState 改动

- 新增 `@Published var hasMonthlyRent: Bool = false`、`@Published var monthlyRentVehicleId: Int?`
- `applyUserInfo(_:)` 读取 `info.hasMonthlyRent ?? false`、`info.monthlyRentVehicleId`；`logout()` 重置为 false/nil
- `refreshProfile()` **去掉** `wallet()` 与 `creditInfo()` 的重复调用（直接依赖 `getInfo` 的 `balance/creditScore` 字段），保留 `userInfo()` 刷新
- 新增 `register(phone:password:captcha:nickName:schoolId:campusId:) async throws`：调用 `api.register` → 拿到 `token` → 写 `api.token` + `TokenStore.save(token)` + `isLoggedIn = true` → `await bootstrap()`
- `switchCampus` 失败时 `showToast(error.localizedDescription)`（已有）；成功后确保 `hasMonthlyRent` 等不被清空（不需要重拉 getInfo）
- 其他逻辑不变

---

## 5. 页面改动 / 新增

### 5.1 F1 待支付订单锁定与取消

**RideView**
- 待支付订单卡片（`pendingSection` / `pendingOrders` 行）在「支付」按钮旁/下方增加：
  - 若 `order.lockExpireTime` 非空，显示「锁定至 {lockExpireTime}」小字（或「车辆已锁定 · 到期自动取消」）；
  - 增加「取消订单」按钮（红色/次要样式）→ 弹出确认 `confirmationDialog` → 调 `APIClient.shared.cancelRideOrder(rideId:)` → 成功 toast「订单已取消」→ `await refresh(...)`；失败 toast 服务端 msg。
- 「还车」结果处理：`rideEnd` 返回 `paid == false` 时，toast「余额不足，订单已转待支付，请充值后支付」并提示车辆已锁定（已有 paid 处理，补充 `lockExpireTime` 文案可选）。
- 开锁失败（如「您有待支付订单，请先支付或取消」「车辆待支付锁定中，暂不可用」）照常 toast `error.localizedDescription`（已有 errorText/alert 逻辑）。

**OrdersView / OrderDetailView（充电订单）**
- `OrdersView` 行：待支付订单若有 `lockExpireTime` 在状态旁显示「锁定至 ...」小字（可选）。
- `OrderDetailView`：当 `order.chargingOrdersType == 2`（待支付）时：
  - 显示「订单锁定中 · 到期自动取消」提示（若有 `lockExpireTime` 显示到期时间）；
  - 支付按钮保持（余额支付）；
  - 新增「取消订单」按钮 → 确认 → `cancelChargingOrder(orderId:)` → 成功 toast「订单已取消」并 `dismiss()` → 刷新订单列表（`app.refreshOrders()` 或 `app.loadOrders()`）。
- `OrderDetailView` 的 `order` 是 sheet 传入的快照；取消/支付成功后调用 `await app.loadOrders()` 刷新列表；支付后已有 dismiss。

### 5.2 F2 维保仅月租用户 + F3 故障申报入口

**ProfileView**
- 根据 `app.hasMonthlyRent` 动态显示菜单：
  - `hasMonthlyRent == true`：显示「维保预约」（打开 `MaintenanceView`，原逻辑）
  - `hasMonthlyRent == false`：显示「故障申报」（打开 `FaultReportView`，新页面），不显示「维保预约」（或显示但点击进入锁定提示也可——按「普通扫码/月卡不得预约维保」建议直接显示故障申报，隐藏维保入口）
- 保留其余菜单（钱包/卡包/信用分/实名/驾照/校园通行证/退出）。
- 头部不要求改；可在菜单上部或「我的车辆」附近不改。

**HomeView**
- 快捷入口第 3 个（原「维保预约」）改为动态：
  - `app.hasMonthlyRent == true` → icon `wrench.and.screwdriver.fill`，标题「维保预约」，点击打开 `MaintenanceView`
  - `app.hasMonthlyRent == false` → icon `exclamationmark.triangle.fill`（或 wrench），标题「故障申报」，点击打开 `FaultReportView`
- 其余入口不变（扫码用车→RideView、充电服务→切 Tab、我的订单→切 Tab）。

**VehicleDetailView**
- 「预约维保」按钮改为动态：
  - 有月租 → 原标题「预约维保」，打开 `MaintenanceView(presetCar: car)`
  - 无月租 → 标题「故障申报」，打开 `FaultReportView(presetCar: car)`（若 `FaultReportView` 支持预选车辆）
- 月租区块不变。

**MaintenanceView（加固锁定态）**
- 打开时若 `app.hasMonthlyRent == false`（或接口返回「仅月租用户可预约维保」）：显示锁定卡片：
  - 标题「维保预约 · 月租专享」
  - 说明「普通扫码 / 月卡用户暂不可预约维保，请使用故障申报；月租用户可预约维保。」
  - 按钮「故障申报」（打开 `FaultReportView`）与「去月租」（dismiss 后由调用方或简单提示「请在车辆详情页选择月租」）
  - 隐藏/禁用提交按钮。
- 有月租时保持原表单逻辑。

### 5.3 F3 新页面 `Features/Fault/FaultReportView.swift`

- 结构：`NavigationStack` + `ScrollView`，标题「故障申报」，toolbar 关闭按钮。
- 顶部说明卡片：「普通扫码 / 月卡用户车辆故障申报；月租用户请使用维保预约」。
- 表单（新建申报）：
  - 车辆选择：Picker 从 `app.fleet`（当前校区车辆，或 `presetCar` 预选）选择，显示 `carName + licenseTag`；
  - 故障类型 Picker：1 刹车、2 车灯、3 轮胎、4 电池、5 车架、6 其他；
  - 故障描述 `TextEditor`（必填，≤500 字）；
  - 地点描述 TextField（可选）；
  - 照片（可选）：`PhotosPicker` 选 1 张 → `api.uploadImage` 拿 URL 存入 `images: [String]`（上传失败可忽略继续提交）；
  - 「提交申报」按钮 → `submitFaultReport(...)` → 成功 toast「申报成功」、清空表单、刷新列表。
- 我的申报列表：`faultReports()`，每条卡片显示：编号、车牌/车型、`faultTypeLabel`、描述（截断）、`statusLabel` 彩色胶囊（0待处理 橙 / 1处理中 蓝 / 2已完成 绿 / 3已驳回 红）、时间、`handleRemark`（若有）。
- `.task { await reload() }`、支持 `.refreshable`；失败时 toast。
- 支持 `presetCar: BsCar?` 可选参数，用于从车辆详情进入时预选车辆。

### 5.4 F5 新页面 `Features/Auth/RegisterView.swift` + LoginView 入口

**RegisterView**
- 表单：
  - 手机号 TextField（numberPad，11 位）
  - 验证码行：TextField + 「获取验证码」按钮（调用 `api.registerCaptcha(phone:)`，演示环境服务端直接返回验证码 → 自动填入 + toast；60 秒倒计时可选）
  - 密码 SecureField、确认密码 SecureField
  - 昵称 TextField（可选，placeholder「选填，默认 同学+手机尾号」）
  - 学校/校区：调用 `api.campuses()`（免登录，`/common/campus/list?schoolId=1`）加载校区列表，Picker 选择校区（默认第一个：阳光学院（校本部），可切滨海校区）
  - 提交按钮「注册并登录」：校验手机号 11 位、验证码非空、密码 6–20 位、两次密码一致；调用 `app.register(phone:password:captcha:nickName:schoolId:1,campusId:)`；成功后自动登录进入首页（AppState 已处理）；失败显示 `error.localizedDescription`（如「验证码错误或已过期」「该手机号已注册」）。
- 页面用 `NavigationStack` + toolbar 关闭按钮，或作为 sheet 从 LoginView 弹出；样式与 LoginView 一致（绿色主题）。
- 允许 DEBUG `CAMPUS_OPEN=register` 自动打开注册页（可在 `RootView` 的 LoginView 上处理，或 LoginView.onAppear 检测；当未登录且 `CAMPUS_OPEN=register` 时弹出 RegisterView）。

**LoginView**
- 底部/卡片下方加一行「还没有账号？立即注册」按钮 → 打开 `RegisterView`（sheet 或 fullScreenCover）。
- 保留原有短信登录逻辑与调试自动填充。

---

## 6. DEBUG 调试入口

保留现有 `CAMPUS_TOKEN` / `CAMPUS_TAB` / `CAMPUS_OPEN=wallet|pass|credit|realname|license|rfid|ride` / `CAMPUS_SHOW_RIDE` / `CAMPUS_DEMO`。
新增：
- `CAMPUS_OPEN=fault` → 已登录时 Home 自动打开 `FaultReportView`
- `CAMPUS_OPEN=register` → 未登录（登录页）时自动打开 `RegisterView`

---

## 7. 验收要求

1. `xcodebuild ... build` 成功（0 error）。
2. 不改后端；不改 `CampusEV/Info.plist` 已有权限（如需相册权限已有 `NSPhotoLibraryUsageDescription`）。
3. 在模拟器验证（后端 `127.0.0.1:8088` 已启动）：
   - 未登录页可打开注册页；注册页校区选择正常。
   - `CAMPUS_OPEN=fault` 打开故障申报页；`CAMPUS_OPEN=wallet/pass/credit/...` 仍正常。
   - 骑行页/订单详情待支付订单显示锁定信息与取消按钮。
   - `hasMonthlyRent` 状态影响 Profile/Home/VehicleDetail 的维保/故障入口（种子用户 13812340721 默认无月租 → 显示故障申报；购买月租后显示维保预约）。
4. 汇报修改/新增文件与编译结果。
