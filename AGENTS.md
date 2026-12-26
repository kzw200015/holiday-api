# AGENTS.md

`holiday-api` 是中国节假日查询纯 Go API 服务（net/http + chi/v5 · pgx/v5 · sqlc · goose · viper · slog · `github.com/kzw200015/gokit`；Go 版本与 `go.mod` 对齐）。仓库根目录即 Go 模块，无前端。

- 写代码或审查 diff 前，先读 `CODING_STANDARDS.md`（分层、事务与租约、错误与日志、配置、测试细则的唯一规范源）。
- 接口契约、环境变量清单与 Docker 部署方式见 `README.md` 与 `configs/config.example.yaml`。

## 常用命令

```sh
cp configs/config.example.yaml configs/config.yaml   # 首次本地开发；填入 database.dsn
go run ./cmd/dev run                     # 编译并启动（-config configs/config.yaml），默认 :8000
go run ./cmd/dev migrate                 # 仅执行未应用的数据库迁移后退出（-migrate-only）
go run ./cmd/dev generate                # 改了 db/migrations 后同步 sqlc 代码与 db/schema.sql（需要 Docker）
go run ./cmd/dev sqlc                    # 只改了 dao/*.sql 时重新生成
go run ./cmd/dev migration <name>        # 新建 goose SQL 迁移
go run ./cmd/dev lint / go run ./cmd/dev fmt   # golangci-lint v2 检查 / 格式化
go run ./cmd/dev test -race ./...        # 共享临时 PG 容器跑全量竞态测试（需要 Docker）
go test -short -race ./...               # 跳过数据库测试
```

## 核心约束

- **分层与守护**：业务按领域三层组织（`handler/` → `service/` → `dao/`）；通用基础设施统一复用 `github.com/kzw200015/gokit`。`internal/arch_test.go`（`gokit/archtest`）自动校验三层依赖方向、外部适配器隔离与 `ForbidLocalInfra`（禁止在 `internal/infra` 自建副本）。
- **外部适配器与纯计算**：`internal/holiday` 根包放纯类型、北京时间日期计算与 `Source` 接口；外部数据源适配器 `internal/holiday/holidaycn`（拉取 GitHub `holiday-cn`，禁止跟随重定向、404 视为未发布、严格校验 `YYYY-MM-DD`）仅由 `internal/app` 装配。
- **代码生成与表结构**：不手改 `internal/holiday/dao/*.go` 与 `db/schema.sql`；`sqlc.yaml` 不生成 JSON tag，service 返回自有视图类型 `Detail`。改表结构通过新增 goose 迁移后运行 `go run ./cmd/dev generate` 同步。
- **业务与运行时不变量**：
  - 「今天」「今年」与每日 `04:30` 刷新统一按固定 UTC+8 北京时间（`holiday.ChinaLocation`）计算，不依赖系统时区或容器 tzdata。
  - 查询优先取 `holiday_days` 表内安排，查无记录按周末规则判断（`name` 为空串）。
  - 刷新在事务外并行拉取当年与次年，进程内合并并发调用、跨实例经 `database.TryLease`（`locks.LeaseHolidayRefresh`）互斥，并在 `lease.InTx` 内原子替换整年；拉到空列表或失败时绝不改动现有数据。
  - 冷启动时若库里无今年安排则同步拉取，失败拒绝启动；已有今年安排则交由 `background.Manager` 异步刷新。
  - `app.Run` 关闭顺序：先排空 HTTP 在途请求，再调用 `background.Manager.Shutdown` 停止并等待全部后台任务退出，最后由 `main` 关闭连接池。
- **HTTP 与配置**：业务路由与探针（`/api/livez`、`/api/readyz`）集中在 `internal/app/routes.go` 注册；所有业务接口统一返回 `response.OK` / `gokit` 错误信封 `{code, message, data}`；配置前缀为 `HOLIDAY_`，经 `gokit/configx` 拒绝未知 YAML 键并由 `internal/config/config_test.go` 守护 `configs/config.example.yaml` 同步。
- **提交约定**：Conventional Commits，简体中文描述，例如 `feat: 新增节假日批量查询接口`。

## 第一方基础库 `gokit`

把 `github.com/kzw200015/gokit` 视为自己维护的一等源码，而不是只能绕行的第三方黑盒。需要通用基础设施或测试辅助（HTTP、配置、日志、数据库/锁/租约、后台任务、测试桩等）时，先用 `go list -m -f '{{.Dir}}' github.com/kzw200015/gokit` 查源码优先复用；遇到缺陷、能力缺口或跨项目通用的改进，纳入 `gokit` 根治，不在业务仓打补丁或复制重写。

- **本地可写（如通过 `go.work` 挂载本地 `gokit`）**：直接联动修改并跑通 `gokit` 测试与 lint；涉及破坏性 API 变更或发版升级 `go.mod` 前先与用户确认。
- **仅模块缓存只读**：定位 `gokit` 具体文件与改法后告知用户，由用户决定启用 `go.work` 联调或单独发版。
