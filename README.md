# 校园电驴 CampusEV

校园共享电动车系统。本仓库同时包含 iOS 客户端、Go 后端和 Web 管理后台。业务数据在 MongoDB，付款锁和短时状态在 Redis。

客户端默认访问已部署的 HTTPS 接口。本地开发可以把地址改回 `http://127.0.0.1:8088/dev-api`。

| 目录 | 内容 |
|---|---|
| `CampusEV/`、`CampusEV.xcodeproj` | SwiftUI iOS 客户端 |
| `CampusEV-Backend/` | Go 后端：`/dev-api` 接口与 `/admin` 管理后台 |
| `CampusEV-Backend/docs/API.md` | 接口说明 |
| `Docs/` | 系统设计说明与截图 |

## 1. 运行环境

- macOS、Xcode，iOS 17 及以上
- 模拟器：iPhone 17
- Go 1.22 及以上
- MongoDB 6 及以上，单节点副本集 `rs0`
- Redis 6 及以上

后端启动只检查连接和模式版本。空库需要先运行迁移命令和种子命令。每个业务集合至少 20 条。

## 2. 启动后端

在仓库根目录执行：

```bash
cd CampusEV-Backend
```

先确认 MongoDB 副本集和 Redis 已启动，再创建课程账号、迁移并写入种子：

```bash
bash database/testdata/start-local.sh
bash scripts/mongo_init.sh
bash scripts/mongo_users.sh
go run ./cmd/migrate up
go run ./cmd/seed
```

新建本机 `.env`，不要提交这个文件。

```bash
EV_MONGO_URI='mongodb://127.0.0.1:27017/?replicaSet=rs0'
EV_MONGO_DB=campus_ev
EV_REDIS_ADDR=127.0.0.1:6379
EV_REDIS_DB=0
EV_JWT_SECRET='please-change-to-a-long-random-secret-string'
EV_PAY_LOCK_MINUTES=30
EV_PORT=8088
# 地图 Key 只放在环境变量里。未配置时充电页地图不可用，其余功能仍可运行。
# AMAP_JS_KEY=
# AMAP_SECURITY_JS_CODE=
```

启动：

```bash
go run ./cmd/server
```

服务监听 `http://127.0.0.1:8088`。健康检查：`GET /healthz`，返回 `code` 为 200、`data` 为 `up`。

管理后台：`http://127.0.0.1:8088/admin`。

更完整的环境变量、表结构和后台路由见 [`CampusEV-Backend/README.md`](CampusEV-Backend/README.md)。

## 3. 运行 iOS 客户端

1. 用 Xcode 打开仓库根目录的 `CampusEV.xcodeproj`
2. Scheme 选择 `CampusEV`
3. 目标选择 iPhone 17 模拟器
4. 运行

客户端默认访问云端接口。联调本机后端时，在 Scheme 的环境变量中加入：

```text
CAMPUS_BASE_URL=http://127.0.0.1:8088/dev-api
```

命令行编译：

```bash
xcodebuild -project CampusEV.xcodeproj -scheme CampusEV \
  -sdk iphonesimulator -destination 'platform=iOS Simulator,name=iPhone 17' \
  -configuration Debug build CODE_SIGNING_ALLOWED=NO
```

## 4. 账号

| 用途 | 账号 | 密码 |
|---|---|---|
| App 登录，余额 200，信用 100 | `13812340721` | `123456` |
| 其他测试用户 | `13800000001` 至 `13800000008` | `123456` |
| 本地管理后台 | `admin` | `password` |

登录页先获取验证码。演示环境会把验证码直接返回并自动填入，再登录即可。

种子用户已有一张生效通行证，默认未完成实名和驾照。

充值使用模拟收银台，渠道为微信、支付宝、校园卡，不会发起真实支付。

## 5. 功能

