# 校园电驴 · CampusEV（V2）

阳光学院校园共享电动车系统 **单体仓库**：iOS 客户端（Swift + SwiftUI）+ Go + MySQL 后端。

| 目录 | 说明 |
|---|---|
| `CampusEV/` + `CampusEV.xcodeproj` | iOS App |
| `CampusEV-Backend/` | Go 后端（`/dev-api` + `/admin`） |
| `Docs/` | 系统设计说明与截图 |

数据来自已部署的云端后端：`https://bike-api.yokino.top/dev-api`（Azure VPS · Nginx + Cloudflare；本地开发仍可跑 `http://127.0.0.1:8088/dev-api`）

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
| 首页 | 校区切换、余额/信用分、雨天调度卡、换电入口、统计、附近站点、推荐车辆、进行中充电 | `GET /getInfo`、`/ops/dispatch`、`/common/campus/list`、`/user/campus/switch` |
| 扫码用车 | 当前限速（含雨天）、雨棚站点推荐、健康分/电量、开锁、还车、刹车评分、支付、骑行订单 | `/ride/limit`、`/ride/nearby`、`/ride/start`、`/ride/active`、`/ride/end`、`/ride/brake-rating`、`/ride/pay`、`/ride/orders` |
| 我的钱包 | 余额、累计充值/消费、充值（微信/支付宝/校园卡模拟收银台）、交易记录 | `GET /wallet`、`/wallet/transactions`、`POST /wallet/recharge` |
| 我的卡包 | 我的卡券、购买次卡（月卡 10/30/60 次、7 日卡 10 次），不绑定车辆 | `/pass/products`、`/pass/buy`、`/pass/mine` |
| 月租 | 车辆详情按月租用指定车辆（450–900 元/月，按车况浮动，租期不限时长） | `POST /rent/monthly` |
| 信用分 | 分数/状态（正常/限速/禁用）、学习视频加分（日 5 分/月 20 分）、扣分规则、信用记录 | `/credit/me`、`/credit/logs`、`/credit/rules`、`/credit/learning/*` |
| 实名认证 | 身份证/护照 + 学生证学号 + 校区，提交约 10 秒自动通过（测试），可轮询状态 | `GET /realname/me`、`POST /realname/submit`、`POST /common/upload` |
| 驾驶证 | 准驾车型 D/E/F + 有效期，通过后限速 40 km/h，否则 25 km/h | `GET /license/me`、`POST /license/submit` |
| 校园通行证 | RFID 通行证申请（约 10 秒自动通过）、挂失/解挂/注销、进出记录 | `/rfid/passes*` |
| 私人车 | 凭生效通行证添加私人车（私人蓝牌样式）、删除 | `/private-vehicles*` |
| 车辆 | 当前校区车队、健康分/下架原因、PlateView 车牌、参数详情、月租价/车况、里程折线图 | `/bs-car/car/list`、`/vehicle/health`、`/bs-vehicle-owner/vehicle-mileage/list` |
| 充电 | 高德 JS API 真实地图（WKWebView）、站点雨棚/空闲车、选桩选车、开始充电、实时卡片（含断电提示）、换电入口 | `/bs-smart-charger/station/alllist?campusId=`、`/pile/alllist?campusId=`、`POST /orders` |
| 换电 | 选车、选柜、即时换电、换电记录 | `/swap/cabinets`、`/swap/vehicles`、`/swap/execute`、`/swap/records` |
| 订单 | 全部/进行中/待支付/已完成筛选、详情、结束充电、余额支付 | `/bs-smart-charger/orders/*` |
| 维保 | 方案选择、预约、开始维修、完成、余额支付 | `/bs-vehicle-owner/maintenance-*` |
| 我的 | 资料/信用/余额、我的钱包/卡包/信用分/实名/驾照/通行证/维保入口、退出 | `GET /getInfo` |

## 三、关键业务规则

- **学校/校区**：阳光学院（校本部、滨海校区）；用户注册/切换校区；同校校区可切换，车辆/站点随校区过滤；**不允许跨校区还车**（可以骑出校园，但还车站点必须与订单校区一致）。
- **计费**：按余额扣款；扫码按次 3 元含 20 分钟，超出每 10 分钟 1 元（不足 10 分钟按 10 分钟），骑行中余额不足会断电（`powerCut`）；余额不足新解锁会被拦截。
- **卡券**：次卡（月卡）不绑定车辆；月租绑定指定车辆、租期内不限时长；骑行优先顺序：月租该车 → 次卡 → 余额。
- **充值**：微信支付 / 支付宝 / 校园卡，弹出**模拟收银台**（不接真实支付）。
- **信用分**：100 分制；危险/违约行为扣分；学习视频按时长 +1/+2 分，每日上限 5 分、每月上限 20 分；<60 限速 15 km/h；<40 骑行功能禁用（充电、维保、通行证私人车不受影响）；每学年 9 月 1 日重置为 100。
- **限速**：无有效驾照 25 km/h；有效 D/E/F 驾照 40 km/h；信用 <60 → 15 km/h；下课时段（默认工作日 11:40–12:10、17:20–17:50，后台可改）全员 ≤20 km/h；小雨/雨/雪 15 km/h、暴雨/大雨 12 km/h；多项取最小值。
- **车辆健康**：健康分 = 胎压 35% + 电池健康 35% + 刹车 30%；刹车由用户评分。故障、维保、电池故障、胎压警告或健康分过低时车辆下架。
- **实名/驾照/RFID 审核**：提交后 10 秒自动通过（测试 relay），后台仍可人工审核。
- **车牌**：`福州·XXXXX`（其他城市同理），营运（黄→白渐变）7 成 / 私人（蓝→白渐变）3 成；私人车通过 RFID 通行证加入。

## 四、技术栈

