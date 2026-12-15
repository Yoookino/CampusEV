# CampusEV iOS V2 改造规格（交给 Cursor Agent 执行）

> 项目路径：`/Users/yoookino/Documents/期末作业/CampusEV`（SwiftUI，iOS 17+，工程 `CampusEV.xcodeproj`，Bundle ID `com.yoookino.CampusEV`）。
> 后端：本机 `http://127.0.0.1:8088/dev-api`（Go + MySQL，已实现 V2 接口）。**不要修改后端项目**。
> 编译命令（必须通过）：
> ```bash
> xcodebuild -project /Users/yoookino/Documents/期末作业/CampusEV/CampusEV.xcodeproj -scheme CampusEV \
>   -sdk iphonesimulator -destination 'platform=iOS Simulator,id=02573CB8-DC9A-48D0-BF86-F00DE30BB140' \
>   -configuration Debug build CODE_SIGNING_ALLOWED=NO
> ```

## 0. 现有代码结构（先读一遍）

- `Core/Theme.swift`：配色 + `AppConfig.baseURL = "http://127.0.0.1:8088/dev-api"`
- `Core/APIClient.swift`：通用 `send<T>` + 各接口方法（RuoYi 风格响应 `{code,msg,data}` / `{code,msg,rows,total}`）
- `Core/AppState.swift`：`@MainActor ObservableObject` 全局状态
- `Models/Models.swift`：`BsCar, ChargingStation, ChargingPile, ChargingOrder, NearbyVehicle, ActiveRide, RideOrder ...`
- `Features/Auth/LoginView.swift`、`Home/HomeView.swift`、`Charging/ChargingView.swift`、`Vehicles/VehicleListView.swift`、`Vehicles/VehicleDetailView.swift`、`Orders/OrdersView.swift`、`Ride/RideView.swift`、`Maintenance/MaintenanceView.swift`、`Profile/ProfileView.swift`
- `Components/Components.swift`：`CardBackground` / `card()` / `StatusChip` / `StatTile` / `PrimaryButtonStyle` / `EmptyStateView` / `LoadingRow` / `ToastView` 等

所有新增接口都在 `/dev-api` 下，响应壳 `{code,msg,data}`，需登录接口自带 `Authorization: Bearer`（`APIClient.send` 已处理）。**字段名必须与下方约定完全一致。**

---

## 1. 数据模型新增 / 扩展（Models.swift）

### 1.1 扩展现有模型（全部新增字段用可选类型，保证旧响应可解析）

- `BsCar` 增加：`plateCity: String?`、`plateNature: Int?`、`plateNatureLabel: String?`、`monthlyRentPrice: Double?`、`conditionLabel: String?`、`campusId: Int?`、`rentedByMe: Bool?`、`rentExpireTime: String?`
- `UserInfoResponse` 增加（顶层）：`schoolId: Int?`、`campusId: Int?`、`campusName: String?`、`realNameStatus: Int?`、`licenseStatus: Int?`、`creditScore: Int?`、`balance: Double?`
- `NearbyVehicle` 增加：`plateCity: String?`、`plateNature: Int?`、`plateNatureLabel: String?`、`monthlyRentPrice: Double?`、`conditionLabel: String?`、`rentedByMe: Bool?`
- `ActiveRide` 增加：`plateCity: String?`、`plateNature: Int?`、`plateNatureLabel: String?`、`speedLimit: Int?`、`feeMode: String?`、`feeModeLabel: String?`、`powerCut: Bool?`、`balance: Double?`
- `RideOrder` 增加：`plateCity: String?`、`plateNature: Int?`、`plateNatureLabel: String?`、`paymentMethod: String?`、`paymentMethodLabel: String?`、`feeMode: String?`、`feeModeLabel: String?`
- `RealtimeCharging` 增加：`powerCut: Bool?`、`balance: Double?`

### 1.2 新模型