| 模块 | 说明 |
|---|---|
| 登录与注册 | 手机号、验证码、密码登录；注册时选择校区 |
| 首页 | 校区切换、余额、信用分、天气调度、换电入口、附近站点、推荐车辆 |
| 扫码用车 | 限速、附近车辆、开锁、骑行计费、还车、刹车评分、支付 |
| 充电 | 高德地图显示充电站，选桩选车，开始充电，查看实时数据，结束并支付 |
| 换电 | 选择可换车辆和换电柜，即时换电，查看记录 |
| 车辆 | 当前校区车队、健康分、下架原因、车牌、参数、月租、里程 |
| 钱包与卡包 | 余额、流水、模拟充值、次卡、指定车辆月租 |
| 信用分 | 分数、规则、学习加分、信用记录 |
| 实名、驾照、通行证 | 提交资料，约 10 秒自动审核，后台仍可人工处理 |
| 私人车 | 通行证生效后添加或删除本人私人车 |
| 故障申报 | 非月租用户提交故障并查看处理结果 |
| 维保 | 月租用户预约、开始维修、完成维修、余额支付 |
| 订单 | 充电订单和骑行订单的查询、结束、支付、取消 |
| 管理后台 | 车辆、站点、订单、用户、审核、信用、换电、健康、天气等数据维护 |

## 6. 业务规则

- 系统包含两个校区。车辆、站点、骑行按当前校区过滤。可以骑出校园，还车站点必须与订单校区一致。
- 空闲车辆有自己的经度和纬度。车可以停在站点内，也可以停在站点外。查询某站点附近车辆时，同时返回该站点车辆和站点外空闲车。还车后车辆坐标更新为还车站点坐标。
- 扫码骑行按余额扣款：3 元含 20 分钟，超出后每 10 分钟 1 元，不足 10 分钟按 10 分钟计。骑行中应付金额超过余额时断电。余额不足不能新开锁。
- 次卡不绑定车辆。月租绑定指定车辆，租期内不限时长。计费优先顺序为该车月租、次卡、余额。
- 信用分满分 100。学习视频每日最多加 5 分、每月最多加 20 分。低于 60 分限速 15 km/h，低于 40 分不能骑行。每个学年 9 月 1 日重置为 100。
- 当前限速取驾照、信用、下课时段和天气中的最小值。无有效驾照 25 km/h，有效 D/E/F 驾照 40 km/h。下课时段默认工作日 11:40–12:10、17:20–17:50，全员不超过 20 km/h。
- 校园所在城市的天气由后端定时采集。小雨、雨、雪限速 15 km/h，暴雨、大雨限速 12 km/h。雨天优先推荐有雨棚的站点。
- 车辆健康分 = 胎压 35% + 电池健康 35% + 刹车 30%。刹车由还车后的 1 至 5 星评分折算，没有评分时按 80 分。存在未处理故障、维保进行中、电池故障、胎压警告，或健康分低于 50 时，车辆下架。
- 换电对象为本人私人车、月租车或当前骑行车辆。月租该车换电免费，其余从余额扣 2 元。
- 维保仅对有效月租用户开放。状态依次为已预约、维修中、待支付、已完成，也可以取消。支付后复位胎压警告并提升电池健康。
- 骑行或充电产生待支付订单后，车辆和该用户的新开单会被锁定。支付、手动取消或 30 分钟超时后释放。
- 未登录和其他用户只能看到营运车。车主可以看到自己的私人车。
- 实名、驾照和通行证在演示环境中提交约 10 秒后自动通过。
- 车牌格式为城市加号码。营运车使用黄白渐变，私人车使用蓝白渐变。

## 7. 地图

充电页使用高德 JS API 显示站点。地图 Key 保存在后端环境变量中，登录后通过 `GET /dev-api/map/amap` 以 AES-256-GCM 密文返回，客户端用当前 Token 解密后再加载地图。接口响应中不包含明文 Key。

## 8. 目录结构