- **SwiftUI**（iOS 17+，`NavigationStack`、`Charts`、`AsyncImage`、`PhotosPicker`）
- **高德地图**：WKWebView + 高德 JS API 2.0。Key 与 securityJsCode 由后端环境变量保存，登录后通过 `GET /map/amap` 以 AES-256-GCM 密文下发，客户端用当前 Token 解密
- **async/await + URLSession**，`Codable` 模型，MVVM（`AppState` 统一状态）
- **Keychain** 持久化 Token（`TokenStore`）
- HTTP 明文后端：`Info.plist` 中开启 ATS 例外（仅课程演示用）

## 五、运行

1. 先启动后端（详见 [`CampusEV-Backend/README.md`](CampusEV-Backend/README.md)）：
   ```bash
   cd CampusEV-Backend
   export PATH="$HOME/tools/go/bin:$PATH" GOPROXY=https://goproxy.cn,direct
   go run ./cmd/server      # 监听 :8088
   ```
2. 用 Xcode 打开根目录 `CampusEV.xcodeproj`
3. Scheme 选 `CampusEV`，目标选 `iPhone 17`（iOS 27.3 模拟器）
4. `Cmd + R`

**测试账号**：手机号 `13812340721`，密码 `123456`（种子数据：校本部、余额 200、信用 100、已有一条生效 RFID 通行证 `E2A1B3C4D5`、未实名未驾照）
登录页点击「获取验证码」后，服务端返回的验证码会自动填入，再点登录即可。

截图见 `Docs/Screenshots/`（01–14）。

### 调试参数（仅 DEBUG 构建）

| 环境变量 | 作用 |
|---|---|
| `CAMPUS_TOKEN` | 启动时注入 Bearer Token，跳过登录 |
| `CAMPUS_BASE_URL` | 覆盖接口地址，例如本地 `http://127.0.0.1:8088/dev-api` |
| `CAMPUS_TAB` | 初始 Tab：0 首页 / 1 充电 / 2 车辆 / 3 订单 / 4 我的 |
| `CAMPUS_OPEN` | 启动后自动打开页面：`wallet` / `pass` / `credit` / `realname` / `license` / `rfid` / `ride` / `swap` / `maintenance` / `fault` / `mine` |
| `CAMPUS_SHOW_RIDE=1` | 等价打开「扫码用车」 |
| `CAMPUS_DEMO=1` | 预置一个本地演示充电会话 |

## 六、目录结构

```
CampusEV/                         # 仓库根目录
├── CampusEV.xcodeproj
├── Info.plist
├── Docs/
├── CampusEV/                     # iOS 源码
│   ├── CampusEVApp.swift
│   ├── RootView.swift
│   ├── Core/                     # APIClient / AppState / TokenStore / Theme
│   ├── Models/
│   ├── Components/
│   └── Features/                 # Auth / Home / Ride / Charging / …
└── CampusEV-Backend/             # Go + MySQL 后端
    ├── cmd/server/
    ├── internal/
    ├── migrations/
    ├── web/                      # /admin 管理后台
    └── README.md
```

## 七、注意事项

- 后端是 HTTP 明文，正式上线需换 HTTPS 并关闭 ATS 例外
- 验证码由接口直接返回、10 秒自动审核、模拟支付均为课程演示设计
- 高德地图依赖网络（Web JS API 2.0），首次加载需联网；模拟器无法访问网络时地图卡片只显示占位背景
- 开始充电 / 结束充电 / 支付 / 骑行开锁与还车 / 购卡 / 月租都是真实写操作，演示时会产生数据

## 八、V3 迭代（F1–F5）

- **F1 待支付订单锁定**：骑行/充电待支付订单会锁定车辆并阻止该用户新开单；订单页/骑行页显示锁定时间与「取消订单」（支付成功、手动取消、30 分钟超时自动释放）。
- **F2 维保仅限月租用户**：`getInfo.hasMonthlyRent` 控制入口；非月租用户「我的/首页/车辆详情」显示「故障申报」而非维保；维保页对非月租显示锁定引导。
- **F3 故障申报**：普通扫码/月卡用户新页面 `Features/Fault/FaultReportView.swift`（列表 + 新建表单）；月租用户后端拒绝并提示走维保。
- **F4 私人车可见性**：后端按 token 过滤，只返回营运车 + 本人私人车；匿名/其他用户不可见。
- **F5 注册模块**：登录页「立即注册」→ `RegisterView`（手机号、注册验证码、密码、校区 Picker，注册后自动登录）。
- 调试入口新增 `CAMPUS_OPEN=fault` / `CAMPUS_OPEN=register`。
- 截图新增：`15-故障申报.png`、`16-注册账号.png`、`17-待支付锁定.png`。

## 九、V5 迭代（换电 / 雨天调度 / 健康维保）

- **换电柜**：校园换电柜即时换电。本人私人车、月租车或当前骑行车辆可换；月租该车免费，其余从余额扣 2 元。入口：首页调度卡、充电页、车辆详情、我的。
- **下雨天调度**：福州天气由后端实时采集。小雨/雨/雪时全员限速 15 km/h，暴雨/大雨 12 km/h，并与驾照、信用、下课时段取最小值。雨天优先推荐有雨棚站点取还车。
- **车辆健康分**：胎压 35% + 电池健康 35% + 刹车 30%。刹车由用户还车后 1–5 星评分折算；无评分默认 80。未处理故障、维保进行中、电池故障、胎压警告或健康分低于 50 的车辆自动下架。
- **维保闭环**：月租用户预约 → 开始维修 → 维修完成 → 余额支付。支付后复位胎压警告、提升电池健康并写入刹车复检。
- 调试入口新增 `CAMPUS_OPEN=swap` / `CAMPUS_OPEN=maintenance`。
