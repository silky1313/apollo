# Web 国际化

对应 `docs/todo.md`。前端支持中英文切换。README 截图和中英文档在国际化完成后做。

## 1. 范围与取舍

- 只改 `web/`。不改 `video-server`、`agent-server` 的服务端文案。
- 服务端已按 `Accept-Language` 返回中英文错误；前端切换语言后把该请求头改成当前语言。
- 不引入 `i18next` / `react-i18next`。Apollo Web 是小型 Vite SPA，没有 SSR、远程词条和几十个 namespace。
- 借鉴 monorepo 的词条组织方式，不照搬 Next 运行时：
  - 中英文件分离，按页面拆 namespace。
  - 中文是源语言，英文 key 与中文对齐。
  - 组件只通过 `t()` 取文案，不在 JSX 里写死中英文。
- 不做复数规则、不做远程拉取、不做 ICU 富文本。

## 2. 词条文件

目录：

```text
web/src/i18n/
  locales/zh/*.json
  locales/en/*.json
```

namespace 与页面对齐：

| 文件 | 覆盖 |
| --- | --- |
| `common.json` | 导航、通用按钮、加载、重试、语言切换 |
| `login.json` | 登录 / 注册 |
| `library.json` | 片库、目录、搜索 |
| `player.json` | 播放页、字幕 |
| `agent.json` | AI 推荐对话 |
| `settings.json` | 常规设置、媒体目录、观影偏好、播放状态 |
| `api.json` | 前端请求失败时的兜底文案 |

约定：

- key 用点分层级，例如 `login.submit`、`player.resume`。
- 插值用 `{name}`，中英两侧占位符必须一致。
- `zh` 与 `en` 的文件名、key 集合必须相同。
- 缺 key 时回退到中文；中文也没有则显示 key 本身，便于发现漏翻。

## 3. 运行时

- `web/src/i18n/index.ts`：加载全部 JSON，提供 `t(key, vars?)` 和 `useI18n()`。
- 语言状态放现有 zustand，不新建全局 Context 框架。
- 语言值只保留 `zh` | `en`。
- 持久化键：`apollo.locale`。
- 首次进入：本地已保存则用保存值；否则浏览器语言以 `zh` 开头用中文，其余用英文。
- 切换语言后：
  - 更新 `document.documentElement.lang` 为 `zh-CN` 或 `en`。
  - 后续 API 请求的 `Accept-Language` 跟随当前语言。
- 语言切换入口：
  - 登录页右上角。
  - 设置里的常规设置页。

## 4. 组件改造规则

- 用户可见文案全部进 JSON，包括按钮、空状态、aria-label、placeholder、确认框。
- 代码注释、测试夹具、媒体文件名、后端返回的业务数据不翻译。
- `api/index.ts` 的兜底错误走 `api.json`。
- 字幕标签里的「听障」「强制」走 `player.json`。
- 不在组件里写 `locale === 'zh' ? ... : ...`。

## 5. 测试

- `zh` / `en` 同名 JSON 的 key 集合一致。
- 插值占位符两侧一致。
- 切换语言后 `t()` 返回对应文案。
- 现有单测默认中文，字幕标签断言保持中文。

## 6. 实施顺序

1. 撤回当前未完成的 TS 词条草稿，避免半套实现留在仓库。
2. 落地 JSON 词条、`t()`、语言切换和 `Accept-Language`。
3. 按页面替换硬编码文案。
4. 补 key 对齐测试，跑 `npm run build` 与 `npm test`。
5. 浏览器切换中英文，检查登录、片库、播放、AI 推荐、设置页。
6. 国际化完成后再做 README：英文主文档加截图，另附 `README.zh.md`。

## 7. 明确不做

- 不把服务端 `locales/*.yaml` 和前端 JSON 合成一套。
- 不按 monorepo 拆 80+ 个 namespace。
- 不在这次做 README 截图。
