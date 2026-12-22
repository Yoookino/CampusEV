# 数据库命令与测试基座

本目录配合迁移命令使用。服务启动只检查模式版本，不会在这里自动执行迁移或播种。

## 本地启动

```bash
bash database/testdata/start-local.sh
go run ./cmd/migrate precheck
go run ./cmd/migrate up
go run ./cmd/seed
go run ./cmd/server
```

- `precheck` 只读，不写进度集合。
- `up` 按登记顺序执行尚未完成的版本。写入前备份将改动的非 legacy 集合。
- `stamp` 只给已经完成 V6 的库登记版本，不改业务数据。
- `backup` / `restore <backup-id>` 备份或恢复非 legacy 集合。
- `down` 用最近一次 `up` 的备份做恢复。升级后的新写入会丢失，只能在停写期间使用。先运行 `go run ./cmd/migrate down` 查看将丢失的内容，确认后运行 `go run ./cmd/migrate down --confirm`。
- 目标不是本机，或库名不是 `campus_ev_it_*` 且进程环境没有 `EV_MIGRATE_AUTHORIZE=1` 时，写入命令会拒绝执行。`campus_ev` 需要当次明确授权。授权不能从 `.env` 继承。
- 已完成 V6 的库不能用 `up` 重跑初始化。`seed` 只初始化空业务库。
- 恢复会先校验备份清单、文件和计数，再把控制状态改成 `restoring`。中途失败时库保持不可启动，只能用同一备份编号重试 `restore`。
- 版本异常落库后，需处理并删除对应异常记录，再重新执行 `up` 验收。`stamp` 不能把 `running`/`blocked` 改成完成。

已完成 V6 的现有库：

```bash
go run ./cmd/migrate stamp
go run ./cmd/migrate up
go run ./cmd/server
```

## 新增一个迁移版本

1. 在 `internal/db/` 增加版本实现。按下面顺序写 `Apply`：
   - `docs, err := run.NextBatch(ctx, coll, pendingFilter)` 读取下一批仍符合迁移前条件的文档。`_id` 可以是混合类型。
   - 对每条文档按原状态、原类型做条件更新，并核对匹配数；零匹配视为本条已被处理或已被别人改过，不要用旧文档整份覆盖。
   - 整批成功后调用 `run.MarkBatch(docs)`。`SaveProgress` 只保存当前进度，不推进水位，不能代替 `MarkBatch`。
   - 重放不能保证无条件 `$inc` 只执行一次。
   - 必须填写 `Version.Pending`。`Pending` 为 nil 时 `up` 拒绝执行该版本。没有待迁文档时，例如只建索引或改校验器，写成空 map。有待迁文档时按集合给出迁移前过滤条件；完成前框架会逐项计数，任何一项不为 0 都不能标记完成。
   - 异常用 `Run.LogAnomaly` 记录，异常未清零前不要把版本标成完成。
2. 在 `internal/db/migrate_runner.go` 的 `registeredVersions()` 里追加该版本，版本号排在已有版本之后。
3. 把 `internal/db/schema_version.go` 的 `RequiredSchemaVersion` 改成新版本号。启动检查会要求这个版本。
4. 为该版本补集成测试：空跑、中断后续跑、重复执行、缺备份拒绝、从备份恢复。测试使用 `internal/testdb`，库名是独立的 `campus_ev_it_*`。
5. 不要在 `cmd/server` 启动路径调用新版本。不要改、覆盖或删除 `legacy_ev_*`。

版本进度写在 `ev_schema_migration`，异常写在 `ev_migrate_anomaly`。当前模式版本写在 `ev_schema_flag` 的 `schema_version`。权威运行状态写在 `ev_migrate_control` 的一条记录里，取值只有 `idle`、`migrating`、`restoring`。服务只在 `idle` 且版本符合要求时启动。控制集合不存在时按 `idle` 处理。

当前登记顺序：`v6_schema` → `b_indexes` → `m_weather_expire` → `g_pass_usage` → `t_int_long`。已完成 V6 的库先 `stamp`，再 `up` 执行后续版本。`b_indexes` 会创建业务编号、查询和部分唯一索引，并把校验器设为 moderate。实名证件号/学号唯一索引和流水幂等键索引不在本组。

## 新增一个集成测试

1. 先运行 `bash database/testdata/start-local.sh`。
2. 测试包的 `TestMain` 调用 `testdb.RequireLocalForMain()`。地址不是本机、Mongo 不是本机副本集、或本地服务不可用时，测试失败，不要 `Skip`。
3. 每个用例用 `testdb.Open(t)` 打开独立库。不要读取仓库 `.env`，不要连接真实库，不要 `FLUSHDB`。
4. 需要模式和种子时，先 `db.Up`，再 `db.Seed`。
5. 运行：

```bash
go test -count=1 -v ./internal/store -run 'TestLocalReplicaSetAndRedis|TestHelpersUseCallerContext|TestMigratePrecheckReadOnly|TestCheckRefsUsesSessionContext'
go test -count=1 -v ./cmd/server -run TestStartupDoesNotMutateData
```

`TestStartupDoesNotMutateData` 会启动天气同步。天气写入只允许落在 `ev_weather` 及其计数器。测试会等待本轮同步结束，再比较其余业务数据。
