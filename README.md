# T-Get

T-Get 是一个基于 Vue 3 与 Gin 的 Telegram 桌面管理工具，用于下载消息直链视频，以及群组或频道指定范围内的文件。

最终发布目标是将 Vue 静态资源嵌入 Gin，交付单个可执行文件；首次运行后由程序在外部创建可变的 SQLite 数据文件。

## 当前功能

- 管理员登录与受保护路由
- Telegram 用户账号扫码、验证码与二步验证登录
- 下载任务面板支持消息直链和群组/频道两种模式
- 单次提交 `1..100` 条消息直链，可选探测媒体组；也可按时间或消息 ID 范围下载群组/频道文件及频道讨论区附件
- 可调并发、单任务下载限速、任务统计、下载进度、分类日志与 SSE 实时输出
- 跟随系统的亮色/暗色主题，可手动切换并保留选择
- 本地 SQLite 数据库、JWT 管理员会话和桌面管理控制台

## 技术栈

- 前端：直接基于 [jekip/naive-ui-admin](https://github.com/jekip/naive-ui-admin) 模板核心，使用 Vue 3、TypeScript、Vite、Naive UI、Pinia、Vue Router 和 Axios
- 后端：Go、Gin、gotd、JWT、SQLite

管理端基于 `naive-ui-admin` 的布局与基础设施，业务页面为仪表盘、下载任务、任务日志和系统设置。第三方版权与许可声明见 [web/public/THIRD_PARTY_LICENSES.md](web/public/THIRD_PARTY_LICENSES.md)。

## 项目结构

```text
T-Get/
├── docs/    # 开发文档与工程标准
├── server/  # Gin API
└── web/     # Vue 3 管理端
```

## 开发文档

环境配置、启动方式和全部开发标准见 [docs/README.md](docs/README.md)。
