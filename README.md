# 校园电驴 · CampusEV（V2）

**阳光学院校园共享电动车管理 App**（Swift + SwiftUI），配套自研 Go + MySQL 后端 `../CampusEV-Backend`。

数据全部来自本项目自建后端：`http://127.0.0.1:8088/dev-api`

---

## 一、开发方向

面向阳光学院（校本部 / 滨海校区）的校园共享电动车系统：

- **主流程骑行**：找车 → 扫码开锁 → 骑行中实时计费/限速 → 还车结算 → 余额支付
- **充电服务**：高德地图充电站 → 选桩 → 开始充电 → 实时充电数据 → 结束/支付
- **用户体系**：余额钱包（模拟收银台充值）、月卡/次卡、指定车辆月租、信用安全分与学习、实名认证、驾驶证限速、校园 RFID 通行证与私人车
- **车辆与维保**：福州/各地号牌（营运黄白渐变 / 私人蓝白渐变）、车辆参数、里程、维保预约

## 二、基本功能

| 模块 | 功能 | 对接接口 |
|---|---|---|
| 登录 | 手机号 + 短信验证码登录，Token 存 Keychain | `GET /sms/captcha`、`POST /sms/login` |
| 首页 | 校区切换、余额/信用分、统计、附近站点、推荐车辆、进行中充电 | `GET /getInfo`、`/common/campus/list`、`/user/campus/switch` |
| 扫码用车 | 当前限速、实名/信用拦截、附近车辆、开锁、骑行中（余额不足断电提示）、还车、支付、骑行订单 | `/ride/limit`、`/ride/nearby`、`/ride/start`、`/ride/active`、`/ride/end`、`/ride/pay`、`/ride/orders` |
| 我的钱包 | 余额、累计充值/消费、充值（微信/支付宝/校园卡模拟收银台）、交易记录 | `GET /wallet`、`/wallet/transactions`、`POST /wallet/recharge` |
| 我的卡包 | 我的卡券、购买次卡（月卡 10/30/60 次、7 日卡 10 次），不绑定车辆 | `/pass/products`、`/pass/buy`、`/pass/mine` |
| 月租 | 车辆详情按月租用指定车辆（450–900 元/月，按车况浮动，租期不限时长） | `POST /rent/monthly` |
| 信用分 | 分数/状态（正常/限速/禁用）、学习视频加分（日 5 分/月 20 分）、扣分规则、信用记录 | `/credit/me`、`/credit/logs`、`/credit/rules`、`/credit/learning/*` |
| 实名认证 | 身份证/护照 + 学生证学号 + 校区，提交约 10 秒自动通过（测试），可轮询状态 | `GET /realname/me`、`POST /realname/submit`、`POST /common/upload` |
| 驾驶证 | 准驾车型 D/E/F + 有效期，通过后限速 40 km/h，否则 25 km/h | `GET /license/me`、`POST /license/submit` |
| 校园通行证 | RFID 通行证申请（约 10 秒自动通过）、挂失/解挂/注销、进出记录 | `/rfid/passes*` |
| 私人车 | 凭生效通行证添加私人车（私人蓝牌样式）、删除 | `/private-vehicles*` |
| 车辆 | 当前校区车队、PlateView 车牌、参数详情、月租价/车况、里程折线图 | `/bs-car/car/list`、`/bs-vehicle-owner/vehicle-mileage/list` |
| 充电 | 高德 JS API 真实地图（WKWebView）、站点列表、选桩选车、开始充电、实时卡片（含断电提示） | `/bs-smart-charger/station/alllist?campusId=`、`/pile/alllist?campusId=`、`POST /orders` |
| 订单 | 全部/进行中/待支付/已完成筛选、详情、结束充电、余额支付 | `/bs-smart-charger/orders/*` |
| 维保 | 服务站列表、车辆/联系人/时间选择、提交预约 | `/bs-vehicle-owner/maintenance-*` |
| 我的 | 资料/信用/余额、我的钱包/卡包/信用分/实名/驾照/通行证/维保入口、退出 | `GET /getInfo` |

## 三、关键业务规则

- **学校/校区**：阳光学院（校本部、滨海校区）；用户注册/切换校区；同校校区可切换，车辆/站点随校区过滤；**不允许跨校区还车**（可以骑出校园，但还车站点必须与订单校区一致）。
- **计费**：按余额扣款；扫码按次 3 元含 20 分钟，超出每 10 分钟 1 元（不足 10 分钟按 10 分钟），骑行中余额不足会断电（`powerCut`）；余额不足新解锁会被拦截。
- **卡券**：次卡（月卡）不绑定车辆；月租绑定指定车辆、租期内不限时长；骑行优先顺序：月租该车 → 次卡 → 余额。
- **充值**：微信支付 / 支付宝 / 校园卡，弹出**模拟收银台**（不接真实支付）。
- **信用分**：100 分制；危险/违约行为扣分；学习视频按时长 +1/+2 分，每日上限 5 分、每月上限 20 分；<60 限速 15 km/h；<40 骑行功能禁用（充电、维保、通行证私人车不受影响）；每学年 9 月 1 日重置为 100。
- **限速**：无有效驾照 25 km/h；有效 D/E/F 驾照 40 km/h；信用 <60 → 15 km/h；下课时段（默认工作日 11:40–12:10、17:20–17:50，后台可改）全员 ≤20 km/h；多项取最小值。
- **实名/驾照/RFID 审核**：提交后 10 秒自动通过（测试 relay），后台仍可人工审核。
- **车牌**：`福州·XXXXX`（其他城市同理），营运（黄→白渐变）7 成 / 私人（蓝→白渐变）3 成；私人车通过 RFID 通行证加入。

