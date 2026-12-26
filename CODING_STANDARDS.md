# 代码规范

写代码与审查 diff 时逐条对照的唯一规范源。包依赖方向已由 `internal/arch_test.go` 自动校验，不在此重复。

## Go 结构

- 实现接口的类型（含测试里的假实现）在类型定义旁边写编译期断言 `var _ Interface = (*Impl)(nil)`；避免为断言引入跨层包依赖。
- 业务按领域分包，领域内分 `handler/`、`service/`、`dao/` 三个子包：
  - `handler/`：只绑定与校验参数、调用本领域 `Service`、输出响应；HTTP 中间件写成 `Handler` 的方法放在同包 `middleware.go`。
  - `service/`：业务规则、事务、后台循环与读写数据库（经本领域 `dao`）；不依赖 HTTP 层，业务错误返回 `apierr`。
  - `dao/`：`.sql` 查询和 sqlc 生成代码，不手改生成的 `.go` 文件。
- 外部系统适配与纯计算：对接外部系统时，接口与交换类型放在领域根包（或公共纯计算包），具体适配器放在子包并仅由 `internal/app` 装配；纯计算包与适配器不访问数据库、不依赖 `httpx` 与 `chi`，外部错误由领域包自行定义类型，再由 `service` 按场景转换或包装。
- 领域子包统一命名为 `handler`、`service`、`dao`，跨包引用时起别名 `<领域>svc`、`<领域>handler`（如 `holidaysvc`、`holidayhandler`）；持有 service 的变量用复数名词（`holidays := holidaysvc.NewService(...)`）。
- `handler/handler.go` 是领域 handler 包入口（包文档、`Handler`、构造），`service/service.go` 放骨架（包文档、`Service`、构造、共用错误）；路由统一在 `internal/app/routes.go` 集中注册。功能多时按领域概念拆成并列文件，handler、service、dao 同功能文件同名，请求结构紧挨使用它的接口，测试为 `<功能>_test.go`。
- service 返回自有视图类型，不直接输出 sqlc 的行类型：`sqlc.yaml` 不生成 JSON tag 也不开启 `emit_empty_slices`，JSON 形状不随查询列变化，空切片在视图层显式构造 `[]`。
- 领域之间只调用对方 `Service`，不引用对方 `dao`；跨领域查询在自己的 `dao` 中写 SQL；跨领域共享事务由调用方开启，通过 `tx pgx.Tx` 传给对方的 `XxxInTx` 方法。
- 每张表只由一个领域写入，其他领域只读（外键级联删除除外）；变更表结构通过新增 goose 迁移完成，再执行 `go run ./cmd/dev generate` 同步 sqlc 代码与 `db/schema.sql`，已发布迁移不修改。`db/embed.go` 仅内嵌 `migrations/*.sql`，批量写入优先用单语句 `unnest`。
- `app.New` 与各构造函数只构造对象，不做 IO。`app.Run` 的关闭顺序固定为：先排空 HTTP 在途请求，再调用 `background.Manager.Shutdown` 取消并等待全部后台任务退出，最后由调用方关闭连接池。
- **第一方基础库 `gokit`**：通用基础设施统一来自 `github.com/kzw200015/gokit`，不在 `internal/infra` 自建副本或在业务仓打补丁。

## 数据库与并发

- 隔离级别保持默认的 `READ COMMITTED`；仅在需要跨多条查询读取同一时刻快照时使用只读 `REPEATABLE READ` 无锁事务。
- 并发互斥按场景区分，不混用：
  - **跨实例长时任务（含网络 IO）**：使用 `database.TryLease`（`leases` 表租约），租约键集中登记在 `internal/locks`；持租约后的数据库写入须经 `lease.InTx` / `lease.AssertInTx` 校验 fencing token 并设置短事务超时，防止失锁后旧数据覆写。
  - **业务短写事务并发保护**：使用事务级咨询锁（`database.AdvisoryLock`，基于 `pg_advisory_xact_lock`），随事务提交/回滚自动释放且兼容 PgBouncer transaction pooling；按固定全局偏序在事务开头获取后再查询，禁止跨事务的会话级咨询锁。