```swift
struct Campus: Decodable, Identifiable { let id: Int; let schoolId: Int?; let name: String; let address: String?; let longitude: Double?; let latitude: Double? }

struct WalletInfo: Decodable { let balance: Double?; let totalRecharge: Double?; let totalSpend: Double? }
struct WalletTxn: Decodable, Identifiable { let id: Int; let txnNo: String?; let txnType: Int?; let txnTypeLabel: String?; let amount: Double?; let balanceBefore: Double?; let balanceAfter: Double?; let channel: String?; let channelLabel: String?; let remark: String?; let createTime: String? }
struct RechargeResult: Decodable { let balance: Double?; let txnNo: String? }

struct PassProduct: Decodable, Identifiable { let id: Int; let name: String; let count: Int?; let validDays: Int?; let price: Double?; let description: String? }
struct UserPass: Decodable, Identifiable { let passId: Int; let name: String?; let kind: Int?; let kindLabel: String?; let vehicleId: Int?; let totalCount: Int?; let remainingCount: Int?; let startTime: String?; let expireTime: String?; let status: Int?; let statusLabel: String? }
struct BuyPassResult: Decodable { let passId: Int?; let name: String?; let remainingCount: Int?; let expireTime: String?; let balance: Double? }
struct RentMonthlyResult: Decodable { let price: Double?; let expireTime: String?; let balance: Double? }

struct CreditInfo: Decodable { let score: Int?; let status: String?; let statusLabel: String?; let academicYear: String?; let todayLearnPoints: Int?; let monthLearnPoints: Int?; let dailyLimit: Int?; let monthlyLimit: Int?; let nextResetDate: String? }
struct CreditLog: Decodable, Identifiable { let id: Int; let changeAmount: Int?; let beforeScore: Int?; let afterScore: Int?; let type: Int?; let typeLabel: String?; let reason: String?; let createTime: String? }
struct CreditRule: Decodable, Identifiable { let id: Int; let code: String?; let name: String?; let category: Int?; let categoryLabel: String?; let points: Int?; let description: String? }
struct LearningVideo: Decodable, Identifiable { let id: Int; let title: String?; let description: String?; let durationSec: Int?; let points: Int?; let cover: String?; let learnedToday: Bool? }
struct LearningResult: Decodable { let points: Int?; let score: Int?; let todayLearnPoints: Int?; let monthLearnPoints: Int? }

struct RealNameInfo: Decodable { let id: Int?; let idType: Int?; let realName: String?; let idNumber: String?; let idFrontImg: String?; let idBackImg: String?; let studentNo: String?; let schoolId: Int?; let campusId: Int?; let studentCardImg: String?; let status: Int?; let statusLabel: String?; let rejectReason: String?; let createTime: String?; let reviewedAt: String? }
struct DriverLicenseInfo: Decodable { let id: Int?; let licenseNo: String?; let licenseClass: String?; let validFrom: String?; let validUntil: String?; let imagePath: String?; let status: Int?; let statusLabel: String?; let rejectReason: String?; let createTime: String?; let reviewedAt: String? }

struct RfidPass: Decodable, Identifiable { let id: Int; let passNo: String?; let status: Int?; let statusLabel: String?; let remark: String?; let issuedAt: String?; let createTime: String?; let boundVehicleId: Int?; let boundPlate: String? }
struct RfidAccessLog: Decodable, Identifiable { let id: Int; let gateName: String?; let direction: Int?; let directionLabel: String?; let accessTime: String? }
struct PrivateVehicle: Decodable, Identifiable { let id: Int; let plateCity: String?; let plateNo: String?; let plateNature: Int?; let plateNatureLabel: String?; let brand: String?; let model: String?; let color: String?; let vin: String?; let rfidPassId: Int?; let rfidPassNo: String?; let status: Int?; let createTime: String? }

struct RideLimit: Decodable { let speedLimit: Int?; let baseLimit: Int?; let licenseLimit: Int?; let creditLimit: Int?; let periodLimit: Int?; let periodName: String? }
struct RideEndResult: Decodable { let rideId: Int?; let amount: Double?; let durationMin: Double?; let distanceKm: Double?; let paymentMethod: String?; let paymentMethodLabel: String?; let balance: Double?; let paid: Bool?; let status: Int? }
```
`RideStartResult` 增加 `speedLimit: Int?`、`feeMode: String?`、`feeModeLabel: String?`、`balance: Double?`。

