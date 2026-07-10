# T-Get

T-Get 是一个基于 Vue 3 与 Gin 的桌面管理工具骨架，提供单管理员登录、JWT 会话、系统状态仪表盘和本地数据持久化。

最终发布目标是将 Vue 静态资源嵌入 Gin，交付单个可执行文件；首次运行后由程序在外部创建可变的 SQLite 数据文件。

## 当前功能

- 管理员登录与受保护路由
- Gin REST API 与统一响应格式
- 本地 SQLite 数据库和 bcrypt 密码存储
- 服务与数据库健康检查
- 桌面端管理控制台

## 技术栈

- 前端：Vue 3、TypeScript、Vite、Element Plus、Pinia、Vue Router、Axios
- 后端：Go、Gin、JWT、SQLite

## 项目结构

```text
T-Get/
├── docs/    # 开发文档与工程标准
├── server/  # Gin API
└── web/     # Vue 3 管理端
```

## 开发文档

环境配置、启动方式和全部开发标准见 [docs/README.md](docs/README.md)。
