# API 开发标准

## 1. 基础约定

- 所有业务 API 使用 `/api/v1` 前缀。
- 请求与响应使用 UTF-8 JSON，时间使用 RFC 3339。
- JSON 字段使用 camelCase，URL 资源名使用小写复数和连字符。
- HTTP 状态码表达传输结果，响应 `code` 表达同一结果；禁止所有错误都返回 HTTP 200。
- 新增或修改端点时必须同步更新本文档、前端类型和集成测试。

## 2. 统一响应

成功响应使用 HTTP 200，`code` 固定为 `0`：

```json
{
  "code": 0,
  "msg": "ok",
  "data": {}
}
```

错误响应的 HTTP 状态与 `code` 相同，`data` 为 `null`：

```json
{
  "code": 400,
  "msg": "请求参数无效",
  "data": null
}
```

不得向客户端返回 SQL、内部临时路径、堆栈、密钥、token 解析细节或第三方原始错误。任务的 `outputPath` 是管理员需要的明确业务字段，不属于内部错误详情。

## 3. 状态码

| 状态 | 场景 |
| --- | --- |
| `200` | 请求成功 |
| `400` | JSON、查询参数或业务输入无效 |
| `401` | 未登录、token 无效/过期、账号失效 |
| `403` | 已登录但权限不足；当前尚未启用 RBAC |
| `404` | 路由或资源不存在 |
| `405` | HTTP 方法不允许 |
| `409` | 当前 Telegram 登录状态与操作不匹配 |
| `413` | 请求体过大 |
| `429` | 登录等敏感接口触发限流；返回 `Retry-After` |
| `500` | 未预期的服务或数据库错误 |
| `502` | Telegram 网络或上游服务连接失败 |
| `503` | 健康检查发现关键依赖不可用 |
| `504` | Telegram 连接超时 |

同一错误只在最高处理层记录一次。4xx 不记录内部堆栈，5xx/503 使用结构化日志记录内部原因。

## 4. 鉴权

受保护接口使用：

```http
Authorization: Bearer <token>
```

JWT 只允许 HS256，并校验 issuer、签发时间和过期时间。token 中保存用户 ID、用户名和角色；中间件还必须从数据库确认用户仍存在且启用。密码和密码哈希不得进入 token 或响应。

## 5. 现有接口

### 健康检查

```http
GET /api/v1/health
```

无需鉴权。SQLite 不可用时返回 503。

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "status": "ok",
    "service": "t-get-api",
    "version": "0.1.0",
    "environment": "development",
    "time": "2026-07-11T03:00:00+08:00",
    "uptimeSeconds": 120
  }
}
```

### 管理员登录

```http
POST /api/v1/auth/login
Content-Type: application/json
```

```json
{
  "username": "admin",
  "password": "admin123"
}
```

成功：

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "token": "<jwt>",
    "expiresAt": "2026-07-12T03:00:00Z",
    "user": {
      "username": "admin",
      "displayName": "管理员",
      "role": "admin"
    }
  }
}
```

用户名或密码错误统一返回 401，不得暴露哪个字段错误。请求体上限为 4 KiB，接口按客户端 IP 固定窗口限流。

### 当前管理员

```http
GET /api/v1/auth/me
Authorization: Bearer <token>
```

```json
{
  "code": 0,
  "msg": "ok",
  "data": {
    "username": "admin",
    "displayName": "管理员",
    "role": "admin"
  }
}
```

## 6. 仪表盘

```http
GET /api/v1/dashboard/summary
Authorization: Bearer <token>
```

返回 `totalTasks`、`runningTasks`、`successTasks`、`failedTasks` 和当前所有运行任务合计的 `downloadSpeedBytes`。

## 7. 任务

新任务类型为 `download` 或 `forward`；历史 `video` 和 `chat_export` 只为已有数据库记录保留，不能通过 API 新建。`type` 省略时按 `download` 处理。`mode` 区分消息直链 `messages` 与群组/频道范围 `chat`，其中 `forward` 只支持 `messages`。