---

## 2. APIClient 新增方法（`Core/APIClient.swift`）

沿用 `send<T>(path, method:, query:, json:)`：

- 校区：`campuses()` → GET `/common/campus/list?schoolId=1`（`ListResponse<Campus>.data`）；`switchCampus(campusId:)` → POST `/user/campus/switch`
- 钱包：`wallet()` → GET `/wallet`（`ObjectResponse<WalletInfo>`）；`walletTransactions()` → GET `/wallet/transactions`（`ListResponse<WalletTxn>`）；`recharge(amount: Double, channel: String)` → POST `/wallet/recharge`（`ObjectResponse<RechargeResult>`）
- 卡券：`passProducts()` → GET `/pass/products`；`buyPass(productId:)` → POST `/pass/buy`；`myPasses()` → GET `/pass/mine`
- 月租：`rentMonthly(vehicleId:, months: Int = 1)` → POST `/rent/monthly`（`ObjectResponse<RentMonthlyResult>`）
- 信用：`creditInfo()` → GET `/credit/me`；`creditLogs()` → GET `/credit/logs`；`creditRules()` → GET `/credit/rules`；`learningVideos()` → GET `/credit/learning/videos`；`completeLearning(videoId:)` → POST `/credit/learning/complete`（`ObjectResponse<LearningResult>`）
- 实名：`realNameMe()` → GET `/realname/me`（`ObjectResponse<RealNameInfo>`，无记录 data 为 null）；`submitRealName(_ body: [String: Any])` → POST `/realname/submit`
- 驾照：`licenseMe()` → GET `/license/me`；`submitLicense(_ body: [String: Any])` → POST `/license/submit`
- 骑行：`rideLimit()` → GET `/ride/limit`（`ObjectResponse<RideLimit>`）；`rideStart` 改为返回 `RideStartResult`（已存在，扩展字段）；`rideEnd` 返回扩展后的 `RideEndResult`；`rideActive` / `rideOrders` 自动使用扩展模型
- RFID：`rfidPasses()` → GET `/rfid/passes`；`applyRfidPass(passNo:, remark:)` → POST `/rfid/passes/apply`；`rfidPassLost(id:)` / `rfidPassUnlost(id:)` / `rfidPassCancel(id:)` → POST `/rfid/passes/{id}/lost|unlost|cancel`；`rfidPassLogs(id:)` → GET `/rfid/passes/{id}/logs`
- 私人车：`privateVehicles()` → GET `/private-vehicles`；`addPrivateVehicle(...)` → POST `/private-vehicles`；`deletePrivateVehicle(id:)` → DELETE `/private-vehicles/{id}`
- 上传：`uploadImage(data: Data, filename: String)` → POST `/common/upload`（multipart/form-data，字段名 `file`），解析 `{"data":{"url":"/uploads/..."}}` 返回 url 字符串。实现可用 URLSession 手工拼 multipart body（不要引入第三方库）。
- 错误：`APIError.server(msg)` 已有，`error.localizedDescription` 显示中文 msg。

---

## 3. AppState 扩展（`Core/AppState.swift`）

- 新增 `@Published var campuses: [Campus] = []`、`@Published var campusId: Int?`、`@Published var campusName: String = ""`、`@Published var creditScore: Int = 100`、`@Published var realNameStatus: Int = 0`、`@Published var licenseStatus: Int = 0`、`@Published var balance: Double = 0`
- `bootstrap()` 读取 `getInfo` 的顶层字段写入以上状态；同时 `loadCampuses()`（`/common/campus/list`）并确定 `campusName`（按 campusId 匹配，或使用 getInfo 的 campusName）
- `refreshProfile()`：重新调用 `userInfo()`（及可选的 `wallet()`/`creditInfo()`）刷新上述状态，供充值、认证、学习等操作后调用
- `switchCampus(_ campus: Campus) async`：调用 `api.switchCampus(campusId:)` 成功后更新 `campusId/campusName`，再并行 `loadStations()/loadPiles()/loadFleet()/loadOrders()`，`showToast("已切换到 \(campus.name)")`
- `loadStations()`/`loadPiles()` 带 `campusId` 查询参数过滤当前校区（后端支持 `?campusId=`；若后端忽略则客户端按 `station.campusId` 过滤也可——`ChargingStation` 后端未新增 campusId 字段时不要强依赖）
- 登录后 `login()` 里也调用 `loadCampuses()` + `refreshProfile()`

