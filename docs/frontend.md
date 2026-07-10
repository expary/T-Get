# 前端开发标准

## 1. 技术栈与基本约束

- 使用 Vue 3、Vite 和 TypeScript，组件统一采用 `<script setup lang="ts">` 与 Composition API。
- `tsconfig.json` 保持 `strict`、`noUnusedLocals`、`noUnusedParameters` 开启；禁止用 `any` 绕过类型检查。
- UI 组件库使用 Element Plus。Vue 3 不使用旧版 Element UI，也不重复封装 Element Plus 已提供的基础组件。
- 全局状态使用 Pinia，路由使用 Vue Router，请求使用项目统一的 Axios 实例，图标使用 `lucide-vue-next`。
- 优先复用 Vue、浏览器原生能力和已安装依赖；未经评估不增加新依赖。

## 2. 目录与模块边界

当前功能较少，保持现有扁平结构：

```text
web/src/
├── api.ts              # API 实例、数据类型和请求函数
├── router.ts           # 路由表与全局守卫
├── stores/             # Pinia 状态
├── layout/             # 页面布局
├── views/              # 路由页面
├── App.vue
├── main.ts
└── styles.css          # 全局样式与设计变量
```

仅当某个业务域出现多个页面、接口和专用组件时，才按业务拆为同名目录，例如 `views/users/`、`api/users.ts`、`components/users/`。共享两处以上且具有独立职责的 UI 才进入 `components/`；不要为单次使用创建抽象。

## 3. 命名与组件编写

- Vue 组件和文件使用 PascalCase：`AdminLayout.vue`、`LoginView.vue`；路由页面以 `View` 结尾，布局以 `Layout` 结尾。
- TypeScript 变量、函数使用 camelCase；类型和接口使用 PascalCase；常量仅在真正不可变且跨作用域使用时采用 UPPER_SNAKE_CASE。
- 布尔值使用 `is`、`has`、`can` 前缀，如 `isLoading`；事件处理函数使用 `handle` 前缀；请求函数使用动作动词，如 `getHealth`、`login`。
- Props、emits 和 API 返回值必须有明确类型；模板中避免复杂表达式，派生值放入 `computed`。
- 页面负责组织流程，Pinia 负责跨页面共享状态，API 文件负责网络边界；不要把仅供单个组件使用的状态放入 Pinia。

## 4. Element Plus 与交互

- 表单、按钮、表格、分页、弹窗、菜单、提示、加载和结果反馈必须优先使用对应的 `el-*` 组件；只有 Element Plus 无法满足明确需求时才编写自定义组件。
- 表单使用 `el-form`、`FormRules` 和 `validate()`，前端校验用于即时反馈，后端仍负责最终校验。提交期间禁用重复操作并显示 `loading`，在 `finally` 中恢复状态。
- 所有异步页面都必须覆盖加载、空数据、错误和成功状态。加载使用 `el-skeleton` 或组件自带 loading，空数据使用 `el-empty`，错误使用 `el-result` 或 `ElMessage`，并在可恢复时提供重试。
- 创建、编辑成功使用简短反馈；删除、覆盖等不可逆操作执行前必须用 `ElMessageBox.confirm` 二次确认，确认按钮明确写出动作。
- 不嵌套无意义卡片；操作按钮使用语义明确的 Element Plus 类型，危险操作使用 `danger`。

## 5. API、类型与认证

- 所有请求通过 `api.ts` 中的 Axios 实例发送，统一使用 `/api/v1`、超时、认证头和响应拦截器；组件内不得直接创建 Axios 实例。
- 生产请求必须保持 `/api/v1` 相对路径，不得硬编码后端域名或端口；开发环境差异只由 Vite proxy 处理，以便前端资源嵌入 Gin 后同源运行。
- 按后端响应声明 `ApiResponse<T>` 和具体数据类型，函数返回业务数据类型，不向页面泄漏未处理的 Axios 响应。错误统一转换为可展示的 `Error`。
- token 使用现有键 `t-get.token` 存入 `localStorage`，请求拦截器统一附加 `Authorization: Bearer <token>`；业务代码不得自行拼接认证头。
- 收到 HTTP 401 时统一清除 token，并跳转 `/login`，保留当前站内路径作为 `redirect`；不得把 token 写入 URL、日志或错误提示。

## 6. 状态与路由

- Pinia store 使用组合式写法，暴露完成业务动作所需的最小状态和方法；认证状态统一由 `useAuthStore` 管理。
- 页面路由默认懒加载；公共页面通过 `meta.public` 明确标记，其余页面默认需要登录。
- 全局路由守卫负责：阻止未登录用户访问受保护页面、恢复当前用户、认证失效时退出并返回登录页、已登录用户离开登录页。
- 登录后的 `redirect` 只接受以 `/` 开头的站内路径，避免外部重定向。

## 7. 样式、桌面端与可访问性

- 样式类采用 BEM：`block`、`block__element`、`block--modifier`；组件样式默认 `scoped`，全局重置和公共变量放在 `styles.css`。
- 颜色、边框、文字和状态色优先使用 Element Plus CSS 变量，如 `--el-text-color-primary`、`--el-border-color-lighter`，避免散落的重复色值。
- 间距采用 4px 基准倍数；卡片、按钮和面板圆角不超过 8px，除头像、圆形图标按钮等本身为圆形的控件。
- 图标统一使用 `lucide-vue-next`。仅图标按钮必须有 `aria-label`，含义不直观时使用 `el-tooltip`；纯装饰图标添加 `aria-hidden="true"`。
- 本项目只开发桌面管理端，页面最小宽度为 1024px；不编写移动端断点、抽屉导航或触摸端适配。桌面端仍需避免文字溢出和控件重叠。

## 8. 质量门禁

提交前在 `web/` 目录执行：

```bash
npm run typecheck
npm run build
```

两条命令必须通过；不得通过关闭 TypeScript 严格规则或提交未使用代码来规避错误。涉及登录、路由、表单或异步状态的改动，还需手动验证成功、失败和刷新后的行为。

发布时前端构建产物由 Go `embed` 打包，不要求目标机器安装 Node.js。生成目录、SPA fallback 和缓存规则遵循 [单文件发布标准](distribution.md)。