创建任务：

```http
POST /api/v1/tasks
Content-Type: application/json
Authorization: Bearer <token>

{
  "type": "download",
  "mode": "messages",
  "sourceUrls": [
    "https://t.me/example_channel/42",
    "https://t.me/c/123456/78"
  ],
  "detectGroupedMedia": true
}
```

`messages` 模式的 `sourceUrls` 去除首尾空白、空项和重复项后必须包含 `1..100` 个带消息 ID 的 Telegram 消息直链。公开频道和当前账号可访问的 `/c/` 私有频道均可使用；带 `comment` 查询参数的讨论组评论链接不支持。服务会先校验全部链接，再在一个 SQLite 事务中逐链接创建任务，失败时不会留下部分任务。为兼容旧客户端，请求省略 `mode` 但提供 `sourceUrls` 时仍按 `messages` 处理；新客户端必须显式提交 `type` 和 `mode`。

群组/频道范围任务：

```json
{
  "type": "download",
  "mode": "chat",
  "sourceUrl": "https://t.me/example_channel",
  "rangeType": "time",
  "rangeStart": 1783699200,
  "rangeEnd": 1783785599,
  "includeDiscussion": true
}
```

`chat` 模式只接受不带消息 ID 的公开用户名链接或当前账号对话列表中的 `/c/<channelId>` 链接，并且一次创建一个任务。`rangeType` 必须是 `time` 或 `message_id`：时间值是 Unix 秒，消息 ID 是正整数；两种范围都包含起点和终点，且满足 `1 <= rangeStart <= rangeEnd <= 2147483647`。`detectGroupedMedia` 不能用于该模式。

范围任务下载所选消息中 gotd 可解析为 `File` 的附件，包括视频、文档和图片等。`includeDiscussion` 只对广播频道生效：范围先筛选频道消息，再抓取这些消息对应讨论线程中的附件；普通群组设置该选项时会记录警告并忽略。频道没有讨论组或所选消息没有可读讨论线程时记录警告，仍继续处理频道自身附件；权限、网络或其他 Telegram RPC 错误使任务失败。

文件转发任务：

```json
{
  "type": "forward",
  "mode": "messages",
  "sourceUrls": ["https://t.me/example_channel/42"],
  "targetUrl": "https://t.me/target_channel",
  "detectGroupedMedia": true,
  "silent": false,
  "dropAuthor": false,
  "dropMediaCaptions": false
}
```

`forward` 使用与下载相同的消息直链批量校验，每个来源链接创建一个任务。`targetUrl` 必须是不带消息 ID 的公开用户、群组或频道用户名、`@username`、公开链接，或当前账号对话列表中可解析的 `/c/<channelId>` 链接。邀请链接不接收，也不会自动加入目标。转发任务不接受 `sourceUrl`、范围字段或 `includeDiscussion`。

转发只选择来源消息中的文件附件；消息没有 gotd 可解析的文件时任务失败。开启 `detectGroupedMedia` 后选择同一媒体组内最多 10 条消息的文件并一次转发，保持消息 ID 顺序。`silent` 表示目标客户端不触发通知，`dropAuthor` 隐藏原作者，`dropMediaCaptions` 移除媒体说明文字；后两项是独立选项。当前不支持转发到指定主题、计划转发、置顶、自动加入会话或付费消息。

受保护内容返回可展示的任务失败原因，不尝试绕过 Telegram 限制。目标不可访问、账号没有写入或对应媒体类型权限、慢速模式不允许批量消息等情况同样使任务失败；第三方原始 RPC 错误不会直接返回给客户端。

请求类型、链接或字段组合无效时创建接口返回 HTTP 400，且不写入任何任务。Telegram 内容、访问和权限错误发生在异步执行阶段：创建接口已成功返回，随后任务进入 `failed`，具体脱敏原因写入 `errorMessage` 和任务日志。