```text
CampusEV/
├── CampusEV.xcodeproj
├── Info.plist
├── README.md
├── Docs/
│   ├── 系统设计说明.md
│   └── Screenshots/
├── CampusEV/
│   ├── CampusEVApp.swift
│   ├── RootView.swift
│   ├── Core/            API 请求、登录态、Token、地图解密
│   ├── Models/
│   ├── Components/
│   └── Features/        登录、首页、骑行、充电、换电、车辆、订单、维保、我的
└── CampusEV-Backend/
    ├── cmd/server/      服务入口
    ├── internal/api/    /dev-api
    ├── internal/biz/    计费、限速、健康、换电、天气
    ├── internal/admin/  /admin
    ├── internal/db/     集合、校验器、索引与种子数据
    ├── internal/store/  MongoDB 与 Redis
    ├── web/             后台模板与样式
    ├── scripts/         冒烟、课程检测、备份恢复
    ├── docs/API.md
    └── README.md
```

## 9. 测试

后端冒烟测试会读取 `CampusEV-Backend/.env`，并删除后重建本地 `campus_ev` 库。请只在本地库执行。

```bash
cd CampusEV-Backend
go test ./internal/biz ./internal/db
chmod +x scripts/smoke.sh
./scripts/smoke.sh
```

脚本覆盖登录、注册、校区、钱包、卡券、信用、实名、驾照、通行证、充电、骑行、换电、维保、地图密文和管理后台页面。通过时最后一行是 `全部冒烟测试通过 ✓`。

## 10. 调试参数

以下环境变量只在 Debug 构建中生效。

| 环境变量 | 作用 |
|---|---|
| `CAMPUS_TOKEN` | 启动时写入 Bearer Token，跳过登录页 |
| `CAMPUS_BASE_URL` | 覆盖接口地址 |
| `CAMPUS_TAB` | 初始 Tab：0 首页，1 充电，2 车辆，3 订单，4 我的 |
| `CAMPUS_OPEN` | 启动后打开指定页面：`wallet`、`pass`、`credit`、`realname`、`license`、`rfid`、`ride`、`swap`、`maintenance`、`fault`、`register`、`mine` |
| `CAMPUS_SHOW_RIDE` | 设为 `1` 时打开扫码用车 |
| `CAMPUS_DEMO` | 设为 `1` 时预置一个本地演示充电会话 |

## 11. 截图

截图位于 `Docs/Screenshots/`。

| 文件 | 页面 |
|---|---|
| `01-登录页.png` | 登录 |
| `02-首页.png` | 首页 |
| `03-充电服务.png` | 充电 |
| `04-校园车辆.png` | 车辆 |
| `05-我的订单.png` | 订单 |
| `06-我的.png` | 我的 |
| `07-扫码用车.png` | 扫码用车 |
| `08-管理后台.png` | 管理后台 |
| `09-我的钱包.png` | 钱包 |
| `10-我的卡包.png` | 卡包 |
| `11-信用分.png` | 信用分 |
| `12-实名认证.png` | 实名 |
| `13-驾驶证.png` | 驾照 |
| `14-校园通行证.png` | 通行证 |
| `15-故障申报.png` | 故障申报 |
| `16-注册账号.png` | 注册 |
| `17-待支付锁定.png` | 待支付锁定 |
| `18-后台车辆管理.png` | 后台车辆列表 |
| `19-后台车辆编辑.png` | 后台车辆编辑 |
| `20-后台订单管理.png` | 后台订单 |

## 12. 说明

- 云端接口使用 HTTPS。本机联调使用 HTTP，工程里保留了 ATS 例外，便于模拟器访问本地后端。
- 验证码直接返回、审核自动通过、模拟支付，都是课程演示用的设计。
- 高德地图需要联网。地图 Key 未配置或解密失败时，充电页显示地图暂不可用。
- 开始充电、结束充电、支付、开锁、还车、购卡和月租都会写入真实数据。
- 本地管理后台账号写在文档中的是演示占位。部署环境的后台密码由服务器环境变量单独配置。
