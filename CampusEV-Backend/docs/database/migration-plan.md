# CampusEV 迁移与上线计划

- 基线：`74e3661`。当前启动流程会执行迁移、种子、引用修复和引用审计。
- 本文只设计命令和步骤。不连接真实库，不执行迁移。
- `legacy_ev_*` 全程只读。禁止改名、覆盖、删除，也不作为回填来源。
- 真实库上的停写、备份、迁移、核对、回滚，都须用户授权后才能执行。
- 测试只使用本地副本集和本地 Redis。

---

## 1. 启动流程改为只检查

启动时只做：

1. 连接 MongoDB 和 Redis。
2. 读取 `ev_schema_flag` 中的模式版本。
3. 版本低于程序要求时，拒绝启动，并提示先运行迁移命令。
4. 版本符合时，开始监听端口。

从启动中移出：`Migrate`、校验器、索引、`EnsureDocModelV6`、`EnsureV5`、`Seed`、`seedSupplement`、`padCourseData`、`backfillEBikeScale`、`backfillActiveChargeCars`、`repairRefs`、`AuditRefs`、`EnsureAdminPassword`。

`backfillEBikeScale` 从启动删除。补查第 11.4 节的只读模拟显示，若下次启动执行的是 `e3cdcef` 这份公式，当前充电订单不会被改写。运行中的二进制是否就是该提交，仍待确认。无论模拟结果如何，启动路径都不再调用它。

本地空库初始化顺序：启动本地副本集和 Redis，运行迁移命令，运行本地种子命令，再启动服务。

---

## 2. 命令形态

```text
CampusEV-Backend/database/
  migrations/
  checks/
  backups/
  testdata/
  README.md
```

每个迁移版本记录版本号、是否已执行、开始和结束时间、处理条数、最后成功的文档编号、异常条数。

命令要求：

- 已改过的文档跳过。
- 按 `_id` 排序分批。
- 每批成功后写进度。中断后从上次进度继续。
- 异常未清零前，该版本不标记完成。
- 命令发现目标库不是本地测试库、且没有显式授权标记时，拒绝写入。

---

## 3. 测试基座

PR A 提供本地集成测试基座，后续每个实现 PR 都用它。

基座包括：

1. 本地单成员副本集，库名使用测试专用名，例如 `campus_ev_it`。
2. 本地 Redis。
3. 测试启动时检查 Mongo 地址和 Redis 地址都是本机。发现非本机地址则测试失败，不继续。
4. 每个测试自己准备数据，结束后丢弃测试库。
5. 不读取真实库的连接配置。

后续 PR 用这个基座做：并发、回滚、幂等、迁移中断后续跑、迁移回滚。只跑不连库的单元测试，不能代替这些用例。

建议命令形态，实施时按实际脚本名落地，但每个 PR 的验收必须能写成下面这种可执行命令：

```bash
# 启动本地副本集和 Redis，不连接真实库
CampusEV-Backend/database/testdata/start-local.sh

cd CampusEV-Backend
go test ./internal/store -run TestLocalReplicaSetAndRedis -count=1
```

---

## 4. 备份、核对、回滚

每个会写数据的版本执行前，对将要修改的集合做备份，并记录文档数。同时记录 `legacy_ev_*` 的文档数。没有可用备份时，不执行该版本。

每个版本结束后核对：文档数、关键字段、legacy 集合未变、异常日志都有结论。

回滚优先用该版本开始前的备份恢复被改集合。回滚不触碰 `legacy_ev_*`。若新代码已经按分写入了新流水，回滚必须包含从备份恢复，不能只把字段改回 double。

---

## 5. 迁移顺序

### 5.1 只读预检

1. 确认部署是副本集，事务可用。
2. 再统计每个集合 `_id != 业务编号` 的数量。补查已得到 0，命令仍要复查。
3. 统计金额字段。补查已确认：余额、流水、站点电价没有超过两位小数；充电订单的 `payment_amount`、`total_amount`、`electricity_cost`、`service_fee` 分别有 12、15、12、19 条超过两位小数。
4. 再统计实名证件号、学号的重复和空值。补查已得到 0。
5. 统计同一用户、同一车辆、同一充电桩的进行中订单重复，以及同一车辆多条 `status=1` 的锁。
6. 统计骑行单缺少 `pass_usage`、但能从 `ev_user_pass.usages` 对上的数量。不读取 legacy。
7. 统计天气文档缺少 `expire_at` 的数量。
8. 列出 11 个余额与流水不一致的补齐用户，只出报告。
9. 列出没有对应扣款流水的余额已支付订单。补查得到充电 25 张、骑行 14 张。只出报告，不补流水。
10. 记录 `legacy_ev_*` 的文档数。

