# 聊天记录

正文是 Agent 上的一份 JSONL，聊天页是 MySQL 的 `chats` 一行，两者都由 Agent 管理。浏览器只留当前打开的页，刷新后重新拉取。

Web 网关把 `/api/agent/**` 直接转给 Agent。Agent 把登录 Cookie 交给 Server 的内部鉴权接口取得 `userId`，客户端不提交 `userId`。

## 一次询问

用户 42 在页 `6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0` 发送「有没有诺兰的片子」。还没有页时，浏览器先 `POST /api/agent/chats`，Agent 插入一行并返回 `id`。

1. 浏览器画出用户句和一条空的助手消息，`POST /api/agent/chats/:id/messages`，体只有 `{ "content" }`。登录态在 Cookie 里。
2. Agent 调 Server 的 `/internal/auth/verify` 验证 Cookie，取得用户 42。
3. Agent 获取该 Chat 的执行锁并确认归属。标题为空时写入正文前 40 个字符，然后打开 `/data/sessions/42/6f1c0a2e-3b44-4d1a-9e77-0c5a8b2d11f0.jsonl`。
4. 没有文件就先写 `session` 头，调用模型前追加 `user`。上下文是文件里的 `user`、`assistant`、`toolResult`，系统提示不进文件。
5. 模型需要片库或观影记录时，Agent 写入 `toolCall`，再调用 Server 的 `/internal/agent/videos/search` 或 `/internal/agent/history`，随后写入 `toolResult`。
6. 最终助手消息写入文件后，Agent 输出 `data: [DONE]` 并更新 `updated_at`。连接中断时不更新。

中断后文件里有用户消息，没有半条助手消息。

## 打开

浏览器 `GET /api/agent/chats/:id`。Agent 鉴权并确认归属后，只返回有正文的 `user` / `assistant`。纯工具调用和 `toolResult` 留在文件里，文件不存在时返回 `[]`。

上一节那次询问打开后是：

```json
[
  {"role":"user","content":"有没有诺兰的片子"},
  {"role":"assistant","content":"库里有《盗梦空间》。"}
]
```

## 文件

`{SESSION_DIR}/{userId}/{chatId}.jsonl`。一行一个 JSON，只追加。`chatId` 是 Agent 生成的 UUID。`message` 原样保存 pi 的 `UserMessage`、`AssistantMessage`、`ToolResultMessage`。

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
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_user_updated (user_id, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

## 接口

```
POST   /api/agent/chats                  建页
GET    /api/agent/chats                  当前用户，updated_at 倒序
GET    /api/agent/chats/:id              页面消息
DELETE /api/agent/chats/:id              先删数据库行，再删文件
POST   /api/agent/chats/:id/messages     { "content" }，响应为 SSE
```

```
POST   /internal/auth/verify              验证登录 Cookie，返回 userId
GET    /internal/agent/videos/search      搜索片库
GET    /internal/agent/history            读取观影记录
```

删除时先删数据库行，再删 JSONL。文件删除失败只留下不可访问的孤儿文件并记录错误。流式进行中不允许删除。

## 页面

AI 推荐页左侧是聊天列表和「新对话」。进入时拉列表，有记录则打开最近一条。没有当前页时，发送先建页再发。退出清掉内存里的当前页。
