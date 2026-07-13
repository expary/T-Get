# 前端开发标准

## 1. 技术栈与基本约束

- 使用 Vue 3、Vite 和 TypeScript，组件统一采用 `<script setup lang="ts">` 与 Composition API。
- `tsconfig.json` 保持 `strict`、`noUnusedLocals`、`noUnusedParameters` 开启；禁止用 `any` 绕过类型检查。
- 前端直接以 [jekip/naive-ui-admin](https://github.com/jekip/naive-ui-admin) 模板核心为基线，沿用其 Application Provider、布局、菜单、Header、面包屑、TagsView、MainView 和 Naive UI 组件约定；T-Get 自行维护业务路由、认证守卫和 API 集成，不得在模板外再维护一套平行的管理面板框架。
- 上游演示页面、Mock 数据、权限示例和无关依赖不引入 T-Get；对应位置只保留仪表盘、任务中心、任务日志、系统设置及其真实 API 集成。
- `naive-ui-admin` 采用 MIT License。复用的源代码和发布物必须保留上游版权与许可声明，不得删除已有署名。
- 全局状态使用 Pinia，路由使用 Vue Router，请求使用项目统一的 Axios 实例，图标使用 `lucide-vue-next`。
- 优先复用 Vue、浏览器原生能力和已安装依赖；未经评估不增加新依赖。

## 2. 目录与模块边界

目录与模块边界以 `naive-ui-admin` 模板核心为准；T-Get 业务代码放入对应模块，不重新压平为另一套结构：

```text
web/src/
├── components/Application/  # 模板全局 Provider
├── config/                  # 模板站点配置
├── layout/                  # 模板 Layout 及 Logo、Menu、Header、TagsView、Main 组件
├── stores/                  # T-Get Pinia 状态
├── views/                   # T-Get 路由页面
├── api.ts                   # API 实例、数据类型和请求函数
├── router.ts                # 路由表与全局守卫
├── styles.css               # 主题变量与全局样式
├── App.vue
└── main.ts
```

当前受保护页面固定为仪表盘、任务中心、任务日志和系统设置。任务中心直接提供新建任务面板，任务列表、分类状态和实时输出统一放在任务日志页。

仅当某个业务域出现多个页面、接口和专用组件时，才按业务拆为同名目录，例如 `views/users/`、`api/users.ts`、`components/users/`。共享两处以上且具有独立职责的 UI 才进入 `components/`；不要为单次使用创建抽象。

## 3. 命名与组件编写

- Vue 组件和文件使用 PascalCase，如 `LoginView.vue`；T-Get 路由页面以 `View` 结尾，模板布局组件保留上游目录命名。
- TypeScript 变量、函数使用 camelCase；类型和接口使用 PascalCase；常量仅在真正不可变且跨作用域使用时采用 UPPER_SNAKE_CASE。
- 布尔值使用 `is`、`has`、`can` 前缀，如 `isLoading`；事件处理函数使用 `handle` 前缀；请求函数使用动作动词，如 `getHealth`、`login`。
- Props、emits 和 API 返回值必须有明确类型；模板中避免复杂表达式，派生值放入 `computed`。
- 页面负责组织流程，Pinia 负责跨页面共享状态，API 文件负责网络边界；不要把仅供单个组件使用的状态放入 Pinia。

## 4. Naive UI 与管理端交互

- 表单、按钮、表格、分页、弹窗、菜单、提示、加载和结果反馈必须优先使用 Naive UI 对应组件；所有页面显式导入 `N*` 组件，模板标签按文件既有风格使用 PascalCase 或 `n-*` 写法。只有 Naive UI 无法满足明确需求时才编写自定义组件。
- 表单使用 `NForm`、`FormRules` 和 `FormInst.validate()`，前端校验用于即时反馈，后端仍负责最终校验。提交期间禁用重复操作并显示 `loading`，在 `finally` 中恢复状态。
- 所有异步页面都必须覆盖加载、空数据、错误和成功状态。加载使用 `NSkeleton` 或组件自带 loading，空数据使用 `NEmpty`，错误使用 `NResult` 或 `useMessage()`，并在可恢复时提供重试。
- 创建、编辑成功使用简短反馈；删除、覆盖等不可逆操作执行前必须通过 `useDialog()` 二次确认，并明确配置确认按钮文案。
- 不嵌套无意义卡片；操作按钮使用语义明确的 Naive UI 类型，危险操作使用 `error`。

业务页面沿用以下模板排版，不为每页另造容器体系：

- 仪表盘采用 console 统计卡片和容器响应式 `NGrid`；主内容不足 `960px` 时两列，达到 `960px` 时四列。
- 任务中心使用独立 `NCard` 承载新建任务表单，并用 `NTabs` 提供“消息直链”“群组 / 频道”和“文件转发”三个子页，不显示聊天记录 JSON 入口。
- 消息直链子页使用多行输入一次提交 `1..100` 条带消息 ID 的直链；任意链接无效时不得提交整个批次。“探测媒体组”使用 `NCheckbox` 且默认关闭，开启表示锚点属于媒体组时下载探测到的全部文件附件。
- 群组/频道子页接收不带消息 ID 的目标链接，并用分段单选切换时间范围和消息 ID 范围。时间使用 `NDatePicker` 的日期时间范围并转换为 Unix 秒，ID 使用两个 `NInputNumber`；两种范围都是闭区间，前端必须校验起点不晚于终点。
- “抓取频道讨论组文件”使用 `NCheckbox`；后端仍负责识别目标类型并决定忽略或执行。
- 文件转发子页复用消息直链的多行输入和媒体组探测规则，并要求填写不带消息 ID 的目标用户、群组或频道。静默转发、隐藏原作者和移除媒体说明使用三个独立 `NCheckbox`；页面不展示邀请链接、自动加入、目标主题、计划或置顶控件。
- 任务日志页包含下载与转发任务列表和输出详情，按进行中、等待中、已完成和错误四种状态分类；来源和目标在同一列展示，转发任务不显示下载字节。宽表格只在表格内部横向滚动，日志正文使用固定高度的内部滚动区域，当前任务的日志内容由 SSE 驱动。
- 系统设置采用 24 栅格的 `6/18` 分类布局，左侧使用语义化 `nav` 和固定尺寸的原生按钮切换基础配置与 Telegram 登录。下载/代理/并发/限速与 Telegram API 凭据分别保存，API 凭据不得被手机号校验阻塞。Telegram 登录内部用分段单选切换扫码和手机号模式，二维码使用 `NQrCode`，切换分类时不得销毁尚未保存的表单状态。
- 下载目录输入框可直接编辑，也可打开目录选择器。选择器的地址栏支持输入绝对路径和回车打开，目录树按节点懒加载；路径按接口返回值原样展示和回填，选择后仍需点击“保存通用设置”。
- 同时运行任务数使用 `NInputNumber`，范围 `1..8`；该值由现有“同时下载任务数”设置项提交并约束下载、转发及历史兼容任务。下载限速在界面以 MB/s 编辑，`0` 表示不限速，提交时转换为后端使用的 bytes/s，最大 1024 MB/s；转发不应用下载限速。

## 5. API、类型与认证

- 所有请求通过 `api.ts` 中的 Axios 实例发送，统一使用 `/api/v1`、超时、认证头和响应拦截器；组件内不得直接创建 Axios 实例。
- 生产请求必须保持 `/api/v1` 相对路径，不得硬编码后端域名或端口；开发环境差异只由 Vite proxy 处理，以便前端资源嵌入 Gin 后同源运行。
- 按后端响应声明 `ApiResponse<T>` 和具体数据类型，函数返回业务数据类型，不向页面泄漏未处理的 Axios 响应。错误统一转换为可展示的 `Error`。
- token 使用现有键 `t-get.token` 存入 `localStorage`，请求拦截器统一附加 `Authorization: Bearer <token>`；业务代码不得自行拼接认证头。
- 收到 HTTP 401 时统一清除 token，并跳转 `/login`，保留当前站内路径作为 `redirect`；不得把 token 写入 URL、日志或错误提示。
- 实时任务日志使用浏览器流式 `fetch` 请求 SSE，以便继续发送 Bearer token 和 `Last-Event-ID`；不得使用会迫使 token 进入 URL 的原生 `EventSource`。
- 设置响应中的 `apiHash` 始终为空；页面只根据 `hasApiHash` 显示“已配置”，留空保存表示保留旧值，不得缓存或再次展示原值。

## 6. 状态与路由

- Pinia store 使用组合式写法，暴露完成业务动作所需的最小状态和方法；认证状态统一由 `useAuthStore` 管理。
- 页面路由默认懒加载；公共页面通过 `meta.public` 明确标记，其余页面默认需要登录。
- 全局路由守卫负责：阻止未登录用户访问受保护页面、恢复当前用户、认证失效时退出并返回登录页、已登录用户离开登录页。
- 登录后的 `redirect` 只接受以 `/` 开头的站内路径，避免外部重定向。

## 7. 样式、桌面端与可访问性

- 模板核心及基于上游页面改造的适配样式保留 scoped Less 和原有类名；T-Get 新增业务样式使用 scoped CSS 与 BEM：`block`、`block__element`、`block--modifier`。全局重置和项目变量放在 `styles.css`。
- 全局 Naive UI 主题通过 `NConfigProvider` 在亮色与 `darkTheme` 间切换，项目语义色放在 `styles.css` 的 `--app-*` 变量中；模板布局仅在保持上游视觉时保留必要的局部色值，业务组件优先复用前两者。首次访问没有已保存偏好时跟随 `prefers-color-scheme`，并监听系统主题变化；用户通过 Header 手动切换后，将 `light` 或 `dark` 保存到 `localStorage` 的 `t-get-theme`，后续启动优先使用该选择。
- 间距采用 4px 基准倍数；卡片、按钮和面板圆角不超过 8px，除头像、圆形图标按钮等本身为圆形的控件。
- 图标统一使用 `lucide-vue-next`。仅图标按钮必须有 `aria-label`，含义不直观时使用 `NTooltip`；纯装饰图标添加 `aria-hidden="true"`。
- 本项目只开发桌面管理端，页面最小宽度为 1024px；不编写移动端断点、抽屉导航或触摸端适配。桌面端仍需避免文字溢出和控件重叠。
- 桌面侧栏展开宽度为 `200px`，收缩图标栏为 `64px`；收缩必须通过顶部图标按钮控制，并提供 tooltip 和动态 `aria-label`，不得复用为移动端抽屉。
- 仪表盘每 5 秒、日志页每 5 秒静默刷新任务列表、分类计数和状态，日志正文仍由 SSE 驱动。静默刷新不得反复触发整页骨架、清空上一次可用数据或遮挡用户输入。

## 8. 质量门禁

提交前在 `web/` 目录执行：

```bash
npm run typecheck
npm run build
```

两条命令必须通过；不得通过关闭 TypeScript 严格规则或提交未使用代码来规避错误。涉及登录、路由、表单或异步状态的改动，还需手动验证成功、失败和刷新后的行为。

发布时前端构建产物由 Go `embed` 打包，不要求目标机器安装 Node.js。生成目录、SPA fallback 和缓存规则遵循 [单文件发布标准](distribution.md)。