---

## 4. 新组件（Components/）

### 4.1 `PlateView` 车牌组件（重点）

输入：`plate: String`（如 `福州·A1B23`）、`nature: Int?`（1 营运 / 2 私人，默认 1）、`compact: Bool = false`。

视觉规格：
- 文字：`福州·A1B23(营运)` 或 `(私人)`（如果 plate 已包含括号则不重复加）
- **营运**：背景 **上黄下白渐变**（顶部约 `#FFD54A` → 中部 `#FFE79A` → 底部 `#FFFFFF`），边框/文字深色（`#5A4300`），圆角矩形 + 细边框。
- **私人**：背景 **上蓝下白渐变**（顶部约 `#4F9BFF` → 中部 `#A7CCFF` → 底部 `#FFFFFF`），边框/文字深蓝（`#0B3B8C`），圆角矩形 + 细边框。
- `compact == false`：高约 34pt、字号 15–16 粗体；`compact == true`：高约 24pt、字号 11 粗体，可内联在列表行里。
- 在以下位置使用：`VehicleListView` 行内、`VehicleDetailView` 头部、`RideView` 车辆列表 / 骑行中卡片 / 订单行、`HomeView` 车辆卡片、`ProfileView` 我的车辆、`OrdersView` 订单行（用订单的 `licenseTag` + 无 nature 时默认 1 或传 `order` 新增字段若后端未提供则默认 1）。

### 4.2 模拟收银台 `SimPaymentSheet`

- 用于「钱包充值」：`SimPaymentSheet(amount: Double, onConfirm: (String) -> Void)` 或类似的 `sheet` + 回调。
- 界面：顶部「模拟支付」标题，大金额 `¥100.00`，支付方式选择（**微信支付** / **支付宝** / **校园卡** 三个圆角选项，带图标/色块，点击选中），底部「确认支付」按钮（调用 `onConfirm(channel)`：`"WECHAT"`/`"ALIPAY"`/`"CAMPUS_CARD"`）。
- 选中后显示模拟进度 0.5s 再返回成功；弹窗样式要像真实收银台（半屏 sheet 即可）。**不要用真支付 SDK**。

---

## 5. 页面修改 / 新增

### 5.1 HomeView

- 顶部 header：把问候语下方/旁边加 **校区切换** 按钮（胶囊，显示当前 `campusName`，如「阳光学院（校本部） ▾」；Menu 列出 `app.campuses`，选择后调用 `app.switchCampus(campus)`）。
- 加一条小状态栏（可选）：`余额 ¥xx`、`信用分 xx`（点击可跳 `Profile` 或弹对应页）。
- 车辆卡片里用 `CarImageView` + `PlateView(compact: true)`（无图仍用占位图）。
- 快捷入口保持：扫码用车（RideView）、充电服务、维保预约、我的订单；「找一辆车」仍打开 RideView。
- 支持 DEBUG 环境变量 `CAMPUS_OPEN`（见 §6）。

### 5.2 ProfileView

- 头部展示：昵称、手机号、角色、**信用分** 徽章、**余额**。
- 菜单新增（按顺序）：
  1. 我的钱包（打开 `WalletView`）
  2. 我的卡包（打开 `PassView`）
  3. 信用分（打开 `CreditView`，右侧显示当前分数）
  4. 实名认证（打开 `RealNameView`，右侧显示 已认证/未认证/审核中/已驳回）
  5. 驾驶证（打开 `LicenseView`，右侧显示 已认证/未认证/审核中/已驳回/已过期）
  6. 校园通行证（打开 `RfidPassView`，右侧显示 通行证/私人车）
  7. 维保预约（原有）
  8. 退出登录（原有）
- 我的车辆里的车牌用 `PlateView`。

### 5.3 新页面 `Features/Wallet/WalletView.swift`

