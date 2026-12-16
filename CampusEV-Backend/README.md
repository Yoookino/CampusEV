# CampusEV 后端

阳光学院校园共享电动车 **Go + MySQL** 后端（V3，兼容 V1/V2），提供 `/dev-api` REST 接口（与 Swift 客户端 `CampusEV` 字段兼容）与 `/admin` Web 管理后台。V3 在 V2 基础上增加待支付订单锁、维保月租限制、故障申报、私人车可见性、注册增强与数据库安全加固。

## 环境要求

- Go 1.22+（本机 `~/tools/go/bin/go`，1.27.5）
- MySQL 8+，库 `campus_ev`，用户 `ev_app` / `EvApp@2026`

## 快速启动

```bash
export PATH="$HOME/tools/go/bin:$PATH"
export GOPROXY=https://goproxy.cn,direct
cd /Users/yoookino/Documents/期末作业/CampusEV-Backend
cp .env.example .env   # 首次：填写/确认 DSN 与 JWT（DSN 建议单引号包裹）
chmod 600 .env
# 可选：mysql -uroot -p < scripts/db_security.sql
go run ./cmd/server
```

服务默认监听 **http://127.0.0.1:8088**。启动时先用 **`EV_MIGRATE_DSN`**（`ev_migrator`）执行建表，再用 **`EV_DSN`**（`ev_app`）连接做种子与服务。
首次启动会在 `sys_user` 为空时写入种子数据（幂等）。

### 环境变量（`.env`）

| 变量 | 说明 |
|------|------|
| `EV_DSN` | **必填**，运行时 MySQL DSN（`ev_app`，仅 DML） |
| `EV_MIGRATE_DSN` | 迁移 DSN（`ev_migrator`，含 DDL）；未设则回退 `EV_DSN` |
| `EV_JWT_SECRET` | **必填**，JWT HS256 密钥 |
| `AMAP_JS_KEY` | 高德 JS API Key，仅保存在环境变量 |
| `AMAP_SECURITY_JS_CODE` | 高德 securityJsCode，仅保存在环境变量 |
| `EV_PAY_LOCK_MINUTES` | 待支付锁定时长（分钟），默认 `30` |
| `EV_PORT` | 监听端口，默认 `8088` |

> DSN 中含 `&` 时请用单引号包裹整行值，避免 shell `source` 解析错误。DSN 建议带 `multiStatements=true`。

## 账号

| 用途 | 账号 | 密码 |
|------|------|------|
| App 短信/密码登录（校本部，余额 200） | `13812340721` | `123456` |
| 测试用户（信用 55 / 35 分等） | `13800000001` ~ `08` | `123456` |
| 管理后台 | `admin` | `password` |

**模拟支付**：`POST /dev-api/wallet/recharge` 的 `channel` 取 `WECHAT` / `ALIPAY` / `CAMPUS_CARD`，直接加余额并写流水，无真实第三方支付。

**自动审核（测试）**：实名、驾照、RFID 通行证提交后约 **10 秒**自动通过（`getInfo`、`realname/me` 等入口触发）。

## 功能

### `/dev-api`（Swift 客户端接口）

- 认证：短信验证码 / 短信登录 / **注册（验证码必填、选校区、初始化钱包信用、返回 token）** / 密码登录 / getInfo（含 `hasMonthlyRent`、校区、信用、余额）/ logout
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
- 维保：服务站、**预约（仅有效月租用户）**
- **故障申报**：非月租用户扫码/次卡报障、我的列表、后台处理
- 骑行：**待支付锁**（还车/充电待支付锁车、支付/取消/超时释放）、限速、附近车（排除锁定车）、开锁（待支付拦截）、还车、支付、取消、订单列表（`locked`/`lockExpireTime`）
- 车辆列表：**匿名/他人仅营运车，车主可见自己的私人车**
- 其他：天气、城市、省份
- **V5 换电 / 雨天调度 / 健康维保**：换电柜列表与即时换电；雨天限速与雨棚站点调度；车辆健康分（胎压、电池健康、用户刹车评分）；故障/维保下架；维保预约-维修-支付。福州天气由 Open-Meteo 实时采集，约 15 分钟刷新一次并写入当日记录。

