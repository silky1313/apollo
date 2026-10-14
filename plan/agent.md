# 电影推荐 Agent

片库很大，对话不再把整份目录和观影记录塞进提示词。agent 用 `@earendil-works/pi-agent-core@1.2.0` 和 `@earendil-works/pi-ai@1.2.0`（npm 最新版）做工具循环，需要时再向 Go 查。模型仍走现在的 OpenAI 兼容接口：`AI_BASE_URL`、`AI_API_KEY`、`AI_MODEL`。

tool 定义在 agent 进程里，`execute` 用 HTTP 调内部接口，不走 gRPC。`userId` 放进这次请求的闭包，不作为 tool 参数交给模型。

```
浏览器 --SSE--> Go /api/agent/chats/:id/messages --SSE--> agent /v1/movie/chats/:id/messages
                                              |
                                              | HTTP + AGENT_INTERNAL_TOKEN
                                              v
                                    Go /internal/agent/...
```

浏览器只跟 Go 说话，请求体只有 `content`。Go 从登录态取出 `user_id` 交给 agent。口令只在两个容器之间，不对返回 401。前端 SSE 不变：`data: {"content":"..."}`，工具过程不转给浏览器。聊天页和 JSONL 见 `plan/chat-session.md`。

## 工具

声明在 agent，扫目录和读观影记录在 server。记录规则见 `plan/watch-history.md`。agent 容器没有片库，也不连 MySQL。`execute` 失败就抛错。

### search_videos

| 参数 | 说明 |
|------|------|
| `query` | 文件名子串，大小写不敏感，至少 1 个字符 |
| `limit` | 可选，默认 20，最大 30 |

递归已配置的分类目录，跳过 `.` 开头的文件和目录，只保留 `mp4`、`mkv`、`avi`、`webm`、`flv`、`mov`。命中后返回 `folder`、`path`、`name`、`size`，没有命中返回空列表。走到上限就停。不接受绝对路径。文件浏览接口仍一层层列。

`GET /internal/agent/videos/search`

### get_watch_history

没有参数。分类与 `plan/watch-history.md` 相同：正在看、已看完、点开未看。不存在的 path 丢掉。上限仍是 30 / 50 / 20。

`GET /internal/agent/history`

## 提示词

只写角色和用工具的规则。推荐或问看过什么时先查观影记录；问库里有没有某部片子时先搜索。正在看的可以说出上次位置。已看完的不主动再推荐。点开未看不算看过。查不到就直说。

## 实现顺序

1. Go 内部接口和搜索单测（递归、上限、不能逃出配置目录）。
2. agent 接入 pi，无工具时 SSE 与现在一致。
3. 接上两个 tool，去掉 `context` 和 `buildVideoContext`。
