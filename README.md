# holiday-api

中国节假日查询 API：给一个日期，回答这天是不是休息日、属于哪个节假日。

法定假日与调休按国家公布的安排算，不在安排里的日期按周末判断；「今天」按北京时间（UTC+8）算，不跟着服务器的时区走。节假日安排来自 [holiday-cn](https://github.com/NateScarlet/holiday-cn)，存进 PostgreSQL，启动时拉一次，之后每天北京时间 4:30 刷新当年与次年（多实例经 `leases` 表租约互斥）。

## 接口

两条接口的参数一样：`date` 写成 `YYYY-MM-DD`，省略或空串时查北京时间的今天。所有业务接口统一返回 `{"code": 0, "message": "ok", "data": ...}` 信封，并保留 REST 语义的 HTTP 状态码。

`GET /api/holiday/is-holiday`：`data` 为布尔值，表示这天是不是休息日。

```bash
$ curl 'http://localhost:8000/api/holiday/is-holiday?date=2026-01-01'
{"code":0,"message":"ok","data":true}
```

`GET /api/holiday/detail`：`data` 为日期详情，含是否休息与节假日名称；不在安排里的日期名称为空串。调休上班的日子 `isOffDay` 为 `false`，名称是它所属的节假日。

```bash
$ curl 'http://localhost:8000/api/holiday/detail?date=2026-01-04'
{"code":0,"message":"ok","data":{"date":"2026-01-04","isOffDay":false,"name":"元旦"}}
```

参数不合法或路由不存在时由全局错误处理器返回统一 JSON 响应 `{"code": 1, "message": "...", "data": null}` 与对应 HTTP 状态码（如 400、404、405）。

健康检查探针：
- `GET /api/livez`：进程存活探针（不检查数据库，返回 `200 ok`）
- `GET /api/readyz`：数据库就绪探针（`200 ok` / `503 database unavailable`）

## 部署

可直接基于 [compose.yaml](compose.yaml) 或镜像 `kzw200015/holiday-api` 与 PostgreSQL 18 一起部署；服务启动时默认自动执行内嵌的 goose 数据库迁移。

```bash
docker compose up -d --build
```

首次启动且库里没有今年安排时，会先同步拉取今年的节假日安排再开始监听，拉不到则拒绝启动；之后库里已有今年数据时，启动刷新放到后台执行，数据源暂时连不上也照常启动。

全部配置项与默认值见 [configs/config.example.yaml](configs/config.example.yaml)。服务默认不读取文件，全部配置可通过 `HOLIDAY_` 前缀环境变量覆盖（层级用下划线连接），常用项：

| 环境变量                       | 默认值        | 说明                                         |
| ------------------------------ | ------------- | -------------------------------------------- |
| `HOLIDAY_DATABASE_DSN`         | 必填          | PostgreSQL 连接串                            |
| `HOLIDAY_SERVER_ADDR`          | `:8000`       | 监听地址                                     |
| `HOLIDAY_OUTBOUND_TIMEOUT`     | `30s`         | 拉取节假日数据的超时                         |
| `HOLIDAY_OUTBOUND_USER_AGENT`  | 桌面版 Chrome | 拉取节假日数据用的 User-Agent                |
| `HOLIDAY_OUTBOUND_PROXY`       | 无            | 可选固定代理地址（留空时自动读取 `HTTPS_PROXY`） |
| `HOLIDAY_LOG_LEVEL`            | `info`        | 日志级别：`debug` / `info` / `warn` / `error` |
| `HOLIDAY_LOG_FORMAT`           | `json`        | 日志格式：`json` / `text`                    |

也支持先独立执行迁移再启动应用：`holiday-api -migrate-only`。

## 开发

需要 Go 1.27+、PostgreSQL（或 Docker，供测试与导出 schema）、`sqlc` 和 `golangci-lint`。

```bash
cp configs/config.example.yaml configs/config.yaml   # 填 database.dsn
go run ./cmd/dev run                                 # 编译并启动（监听 :8000）
```

常用命令（全部经 `cmd/dev` 入口提供）：

```bash
go run ./cmd/dev test -race ./...   # 起共享临时 PG 容器运行全量竞态测试
go run ./cmd/dev lint               # golangci-lint 静态检查
go run ./cmd/dev fmt                # 格式化 Go 代码
go run ./cmd/dev generate           # 变更迁移后同步 sqlc 代码与 db/schema.sql
go run ./cmd/dev build              # 编译二进制到 bin/server
```

技术栈：Go + `chi/v5` + `pgx/v5` + `sqlc` + `goose` + `gokit` + PostgreSQL。

## 许可证

[MIT](LICENSE)