三种创建形式成功响应的 `data` 都是 `Task[]`。消息直链下载和文件转发按创建顺序返回多个任务，群组/频道范围下载返回只含一个任务的数组：

```json
[
  {
    "id": 18,
    "sourceUrl": "https://t.me/example_channel/42",
    "type": "download",
    "mode": "messages",
    "detectGroupedMedia": true,
    "rangeType": "",
    "rangeStart": 0,
    "rangeEnd": 0,
    "includeDiscussion": false,
    "targetUrl": "",
    "silent": false,
    "dropAuthor": false,
    "dropMediaCaptions": false,
    "status": "pending",
    "progress": 0,
    "bytesDownloaded": 0,
    "totalBytes": 0,
    "outputPath": "",
    "errorMessage": "",
    "createdAt": "2026-07-11T03:00:00Z",
    "updatedAt": "2026-07-11T03:00:00Z"
  }
]
```

`detectGroupedMedia` 省略时默认为 `false`，此时只处理直链消息自身的文件。设为 `true` 且锚点带 Telegram `grouped_id` 时，最多探测同一媒体组的 10 项，按消息 ID 升序处理组内全部文件。单文件下载任务的 `outputPath` 是文件，多文件组下载任务的 `outputPath` 是包含任务 ID 的独立相册目录；转发任务不生成本地文件，`outputPath` 保持空字符串。

`chat` 任务的 `outputPath` 是当前任务独占的范围文件目录。由于照片等附件没有可靠的预知大小，范围任务的 `progress` 按已完成文件数计算，`bytesDownloaded` 与仪表盘汇总下载速度仍随写入更新，`totalBytes` 保持 `0`；成功时统一置为 `100`。

列表与详情：

```http
GET /api/v1/tasks?page=1&pageSize=20&type=download&status=running
GET /api/v1/tasks/:id
```

列表响应的 `data` 使用：

```json
{
  "items": [],
  "total": 0,
  "page": 1,
  "pageSize": 20
}
```

`type` 过滤可使用 `download`、`forward`、`video` 或 `chat_export`；后两项只用于查看历史记录。任务状态固定为 `pending -> running -> succeeded|failed`；`cancelled` 为保留的终态，当前没有取消端点。进程重启时遗留的 `running` 任务标记为 `failed`，尚未开始的 `pending` 任务继续按 ID 顺序执行。消息直链媒体组下载的 `bytesDownloaded` / `totalBytes` 是选中文件已写入字节和已知文件大小总和；转发任务按文件数更新进度，字节字段保持 `0`。

## 8. 任务日志

历史日志：

```http
GET /api/v1/tasks/:id/logs?afterId=0&limit=200
```

实时日志：

```http
GET /api/v1/tasks/:id/logs/stream
Accept: text/event-stream
Authorization: Bearer <token>
Last-Event-ID: 10
```

SSE 端点不使用统一 JSON envelope。每条事件名为 `log`，`id` 是持久化日志 ID，`data` 是 `TaskLog` JSON。连接先回放 `Last-Event-ID` 之后的 SQLite 日志，再订阅实时日志；任务进入终态后关闭。浏览器必须使用支持自定义 `Authorization` 头的流式 `fetch`，禁止把 JWT 放进查询参数。

任务中心只负责创建下载和转发任务。任务列表、状态筛选和当前任务的实时输出统一放在日志页；日志页把任务分为 `running`（进行中）、`pending`（等待中）、`succeeded`（已完成）和 `failed`（错误）四组，保留的 `cancelled` 状态归入错误组。任务列表和状态每 5 秒静默刷新，SSE 只负责当前选中任务的日志内容；状态刷新失败不得清空上一次可用数据。

## 9. 设置与 Telegram 登录

```http
GET /api/v1/settings
GET /api/v1/settings/directories?path=/absolute/path
PUT /api/v1/settings
PUT /api/v1/settings/general
PUT /api/v1/settings/telegram-api
```

