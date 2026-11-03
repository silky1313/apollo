# 前端接入 React Router + 设置页占位（计划 A）

## 决定

| 项 | 决定 |
| --- | --- |
| 框架 | 前端是 React，不是 Vue；不用 Vue Router，用 React 对应的 `react-router-dom` |
| 依赖 | `react-router-dom@^6.28.0` 已在 `web/package.json`，零引用，不新增依赖 |
| 模式 | `BrowserRouter`（不用 HashRouter）；nginx 已有 `try_files ... /index.html` 回退，不改部署、不改后端 |
| 范围 | 只做路由化 + `/settings` 占位页 |

## 路由表

| 路由 | 页面 | 说明 |
| --- | --- | --- |
| `/` | → `/videos` | `Navigate replace` |
| `/login` | `LoginPage` | 未登录访问任意路由跳此页 |
| `/videos` | `VideoPage` | collection 列表 |
| `/videos/:collection/*` | `VideoPage` | 目录浏览，`*` 为目录相对路径，空为 collection 根 |
| `/play/:collection/*` | `VideoPlayer` | `*` 为文件相对路径 |
| `/agent` | `AgentPage` | 无选中对话，沿用现有默认行为（首个/新建） |
| `/agent/:chatId` | `AgentPage` | 取代现有 `?chat=<id>` |
| `/settings` | `SettingsPage` | 占位页，不拆子路由，不调 API、不放假 CRUD |
| `*` | → `/videos` | 未知路由回首页 |

受保护路由共用一个布局（`Sidebar + <Outlet/>`），登录校验仍走现有 `fetchMe` + `useAuthStore`。

## 改造点

| 文件 | 改造 |
| --- | --- |
| `web/src/main.tsx` | 外层包 `<BrowserRouter>` |
| `web/src/App.tsx` | `renderContent()` 的 `switch(section)` + `video` 本地 state 改为 `<Routes>` 嵌套布局；删除 `?chat` 检测 effect |
| `web/src/components/Sidebar.tsx` | 按钮 `setSection` 改 `NavLink`（`isActive` 高亮）；新增「设置」入口指向 `/settings`；删除 `onNavigate` prop |
| `web/src/pages/VideoPage.tsx` | `collection/path` 本地 state 改从 `useParams` 派生，参数变化时 `useEffect` 加载；点视频 `navigate('/play/...')`，删除 `onPlayVideo` prop 和渲染期 `if (!initialized)` hack |
| `web/src/pages/VideoPlayer.tsx` | props `collection/path/onBack` 改 `useParams`；返回用 `navigate(-1)`，无历史时回落到对应 collection 目录 |
| `web/src/pages/AgentPage.tsx` | 删除 `selectChatUrl` 手写 `history.replaceState`，对话切换改 `navigate('/agent/<id>')`；初始化从 `chatId` 参数读选中对话 |
| `web/src/store/index.ts`、`web/src/types/index.ts` | 删除 `useNavStore` 和 `NavSection` 类型；`signedOut` 里去掉 `setSection('video')` |
| 新增 `web/src/pages/SettingsPage.tsx` | 占位页 |

## 约束

- collection 名和路径含空格、中文、斜杠：拼 URL 时逐段 `encodeURIComponent`，`*` 按 `/` 切分后逐段编码，不整串拼接裸路径。
- 旧链接 `?chat=<id>` 不再兼容，统一走 `/agent/:chatId`（内部应用，无外部存量链接）。

## 实施顺序

1. `main.tsx` + `App.tsx` 接入 Router 和布局路由，页面先按现有 props 适配，保证可构建。
2. `Sidebar` 改 `NavLink` 并加设置入口。
3. `VideoPage`、`VideoPlayer` 改参数驱动。
4. `AgentPage` 改 `chatId` 参数驱动，删除 `?chat` 相关代码。
5. 新增 `SettingsPage` 占位页。
6. 删除 `useNavStore`、`NavSection` 等残留，构建验证。
7. 按「验收」更新 E2E 并运行。

## 验收

- 更新 `test/e2e/test/`：新增经 nginx（`baseURL`）直接请求新路由的用例，含 `/videos`、带中文与多层目录的 `/videos/:collection/*`、`/play/:collection/*`、`/agent`、`/agent/<chatId>`、`/settings`，断言返回 `200` 且为 SPA 的 `index.html`（不 404）；原有 auth/media/history/agent 用例保持不变。
- `E2E_AGENT=0 make e2e-dev` 全部通过即验收通过，不再单独列人工点检项。
