# SQLite 开发标准

## 1. 当前方案

- 数据库使用本地 SQLite 文件，不使用 MySQL、GORM 或外部数据库服务。
- Go 代码通过 `database/sql` 和 `github.com/mattn/go-sqlite3` 访问数据库。
- 默认路径为 `server/data/t-get.db`，可用 `DATABASE_PATH` 覆盖。
- `server/data/`、WAL 和 SHM 文件必须保持在 Git 忽略列表中。
- SQLite 是可变运行数据，不得嵌入只读发布二进制；单文件交付表示首次只分发一个可执行文件，运行后仍会生成数据库文件。

数据库目录创建权限为 `0700`，主文件权限为 `0600`。连接启用 foreign keys、WAL 和 `5s` busy timeout。当前单机单管理员场景固定一个连接；只有并发写入成为实测瓶颈或出现多实例部署时，才迁移到服务型数据库。

## 2. Schema 版本

SQLite 原生 `PRAGMA user_version` 是 schema 版本来源，当前版本为 `5`。

启动时必须遵循以下流程：

1. 读取 `user_version`。
2. 按 `v1`、`v2`、`v3`、`v4`、`v5` 顺序逐个在独立事务中执行缺失迁移。
3. 每步完成后在同一事务中写入对应 `user_version`。
4. 版本等于程序支持版本时继续启动。
5. 高于当前版本或缺少迁移步骤时拒绝启动，禁止猜测或静默降级。

从 v2 开始必须增加显式、顺序执行的升级步骤，不能只改写 v1 schema 并假设已有数据库会自动变化。每次迁移必须在同一事务中完成，测试空库初始化和上一版本升级，并同步更新本文档。

## 3. 当前数据模型

字段使用小写 snake_case。v1 的 `sys_user`：

| 字段 | SQLite 类型 | 约束 | 用途 |
| --- | --- | --- | --- |
| `id` | `INTEGER` | 主键、自增 | 稳定用户标识 |
| `username` | `TEXT` | 非空、NOCASE、长度 `1-50`、唯一索引 | 登录名 |
| `password_hash` | `TEXT` | 非空、长度 `1-255` | bcrypt 哈希，禁止明文 |
| `display_name` | `TEXT` | 非空、长度 `1-50` | 页面显示名称 |
| `status` | `INTEGER` | 非空、仅 `0/1`、默认 `1` | `0` 禁用，`1` 启用 |
| `create_time` | `TEXT` | 非空、默认 UTC 当前时间 | 创建时间 |
| `update_time` | `TEXT` | 非空、默认 UTC 当前时间 | 更新时间，更新语句必须显式维护 |

数据库约束负责最终完整性，应用校验负责提供清晰错误。不要只依赖其中一层。

v2 首次增加以下表；表格描述当前 v5 结构中的公共字段：

### `download_task`

| 字段 | 用途 |
| --- | --- |
| `source_url` | 原始 Telegram 链接，最长 4096 字符 |
| `task_type` | `download`、`forward`，以及兼容历史数据的 `video`、`chat_export` |
| `status` | `pending/running/succeeded/failed/cancelled` |
| `progress` | `0-100` 整数进度 |
| `bytes_downloaded` / `total_bytes` | 当前写入字节与已知总字节 |
| `download_speed_bytes` | 当前每秒字节数，任务终止时归零 |
| `output_path` | 成功产物路径；单文件为文件，媒体组或范围下载为任务目录，转发任务为空 |
| `error_message` | 已脱敏的失败原因，最长 2000 字符 |
| `created_at` / `updated_at` | UTC 时间 |

v2 的任务类型是 `video` 和 `chat_export`；它们现仅为历史任务兼容保留，新任务写入 `download` 或 `forward`。v3 为 `download_task` 增加 `detect_grouped_media`，使用受 `0/1` CHECK 约束的非空整数，默认 `0`。

v4 为 `download_task` 增加：

| 字段 | 约束与用途 |
| --- | --- |
| `source_mode` | `messages/chat`，默认 `messages` |
| `range_type` | 空字符串、`time` 或 `message_id`，默认空字符串 |
| `range_start` / `range_end` | 非负整数；`chat` 任务保存 Unix 秒或消息 ID 闭区间 |
| `include_discussion` | `0/1`，默认 `0` |

v4 的数据库 CHECK 负责单字段范围，`chat` 模式的起止顺序和字段组合由服务层校验。历史任务迁移后统一为 `source_mode=messages`、空范围、`include_discussion=0`，原 `task_type` 和其他字段保持不变。

v5 重建 `download_task` 和关联日志表，保留原主键、日志外键关系与历史数据，并增加：

