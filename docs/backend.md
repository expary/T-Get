# Gin 后端开发标准

本文适用于 `server/`。目标是维护一个可本地运行、可测试的 Gin 单体 API；标准以当前代码和依赖为准，不为未知需求预建基础设施。

## 1. 技术边界

- Go `1.24`，入口为 `server/main.go`。
- HTTP 使用 Gin，服务生命周期使用标准库 `net/http`。
- 数据访问使用 `database/sql` 和 SQLite 驱动 `github.com/mattn/go-sqlite3`。
- 认证使用 `github.com/golang-jwt/jwt/v5` 的 JWT HS256；密码使用 `golang.org/x/crypto/bcrypt`。
- 日志只使用标准库 `log/slog`。
- 当前未启用 GORM、MySQL、Redis、Swagger；没有明确需求和文档更新时不得引入。

## 2. 代码组织

```text
server/
├── main.go                 # 唯一入口和依赖组装
└── internal/
    ├── auth/               # 认证业务、用户数据访问
    ├── config/             # 环境变量读取与启动校验
    ├── database/           # SQLite 打开与迁移入口
    ├── middleware/         # 跨路由 HTTP 中间件
    ├── response/           # 统一响应
    └── router/             # 路由注册与简单 Handler
```

- `main.go` 只负责加载配置、打开资源、组装依赖、启动及关闭服务，不放业务规则。
- 代码默认放在 `internal/`；只有确实需要被其他 Go module 导入时才创建 `pkg/`。
- 新业务先建立一个职责内聚的 `internal/<domain>` 包。简单 Handler 可留在 `router`；文件明显过大或同一业务出现多个端点时，再移入业务包。
- Handler 只解析 HTTP 输入、校验、调用业务方法并输出响应；Service 只承载业务规则；Repository 只执行 SQL。
- 只有职责已经存在时才拆 `handler.go`、`service.go`、`repository.go`。禁止预建空目录、单实现接口、工厂或“以后可能用到”的公共层。
- 依赖由 `main.go` 显式构造并传入，不使用全局可变单例或隐式容器。
- 包之间不得形成循环依赖；下层返回 Go 错误，不依赖 Gin。

## 3. 命名与格式

- 包名使用简短小写名词，如 `auth`、`database`；包名已表达上下文时，类型不重复包名。
- 文件名使用小写，必要时用下划线，如 `router_test.go`；测试文件与被测包对应。
- 导出标识符使用 PascalCase，包内标识符使用 camelCase；缩写写作 `ID`、`HTTP`、`JWT`、`URL`。
- 哨兵错误命名为 `ErrXxx`，内部错误命名为 `errXxx`；判断错误使用 `errors.Is/As`。
- HTTP 请求和响应类型按用途命名，如 `loginRequest`、`userResponse`，且默认保持包内私有。
- 数据访问方法采用清楚的动词，如 `Create`、`GetByID`、`GetByUsername`、`Count`；不要用含糊的 `Handle`、`Process`。
- 错误增加上下文时使用 `fmt.Errorf("operation: %w", err)`，不得丢弃原始错误。
- 提交前必须运行 `gofmt`；import 顺序由工具维护，不手工制造风格规则。

## 4. REST API

- 所有业务 API 使用 `/api/v1` 前缀；资源路径使用复数名词和小写短横线，不在路径中写实现名称。
- 使用 HTTP 语义：`GET` 查询、`POST` 创建或执行不可幂等命令、`PUT/PATCH` 更新、`DELETE` 删除。
- 资源标识放在路径，如 `/api/v1/users/:id`；筛选、排序和分页放查询参数。
- 仅真实业务命令使用动作路径。当前 `/auth/login`、`/auth/me` 和 `/health` 属于明确例外。
- JSON 字段使用 camelCase；时间统一返回 RFC 3339 字符串，持久化和内部计算默认使用 UTC，明确展示服务器时间时可保留时区偏移。
- 禁止自动修正错误路径或方法；未知路径返回 `404`，已知路径的错误方法返回 `405`。

### HTTP 状态码

| 状态 | 使用场景 |
| --- | --- |
| `200` | 查询、登录、成功更新且有响应体 |
| `201` | 创建资源 |
| `204` | 成功且无需响应体 |
| `400` | JSON、路径或查询参数格式错误 |
| `401` | 缺少、无效或失效的认证信息 |
| `403` | 已认证但无权限 |
| `404` | 资源或接口不存在 |
| `405` | 请求方法不允许 |
| `409` | 唯一键或业务状态冲突 |
| `413` | 请求体或上传文件过大 |
| `429` | 触发限流 |
| `500` | 未预期的服务内部错误 |
| `503` | 数据库等关键依赖不可用 |