- 外部网络请求放在事务之外，拿到结果再开写入事务；普通事务用 `pgx.BeginFunc(ctx, s.pool, ...)`，持租约事务用 `lease.InTx`，回调内只用 `s.q.WithTx(tx)`。
- 并发唯一性与约束校验以数据库约束为准（`database.IsUniqueViolation`、`database.IsCheckViolation`）；查无记录比较 `pgx.ErrNoRows`。
- 批量写/删使用数组参数（`ANY(@ids::...)` 或 `unnest`）在单条 SQL 内完成。
- 业务时间由应用侧 `time.Now()` 计算并传入，便于 `testing/synctest` 控制虚拟时钟；分布式租约例外，按数据库 `now()` 判断过期以统一多实例时钟。
- 列名是 SQL 保留字时加双引号。

## 错误与日志

- 业务 API 统一返回 `{code, message, data}`（`response.OK` / `response.Created`），同时保留 REST 语义的 HTTP 状态码；仅对接无法变更的外部协议时使用 `response.JSON`。
- handler 与 service 出错直接 `return apierr.ErrXxx`，按需 `.WithMessage(...)` 定制用户提示、`.Wrap(err)` 附带底层原因；非业务错误用 `fmt.Errorf("...: %w", err)` 包装，由 `gokit/server` 的全局 `errorHandler` 统一作为 500 处理。
- 自行输出 5xx 响应而不经过 `errorHandler` 的 handler 必须显式注入 `*slog.Logger` 并调用 `response.LogServerError(log, r, err)` 记日志；4xx 不记错误日志。

## handler、API 范式与配置

- **集中路由注册**：全部业务路由在 `internal/app/routes.go` 的 `Handlers.Mounts(maxBodyBytes)` 集中注册并返回 `[]server.Mount` 交给 `server.New`，在 `RegisterFunc(r chi.Router, s *server.Server)` 中经 `s.Handle` / `s.Middleware` 适配业务函数与中间件、经 `s.BodyLimit(maxBodyBytes)` 按路由组限流；领域 `handler/` 只提供处理函数与中间件，不各自注册路由。使用 `chi.Route` + `chi.Group` 时，外层 `Route` 只划分路径前缀，鉴权与权限中间件挂在内层 `r.Group` 上并平铺叶路由，确保未命中子路径返回 404 而非 401/403。
- 路径参数与查询参数采用**显式解析**（`request.PathParam`、`request.PathID`、`request.QueryString`、`request.QueryInt`、`request.QueryBool`、`request.Pagination`），不依赖反射 tag；JSON 请求体结构体实现 `Validate() error` 并经 `request.BindJSON[xxxRequest](r)` 解码校验；校验失败返回 `request.InvalidParam("提示语")`。
- 只看请求本身即可判断的格式校验放 `Validate()` 或显式解析阶段；依赖数据库状态或跨入口复用的业务规则放 `service`。
- **配置**：`config.Load` 经 `gokit/configx.Load` 拒绝未知 YAML 键（含 `null` 值与空映射），所有配置项在 `Defaults` 提供默认值并在 `Normalize`/`Validate` 做 fail-fast 校验；敏感项（含凭据的代理地址、密钥等）校验失败时错误信息不回显原值；同步更新 `configs/config.example.yaml` 并由 `configtest.AssertExampleSync` 守护。

## 测试

- **测试价值准入门槛**：核心判据为**业务回归时必须失败，行为不变的重构下必须继续通过**。
  - 避免低价值测试：静态常量或枚举映射的逐项复述；测标准库或框架默认行为；假实现透传断言；单元测试里断言 SQL 文本；脆弱的内部实现断言（改为断言数据库终态、HTTP 响应与错误码等可观测行为）。
  - 结构相同、仅入参和预期不同的分支折叠为表驱动测试（`t.Run`）。
- 数据库测试使用真实 PostgreSQL：测试包在 `TestMain` 调用 `testenv.Main(m)`，用例通过 `testenv.New(t)` 获取独立库并开启 `t.Parallel()`。
- **职责边界**：业务规则（日期校验、周末兜底、事务原子替换、租约冲突、冷启动守卫、定时刷新）在领域 `service_test` 覆盖；业务 HTTP 契约测试放在 `internal/apitest`（复用 `testutil.Serve`/`CallAPI`/`AssertAPIErrors`）；通用基础设施测试留在 `github.com/kzw200015/gokit`；外部 HTTP 适配器测试通过 `testutil.FakeTransport` 回放 `testdata/` 样本，不联网。
- 比较结构体、切片和 map 用 `cmp.Diff`，JSON 语义比较用 `testutil.AssertJSON`，不引入 `testify`。
- 涉及后台任务、定时器的测试放进 `testing/synctest` 气泡（借助 `testenv.SyncTest`），用假时间推进，不靠真实 `sleep`。
