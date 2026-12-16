# CampusEV 后端

校园共享电动车后端。提供 `/dev-api` 接口和管理后台 `/admin`。接口字段与仓库中的 Swift 客户端一致。

## 环境要求

- Go 1.22 及以上
- MySQL 8 及以上
- 数据库名 `campus_ev`

## 启动

在本目录执行：

```bash
mysql -uroot -p < scripts/db_security.sql
```

该脚本创建 `campus_ev`，以及两个本地账号：

| 账号 | 用途 |
|---|---|
| `ev_app` | 运行时读写，不含建表权限 |
| `ev_migrator` | 启动时执行建表和字段迁移 |

新建 `.env`，不要提交。DSN 含 `&` 时，整行值用单引号包起来，并保留 `multiStatements=true`。

```bash
EV_DSN='ev_app:EvApp@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local&multiStatements=true'
EV_MIGRATE_DSN='ev_migrator:EvMigrate@2026@tcp(127.0.0.1:3306)/campus_ev?parseTime=true&charset=utf8mb4&loc=Local&multiStatements=true'
EV_JWT_SECRET='please-change-to-a-long-random-secret-string'
EV_PAY_LOCK_MINUTES=30
EV_PORT=8088
# 至少 12 位。留空时，首次种子使用本地演示密码。
# EV_ADMIN_PASSWORD=
# AMAP_JS_KEY=
# AMAP_SECURITY_JS_CODE=
```

然后启动：

```bash
go run ./cmd/server
```

默认地址为 `http://127.0.0.1:8088`。启动时先用 `EV_MIGRATE_DSN` 建表，再用 `EV_DSN` 连接。`sys_user` 为空时写入种子数据，重复启动不会重复插入。

健康检查：`GET /healthz`，返回 `code` 为 200、`msg` 为 `ok`、`data` 为 `up`。

## 环境变量

| 变量 | 说明 |
|---|---|
| `EV_DSN` | 必填。运行时 MySQL 连接串 |
| `EV_MIGRATE_DSN` | 建表连接串。未设置时使用 `EV_DSN` |
| `EV_JWT_SECRET` | 必填。用户 JWT 密钥 |
| `EV_ADMIN_PASSWORD` | 可选。至少 12 位。首次写入种子数据时，用它作为管理后台密码 |
| `AMAP_JS_KEY` | 高德 JS API Key，只保存在环境变量 |
| `AMAP_SECURITY_JS_CODE` | 高德 securityJsCode，只保存在环境变量 |
| `EV_PAY_LOCK_MINUTES` | 待支付锁定分钟数，默认 30 |
| `EV_PORT` | 监听端口，默认 8088 |

## 账号

| 用途 | 账号 | 密码 |
|---|---|---|
| App 登录，余额 200 | `13812340721` | `123456` |
| 其他测试用户 | `13800000001` 至 `13800000008` | `123456` |
| 本地管理后台 | `admin` | `password` |

`POST /dev-api/wallet/recharge` 的 `channel` 取 `WECHAT`、`ALIPAY`、`CAMPUS_CARD`。充值直接增加余额并写流水。

实名、驾照和通行证提交后约 10 秒自动通过。

## 接口

全部接口见 [`docs/API.md`](docs/API.md)。

`/dev-api` 覆盖认证、校区、钱包、卡券、月租、信用、实名、驾照、通行证、私人车、车辆、充电、骑行、换电、维保、故障申报、天气和加密地图配置。

车辆记录包含 `longitude`、`latitude`。`currentStationId` 为空表示车辆停在站点外。

`GET /dev-api/map/amap` 需要登录。返回 AES-256-GCM 密文，不返回明文地图 Key。

校园所在城市的当日天气从 Open-Meteo 采集，约 15 分钟刷新一次，并写入当天天气记录。

## 管理后台

登录地址：`http://127.0.0.1:8088/admin/login`。

页面由服务端模板渲染。列表支持查询，操作结果通过 `?msg=` 返回。

| 分组 | 页面 | 主要写操作 |
|---|---|---|
| 概览 | `/admin` | 无 |
| 运营 | `/admin/vehicles`、`/stations`、`/piles`、`/charging-orders`、`/ride-orders`、`/order-locks`、`/fault-reports` | 保存、删除；车辆启停；桩状态；释放订单锁；处理故障 |
| 用户 | `/admin/users`、`/realname`、`/license`、`/wallet`、`/credit`、`/pass-products`、`/rfid`、`/private-vehicles` | 用户保存、删除、重置密码、启停；钱包调账；信用扣分；规则和视频保存；通行证审核 |
| 车辆资产 | `/admin/maintenance`、`/maintenance-stations`、`/maintenance-plans`、`/batteries`、`/battery-swaps`、`/tire-pressure`、`/swap-cabinets`、`/brake-ratings` | 新增、编辑、保存、删除；维保状态更新。刹车评分页只读 |
| 系统 | `/admin/campuses`、`/speed-periods`、`/cities`、`/weather`、`/home-piles` | 校区和时段保存、删除。校区仍有关联数据时不能删除 |

各资源提供 `GET .../new`、`GET .../edit?id=` 和 `POST .../save`。充电订单和骑行订单另有详情页。

车辆编辑页可以填写经度、纬度，站点可以留空。

## 数据库

表结构在 `migrations/schema.sql`，当前 41 张表。金额、信用分、订单状态等字段带 MySQL `CHECK`。

种子数据包括两个校区、充电站、60 辆车、换电柜、卡券、信用规则、学习视频和一张演示通行证。部分空闲车停在站点内，其余停在校区附近的站点外，并写入各自坐标。

需要清空本地库时：

```bash
mysql -uroot -p -e "DROP DATABASE IF EXISTS campus_ev; CREATE DATABASE campus_ev CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql -uroot -p < scripts/db_security.sql
```

`scripts/backup.sh` 会把库导出到 `backups/`。

## 目录

```text
cmd/server/       入口
internal/api/     /dev-api
internal/biz/     钱包、信用、限速、健康、换电、天气
internal/admin/   管理后台
internal/auth/    JWT 与管理员会话
internal/db/      连接、迁移、种子、管理员密码
internal/config/  环境变量
migrations/       schema.sql
web/templates/    后台页面
web/static/       后台样式
scripts/smoke.sh  冒烟测试
docs/API.md       接口文档
```

## 测试

冒烟脚本会读取本目录 `.env`，删除并重建 `campus_ev`，测试结束后释放 8088 端口。只在本地数据库执行。

```bash
go test ./internal/biz ./internal/db
chmod +x scripts/smoke.sh
./scripts/smoke.sh
```

测试覆盖接口、待支付锁定、注册、自动审核、地图密文、换电、维保，以及管理后台页面和管理端增删改查。

## 客户端地址

仓库内 iOS 客户端默认请求云端接口。联调本后端时，在 Debug 环境变量中设置：

```text
CAMPUS_BASE_URL=http://127.0.0.1:8088/dev-api
```

真机联调时，把 `127.0.0.1` 换成本机局域网地址。