完整接口见 `docs/API.md`；规格见 `SPEC.md` / `SPEC-V2.md` / **`SPEC-V3.md`**。

### `/admin`（Web 管理后台，V4 全模块 CRUD）

登录后可见（服务端模板渲染，内嵌 `admin.css`，侧边栏分组；列表支持搜索/筛选，`?msg=` 操作反馈）。规格见 **`SPEC-V4-ADMIN.md`**。

| 分组 | 列表路径 | 典型写操作 |
|------|----------|------------|
| 概览 | `/admin` | — |
| 运营 | `/admin/vehicles`、`/stations`、`/piles`、`/charging-orders`、`/ride-orders`、`/order-locks`、`/fault-reports` | `POST .../save`、`.../delete`；车辆 `toggle`；桩 `state`；订单锁 `POST .../{id}/release`；故障 `POST .../{id}/handle` |
| 用户 | `/admin/users`、`/realname`、`/license`、`/wallet`、`/credit`、`/pass-products`、`/rfid`、`/private-vehicles` | 用户 `save`/`delete`/`reset-pwd`/`toggle`；钱包 `POST /wallet/adjust`、流水 `GET /wallet/transactions`；信用 `POST /credit/deduct`；规则/视频 `GET /credit/rules`、`/credit/videos` 及 `rules/save`、`videos/save`；通行证 `rfid/save`/`review` |
| 车辆资产 | `/admin/maintenance`、`/maintenance-stations`、`/maintenance-plans`、`/batteries`、`/battery-swaps`、`/tire-pressure`、`/swap-cabinets`、`/brake-ratings` | 各模块 `new`/`edit`/`save`/`delete`；预约 `POST /maintenance/status`；刹车评分为只读列表 |
| 系统 | `/admin/campuses`、`/speed-periods`、`/cities`、`/weather`、`/home-piles` | `campuses/save`/`delete`（有关联数据时拒绝删除）；`speed-periods/save`/`delete` |

各资源均提供 `GET .../new`、`GET .../edit?id=` 与 `POST .../save`（充电/骑行订单另有 `GET .../detail?id=`）。保留 V1–V3 兼容路由（如 `stations/save`、`pass-products/save`、`credit/video` 等）。

## 数据库与安全

- **账号拆分**（`scripts/db_security.sql`）：`ev_app` 仅 `SELECT/INSERT/UPDATE/DELETE`；`ev_migrator` 含 DDL 用于迁移。
- **约束**：`schema.sql` 对钱包余额、信用分、订单状态等添加 MySQL `CHECK`（需 MySQL 8+）。
- **备份**：`scripts/backup.sh`（`mysqldump` + gzip 到 `backups/`，目录已 gitignore）。

## 数据库

V2 在 V1 表上扩展字段并新增学校/校区、钱包、卡券、信用、实名驾照、RFID、时段限速等表，定义见 `migrations/schema.sql`。

种子场景：**阳光学院**校本部/滨海校区、福州坐标充电站、60 辆共享车（7:3 营运/私人）、卡券产品、信用规则与学习视频、通行证 `E2A1B3C4D5` 等。首次启动（`sys_user` 为空）自动写入。

**重建库**（本地全量测试，推荐用 root 后重跑 `scripts/db_security.sql`）：

```bash
mysql -uroot -e "DROP DATABASE IF EXISTS campus_ev; CREATE DATABASE campus_ev CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql -uroot < scripts/db_security.sql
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

`scripts/smoke.sh` 会 `source .env`、执行 `db_security.sql`、**DROP/CREATE `campus_ev`**，覆盖 V1/V2/V3（注册、F1 待支付锁、F2/F3/F4/F5、自动审核等）、**全部管理后台页面 GET**，以及 **V4 各模块增删改查冒烟**，结束后释放 8088 端口。

## iOS 客户端对接

`CampusEV` 工程 `CampusEV/Core/Theme.swift` 中：

```swift
static let baseURL = "http://127.0.0.1:8088/dev-api"
static let assetHost = "http://127.0.0.1:8088/dev-api"
```

真机调试时把 `127.0.0.1` 换成本机局域网 IP。

## 健康检查

`GET /healthz` → `{ "code": 200, "data": "up" }`
