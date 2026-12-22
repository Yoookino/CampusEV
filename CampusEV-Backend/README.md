# CampusEV 后端

校园共享电动车后端。提供 `/dev-api` 接口和管理后台 `/admin`。接口字段与仓库中的 Swift 客户端一致。业务数据在 MongoDB，付款锁、车辆锁和短信短时状态在 Redis。`/dev-api` 仍由 Go 输出原有 JSON。

## 环境要求

- Go 1.22 及以上
- MongoDB 6 及以上，单节点副本集 `rs0`，地址 `127.0.0.1:27017`
- Redis 6 及以上，地址 `127.0.0.1:6379`
- 数据库名 `campus_ev`

多文档事务需要副本集。本机可以只起一个 `mongod`：

```bash
mkdir -p /tmp/mongo-data /tmp/mongo-log
mongod --replSet rs0 --bind_ip 127.0.0.1 --port 27017 --dbpath /tmp/mongo-data --logpath /tmp/mongo-log/mongod.log --fork
mongosh --eval 'rs.initiate({_id:"rs0", members:[{_id:0, host:"127.0.0.1:27017"}]})'
redis-server --daemonize yes
```

## 启动

在本目录新建 `.env`，不要提交。

```bash
EV_MONGO_URI='mongodb://127.0.0.1:27017/?replicaSet=rs0'
EV_MONGO_DB=campus_ev
EV_REDIS_ADDR=127.0.0.1:6379
EV_REDIS_DB=0
EV_JWT_SECRET='please-change-to-a-long-random-secret-string'
EV_PAY_LOCK_MINUTES=30
EV_PORT=8088
# 至少 12 位。留空时，首次种子使用本地演示密码。
# EV_ADMIN_PASSWORD=
# AMAP_JS_KEY=
# AMAP_SECURITY_JS_CODE=
```

空库先迁移、再播种，然后启动。服务启动只检查连接和模式版本，不会自动迁移、播种、回填或改管理员密码。

```bash
go run ./cmd/migrate up
go run ./cmd/seed
go run ./cmd/server
```

已完成文档模型 V6、但还没有登记 `schema_version` 的现有库，只登记版本、不改业务数据：

```bash
go run ./cmd/migrate stamp
go run ./cmd/migrate up
```

默认地址为 `http://127.0.0.1:8088`。版本不足时进程会退出，并提示先运行迁移命令。启动后仍会异步同步当天天气，这是正常业务写入，只更新天气记录。

健康检查：`GET /healthz`，返回 `code` 为 200、`msg` 为 `ok`、`data` 为 `up`。

## 环境变量

| 变量 | 说明 |
|---|---|
| `EV_MONGO_URI` | MongoDB 连接串，默认带 `replicaSet=rs0` |
| `EV_MONGO_DB` | 库名，默认 `campus_ev` |
| `EV_REDIS_ADDR` | Redis 地址，默认 `127.0.0.1:6379` |
| `EV_REDIS_PASSWORD` | Redis 密码，可空 |
| `EV_REDIS_DB` | Redis 库号，默认 0 |
| `EV_JWT_SECRET` | 必填。用户 JWT 密钥 |
| `EV_ADMIN_PASSWORD` | 可选。至少 12 位。首次写入种子数据时，用它作为管理后台密码 |
| `AMAP_JS_KEY` | 高德 JS API Key，只保存在环境变量 |
| `AMAP_SECURITY_JS_CODE` | 高德 securityJsCode，只保存在环境变量 |
| `EV_PAY_LOCK_MINUTES` | 待支付锁定分钟数，默认 30 |
| `EV_PORT` | 监听端口，默认 8088 |
| `EV_MIGRATE_AUTHORIZE` | 写入 `campus_ev` 或其他非 `campus_ev_it_*` 库时，必须在进程环境中显式设为 `1`。不能从 `.env` 继承，也不接受 `true`/`yes` |

## 账号

| 用途 | 账号 | 密码 |
|---|---|---|
| App 登录，余额 200 | `13812340721` | `123456` |
| 其他测试用户 | `13800000001` 至 `13800000008` | `123456` |
| 本地管理后台 | `admin` | `password` |

`POST /dev-api/wallet/recharge` 的 `channel` 取 `WECHAT`、`ALIPAY`、`CAMPUS_CARD`。同一用户的钱包操作先拿 Redis 键 `pay:wallet:{uid}`，拿不到就返回“支付处理中，请勿重复提交”。最终余额和流水写在 MongoDB 事务里。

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

## 数据库（文档模型 v6）

业务存储采用 MongoDB 文档模型，详见 [`docs/MODEL-V6.md`](docs/MODEL-V6.md)。与最初的表映射版本相比：

- **嵌入子文档**：钱包、信用分、实名、驾照嵌入 `sys_user`；私人车嵌入 `ev_rfid_pass`；充电桩嵌入 `ev_station.piles[]`；维保方案嵌入 `ev_maintenance_station.plans[]`；限速时段集中在 `ev_config` 单文档；次卡使用记录嵌入 `ev_user_pass.usages[]`；家庭桩分享嵌入 `ev_home_pile.shares[]`；刹车评分嵌入骑行订单/维保预约。顶层业务集合从 41 个减少到 30 个。
- **读路径去 join**：骑行/充电订单、故障申报、换电记录、维保预约保存车辆、用户、站点、桩的快照子文档；车辆保存校区/站点快照与 `health` 子文档；列表接口一次查询即可展示。
- **MongoDB 原生特性**：
  - TTL 索引：`ev_sms_code.expire_time`、`ev_weather.expire_at`、`ev_rfid_access_log.access_time` 自动过期；
  - 多键索引：`ev_vehicle.search_terms`（2-gram 数组替换正则全表扫描）、`ev_station.piles.pile_id`（唯一）、`ev_station.piles.pile_state`、`ev_user_pass.usages.ride_id`；
  - 复合索引：按用户+状态、用户+订单号、校区+状态等真实查询建立；
  - 聚合管道：后台看板用 `$facet`/`$group`/`$size`/`$filter`，车辆健康分从两份嵌入评分聚合；
  - 原子更新：钱包余额 `$inc` 条件扣减、次卡核销 pipeline 更新（扣次数+置状态+写 usage）、桩状态 `$elemMatch` + `arrayFilters` 抢占、刹车评分 `findOneAndUpdate` 仅写一次。