`GET /settings/directories` 只接受绝对路径并返回该路径下的子目录，用于可输入地址的本地目录树懒加载；不返回文件、符号链接或文件内容。地址输入和节点选择以接口返回的路径原样展示、回填，前端不得自行裁剪目录名中的空格；选择目录只更新未保存的表单值，仍需调用设置更新接口才会持久化。兼容端点 `PUT /settings` 接收全部字段。新页面分别使用：

- `PUT /settings/general`：只接收 `downloadDir`、`proxyUrl`、`downloadConcurrency`、`downloadSpeedLimit`；
- `PUT /settings/telegram-api`：只接收 `apiId`、`apiHash`，不要求手机号。

`downloadConcurrency` 为 `1..8`，控制下载、转发和历史聊天导出任务合计的并行执行数，默认 `1`，保存后立即影响任务调度。提高上限后可继续领取任务；降低上限只阻止领取超出新上限的任务，不取消或中断正在执行的任务。`downloadSpeedLimit` 使用 bytes/s，`0` 表示不限速，最大 `1073741824`（1 GiB/s）；限制按每个消息直链或范围下载任务独立计算，只在任务开始时读取，转发和历史聊天 JSON 导出不受限。多个下载任务并行时总带宽可能达到单任务限制的倍数。

`proxyUrl` 可为空，或使用不含账号密码、查询串和片段的 `socks5://`、`socks5h://`、`http://`、`https://` 地址。`apiHash` 仅在更新请求中接收；任何响应中固定为空字符串，并通过 `hasApiHash` 表示是否已配置。空 `apiHash` 表示保留已有值。

Telegram 登录端点：

```http
GET  /api/v1/telegram/auth/status
POST /api/v1/telegram/auth/start       {"phone":"+8613800000000"}
POST /api/v1/telegram/auth/qr/start
POST /api/v1/telegram/auth/code        {"code":"12345"}
POST /api/v1/telegram/auth/password    {"password":"..."}
POST /api/v1/telegram/auth/logout
```

登录状态固定为 `logged_out`、`qr_required`、`code_required`、`password_required`、`authenticated`。`qr_required` 状态额外返回临时 `qrUrl` 和 RFC 3339 格式 `qrExpiresAt`；二维码到期后 gotd 自动生成新 token，前端轮询状态并替换二维码。状态和 QR 启动响应必须设置 `Cache-Control: no-store`。

扫码登录只使用已保存的 API ID、API Hash 和代理，不要求手机号。手机号登录在 `start` 中校验并保存手机号，再发送验证码。两种方式遇到已开启二步验证的账号都会进入 `password_required`。`logout` 注销 Telegram 授权、停止 gotd 客户端并删除本地 session，重复调用保持成功。程序启动只恢复已有 gotd session，未授权时不得自动生成二维码或发送验证码。

## 10. 新增资源接口

资源接口优先使用标准 REST 语义：

| 操作 | 方法与路径 |
| --- | --- |
| 列表 | `GET /api/v1/resources?page=1&pageSize=20` |
| 详情 | `GET /api/v1/resources/:id` |
| 新增 | `POST /api/v1/resources` |
| 更新 | `PUT /api/v1/resources/:id` |
| 删除 | `DELETE /api/v1/resources/:id` |

分页数据放在统一响应的 `data` 中：

```json
{
  "items": [],
  "total": 0,
  "page": 1,
  "pageSize": 20
}
```

规则：

- Handler 只负责绑定、校验、调用服务和映射响应。
- 必填、长度、范围和枚举在信任边界显式校验。
- ID 解析错误返回 400，合法但不存在返回 404。
- 创建成功返回创建后的稳定 ID；批量操作必须定义部分失败语义后再实现。
- 破坏兼容性的字段或语义变更进入新的 API 主版本，不静默改变 v1。