错误必须使用真实 HTTP 状态码，禁止用 `200` 包装失败。

## 5. Context、输入与体积限制

- Handler 使用 `c.Request.Context()`，并将 `context.Context` 作为 Service、Repository 方法的第一个参数向下传递。
- SQL 必须调用 `QueryContext`、`QueryRowContext`、`ExecContext` 或 `BeginTx`；外部 HTTP 请求必须使用 `NewRequestWithContext` 并设置明确超时。
- 不把 Context 存进结构体，不用 `context.Background()` 替代请求 Context。启动、迁移和关闭流程可创建各自的超时 Context。
- 每个端点定义专用请求结构，使用 Gin binding 标签做格式校验，再做去空格、范围、枚举和跨字段等语义校验。
- 路径 ID 必须解析并检查错误及有效范围；不得忽略 `strconv`、绑定或数据库错误。
- 在解析前用 `http.MaxBytesReader` 限制请求体。登录请求当前上限为 `4 KiB`；新增普通 JSON 端点默认不超过 `1 MiB`，确需更大时在端点旁定义有业务依据的常量。
- 上传接口必须同时限制总请求体、单文件大小和允许类型；不要只信任文件扩展名或客户端 `Content-Type`。
- 参数错误只返回稳定、可理解的字段信息；解析器、SQL、文件路径和内部类型信息不得返回客户端。

## 6. 统一响应与错误

有响应体时统一使用 `internal/response`：

```json
{
  "code": 0,
  "msg": "ok",
  "data": {}
}
```

- 成功响应 `code` 为 `0`；失败响应的 `code` 与 HTTP 状态码一致，`data` 为 `null`。
- Handler 不直接散落 `c.JSON`，统一调用 `response.Success` 或 `response.Error`；`204` 不写响应体。
- 可预期业务错误应定义稳定的哨兵错误或带状态的应用错误，并由 HTTP 边界映射；只有多个 Handler 真正需要时才增加通用错误类型。
- Repository 和 Service 包装错误后向上传递，不重复记录。最外层 Handler 或中间件只记录一次需要排查的 `5xx` 错误。
- `4xx` 只在具有安全或运营价值时记录；密码错误等正常拒绝不得刷错误日志。
- 客户端统一看到脱敏文案，如“服务器内部错误”；原始错误、SQL、堆栈、密钥、密码和哈希只允许存在于受控服务端日志中。
- Recovery 在响应尚未写出时返回 `500`；不得把 panic 值或堆栈返回客户端。

## 7. 日志与中间件

- `slog` 的 Handler 和级别仅在 `main.go` 初始化一次；业务代码使用默认 logger 或显式注入的 logger，不在各包重复配置。
- 日志使用结构化字段，如 `method`、`path`、`status`、`duration_ms`、`user_id`、`error`；禁止用 `fmt.Printf` 拼接运行日志。
- 不记录 `Authorization`、Cookie、密码、JWT、完整请求体或其他敏感数据。
- 全局中间件顺序固定为：请求日志 -> Recovery -> CORS。这样 panic 先被恢复并写入状态，再由最外层请求日志记录最终结果。
- 路由级中间件按：体积限制/限流 -> 认证 -> 授权 -> Handler。只在需要的路由上安装，不为单一端点增加全局中间件。
- CORS 使用配置中的精确来源白名单，允许头和方法保持最小集合，预检成功返回 `204` 并设置 `Vary: Origin`。使用凭据时不得配置通配来源。
- 未显式配置受信代理前，只使用连接的 `RemoteAddr`，不得信任调用方可伪造的转发 IP 头。
- 当前登录限流为单进程内存状态，适合本地单管理员工具；只有部署多实例或需要重启后保留限流状态时才更换共享方案。

## 8. 认证与密码

- JWT 只接受 HS256，并显式限制有效算法，防止算法替换。
- Token 必须校验签名、issuer `t-get`、`exp`、`iat`、subject 与用户 ID 一致性；原始 Token 长度上限为 `4096` 字节。
- Token 仅放必要的用户 ID、用户名和当前角色，不放密码、哈希、密钥或个人敏感信息。
- 受保护请求从 `Authorization: Bearer <token>` 读取令牌；格式不完整、签名错误、过期或用户失效均返回相同的 `401` 文案。
- 每次认证后按用户 ID 查询数据库并检查 `status`，不能仅相信 Token 中的用户状态；用户名等关键标识也要与当前记录一致。
- HS256 密钥来自环境变量；生产环境至少 `32` 字节，且不得使用开发默认值、写入仓库或输出到日志。
- 密码使用 `bcrypt.GenerateFromPassword` 和 `bcrypt.CompareHashAndPassword`，当前成本使用 `bcrypt.DefaultCost`。输入必须限制为 `1..72` 字节。
- 用户不存在时仍使用固定的有效 bcrypt 哈希进行比较，减少用户名枚举的时序差异。
- 数据库只存 `password_hash`；任何响应、日志和调试输出都不得包含明文密码或哈希。