- **校验与引用**：JSON Schema 校验器覆盖嵌套字段（`sys_user.wallet.balance >= 0`、`sys_user.credit.score 0..100`、`brake_rating.score 1..5`、`piles[].pile_state` 等）。嵌入关系天然一致，不再需要逻辑外键；`store.RefRules` 只保留独立聚合之间的引用校验（含充电桩必须位于站点 `piles` 中、维保方案必须位于服务站 `plans` 中）。
- **旧数据迁移**：集合、校验器、索引和 V6 文档整理改由 `go run ./cmd/migrate up` 执行。服务启动不再调用这些步骤。未去掉 `dropTarget` 之前，新命令会拒绝改名仍叫旧名的集合，避免覆盖 `legacy_ev_*`。

种子数据包括学校、校区、充电站（含 42 个嵌入桩）、60 辆车、换电柜、卡券、信用规则、学习视频和演示通行证。演示学校 id 仍是 1，名称仍是 `阳光学院`；校区 id 1、2 保留，其中 id 1 的名称包含 `校本部`。其余课程补数使用“合作院校”“扩展校区”这类名称。

课程脚本：

```bash
bash database/testdata/start-local.sh
bash scripts/mongo_init.sh
bash scripts/mongo_users.sh
go run ./cmd/migrate up
go run ./cmd/seed
bash scripts/mongo_tests.sh
bash scripts/mongo_perm_demo.sh
bash scripts/redis_acl.sh
bash scripts/backup.sh
bash scripts/restore.sh
```

| 脚本 | 作用 |
|---|---|
| `scripts/mongo_users.js` | 创建 `ev_app`（读写）、`ev_migrator`（库管理）、`ev_reader`（只读） |
| `scripts/mongo_tests.sh` | 检查集合与嵌入子文档数量、嵌套校验器、唯一/多键/TTL 索引、`explain`、聚合管道和跨文档引用 |
| `scripts/mongo_perm_demo.sh` | 在临时 `--auth` 实例上演示只读账号写入被拒绝 |
| `scripts/redis_acl.sh` | 创建 Redis 只读用户，并确认 `SET` 被拒绝 |
| `scripts/backup.sh` | `mongodump` 后打包到 `backups/` |
| `scripts/restore.sh` | 用最近一次备份 `mongorestore --drop` |

需要清空本地库时：

```bash
mongosh --eval 'db.getSiblingDB("campus_ev").dropDatabase()'
redis-cli FLUSHDB
```

本机默认 `mongod` 可以不开启 `--auth`，应用直接连接。要让 MongoDB 真正执行账号权限，需要用 `--auth` 启动，并在连接串里带上用户名和密码。

## 目录

```text
cmd/server/       入口。只检查连接和模式版本
cmd/migrate/      迁移、预检、登记版本、备份、恢复
cmd/seed/         本地种子
cmd/adminpw/      按环境变量更新管理员密码
internal/api/     /dev-api
internal/biz/     钱包、信用、限速、健康、换电、天气
internal/admin/   管理后台
internal/auth/    JWT 与管理员会话
internal/db/      集合、校验器、索引、种子、迁移框架
internal/store/   MongoDB 与 Redis
internal/config/  环境变量
internal/testdb/  本地集成测试基座
database/         迁移说明、检查、备份目录和本地启动脚本
web/templates/    后台页面
web/static/       后台样式
scripts/          冒烟、课程检测、备份恢复
docs/API.md       接口文档
```

## 测试

集成测试只连本机副本集和 Redis。先运行 `bash database/testdata/start-local.sh`。每个测试使用独立的 `campus_ev_it_*` 库，结束后丢弃。本地服务不可用时测试失败，不会跳过。

冒烟脚本会读取本目录 `.env` 中的连接和密钥，但改用本次新建的 `campus_ev_it_smoke_*` 库和本次随机前缀的 Redis 键，不删除 `campus_ev`，也不清空共享 Redis。脚本会先核对本机地址，不改共享账号。测试结束后释放 8088 端口，并只丢弃本次冒烟库和本次前缀下的键。只在本地数据库执行。

```bash
bash database/testdata/start-local.sh
go test -count=1 ./...
chmod +x scripts/*.sh
./scripts/smoke.sh
bash scripts/mongo_tests.sh
```

如何新增迁移版本和集成测试，见 [`database/README.md`](database/README.md)。

测试覆盖接口、待支付锁定、注册、自动审核、地图密文、换电、维保，以及管理后台页面和管理端增删改查。

## 客户端地址

仓库内 iOS 客户端默认请求云端接口。联调本后端时，在 Debug 环境变量中设置：

```text
CAMPUS_BASE_URL=http://127.0.0.1:8088/dev-api
```

真机联调时，把 `127.0.0.1` 换成本机局域网地址。
