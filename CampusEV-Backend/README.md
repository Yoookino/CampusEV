# CampusEV 后端

阳光学院校园共享电动车 **Go + MySQL** 后端（V2），提供 `/dev-api` REST 接口（与 Swift 客户端 `CampusEV` 字段兼容）与 `/admin` Web 管理后台。V1 能力全部保留，并增加校区、钱包、卡券月租、信用分、实名/驾照、RFID 通行证、时段限速等模块。

## 环境要求

- Go 1.22+（本机 `~/tools/go/bin/go`，1.27.5）
- MySQL 8+，库 `campus_ev`，用户 `ev_app` / `EvApp@2026`

## 快速启动

```bash
export PATH="$HOME/tools/go/bin:$PATH"
export GOPROXY=https://goproxy.cn,direct
cd CampusEV-Backend   # 仓库根目录下
go run ./cmd/server
```

服务默认监听 **http://127.0.0.1:8088**。
首次启动会自动执行 `migrations/schema.sql` 建表，并在用户表为空时写入种子数据（幂等）。

### 环境变量

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `EV_PORT` | 端口 | `8088` |
| `EV_DSN` | MySQL DSN | `ev_app:EvApp@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local` |
| `EV_JWT_SECRET` | JWT 密钥 | 开发用内置字符串 |

> 自定义 `EV_DSN` 时请带上 `multiStatements=true`。

## 账号

| 用途 | 账号 | 密码 |
|------|------|------|
| App 短信/密码登录（校本部，余额 200） | `13812340721` | `123456` |
| 测试用户（信用 55 / 35 分等） | `13800000001` ~ `08` | `123456` |
| 管理后台 | `admin` | `admin123` |

**模拟支付**：`POST /dev-api/wallet/recharge` 的 `channel` 取 `WECHAT` / `ALIPAY` / `CAMPUS_CARD`，直接加余额并写流水，无真实第三方支付。

**自动审核（测试）**：实名、驾照、RFID 通行证提交后约 **10 秒**自动通过（`getInfo`、`realname/me` 等入口触发）。

## 功能

### `/dev-api`（Swift 客户端接口）

- 认证：短信验证码 / 短信登录 / 注册 / 密码登录 / getInfo（含校区、信用、余额）/ logout
- 校区：学校/校区列表、切换校区
- 钱包：余额、流水、充值（模拟支付）
- 卡券与月租：产品、购买次卡、我的卡券、车辆月租
- 信用分：查询、流水、规则、学习视频与加分
- 实名 / 驾照：提交与查询、文件上传 `/uploads`
- RFID 通行证与私人车
- 车辆：分页列表（福州号牌、营运/私人、月租价）、胎压
- 充电站与充电桩：站点（内嵌桩）、桩列表
- 充电订单：开始（需余额>0）、结束、列表、**钱包支付**、实时数据（含 `powerCut`/`balance`）
- 里程：车辆月度里程
- 维保：服务站、维保预约
- 骑行：限速查询、附近车（校区/月租过滤）、开锁（实名+信用+余额/次卡/月租）、进行中（按次计费与断电）、还车、余额支付、订单列表
- 其他：天气、城市、省份

完整接口见 `docs/API.md`；规格见 `SPEC.md`（V1）与 `SPEC-V2.md`（V2）。

### `/admin`（Web 管理后台）

登录后可见（服务端模板渲染，CSS 内嵌，无外网 CDN 依赖）：

| 路径 | 页面 |
|------|------|
| `/admin` | 数据看板（统计卡片、最近订单、站点桩位分布） |
| `/admin/vehicles` | 车辆管理（增删改查） |
| `/admin/stations` | 充电站管理 |
| `/admin/piles` | 充电桩管理（状态筛选） |
| `/admin/charging-orders` | 充电订单 |
| `/admin/ride-orders` | 骑行订单 |
| `/admin/users` | 用户管理 |
| `/admin/maintenance` | 维保管理与预约 |
| `/admin/batteries` | 电池与换电记录 |
| `/admin/tire-pressure` | 胎压检测 |
| `/admin/campuses` | 校区管理 |
| `/admin/realname` | 实名审核 |
| `/admin/license` | 驾照审核 |
| `/admin/wallet` | 钱包（只读） |
| `/admin/pass-products` | 卡券产品 |
| `/admin/credit` | 信用分 / 扣分 / 学习视频 |
| `/admin/rfid` | 通行证与私人车 |
| `/admin/speed-periods` | 下课时段限速 |

## 数据库

V2 在 V1 表上扩展字段并新增学校/校区、钱包、卡券、信用、实名驾照、RFID、时段限速等表，定义见 `migrations/schema.sql`。

种子场景：**阳光学院**校本部/滨海校区、福州坐标充电站、60 辆共享车（7:3 营运/私人）、卡券产品、信用规则与学习视频、通行证 `E2A1B3C4D5` 等。首次启动（`sys_user` 为空）自动写入。

**重建库**（本地全量测试）：

```bash
mysql -uev_app -pEvApp@2026 -e "DROP DATABASE IF EXISTS campus_ev; CREATE DATABASE campus_ev CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
```

## 目录结构

```
cmd/server/          # 入口
internal/api/        # /dev-api 处理器
internal/biz/        # 钱包、信用、限速、审核等领域逻辑
internal/admin/      # /admin 后台
internal/auth/       # JWT 与管理员会话
internal/db/         # 连接、迁移、种子
internal/config/     # 配置
internal/labels/     # 状态中文映射
internal/timefmt/    # 时间格式
migrations/          # schema.sql（embed）
web/templates/       # 后台 HTML 模板（embed）
web/static/          # 内嵌 CSS
scripts/smoke.sh     # 接口冒烟测试
docs/API.md          # 接口文档
SPEC.md              # 需求规格书
```

## 测试

```bash
chmod +x scripts/smoke.sh
./scripts/smoke.sh
```

`scripts/smoke.sh` 会先 **DROP/CREATE `campus_ev`**，再启动服务并覆盖 V1+V2 全部接口（含 11 秒自动审核等待、信用拦截、RFID/私人车、钱包充电支付等）及全部管理后台页面，结束后释放 8088 端口。

## iOS 客户端对接

`CampusEV` 工程 `CampusEV/Core/Theme.swift` 中：

```swift
static let baseURL = "http://127.0.0.1:8088/dev-api"
static let assetHost = "http://127.0.0.1:8088/dev-api"
```

真机调试时把 `127.0.0.1` 换成本机局域网 IP。

## 健康检查

`GET /healthz` → `{ "code": 200, "data": "up" }`