- 顶部余额卡片（`¥余额`，渐变绿/深色），「充值」按钮 → 弹出金额选择（10 / 20 / 50 / 100 / 自定义输入）→ 拉起 `SimPaymentSheet`（选微信/支付宝/校园卡）→ 调 `api.recharge` → 成功后刷新余额、刷新流水、toast「充值成功」。
- 「交易记录」列表：`app.walletTransactions()`；每行显示 标题（txnTypeLabel + remark）、时间、金额（+绿/-红）、渠道（channelLabel）、余额 `balanceAfter`。
- 页面出现时 `.task { 加载 wallet + transactions }`，支持下拉刷新。

### 5.4 新页面 `Features/Pass/PassView.swift`（我的卡包）

- 顶部两个区块：
  - **我的卡券**：`myPasses()` 列表：kindLabel（次卡/月租）、name、剩余次数 `remainingCount/totalCount`（次卡）或月租车辆、有效期 `expireTime`、StatusChip（生效中/已用完/已过期）。
  - **购买次卡**（不绑定车辆）：`passProducts()` 列表卡片：名称、`count 次 · validDays 天有效`、价格、描述、「购买」按钮 → 确认弹窗 → `buyPass(productId:)` → 成功后刷新余额/卡包，若服务端返回余额不足（msg 含「余额不足」）则提示去钱包充值。
- 说明文字：月卡购买后不绑定车辆，全校区通用；月租在车辆详情页按月租用指定车辆。

### 5.5 新页面 `Features/Credit/CreditView.swift`

- 顶部信用分卡片：大号 `score` / 100、状态胶囊（正常绿色 / 限速橙色 / 禁用红色）、进度条/圆环（可用简单圆弧或线性进度条）；文案：`status == banned` 时提示「信用分低于 40，骑行功能已禁用（充电、维保仍可使用）；完成学习可恢复」；`status == limited` 时提示「信用分低于 60，骑行限速 15 km/h」；显示「每个学年 9 月 1 日重置」。
- 学习积分：今日已得 `todayLearnPoints/5`、本月已得 `monthLearnPoints/20`、下次重置日期。
- 学习视频列表：`learningVideos()`；每行显示标题、时长（mm:ss）、可得分 `+points 分`、`learnedToday` 时标「今日已学」；点击后弹出学习 sheet（模拟播放：显示视频标题 + 进度条 2 秒动画），完成后调 `completeLearning(videoId:)`，toast `+X 分` 并刷新本页；失败时 toast 服务端 msg（如「今日学习积分已达上限（5分）」）。
- 扣分规则：`creditRules()` 列表（categoryLabel、name、`-points 分`）。
- 信用记录：`creditLogs()` 列表（reason、changeAmount ±、时间、before→after）。

### 5.6 新页面 `Features/Auth/RealNameView.swift`

- 先 `.task { realNameMe() }` 并轮询（每 2 秒）直到 status 非 0（待审 → 10 秒自动通过）。
- 状态：
  - 无记录 / status==2（驳回）：显示表单：证件类型 Picker（身份证/护照，`idType` 1/2）、姓名、证件号、学号（studentNo）、校区 Picker（app.campuses）、三张照片（可选，用 `PhotosPicker` 选图后 `uploadImage` 得到 url；选不到图可留空，不阻塞提交）。提交按钮 → `submitRealName` → 成功后显示"已提交，等待审核（约 10 秒自动通过）"并开始轮询。
  - status==0 待审：显示审核中卡片 + 进度动画/倒计时说明。
  - status==1 通过：显示「已认证」绿色卡片 + 姓名/脱敏证件号/学号/审核时间。
- 驳回时展示 rejectReason。

### 5.7 新页面 `Features/Auth/LicenseView.swift`

- 同 RealNameView 结构：`.task { licenseMe() }` + 2 秒轮询（待审→自动通过）。
- 表单：准驾车型 Picker（D / E / F）、驾照号、有效期起（DatePicker 日期）、有效期止（DatePicker 日期）、驾照照片（可选 PhotosPicker + upload）；提交 → `submitLicense`。
- 通过状态展示：准驾车型、有效期、`当前可享限速 40 km/h`；过期（status==3）显示 `已过期，当前限速 25 km/h` 并允许重新提交；无驾照时说明 `当前限速 25 km/h，上传 D/E/F 驾照可提升至 40 km/h`。
- 日期传后端格式 `yyyy-MM-dd`。

