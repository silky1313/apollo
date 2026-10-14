# 聊天记录

正文是 agent 上的一份 JSONL。聊天页是 MySQL 的 `chats` 一行。浏览器只留当前打开的页，刷新后重新拉取。

agent 读写文件，不连 MySQL。Go 读写 `chats`，不解析 JSONL。浏览器只跟 Go 说话。传输改掉 `plan/agent.md` 里的 `/api/agent/movie/chat` 和请求体 `messages`。工具和提示词仍按那份。

## 一次询问

用户 42 在页 `6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0` 发送「有没有诺兰的片子」。还没有页时，浏览器先 `POST /api/agent/chats`，Go 只插入一行并返回 `id`，不叫 agent。

1. 浏览器画出用户句和一条空的助手消息，`POST /api/agent/chats/:id/messages`，体只有 `{ "content" }`。登录态在 Cookie 里。
2. Go 认出用户 42，确认这行属于他，否则 404。标题为空则写成这句去掉首尾空白后的前 40 个字符，并更新 `updated_at`。然后 `POST /v1/movie/chats/:id/messages`，体是 `{ "userId": 42, "content" }`。请求体一次发完。
3. agent 打开 `/data/sessions/42/6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0.jsonl`。路径必须仍在 `SESSION_DIR` 下，头上的 `id` 必须等于 `chatId`。这个 `chatId` 已有一轮在跑则 409。没有文件就先写 `session` 头。调用模型之前追加这条 `user`。上下文是文件里已有的 `user`、`assistant`、`toolResult`。系统提示当场重拼，不进文件。
4. 模型要查片库或观影记录时，agent 在 `message_end` 把 `toolCall` 写入文件，再调 Go 现有的 `/internal/agent/videos/search` 或 `/internal/agent/history`。Go 验口令后返回 JSON，agent 写入 `toolResult`，然后继续问模型。正文增量只写成 `data: {"content":"..."}`，不落盘。
5. 最后一条助手正文在 `message_end` 写入文件，然后写 `data: [DONE]` 并关闭响应。文件先写完。
6. Go 把 SSE 原样转回浏览器。浏览器把每个 `content` 追加到那条助手消息上，读到 `[DONE]` 停止。Go 读到 `[DONE]` 再更新一次 `updated_at`。连接先断、没有 `[DONE]`，不更新。

中断后文件里有用户消息，没有半条助手消息。

## 打开

浏览器 `GET /api/agent/chats/:id`。Go 确认归属后请求 `GET /v1/movie/chats/:id/messages?userId=42`。agent 只返回有正文的 `user` / `assistant`。纯工具调用和 `toolResult` 留在文件里。文件不存在时返回 `[]`。

上一节那次询问打开后是：

```json
[
  {"role":"user","content":"有没有诺兰的片子"},
  {"role":"assistant","content":"库里有《盗梦空间》。"}
]
```

## 文件

`{SESSION_DIR}/{userId}/{chatId}.jsonl`。一行一个 JSON，只追加。`chatId` 是 Go 生成的 UUID。`message` 原样保存 pi 的 `UserMessage`、`AssistantMessage`、`ToolResultMessage`。

卷 `session-data` 挂到 agent 的 `/data/sessions`。本地默认 `./data/sessions`。

首行 `version` 是这份 JSONL 的格式版本，当前为 1。以后改行结构时用它识别旧文件。`parentId` 指向上一条，按文件顺序回放。

```json
{"type":"session","version":1,"id":"6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0","timestamp":"2026-10-14T14:00:00.000Z"}
{"type":"message","id":"7c2a9e10-0001-4000-8000-000000000001","parentId":null,"timestamp":"2026-10-14T14:00:01.000Z","message":{"role":"user","content":"有没有诺兰的片子","timestamp":1728914401000}}
{"type":"message","id":"7c2a9e10-0002-4000-8000-000000000002","parentId":"7c2a9e10-0001-4000-8000-000000000001","timestamp":"2026-10-14T14:00:02.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_1","name":"search_videos","arguments":{"query":"诺兰"}}],"api":"openai-completions","provider":"apollo","model":"deepseek-chat","stopReason":"toolUse","usage":{"input":820,"output":24,"cacheRead":0,"cacheWrite":0,"totalTokens":844,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"total":0}},"timestamp":1728914402000}}
{"type":"message","id":"7c2a9e10-0003-4000-8000-000000000003","parentId":"7c2a9e10-0002-4000-8000-000000000002","timestamp":"2026-10-14T14:00:02.200Z","message":{"role":"toolResult","toolCallId":"call_1","toolName":"search_videos","content":[{"type":"text","text":"[{\"folder\":\"电影\",\"path\":\"电影/盗梦空间.mkv\",\"name\":\"盗梦空间.mkv\",\"size\":2147483648}]"}],"isError":false,"timestamp":1728914402200}}
{"type":"message","id":"7c2a9e10-0004-4000-8000-000000000004","parentId":"7c2a9e10-0003-4000-8000-000000000003","timestamp":"2026-10-14T14:00:03.000Z","message":{"role":"assistant","content":[{"type":"text","text":"库里有《盗梦空间》。"}],"api":"openai-completions","provider":"apollo","model":"deepseek-chat","stopReason":"stop","usage":{"input":1104,"output":18,"cacheRead":0,"cacheWrite":0,"totalTokens":1122,"cost":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"total":0}},"timestamp":1728914403000}}
```

| 行 | 何时写 |
|---|---|
| `session` | 该聊天第一次发消息，文件尚不存在 |
| `user` | 调用模型之前 |
| `assistant` | 这条助手消息结束时 |
| `toolResult` | 工具返回时 |

## 表

`chats` 是聊天页，不是登录会话。登录仍用 JWT。空标题在列表里显示「新对话」。

```sql
CREATE TABLE chats (
  id         CHAR(36)        NOT NULL,
  user_id    BIGINT UNSIGNED NOT NULL,
  title      VARCHAR(80)     NOT NULL DEFAULT '',
  created_at DATETIME(3)     NOT NULL,
  updated_at DATETIME(3)     NOT NULL,
  PRIMARY KEY (id),
  KEY idx_user_updated (user_id, updated_at),
  CONSTRAINT fk_chats_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

## 接口

```
POST   /api/agent/chats                  建页
GET    /api/agent/chats                  当前用户，updated_at 倒序
GET    /api/agent/chats/:id              页面消息
DELETE /api/agent/chats/:id              先删文件，再删行
POST   /api/agent/chats/:id/messages     { "content" }，响应为 SSE
```

```
POST   /v1/movie/chats/:id/messages      { "userId", "content" }
GET    /v1/movie/chats/:id/messages?userId=
DELETE /v1/movie/chats/:id?userId=       文件不存在也成功
```

删除时文件已去掉但删行失败，留下空页，再删一次即可。流式进行中不允许删除。

## 页面

AI 推荐页左侧是聊天列表和「新对话」。进入时拉列表，有记录则打开最近一条。没有当前页时，发送先建页再发。退出清掉内存里的当前页。

## 实现顺序

1. 迁移、`chats` 仓储、agent 的 JSONL 读写。
2. 上述接口替换现有单次对话。Compose 与 e2e 挂上 `SESSION_DIR`。
3. 推荐页改为列表加打开记录。