### 5.2 版本 1：业务编号唯一索引和查询索引

先查重复，再创建 `index-design.md` 中的索引。不删除旧索引。实名、进行中订单、有效锁、幂等键的部分索引，可以放到对应代码 PR 一起建，但建之前必须完成该节的重复检查。

### 5.3 版本 2：天气过期字段

给缺少 `expire_at` 的天气文档回填 Date。不删除天气文档。

### 5.4 版本 3：核销回填

- 只给缺少 `pass_usage` 的已结束骑行单补字段。
- 来源只使用当前 `ev_user_pass.usages`，按 `ride_id` 匹配。
- 不读取、不修改 `legacy_ev_pass_usage` 或其他 `legacy_ev_*`。
- 不改 `remaining_count`。
- 既有审计显示当前 usages 与旧核销 20/20 一致，且每张卡只有 1 条 usage。回填命令仍只以当前 usages 为准。

原版本 4 的驾照历史回填取消。每人只有一条当前驾照，没有可补的历史。以后重提时由业务代码写入 `driver_license_history`。

### 5.5 版本 4：int 与 long 清洗

按 `data-model.md` 第 12.3 节执行。先统计，再把编号和状态统一为 long，并把字符串形态的 `image_paths` 改成数组。

### 5.6 版本 5：已结算金额改为分，电价改为 Decimal128

这一版本只在停写窗口内执行。不做双读。旧代码按元做 `$inc`，新代码按分做 `$inc`。若迁移后旧进程仍在写，旧逻辑会把“元”加到已经是“分”的余额上。

真实库执行前必须得到用户授权。未授权时，只允许在本地测试库演练。

停写窗口的顺序：

1. 确认第 2.4 节的充电金额异常已经有处理结论。没有结论则停止，不进入停写。
2. 停止写入：停止旧版本服务，确认没有进程再写这个库。
3. 备份将要修改的集合，并记录文档数和 legacy 文档数。
4. 把相关集合校验临时改为 moderate。
5. 把已结算金额从 double 元改为整数分。超过两位小数且未获处理结论的充电金额不改，并记入异常。
6. 把站点电价和订单快照电价从 double 改为 Decimal128，不收成整数分。
7. 核对：可换算字段已是目标类型；除已登记的补齐用户外，余额等于流水合计；电价 Decimal128 的十进制值与迁移前一致；legacy 文档数不变。
8. 核对失败：用第 3 步的备份恢复，重新启动旧版本，停止本次切换。
9. 核对通过：把校验改回 strict，启动只读写新类型的新版本。
10. 新版本启动后若发现仍有旧类型金额，立即停止新版本，按备份恢复，再启动旧版本。

窗口期间不发布“同时读元和分”的过渡代码。

### 5.7 版本 6：幂等键

给已有扣款流水补 `idempotency_key`。补查显示当前 22 条流水全部是充值，扣款流水为 0。命令仍按规则执行：能唯一对应的才补键，对应不上的写入异常日志。然后创建部分唯一索引。历史充值没有客户端幂等键，不给它们补 `RECHARGE:` 键。

### 5.8 版本 7：补齐用户期初流水

须用户授权后才能执行。不修改当前余额。为每个不一致用户插入一笔 `OPENING` 流水，金额等于“当前余额减去现有流水合计”。未授权时只保留报告。

---

## 6. V6 迁移代码仍要留给未迁移的库

当前库的 V6 标记已经是完成，但未迁移的库仍会走 `schema_v6.go`。这两处必须改，放在 PR O：

1. `renameLegacyCollections` 去掉 `dropTarget: true`（`schema_v6.go:986-989`）。目标集合 `legacy_<name>` 已存在时，停止并返回错误，不删除已有目标，也不继续改名。
2. `attachOrphan` 不再把找不到原订单的刹车评分挂到另一张订单上（`schema_v6.go:347-410`）。对不上原骑行编号的评分写入异常记录，保留原评分，不改任何订单的 `brake_rating`。

