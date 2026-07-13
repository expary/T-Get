# 开发与交付标准

## 1. 基本原则

- 先理解现有调用链，再修改代码。
- 优先复用项目代码、Go 标准库、浏览器能力和已安装依赖。
- 只为当前需求增加模块，不预建空目录、单实现接口或未来配置。
- 一个变更应形成可运行的纵向切片：接口、数据、页面、测试和文档一起完成。
- 安全、输入校验、错误处理、可访问性和防止数据丢失的措施不得省略。
- 开发模式保持前后端分离，发布模式按 [单文件发布标准](distribution.md) 生成一个可执行文件。

## 2. 开发环境

| 工具 | 最低版本 |
| --- | --- |
| Go | 1.24 |
| Node.js | 20.19 |
| npm | 10 |

SQLite 嵌入后端，不需要 MySQL 或独立数据库服务。当前 SQLite 驱动使用 CGO，本地 Go 环境需要可用的 C 编译器。Telegram 功能需要用户自己的 API ID、API Hash 和账号；这些值只在管理端设置，不写入源码或环境示例。

## 3. 启动项目

后端默认监听 `8080`：

```bash
cd server
go run .
```

前端默认监听 `5173`：

```bash
cd web
npm install
npm run dev
```

端口冲突时显式覆盖后端端口，并让 Vite 代理指向同一地址：

```bash
cd server
PORT=8081 go run .
```

```bash
cd web
VITE_API_PROXY_TARGET=http://127.0.0.1:8081 npm run dev
```

首次启动会创建 `server/data/t-get.db`，并写入开发账号 `admin` / `admin123`。账号环境变量只用于空库初始化，重启不会覆盖数据库中的密码。

登录管理端后，在“系统设置”分别保存下载/代理和 Telegram API ID/Hash。随后可在“Telegram 登录”中扫码登录，或输入带国家区号的手机号并提交验证码；账号启用二步验证时再提交密码。gotd session 保存为数据库同目录的 `telegram.session`；没有 session 时重启不会自动发起登录。

## 4. 环境变量

项目不加载 `.env` 文件，开发时通过 shell 或运行环境注入变量。

| 变量 | 开发默认值 | 规则 |
| --- | --- | --- |
| `APP_ENV` | `development` | 生产环境使用 `production` |
| `PORT` | `8080` | `1-65535` |
| `CORS_ORIGIN` | `http://localhost:5173` | 只允许明确的前端源；禁止换行 |
| `DATABASE_PATH` | `./data/t-get.db` | 相对路径以 `server/` 启动目录为基准 |
| `ADMIN_USERNAME` | `admin` | 空库初始化使用，长度 `1-50` 个字符 |
| `ADMIN_PASSWORD` | `admin123` | 空库初始化使用，最多 `72` 字节 |
| `JWT_SECRET` | 仅开发默认值 | 生产环境必须更换且至少 `32` 字节 |
| `TOKEN_TTL` | `24h` | Go duration 格式且必须大于 `0` |
| `VITE_API_PROXY_TARGET` | `http://localhost:8080` | Vite 开发代理目标 |

生产模式禁止开发默认密钥，并要求管理员初始密码至少 `12` 个字符。

## 5. 目录职责

```text
server/
├── main.go                 # 配置、依赖装配、服务生命周期
└── internal/
    ├── auth/               # 用户数据访问、bcrypt、JWT
    ├── config/             # 环境变量加载与校验
    ├── database/           # SQLite 连接与 schema 版本
    ├── middleware/         # 日志、恢复、CORS、限流、鉴权
    ├── response/           # 统一 API 响应
    ├── router/             # 路由与 HTTP handler
    ├── settings/           # 本地运行设置
    ├── task/               # SQLite 任务队列与 SSE 日志
    └── telegram/           # gotd 登录、附件下载、文件转发和历史导出兼容

web/src/
├── components/Application/ # Naive UI 全局 Provider
├── config/                 # 管理端站点配置
├── layout/                 # 模板 Layout 与布局组件
├── stores/                 # Pinia 共享状态
├── views/                  # 仪表盘、任务中心、任务日志和系统设置页面
├── api.ts                  # API 类型、请求和拦截器
├── App.vue                 # 根配置与主题
├── main.ts                 # 应用启动入口
├── router.ts               # 路由与守卫
└── styles.css              # 全局变量和基础样式
```

文件增长到难以浏览或出现第二个清晰业务模块时再按领域拆目录，不为“以后可能需要”提前分层。

运行时文件默认位于 `server/data/`：SQLite 数据库、WAL/SHM、`telegram.session` 和默认 `downloads/`。它们均不得提交 Git；下载目录可在设置页改为绝对路径。

当前任务队列新建类型为 `download` 和 `forward`，`video`、`chat_export` 仅用于兼容历史数据库。消息直链和群组/频道范围下载的附件统一写入 `<downloadDir>/files/`；文件转发由 Telegram 服务端完成，不在本地生成产物。任务中心提供消息直链、群组/频道和文件转发三个标签，任务列表与实时输出仍统一位于任务日志页。

## 6. 变更流程

1. 阅读相关标准和现有端到端调用链。
2. 明确 API 契约与数据约束；数据库变更先确定迁移版本。
3. 实现最小完整功能，不引入无关重构或依赖。
4. 增加一个能阻止关键逻辑回归的可运行检查。
5. 执行对应质量命令并完成实际流程联调。
6. 同步更新 `docs/` 中受影响的标准和契约。

新增依赖前必须确认标准库、平台能力和现有依赖不能合理完成需求。锁文件必须随依赖变更提交。

## 7. 质量门禁

后端：

```bash
cd server
find . -type f -name '*.go' -print0 | xargs -0 gofmt -w
go test ./...
go build ./...
go vet ./...
```

前端：

```bash
cd web
npm run typecheck
npm run build
```

仓库检查：

```bash
git diff --check
```

涉及页面流程时还必须在真实浏览器中验证加载、成功、失败、鉴权跳转和控制台错误。当前产品只支持宽度不小于 `1024px` 的桌面端。

自动测试不得依赖 Telegram 外网或真实验证码。真实账号联调只验证用户主动提供的凭据，不把 API Hash、验证码、二步密码或 session 内容写入测试输出。

当前仓库尚未实现前端嵌入流水线；普通 `npm run build` 与 `go build` 仍是两个独立步骤。进入发布阶段后，必须先按 [distribution.md](distribution.md) 建立一个可重复的根构建入口，再宣称产物是单文件。

## 8. 完成定义

- 行为满足需求，且没有静态假数据掩盖未完成接口。
- 信任边界有校验，内部错误未泄露给客户端。
- 数据库变更可从空库重复构建，已有库有明确升级路径。
- Go 测试、构建、vet 与前端类型检查、构建通过。
- 用户可见流程已实际联调。
- 开发文档与代码一致。
