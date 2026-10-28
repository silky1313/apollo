# Chat 消息持久化与 AgentJob 编排

## 目标架构

```text
server
  └── handler/chat
        └── ChatService
              ├── ChatRepository
              ├── ChatMessageRepository
              └── AgentJobManager
                    ├── AgentRequestQueue
                    └── AgentJob
                          ├── ChatRepository
                          ├── ChatMessageRepository
                          ├── AgentFactory
                          └── tools
```

推荐目录：

```text
src/
├── server/server.ts
├── handler/chat.ts
├── handler/sse.ts
├── service/chat.ts
├── harness/agent-job-manager.ts
├── harness/agent-request-queue.ts
├── harness/agent-job.ts
├── harness/agent-factory.ts
├── harness/tool/
├── dao/chat.ts
├── dao/chat-message.ts
└── client/
```

依赖方向为 `server -> handler -> service -> harness/dao`。ChatService 是 Chat 业务入口；Harness 只负责 AgentJob 运行。

## 业务模型

### Chat

持久化会话元数据，不保存消息、Context、Agent 或运行状态。

```sql
CREATE TABLE chats (
  id         CHAR(36)        NOT NULL,
  user_id    BIGINT UNSIGNED NOT NULL,
  title      VARCHAR(80)     NOT NULL DEFAULT '',
  created_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at DATETIME(3)         NULL,
  PRIMARY KEY (id),
  KEY idx_user_deleted_updated (user_id, deleted_at, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

`deleted_at IS NULL` 表示有效 Chat。list、get、send、标题更新和 touch 均只操作有效 Chat。

### ChatMessage

一条 `AgentMessage` 对应一行，只追加，不重写完整 Context。

```sql
CREATE TABLE chat_messages (
  id             BIGINT UNSIGNED   NOT NULL AUTO_INCREMENT,
  parent_id      BIGINT UNSIGNED       NULL,
  user_id        BIGINT UNSIGNED   NOT NULL,
  chat_id        CHAR(36)          NOT NULL,
  format_version SMALLINT UNSIGNED NOT NULL DEFAULT 1,
  payload        JSON              NOT NULL,
  created_at     DATETIME(3)       NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  deleted_at     DATETIME(3)           NULL,
  PRIMARY KEY (id),
  KEY idx_user_chat_deleted_id (user_id, chat_id, deleted_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- `id` 同时作为主键和消息标识，TypeScript 中使用十进制字符串。
- `parent_id` 指向父消息；根消息为 `NULL`。所有消息由此形成树，不单独保存 Branch。
- `payload` 保存完整 `AgentMessage`，其中已经包含 role。
- `deleted_at IS NULL` 表示有效消息，查询和父节点校验只使用有效消息。
- 所有读写同时使用 `user_id + chat_id` 限定所有权。
- 不创建 MySQL 外键，父节点完整性由业务代码校验。
- 直接将 DDL 写入 `infra/mysql/sqls/V1__baseline.sql`；开发、测试数据库重新创建。

### AgentRequest

一次发送消息请求对应一个 AgentRequest，只存在于内存：

- 输入：`userId`、`chatId`、`content`、`parentId`、SSE emit、AbortSignal。
- 保存当前 HTTP 请求的 resolve/reject。
- 等待期间只保存在 AgentRequestQueue 中，不创建 Agent 或 AgentJob。

### AgentJob

AgentRequest 出队时创建一个 AgentJob：

- 持有当前 AgentRequest，完成后 resolve/reject 对应 HTTP 请求。
- 校验 Chat、设置初始标题、加载消息并组装 Context。
- 创建 Agent、注册事件 listener、保存消息并处理取消。
- 完成、失败或取消后释放 Agent。
- 不持久化 AgentJob，不在 Chat 空闲时保留 Agent。

### AgentRequestQueue

AgentJobManager 为有任务的 Chat 临时维护一个 FIFO：

- `pending` 保存等待执行的 AgentRequest。
- 同 Chat 一次只执行一个 AgentRequest。
- 不同 Chat 的 AgentRequest 并行执行。
- 队列只保存等待执行的 AgentRequest，以 `running` 标记是否有 AgentJob 正在执行。
- 不缓存已持久化消息。

## 新增组件

### ChatService

- 实现 create、list、get、send、delete。
- create 只创建 Chat。
- get 调用 `listUITree(userId, chatId)` 返回可见消息树。
- `listUITree` 从 ChatMessageRepository 加载消息，过滤 toolResult/无文本 assistant，并将 parentId 折叠到最近的可见祖先。
- send 将请求交给 AgentJobManager。
- delete 先关闭对应 AgentRequestQueue，再在同一事务中软删除 Chat 及其消息。

### AgentJobManager

- 管理 `userId/chatId -> AgentRequestQueue | ClosingGate`，AgentRequest 出队时创建 AgentJob。
- AgentRequestQueue 负责同 Chat FIFO 和排队取消；运行中取消通过 AgentRequest 的 AbortSignal 传给 AgentJob。
- 每 5 分钟清理一次闲置 AgentRequestQueue。
- 不执行 AgentJob 的业务逻辑，不保存长期 Session、Agent 或消息副本。

### AgentFactory

根据当前分支消息创建新 Agent，并注入模型、System Prompt 和 Tools。Factory 无会话状态。

### ChatMessageRepository

- `list(userId, chatId)`：按 id 升序加载 Chat 的全部有效消息；父消息一定先于子消息，但 Fork 后相邻消息不一定是父子关系。
- `append(userId, chatId, parentId, message)`：插入消息并以字符串返回自增 id。
- `softDelete(userId, chatId, deletedAt)`：设置该 Chat 全部有效消息的 `deleted_at`。

## 主流程

### 1. 创建 Chat

1. 客户端调用 `POST /api/agent/chats` 创建 Chat，响应为 `{ id: chatId }`。
2. `ChatService.create` 插入 Chat，返回 chatId，不创建 AgentRequestQueue。

### 2. 对 Chat 发送消息

1. 新 Chat 使用 `parentId: null`；已有 Chat 先调用 `GET /api/agent/chats/:chatId` 获取消息树，并使用当前末端消息 id 作为 parentId。
2. 客户端调用 `POST /api/agent/chats/:chatId/messages`，请求体为 `{ content, parentId }`。
3. `ChatService.send` 将请求提交给 AgentJobManager。
4. AgentJobManager 将本次发送封装为 AgentRequest，并加入对应 AgentRequestQueue。
5. AgentRequest 出队时，AgentJobManager 创建 AgentJob。
6. AgentJob 校验 Chat 所有权，并检查是否需要设置初始标题。
7. AgentJob 调用 `ChatMessageRepository.list`；parentId 为 null 时 Context 为空，否则从 parentId 回溯到根节点并反转为 Context。
8. AgentJob 通过 AgentFactory 使用 Context 创建 Agent，向 Agent 注册 `message_end` listener，再调用 `agent.prompt(content)`。
9. Agent 在调用模型前发出 user `message_end`。AgentJob 注册的 listener 调用 `ChatMessageRepository.append`，以请求 parentId 写入 user 消息，并将返回的 id 作为父节点游标。
10. user 消息写入完成后 listener 才返回，Agent 随后调用模型。
11. 每次收到 assistant 或 toolResult `message_end`，AgentJob 注册的 listener 都用当前游标作为 `parent_id` 写入；成功后将新 id 更新为游标。
12. assistant 文本增量只发送 SSE，不写数据库；aborted assistant 不写数据库。
13. 最终 assistant 的 `message_end` 写入成功后，`agent.prompt` 才结束。
14. 若任一写入失败，AgentJob 通过当前 HTTP 请求的 SSE 向客户端发送 `error`，不发送 `done`；AgentRequestQueue 进入 broken 并使排队 AgentRequest 失败。
15. 全部写入成功后发送 `done`，其中包含 user message id 和最终 assistant message id；随后更新 Chat 时间并释放 Agent。
16. 队列为空后保持闲置，由 AgentJobManager 的定时任务清理。

服务重启后流程不变，因为 Chat 和消息完全从 MySQL 恢复。

### 3. 同一 Chat 连续发送

1. 第一个 AgentRequest 立即执行，后续 AgentRequest 进入该 Chat 的 FIFO。
2. 前一个 AgentJob 完成消息持久化后，下一个 AgentRequest 才出队并创建 AgentJob。
3. 排队 AgentRequest 已取消时直接返回 aborted，不创建 AgentJob。
4. 当前 AgentRequest 取消时通过 AbortSignal 通知 AgentJob，由 AgentJob 中止其 Agent。

客户端必须为每个排队请求传入明确 parentId；服务端不猜测分支末端。

### 4. 删除 Chat

1. `ChatService.delete` 调用 `AgentJobManager.close`。
2. AgentJobManager 在任何异步等待前安装 ClosingGate，拒绝该 Chat 的新 AgentRequest。
3. AgentJobManager 等待已经接收的 AgentRequest 处理结束。
4. ChatService 开启事务，以同一个 deletedAt 调用 ChatRepository 和 ChatMessageRepository。
5. ChatRepository 按 userId、chatId、`deleted_at IS NULL` 软删除 Chat；更新不到记录时回滚并返回 `chat.not_found`。
6. ChatMessageRepository 按 userId、chatId、`deleted_at IS NULL` 软删除该 Chat 的全部消息。
7. 两次更新提交成功或失败回滚后释放 ClosingGate。

软删除后 list、get、send 均不可见，Chat 和 ChatMessage 记录仍保留。

所有权校验在 AgentRequest 出队并创建 AgentJob 后执行，避免请求先通过校验、再与软删除交错并继续写消息。

### 5. 服务停机

1. AgentJobManager 停止接收新 AgentRequest。
2. 等待所有已接收 AgentRequest 处理完成。
3. 释放 Agent 后再关闭数据库连接。

## 消息持久化约束

- System Prompt 运行时生成，不落库。
- 保存 user、toolResult、非 aborted assistant。
- SSE delta 和 tool execution update 不落库。
- `Agent.subscribe` 支持 async listener；Agent 逐个 await `message_end` listener，user 消息落库完成后才进入模型调用。
- `done` 必须晚于本 AgentJob 全部保留消息落库。
- AgentJob 记录首个 `persistenceError`。后续事件停止写库，禁止 Agent 将 listener 异常转换成普通模型错误后继续发送 `done`。
- 持久化失败时当前 AgentRequestQueue 进入 broken，当前 AgentJob 及排队 AgentRequest 失败；下次请求重新创建队列并从 MySQL 加载。

## 删除旧实现

- 删除 `harness/session/`、SessionManager 和 JSONL 存储。
- 删除 `SessionConfig`、`SESSION_DIR`、TTL、LRU 和 sweep。
- 删除 Compose 中的 session volume 和目录挂载。
- 保留 `harness/tool/`，由 AgentFactory 注入新 Agent。