### 5.8 新页面 `Features/Rfid/RfidPassView.swift`（校园通行证 + 私人车）

- 两个区块：
  - **我的通行证**：`rfidPasses()` 列表：passNo（等宽字体）、statusLabel 胶囊（待审核/生效/已挂失/已注销）、boundPlate（若绑定）、操作按钮（按状态显示：挂失 / 解挂 / 注销 / 进出记录）；「申请通行证」按钮 → sheet 输入 RFID 卡号（passNo）+ 备注 → `applyRfidPass` → 轮询（每 2 秒刷新直到生效，约 10 秒自动通过）。
  - **我的私人车**：`privateVehicles()` 列表，每项显示 `PlateView(plate: "\(plateCity ?? "福州")·\(plateNo ?? "")", nature: 2)` + 品牌/型号 + 通行证号；「添加私人车」按钮 → 仅当有「生效且未绑定」的通行证时可用（否则提示先申请通行证）→ sheet 选择通行证、城市（默认福州）、车牌 5 位、品牌、型号、颜色、车架号 → `addPrivateVehicle` → 刷新；每项支持删除（`deletePrivateVehicle`）。
- 进出记录：点击通行证「进出记录」→ sheet 展示 `rfidPassLogs(id:)`（gateName、directionLabel、accessTime）。

### 5.9 VehicleListView / VehicleDetailView

- 列表行：把原来的 `Text(car.licenseTag)` 换成 `PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)`，保留续航/电池标签。
- 详情页：
  - 顶部展示 `PlateView(plate: car.licenseTag ?? "", nature: car.plateNature)`（大号）。
  - 新增「月租」区块：显示 `月租价格 ¥monthlyRentPrice/月`、车况 `conditionLabel`；按钮「月租 1 个月」（`rentedByMe == true` 时显示「已月租 · 到期 {rentExpireTime}」不可再买；否则点击 → 确认弹窗（显示价格，说明从余额扣款）→ `rentMonthly(vehicleId:)` → 成功 toast 并刷新 `app.loadFleet()`；余额不足时 toast 提示去钱包充值）。
  - 原有「预约维保」「去充电」保留。

### 5.10 RideView 改造

- 顶部显示当前限速条：`.task` 里调用 `app.rideLimit()`（`APIClient.shared.rideLimit()`）得到 `speedLimit` / `periodName`；显示「当前限速 XX km/h」+ 若 `periodName != nil` 显示「· 下课时段」。
- 前置拦截 UI：
  - `app.realNameStatus != 2` → 显示提示卡片「需先完成实名认证才可使用车辆」+ 按钮打开 `RealNameView` sheet；
  - `app.creditScore < 40` → 显示红色提示卡片「信用分低于 40，骑行功能已禁用（充电、维保仍可使用），完成学习可恢复」+ 按钮打开 `CreditView` sheet。
- 附近车辆行：`PlateView(compact: true)` + 车型、月租价/车况（可选）。
- 骑行中卡片：显示 `PlateView`、`feeModeLabel`（余额/次卡/月租）、`speedLimit`（限速 XX km/h）、`powerCut == true` 时显示红色警示条「余额不足，车辆已断电，请充值后结束骑行」并给「去充值」按钮（打开 WalletView）；金额/时长/里程继续实时刷新。
- 还车：调用 `rideEnd` 返回扩展结果；若 `paid == false`（余额不足，待支付）toast「余额不足，订单已转为待支付，请充值后支付」并刷新；否则 toast「还车成功」。
- 待支付订单支付：`ridePay` 用余额；失败显示 msg（如「余额不足，请先充值」）。
- 骑行订单行：显示 `PlateView(compact: true)`、paymentMethodLabel、金额。

### 5.11 OrdersView / ChargingView 小改

