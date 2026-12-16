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

然后启动：

```bash
go run ./cmd/server
```

默认地址为 `http://127.0.0.1:8088`。启动时创建集合、JSON Schema 校验器和索引。`sys_user` 为空时写入种子数据，并把每个业务集合补到至少 20 条。重复启动不会重复插入已有种子。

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

## 数据库

业务集合与原来的 41 张表一一对应，另有 `counters` 和 `ev_schema_flag`。金额、信用分、订单状态等约束写在集合的 JSON Schema 校验器里，例如余额 `>= 0`、信用分 `0～100`、刹车评分 `1～5`。唯一约束和联合索引在启动迁移里创建。

MongoDB 没有 `FOREIGN KEY`。关联编号按逻辑外键维护：写入时检查父记录存在，删除父记录时若仍被子记录引用则拒绝。启动种子结束后会扫描全部逻辑外键，发现连不上的编号就停止启动。`scripts/mongo_tests.sh` 会做孤儿检查、`$lookup` 连接查询，并确认写入路径拒绝不存在的用户。

种子数据包括学校、校区、充电站、60 辆车、换电柜、卡券、信用规则、学习视频和一张演示通行证。演示学校 id 仍是 1，名称仍是 `阳光学院`；校区 id 1、2 保留，其中 id 1 的名称包含 `校本部`。其余课程补数使用“合作院校”“扩展校区”这类名称。

课程脚本：

```bash
bash scripts/mongo_init.sh
bash scripts/mongo_users.sh
bash scripts/mongo_tests.sh
bash scripts/mongo_perm_demo.sh
bash scripts/redis_acl.sh
bash scripts/backup.sh
bash scripts/restore.sh
```

| 脚本 | 作用 |
|---|---|
| `scripts/mongo_users.js` | 创建 `ev_app`（读写）、`ev_migrator`（库管理）、`ev_reader`（只读） |
| `scripts/mongo_tests.sh` | 检查每集合至少 20 条、校验器拒绝、唯一索引、`explain`、逻辑外键和连接查询 |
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
cmd/server/       入口
internal/api/     /dev-api
internal/biz/     钱包、信用、限速、健康、换电、天气
internal/admin/   管理后台
internal/auth/    JWT 与管理员会话
internal/db/      集合、校验器、索引、种子、管理员密码
internal/store/   MongoDB 与 Redis
internal/config/  环境变量
web/templates/    后台页面
web/static/       后台样式
scripts/          冒烟、课程检测、备份恢复
docs/API.md       接口文档
```

## 测试

冒烟脚本会读取本目录 `.env`，删除并重建 `campus_ev`，测试结束后释放 8088 端口。只在本地数据库执行。

```bash
go test ./internal/biz ./internal/db ./internal/api ./internal/admin ./internal/store
chmod +x scripts/*.sh
./scripts/smoke.sh
bash scripts/mongo_tests.sh
```

测试覆盖接口、待支付锁定、注册、自动审核、地图密文、换电、维保，以及管理后台页面和管理端增删改查。

## 客户端地址

仓库内 iOS 客户端默认请求云端接口。联调本后端时，在 Debug 环境变量中设置：

```text
CAMPUS_BASE_URL=http://127.0.0.1:8088/dev-api
```

真机联调时，把 `127.0.0.1` 换成本机局域网地址。
