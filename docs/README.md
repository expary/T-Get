# 开发文档

本目录是 T-Get Telegram 文件下载与转发工具的工程标准入口。实现、测试和文档必须在同一次变更中保持一致。

| 文档 | 内容 |
| --- | --- |
| [development.md](development.md) | 开发环境、启动、配置、工作流和质量门禁 |
| [frontend.md](frontend.md) | naive-ui-admin 模板基线、Vue 3、TypeScript、Naive UI 和前端交互标准 |
| [backend.md](backend.md) | Gin、认证、错误处理、日志和后端测试标准 |
| [database.md](database.md) | SQLite schema、迁移、查询和数据安全标准 |
| [api.md](api.md) | REST API、响应契约、鉴权和错误码标准 |
| [download-path-grouping.md](download-path-grouping.md) | 消息附件与群组/频道范围文件的落盘、媒体组和转发边界 |
| [distribution.md](distribution.md) | Vue 与 Gin 单可执行文件构建和发布标准 |

规则冲突时先修正文档或实现中的错误，再继续开发；不要默许两者长期不一致。

前端直接基于 [jekip/naive-ui-admin](https://github.com/jekip/naive-ui-admin) 模板核心开发，不再维护另一套自定义管理面板框架。上游采用 MIT License；复用或发布其代码时必须保留原版权和许可声明。