- `OrdersView` 列表行：车牌位置用 `PlateView(compact: true)`（`order.licenseTag`，nature 无则默认 1）。
- `OrderDetailView`：支付按钮文案改为「余额支付 ¥x」（可选），失败时展示 `error.localizedDescription`（已有 `app.showToast`）。
- `ChargingView`：`ActiveChargingCard` 当 `realtime?.powerCut == true` 时显示红色提示「余额不足，已断电，请充值」；并给「去充值」按钮（打开 WalletView sheet 或通过通知/回调）；`StationDetailView` 保持兼容（`SelectedCar` 的数据里可显示 `PlateView`）。
- `MaintenanceView` 不变。

### 5.12 高德地图（真实地图，替换 ChargingView 的 MapKit 地图）

用户已提供高德 **Web端 JS API** Key 与安全密钥：
- JS API Key：`9077bd6d274e4bf929761efd217b8811`
- 安全密钥 securityJsCode：`2bbe776e6c8087ab57bef9bfdbc3845f`

实现方式（不引入第三方依赖）：新建 `Features/Charging/AMapView.swift`，用 `UIViewRepresentable` + `WKWebView` 加载本地 HTML 字符串：
```html
<script>window._AMapSecurityConfig = { securityJsCode: '2bbe776e6c8087ab57bef9bfdbc3845f' };</script>
<script src="https://webapi.amap.com/maps?v=2.0&key=9077bd6d274e4bf929761efd217b8811"></script>
```
- 地图居中当前用户校区（`app.campuses` 对应 campusId 的 `longitude/latitude`，无则默认校本部 `119.447887,26.005046`），zoom 15。
- 展示：充电站 Marker（绿色/蓝色气泡或自定义 HTML marker + 名称标签）、可选的附近空闲车辆 Marker（小点/图标）；`AMap.Marker` 带 label；点击 marker 通过 `window.webkit.messageHandlers.mapBridge.postMessage({type:"station", id:...})` 通知 Swift → Swift 弹出/跳转 `StationDetailView`（sheet 或 navigationDestination）。
- 切换校区或站点数据刷新时调用 `evaluateJavaScript("updateMarkers(...)")` 更新中心与标记。
- 若高德加载失败/无网络：降级显示简单占位卡片（不要崩溃）。
- 保留「2 个站点」浮层文字；`ChargingView` 里原来的 `Map(position:)` 换成 `AMapView`（不再需要 `import MapKit` 做地图，但 `StationDetailView` 等无需改）。

---

## 6. DEBUG 调试入口（供验收截图）

在 `HomeView` 的 `.onAppear` 里（`#if DEBUG`）支持环境变量 `CAMPUS_OPEN`：
- `wallet` → 自动打开 `WalletView` sheet
- `pass` → 自动打开 `PassView`
- `credit` → 自动打开 `CreditView`
- `realname` → 自动打开 `RealNameView`
- `license` → 自动打开 `LicenseView`
- `rfid` → 自动打开 `RfidPassView`
- `ride` → 自动打开 `RideView`（等价现有 `CAMPUS_SHOW_RIDE=1`）
保留现有 `CAMPUS_TOKEN` / `CAMPUS_TAB` / `CAMPUS_SHOW_RIDE` 行为。

---

## 7. 验收要求

1. 必须 `xcodebuild ... build` 成功（0 error）。
2. 进入模拟器验证（后端需已启动在 127.0.0.1:8088）：首页显示当前校区与真实车辆数/站点数；切换校区后数据变化；`CAMPUS_OPEN=wallet/pass/credit/realname/license/rfid/ride` 都能打开对应页面不崩溃且能拿到接口数据。
3. 不改后端，不改 `Info.plist` 中已有 ATS 配置（`NSAllowsArbitraryLoads=true` 已允许 HTTP 与高德 HTTPS）；如用相册选图需在 `Info.plist`（位于 `CampusEV/Info.plist`，**不在**同步目录内，直接用 Edit 修改）补 `NSPhotoLibraryUsageDescription`（如需要）。注意：`CampusEV/Info.plist` 路径实际为项目根目录 `CampusEV/Info.plist`。
4. 完成后汇报修改的文件列表与构建结果。
