# TMDB 工具

对应 `docs/todo.md`。Agent 通过 TMDB 官方 v3 API 查询影片评分、演职员、简介并推荐片库外影片。片库外推荐保持纯文本，不出播放卡片。

## 1. 范围与取舍

- 只改 `agent-server`、部署环境配置与 Web 工具标签；不改 `video-server`，不建数据库表，不做本地缓存。
- TMDB 为唯一影视数据主源，暂不接入豆瓣。
- Client 层直接裁剪 TMDB 原始响应，不向模型返回海报、剧照等图片 URL。
- 前端播放卡片仅由 `searchHitsFromMessages` 解析 `search_videos` 结果生成，TMDB 工具结果不触发播放卡片。

## 2. 配置

在 `agent-server/packages/server/src/config/config.ts` 新增 `TmdbConfig` 子结构：

- `TMDB_API_KEY`：只放 `.env.local`，不进仓库。为空时不创建 `TmdbClient`，不向 Agent 注册 TMDB 工具，服务照常启动。
- 鉴权兼容两种凭据：含 `.` 的 TMDB API Read Access Token 走 `Authorization: Bearer`；其余按 v3 API Key 走查询参数 `api_key`。
- `TMDB_BASE_URL`：放 `.env`，默认 `https://api.themoviedb.org/3`，便于国内网络配置反代。
- `TMDB_LANGUAGE`：放 `.env`，默认 `zh-CN`。
- 单次请求超时默认 `10000ms`，并与工具执行的 `AbortSignal` 合并，对话取消时立即中止外部请求。
- `docker-compose.yml` 的 `agent-server` 透传 `TMDB_API_KEY`、`TMDB_BASE_URL`、`TMDB_LANGUAGE`。代理复用现有 `AGENT_NODE_USE_ENV_PROXY` / `AGENT_HTTPS_PROXY`。

## 3. 工具设计

在 `agent-server/packages/server/src/harness/tool/tmdb.ts` 提供三个只读工具：

| 工具 | 参数 | TMDB 端点 | 返回字段（裁剪后） |
| --- | --- | --- | --- |
| `tmdb_search` | `query`、`mediaType`（`multi`/`movie`/`tv`，默认 `multi`）、`year?`、`limit?`（默认 8，上限 15） | `/search/{mediaType}` | `id`、`mediaType`、`title`、`originalTitle`、`year`、`rating`、`voteCount`、`overview` |
| `tmdb_details` | `mediaType`（`movie`/`tv`）、`id` | `/{mediaType}/{id}?append_to_response=credits,recommendations` | `id`、`mediaType`、`title`、`originalTitle`、`year`、`rating`、`voteCount`、`genres`、`runtime`（或 `seasons`/`episodes`）、`overview`、`directors`/`creators`、`cast`、`recommendations` |
| `tmdb_discover` | `mediaType`（`movie`/`tv`）、`genre?`、`yearFrom?`、`yearTo?`、`minRating?`、`minVotes?`（默认 200）、`sortBy?`（`popularity`/`rating`/`release_date`）、`limit?`（默认 8，上限 15） | `/discover/{mediaType}` | 同 `tmdb_search` |

细节约定：

- `tmdb_search` 使用 `multi` 时过滤 `media_type === "person"`，只保留电影和剧集。
- `tmdb_details` 的 `cast` 最多保留前 8 位主演，`recommendations` 最多保留前 6 部关联影片。
- `tmdb_discover` 内建 TMDB 电影/剧集常见中英文类型名到 Genre ID 的映射表，未命中时报错提示可用类型，不让模型猜数字 ID。
- 上游返回 `401`、`404`、`429` 或超时时，抛出简洁错误信息交由工具结果返回，不中断主进程。

## 4. Prompt 与前端

`moviePrompt`（`agent-factory.ts`）仅在启用 TMDB 工具时追加规则：

- 回答影片评分、导演、主演、年份、简介或需要推荐片库外影片时，优先调用 TMDB 工具。
- 评分与演职员信息须以 TMDB 工具结果为准，不凭记忆编造。
- 推荐影片后继续调用 `search_videos` 检查本地片库；命中则说明可播，未命中则仅以文字推荐。

`web/src/components/AgentMessage.tsx` 的 `toolLabels` 补充：

- `tmdb_search`：`查询 TMDB`
- `tmdb_details`：`获取影片详情`
- `tmdb_discover`：`发现影片`

## 5. 代码落点

- `agent-server/packages/server/src/config/config.ts`：`TmdbConfig` 与环境变量加载
- `agent-server/packages/server/src/client/tmdb.ts`：`TmdbClient` 接口与 `HTTPTmdbClient`（注入 `fetch`）
- `agent-server/packages/server/src/harness/tool/tmdb.ts`、`index.ts`：工具定义与条件注册
- `agent-server/packages/server/src/harness/agent-factory.ts`、`server/server.ts`：依赖注入与 Prompt 条件拼接
- `docker-compose.yml`、`.env`：环境变量透传与默认值
- `web/src/components/AgentMessage.tsx`：工具状态中文标签

## 6. 测试

1. `agent-server` 单测（mock `fetch`，不依赖外网）：
   - `config`：缺省值、自定义 `TMDB_BASE_URL` / `TMDB_LANGUAGE`、无 `TMDB_API_KEY` 时不启用。
   - `HTTPTmdbClient`：Bearer Token 与 v3 `api_key` 两种鉴权、字段裁剪、`multi` 过滤人物、`credits` 与 `recommendations` 截断、中英文类型名映射、超时与 HTTP 错误处理。
   - `createMovieTools`：有 `TmdbClient` 时注册 3 个 TMDB 工具；无 `TmdbClient` 时不注册。
2. 端到端测试（`test/e2e/test/agent_test.go`）：
   - 仅在配置 `TMDB_API_KEY` 且 `E2E_AGENT != 0` 时运行。
   - 询问具体影片的导演与评分，断言调用了 `tmdb_search` / `tmdb_details` 且成功。
   - 要求推荐片库外同类型影片，断言调用了 TMDB 工具与 `search_videos`，且片库外影片不产生播放卡片。

## 7. 实施顺序

1. 在 `config.ts` 增加 `TmdbConfig`，并在 `.env` 与 `docker-compose.yml` 透传环境变量。
2. 实现 `client/tmdb.ts` 及响应裁剪、类型映射与单测。
3. 实现 `harness/tool/tmdb.ts`，在 `tool/index.ts`、`agent-factory.ts`、`server.ts` 接入条件注册与 Prompt，并补工具单测。
4. 更新 `web/src/components/AgentMessage.tsx` 的 `toolLabels`。
5. 补充 `test/e2e/test/agent_test.go` 用例并在配置 `TMDB_API_KEY` 后验证。