| 字段 | 约束与用途 |
| --- | --- |
| `target_url` | 转发目标，最长 4096 字符；非转发任务必须为空 |
| `forward_silent` | `0/1`，静默转发，默认 `0` |
| `forward_drop_author` | `0/1`，隐藏原作者，默认 `0` |
| `forward_drop_media_captions` | `0/1`，移除媒体说明，默认 `0` |

v5 将 `task_type` 扩展为 `download/forward/video/chat_export`。`forward` 必须使用 `source_mode=messages`、非空 `target_url`、空范围且不抓取讨论区；非转发任务的目标和三个转发选项必须保持空值或 `0`。`forward_drop_author` 与 `forward_drop_media_captions` 是独立字段，数据库不强制联动。链接格式、来源消息必须带 ID、目标不得带消息 ID 及范围起止顺序仍由路由和服务层校验。

索引只覆盖当前查询：`(status, id)` 用于队列领取，`(created_at DESC, id DESC)` 用于任务列表。

### `task_log`

日志通过外键关联任务并使用 `ON DELETE CASCADE`。`level` 只允许 `debug/info/warn/error`，`message` 最长 4000 字符；`(task_id, id)` 支持历史回放与 SSE 断线续读。

### `app_setting`

使用 `setting_key` / `setting_value` 存放少量本地设置，当前键为 `download_dir`、`proxy_url`、`download_concurrency`、`download_speed_limit`、`telegram_api_id`、`telegram_api_hash` 和 `telegram_phone`；新增设置键不需要修改表结构。

- `download_concurrency` 保存十进制整数 `1..8`，键不存在时默认 `1`。
- `download_speed_limit` 保存 bytes/s 的十进制整数，`0` 表示不限速，最大 `1073741824`（1 GiB/s）；该值限制单个消息直链或范围下载任务，转发和历史聊天 JSON 导出不受限。
- 亮色/暗色主题属于浏览器本地偏好，保存到 `localStorage`，不写入 SQLite。

API Hash 不得通过接口回显或写入日志。数据库文件本身含敏感 session 配置，备份必须按密钥材料保护；当前不做无密钥来源的伪加密。

## 4. 管理员初始化

- 仅当 `sys_user` 为空时创建管理员。
- `ADMIN_USERNAME` 和 `ADMIN_PASSWORD` 只用于首次初始化，不负责密码轮换。
- 密码写库前必须使用 bcrypt `DefaultCost` 哈希。
- 重启、修改环境变量或重复 seed 不得覆盖已有账号。
- 生产环境不得使用默认密码或默认 JWT 密钥。

需要密码修改功能时新增受鉴权的专用流程，并验证旧密码；不要通过每次启动 upsert 密码实现。

## 5. SQL 规则

- 所有外部值必须使用 `?` 占位符，禁止拼接 SQL。
- 查询显式列名，禁止在业务代码使用 `SELECT *`。
- 需要原子性的多步写入必须使用事务。
- 所有查询和写入接收请求 `context.Context`。
- `sql.ErrNoRows` 与数据库故障必须区分；前者可映射为业务结果，后者记录一次并返回 500。
- 错误使用 `%w` 包装上下文，但不得把驱动错误直接返回 API。
- 新增唯一性、状态范围、长度等稳定规则时优先添加数据库约束。
- 新增索引前先写出实际查询条件；低选择性字段不单独建索引。

## 6. 时间与删除

- 资源时间戳使用 RFC 3339；Telegram 时间范围使用 Unix 秒。数据库当前时间字段由 SQLite 以 UTC 写入。
- 更新记录时必须同时设置 `update_time = CURRENT_TIMESTAMP`。
- 当前没有删除用户的需求，不预建软删除协议。
- 需要删除能力时先定义恢复、唯一键复用和关联数据策略，再选择软删除或物理删除。

## 7. 备份与测试

运行中备份必须使用 SQLite backup 能力，例如 `.backup`，不要只复制主文件而遗漏 WAL 数据。恢复前先停止应用并保留原文件。

数据库测试使用 `t.TempDir()` 下的独立文件库，覆盖：

- 空库按顺序初始化至 v5，已有 v1/v2/v3/v4 数据和历史任务无损升级；旧任务保留原 `task_type`，新增转发字段为空或 `0`；
- v5 拒绝缺少目标的转发任务，并允许隐藏原作者与移除媒体说明独立取值；
- seed 幂等与密码非明文；
- 任务状态、进度、日志回放和重启恢复；
- 设置更新时 API Hash 留空保留且响应不回显；
- 正确、错误登录；
- 禁用用户使现有 token 失效；
- 数据库故障返回 500，健康检查返回 503。

不要用裸 `:memory:` 替代文件库；连接池可能让不同连接看到不同内存数据库。

单文件发布前必须确定稳定的数据目录策略；不得依赖启动时的随机工作目录。`DATABASE_PATH` 显式配置始终拥有最高优先级，详细要求见 [单文件发布标准](distribution.md)。