## 9. 配置与启动

配置只从环境变量读取，由 `config.Load` 一次性解析并校验；业务代码不得直接调用 `os.Getenv`。

| 变量 | 开发默认值 | 规则 |
| --- | --- | --- |
| `APP_ENV` | `development` | 不能为空；`production` 启用 Gin release mode 和严格校验 |
| `PORT` | `8080` | `1..65535` |
| `CORS_ORIGIN` | `http://localhost:5173` | 非空，不允许换行 |
| `DATABASE_PATH` | `./data/t-get.db` | 非空；具体规则见数据库文档 |
| `JWT_SECRET` | 仅开发默认值 | 生产至少 32 字节并更换默认值 |
| `TOKEN_TTL` | `24h` | Go duration，且必须大于 0 |
| `ADMIN_USERNAME` | `admin` | `1..50` 个字符 |
| `ADMIN_PASSWORD` | 仅开发默认值 | `1..72` 字节；生产至少 12 个字符并更换默认值 |

- 启动时发现无效或不安全配置必须立即失败，不带病运行。
- 示例配置只能包含无害开发值；生产密钥由部署环境提供。
- 新配置只有在至少两个调用点需要或确需部署调整时才增加，固定业务常量留在代码内。

## 10. 服务生命周期

- `main()` 只调用可返回错误的 `run()`；错误在最外层使用 `slog` 记录一次并以非零状态退出。
- 使用显式 `http.Server`，必须设置 `ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout` 和 `MaxHeaderBytes`。
- 数据库打开、迁移和管理员初始化完成后才监听端口；任何一步失败均停止启动。
- 使用 `signal.NotifyContext` 监听 `SIGINT`、`SIGTERM`；收到信号后调用带 `10s` 超时的 `Server.Shutdown`，等待在途请求结束。
- `http.ErrServerClosed` 是正常关闭，不作为错误；其他监听错误必须向上传递。
- 资源按创建顺序反向关闭，数据库在 HTTP 服务停止后关闭。禁止使用 `os.Exit` 绕过 `run()` 内的清理逻辑。

## 11. SQLite

项目使用 `database/sql` + SQLite。连接参数、文件权限、Schema、迁移、事务、SQL 约束、备份与并发边界统一遵循 [数据库开发标准](./database.md)，本文不重复定义。

## 12. 单文件发布

最终发布产物由 Gin 可执行文件同时承载 API 和嵌入的 Vue 静态资源。必须使用 Go 标准库 `embed`/`io/fs`，API 404 与 Vue Router history fallback 不得混淆。完整构建顺序、路由、缓存和验收规则见 [单文件发布标准](./distribution.md)。

## 13. 测试与验证

- 使用标准库 `testing` 和 `net/http/httptest`；当前没有必要引入断言或 Mock 框架。
- 路由集成测试使用 `t.TempDir()` 中的真实临时 SQLite 数据库，并用 `t.Cleanup` 关闭资源，不读写开发数据库。
- 至少覆盖：成功路径、输入校验、未认证/错误认证、用户状态失效、依赖故障、HTTP 状态码和统一响应格式。
- 同一逻辑有多组输入时使用表驱动测试；只有测试一条完整业务流时才共享顺序状态，其他用例保持独立并可重复运行。
- 测试不得依赖当前时间的精确值、固定端口、外网或执行顺序；需要时间判断时只断言合法范围。
- 修复缺陷时至少增加一个能先复现该缺陷的回归用例。简单结构调整不补无价值测试。

每次后端改动完成后执行：

```bash
cd server
find . -type f -name '*.go' -print0 | xargs -0 gofmt -w
go test ./...
go build ./...
go vet ./...
```

不得通过跳过测试、忽略错误或删除失败断言来获得通过结果。

## 14. 完成检查

- 新代码放在最小且正确的包中，没有空分层或无调用抽象。
- Handler、Service、Repository 的职责和 Context 传递清楚。
- 输入有校验和体积限制，错误响应使用真实 HTTP 状态并完成脱敏。
- 认证端点检查算法、issuer、有效期和当前用户状态；密码只以 bcrypt 哈希存储。
- 新配置有启动校验，生产默认值不会被接受。
- 数据库变更同步更新 `docs/database.md` 和迁移。
- `gofmt`、`go test ./...`、`go build ./...`、`go vet ./...` 全部通过。