同一 PR 还要保证：旧钱包找不到用户、同一用户多条旧实名、迁移重跑时用旧桩数据覆盖站点桩数组，这些情况改为停止并记异常，不静默留下不完整结果。当前库标记已完成时，这些代码不应再执行；未迁移库第一次执行时必须走新规则。

---

## 7. 明确不做的事

- 不在启动时重跑 V6 嵌入迁移。
- 不把 `legacy_ev_*` 改回当前集合名，也不从这些集合回填。
- 不使用 `dropTarget` 覆盖任何已有集合。
- 不因为对账需要而删除 `usages`。
- 不在未授权时给补齐用户补流水或改余额。
- 不在未授权时改写超过两位小数的充电订单金额。
- 不在未验证 explain 之前删除重复索引。
- 不新增通行证过户功能。
- 不把通行日志保留期改成 180 天以外的值。
- 不回写已完成订单上的历史校区名。

---

## 8. PR 拆分

每个实现 PR 都使用第 3 节的本地基座。验收命令里的测试名是实施时必须提供的名字。依赖未完成，不合并后一个 PR。

公共准备命令：

```bash
CampusEV-Backend/database/testdata/start-local.sh
cd CampusEV-Backend
```

| PR | 内容 | 依赖 | 验收命令 |
| --- | --- | --- | --- |
| A | 本地副本集和 Redis 测试基座；迁移命令骨架；版本记录；备份；只读预检；store 的 `Ctx` 辅助函数 | 无 | `go test ./internal/store -run 'TestLocalReplicaSetAndRedis\|TestHelpersUseCallerContext\|TestMigratePrecheckReadOnly' -count=1` |
| B | 业务编号唯一索引和缺失的查询索引 | A | `go test ./internal/db -run 'TestBusinessIDIndexesExplain\|TestIndexMigrationResumeAndRollback' -count=1` |
| C | 启动不再迁移和播种；停止启动时改写订单 | A | `go test ./cmd/server -run TestStartupDoesNotMutateData -count=1` |
| D | 有流水或引用的用户不能删除，失败时账本仍在 | A | `go test ./internal/admin -run TestDeleteUserKeepsLedger -count=1` |
| E | 实名和驾照条件更新；以后重提写历史；证件号和学号部分唯一索引；占用查询改写 | A、B | `go test ./internal/api -run 'TestRealnameConcurrentUnique\|TestRealnameQueryUsesPartialIndex\|TestLicenseResubmitKeepsHistory' -count=1` |
| F | 私人车编辑不改通行证用户；换证同一事务 | A | `go test ./internal/admin -run 'TestPrivateVehicleEditKeepsPassUser\|TestPrivateVehicleRebindRollback' -count=1` |
| G | 只从 `usages` 回填 `pass_usage`；对账不读 legacy | A | `go test ./internal/db -run 'TestPassUsageBackfillFromUsagesOnly\|TestPassUsageBackfillResume' -count=1` |
| H | 停写窗口内把金额改为分、电价改为 Decimal128；计费对比用例 | A、C | `go test ./internal/biz -run 'TestChargeFeeRoundingMatchesCurrentOrder\|TestElectricityPriceKeepsThreeDecimals' -count=1` 以及 `go test ./internal/db -run 'TestMoneyCutoverStopWriteRollback\|TestMoneyMigrationResume' -count=1` |
| I | 支付、还车、停充的事务、幂等和回滚；唯一冲突后在事务外确认 | A、H | `go test ./internal/api -run 'TestPayConcurrentIdempotent\|TestPayRollbackCoversEachWrite\|TestDuplicateKeyConfirmedOutsideTxn\|TestRideEndAndChargeStopRollback' -count=1` |
| J | 换电、购卡、月租、维保支付的事务和幂等 | A、H、I | `go test ./internal/biz -run 'TestSwapRollbackCoversEachWrite\|TestPassBuyRollback\|TestRentRollback\|TestMaintPayIdempotent' -count=1` |
| K | 订单锁；过期旧锁先释放；还车和停充在他人有效锁时仍成功 | A、I | `go test ./internal/biz -run 'TestExpiredLockReleasedBeforeInsert\|TestRideEndSucceedsWhenForeignLockHeld\|TestChargeStopSucceedsWhenForeignLockHeld\|TestRedisUnlockChecksToken' -count=1` |
| L | 信用分条件更新；学习上限在并发下正确；同一视频当天可再次得分；短信原子核销 | A | `go test ./internal/api -run 'TestLearningConcurrentCaps\|TestLearningSameVideoSameDayStillScores\|TestSMSCodeConsumedOnce' -count=1` |
| M | 天气 `expire_at` 回填；校区改名只同步当前快照 | A | `go test ./internal/db -run TestWeatherExpireBackfillResume -count=1` 以及 `go test ./internal/admin -run TestCampusRenameKeepsOrderSnapshot -count=1` |
| N | 补齐用户期初流水 | H，且用户已授权 | `go test ./internal/db -run TestOpeningLedgerRequiresAuthorization -count=1`。未授权时该测试断言命令拒绝写库 |
| O | V6 改名去掉 `dropTarget`；目标已存在则报错；孤立评分只记异常 | A | `go test ./internal/db -run 'TestV6RenameStopsWhenLegacyExists\|TestV6OrphanRatingNotReattached' -count=1` |
| P | 开锁和开始充电的事务与部分唯一索引；失败时车辆和桩回滚 | A、B | `go test ./internal/api -run 'TestRideStartConcurrentSingleActive\|TestChargeStartRollbackPileAndVehicle\|TestRideStartRollbackVehicle' -count=1` |
| Q | 充值可选 `Idempotency-Key`；不传则行为不变 | A、H | `go test ./internal/api -run 'TestRechargeWithoutKeyUnchanged\|TestRechargeSameKeyOnce\|TestRechargeKeyConflictOutsideTxn' -count=1` |
| R | 维保推进带旧状态；非法时间拒绝 | A | `go test ./internal/biz -run 'TestMaintAdvanceRequiresOldStatus\|TestMaintRejectsInvalidTime' -count=1` |
| S | 管理端保存已有订单不改状态、金额和快照 | A | `go test ./internal/admin -run 'TestAdminChargeOrderSaveKeepsSnapshot\|TestAdminRideOrderSaveKeepsStatus' -count=1` |
| T | int 与 long 清洗，以及 `image_paths` 改成数组 | A | `go test ./internal/db -run 'TestIntLongCleanupResume\|TestIntLongCleanupRollback' -count=1` |
| U | 用户删除、实名之外的引用检查在事务内使用同一 session | A | `go test ./internal/store -run TestCheckRefsUsesSessionContext -count=1` |