## 四、技术栈

- **SwiftUI**（iOS 17+，`NavigationStack`、`Charts`、`AsyncImage`、`PhotosPicker`）
- **高德地图**：WKWebView + 高德 JS API 2.0（Key `9077bd6d274e4bf929761efd217b8811` + securityJsCode）
- **async/await + URLSession**，`Codable` 模型，MVVM（`AppState` 统一状态）
- **Keychain** 持久化 Token（`TokenStore`）
- HTTP 明文后端：`Info.plist` 中开启 ATS 例外（仅课程演示用）

## 五、运行

1. 先启动后端（见 `../CampusEV-Backend/README.md`）：
   ```bash
   cd ../CampusEV-Backend
   export PATH="$HOME/tools/go/bin:$PATH" GOPROXY=https://goproxy.cn,direct
   go run ./cmd/server      # 监听 :8088
   ```
2. 用 Xcode 打开 `CampusEV.xcodeproj`
3. Scheme 选 `CampusEV`，目标选 `iPhone 17`（iOS 27.3 模拟器）
4. `Cmd + R`

**测试账号**：手机号 `13812340721`，密码 `123456`（种子数据：校本部、余额 200、信用 100、已有一条生效 RFID 通行证 `E2A1B3C4D5`、未实名未驾照）
登录页点击「获取验证码」后，服务端返回的验证码会自动填入，再点登录即可。

截图见 `Docs/Screenshots/`（01–14）。

### 调试参数（仅 DEBUG 构建）

| 环境变量 | 作用 |
|---|---|
| `CAMPUS_TOKEN` | 启动时注入 Bearer Token，跳过登录 |
| `CAMPUS_TAB` | 初始 Tab：0 首页 / 1 充电 / 2 车辆 / 3 订单 / 4 我的 |
| `CAMPUS_OPEN` | 启动后自动打开页面：`wallet` / `pass` / `credit` / `realname` / `license` / `rfid` / `ride` |
| `CAMPUS_SHOW_RIDE=1` | 等价打开「扫码用车」 |
| `CAMPUS_DEMO=1` | 预置一个本地演示充电会话 |

## 六、目录结构

```
CampusEV/
├── CampusEV.xcodeproj
├── Info.plist                 # ATS 例外、相册权限、定位说明
└── CampusEV/
    ├── CampusEVApp.swift
    ├── RootView.swift         # 登录态切换 + 5 个 Tab
    ├── Core/
    │   ├── APIClient.swift    # 通用请求 + V2 全量接口
    │   ├── AppState.swift     # 全局状态 / 校区 / 余额 / 信用 / 认证状态
    │   ├── TokenStore.swift
    │   └── Theme.swift
    ├── Models/Models.swift    # V1 + V2 模型（钱包/卡券/信用/实名/驾照/RFID/私人车…）
    ├── Components/
    │   ├── Components.swift
    │   ├── PlateView.swift             # 营运黄白 / 私人蓝白渐变车牌
    │   └── SimPaymentSheet.swift       # 模拟收银台（微信/支付宝/校园卡）
    └── Features/
        ├── Auth/LoginView.swift, RealNameView.swift, LicenseView.swift
        ├── Home/HomeView.swift
        ├── Ride/RideView.swift
        ├── Wallet/WalletView.swift
        ├── Pass/PassView.swift
        ├── Credit/CreditView.swift
        ├── Rfid/RfidPassView.swift
        ├── Vehicles/VehicleListView.swift, VehicleDetailView.swift
        ├── Charging/ChargingView.swift, AMapView.swift   # 高德 JS API 地图
        ├── Orders/OrdersView.swift
        ├── Maintenance/MaintenanceView.swift
        └── Profile/ProfileView.swift
```

## 七、注意事项

- 后端是 HTTP 明文，正式上线需换 HTTPS 并关闭 ATS 例外
- 验证码由接口直接返回、10 秒自动审核、模拟支付均为课程演示设计
- 高德地图依赖网络（Web JS API 2.0），首次加载需联网；模拟器无法访问网络时地图卡片只显示占位背景
- 开始充电 / 结束充电 / 支付 / 骑行开锁与还车 / 购卡 / 月租都是真实写操作，演示时会产生数据
