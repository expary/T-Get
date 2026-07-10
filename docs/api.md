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

不得向客户端返回 SQL、文件路径、堆栈、密钥、token 解析细节或第三方原始错误。

## 3. 状态码

| 状态 | 场景 |
| --- | --- |
| `200` | 请求成功 |
| `400` | JSON、查询参数或业务输入无效 |
| `401` | 未登录、token 无效/过期、账号失效 |
| `403` | 已登录但权限不足；当前尚未启用 RBAC |
| `404` | 路由或资源不存在 |
| `405` | HTTP 方法不允许 |
| `429` | 登录等敏感接口触发限流；返回 `Retry-After` |
| `500` | 未预期的服务或数据库错误 |
| `503` | 健康检查发现关键依赖不可用 |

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

## 6. 新增资源接口

资源接口优先使用标准 REST 语义：

| 操作 | 方法与路径 |
| --- | --- |
| 列表 | `GET /api/v1/resources?pageNum=1&pageSize=20` |
| 详情 | `GET /api/v1/resources/:id` |
| 新增 | `POST /api/v1/resources` |
| 更新 | `PUT /api/v1/resources/:id` |
| 删除 | `DELETE /api/v1/resources/:id` |

分页数据放在统一响应的 `data` 中：

```json
{
  "list": [],
  "total": 0,
  "pageNum": 1,
  "pageSize": 20
}
```

规则：

- Handler 只负责绑定、校验、调用服务和映射响应。
- 必填、长度、范围和枚举在信任边界显式校验。
- ID 解析错误返回 400，合法但不存在返回 404。
- 创建成功返回创建后的稳定 ID；批量操作必须定义部分失败语义后再实现。
- 破坏兼容性的字段或语义变更进入新的 API 主版本，不静默改变 v1。