`TestHelpersUseCallerContext` 必须证明：在事务回调里调用 `SetCtx`、`InsertAutoCtx`、`WalletDeductTx` 之后主动失败，这些写入都回滚；若误用旧的 `Set` 或 `InsertAuto`，测试要能发现写入落在事务外。后者作为反例用例保留，防止以后又把无 context 的函数放进事务。

`TestChargeFeeRoundingMatchesCurrentOrder` 必须包含 `data-model.md` 第 2.3 节的四行用例。

`TestMoneyCutoverStopWriteRollback` 在本地库模拟：迁移后若仍用旧的按元 `$inc`，测试失败；核对失败后从备份恢复，旧类型回到迁移前。

可并行：D、E、F、L、R、S 在 A 完成且本地基座可用后，可以同时开发。H 必须在 I、J、Q 之前完成金额切换方案的代码。真实库切换仍要单独授权。

本设计 PR 只提交三份文档，不包含业务代码。

---

## 9. 审计风险追踪

编号与 `audit.md` 第 9 节一致。

| 风险 | 处理 | PR 或理由 |
| --- | --- | --- |
| 1 换电先改电池和车辆，最后才扣款 | 同一事务，失败回滚 | J |
| 2 支付先改订单再扣款 | 同一事务；唯一冲突后在事务外确认 | I |
| 3 订单锁失败被忽略，Redis 释放不核对持有者 | Mongo 为权威；还车和停充不因锁失败而失败；Redis 按 token 释放 | K |
| 4 购卡先扣款再插卡 | 同一事务 | J |
| 5 维保支付先扣款再改状态 | 同一事务，并检查匹配数 | J |
| 6 启动改写已支付充电订单金额 | 从启动删除该回填 | C |
| 7 删除用户先删流水 | 先检查引用，有流水则拒绝删除 | D |
| 8 编辑私人车改掉通行证所属用户 | 普通编辑不得改 `user_id` | F |
| 9 证件号和学号没有唯一约束 | 部分唯一索引，并改写占用查询 | E |
| 10 验证码可被并发使用两次 | 原子核销 | L |
| 11 信用分先读后写绝对值 | 条件更新，同一事务 | L |
| 12 迁移改名可能删除已有历史集合 | 去掉 `dropTarget`，目标已存在则停止 | O |
| 13 孤立刹车评分可挂到另一张订单 | 只记异常，不改挂 | O |
| 14 补齐用户期初余额没有对应流水 | 授权后补 `OPENING` 流水，不改余额 | N |
| 15 金额使用浮点数 | 已结算金额改为整数分；电价改为 Decimal128 | H |
| 16 注册先消耗验证码再检查手机号 | 不做 | 验证码一次性是现有规则。手机号唯一索引已经挡住重复注册。本次不改为先查手机号再核销 |
| 17 实名和驾照整段替换可能盖掉审核 | 条件更新 | E |
| 18 驾照重提丢掉旧记录 | 从这次改动开始写入历史数组。不回填过去的记录 | E |
| 19 维保推进不带旧状态，非法时间写成零值 | 更新带旧状态；非法时间拒绝 | R |
| 19 中的“同一车辆可有多张预约” | 不做 | 现有规格没有限制一车一张未完成预约。本次不新增这条唯一约束 |
| 20 天气记录缺少 `expire_at` | 回填 Date | M |
| 21 通行日志 180 天删除 | 不做 | 已决定继续保留 180 天 |
| 22 核销只留 100 条，历史骑行单没有 `pass_usage` | 从当前 `usages` 回填，对账看骑行单 | G |
| 23 管理端直接改订单状态、金额和快照 | 保存已有订单时不再改这些字段 | S |
| 24 改名后订单快照不跟着改 | 不做回写订单 | 已决定订单保留历史名称。校区改名只同步当前快照，见 M |
| 25 启动时改写进行中充电订单的车辆 | 从启动删除 | C |
| 26 迁移重跑可能用旧桩数据覆盖站点桩数组 | 未完成迁移改为停止并记异常 | O |
| 27 旧钱包找不到用户时仍继续改名 | 停止并记异常 | O |
| 28 同一用户多条旧实名时只留编号较小的一条 | 停止并记异常，不自动挑选 | O |
| 29 换绑私人车是两次更新 | 放进同一事务 | F |
| 30 多处列表没有分页 | 不做 | 这是列表读取方式，不是本次要改的写入正确性。当前数据量小，分页另开需求 |
| 31 按业务编号的查询没有索引 | 补唯一索引和查询索引 | B |
| 32 证件号等字段明文保存 | 不做 | 超出本次数据模型范围，需业务方单独决定 |
| 33 管理端实名列表显示学号和证件照链接 | 不做 | 管理端展示和访问控制，超出本次范围 |
| 34 故障处理记录只留最近 50 条 | 不做 | 有界追加是现有选择，当前每张单只有 1 条 |
| 35 附近车辆逐辆查询锁和月租 | 不做 | 查询次数问题，本次不改列表读取 |
| 36 列表健康分可能不是最新 | 不做 | 列表读已保存分数是当前行为，打开详情时会重算 |
| 37 扫码失败后读取全部车辆 | 不做 | 回退查询，本次不改 |
| 38 限速时段并发编辑后写覆盖 | 不做 | 本次不改管理端时段编辑 |
| 39 还车扣次成功后写订单失败 | 还车整段同一事务 | I |
| 40 浮点舍入回写失败则整笔回滚 | 金额改为整数分后，不再做这次舍入回写 | H |
| 41 说明文档和代码不一致 | 不做单独的代码 PR | 实现各 PR 时同步自己改到的说明。本设计不改 `audit.md`，也不在本 PR 改 `MODEL-V6.md` |

---

## 10. 回填和修复的验收总表

| 项目 | 通过标准 |
| --- | --- |
| 测试库 | 所有集成测试只连本地副本集和本地 Redis |
| 备份 | 每个写版本都有可恢复的备份，并在本地库做过恢复演练 |
| 断点 | 人为中断后续跑，不重复改已经完成的文档 |
| 金额 | 可换算字段为整数分；电价为 Decimal128；未授权的超两位小数充电金额保持原样并留在异常日志 |
| 核销 | 已结束的次卡骑行都有 `pass_usage`，或在异常日志中；回填过程没有读取 legacy |
| 驾照 | 没有历史回填版本。新的重提会写入历史数组 |
| 启动 | 重启服务后，已支付订单金额、余额、锁状态与重启前一致 |
| 真实库 | 未获用户授权时，没有任何命令写入真实库 |
