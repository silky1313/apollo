# Agent 聊天职责迁移

## 决定

- `/api/agent/chats/**` 由 Agent 直接提供，Web 网关不再转给 Server。
- Agent 拥有聊天元数据、消息 JSONL、标题、更新时间、忙状态和删除流程。
- Server 只保留账号鉴权、电影、观影记录，以及供 Agent 调用的电影内部接口。
- JWT 密钥只在 Server。Agent 将请求 Cookie 交给 Server 内部鉴权接口，取得可信 `userId`。
- 客户端不能提交 `userId`。Agent 的所有查询都必须同时限定 `chatId` 和登录用户。
- `chats` 表继续使用 MySQL，运行时只由 Agent 访问；数据库迁移属于 `infra`，不属于任一业务服务。

## API

路径和前端契约保持不变：

```text
POST   /api/agent/chats
GET    /api/agent/chats
GET    /api/agent/chats/:id
DELETE /api/agent/chats/:id
POST   /api/agent/chats/:id/messages
```

- 创建返回 `{ "id": string }`。
- 列表返回 `id`、`title`、`createdAt`、`updatedAt`。
- 打开返回可见的 `user`、`assistant` 消息。
- 发送继续返回 SSE，正文事件和 `[DONE]` 不变。
- 错误保持 `{ "code", "error" }`；保留 400、401、404、409 的现有语义。
- 非法 UUID、记录不存在或不属于当前用户统一返回 `chat.not_found`。

内部鉴权接口：

```text
POST /internal/auth/verify
Cookie: apollo_token=...
Authorization: Bearer <AGENT_INTERNAL_TOKEN>
```

- Server 验证服务口令、JWT 和用户是否仍存在，成功返回 `{ "userId": number }`。
- 无效或已删除的用户返回 `auth.unauthorized`；Server 不可用时 Agent 返回 503。
- Agent 每个请求只鉴权一次；SSE 建立前鉴权，流式过程中不重复调用。

## Agent

1. 配置增加 MySQL；继续使用 `AGENT_SERVER_URL` 和 `AGENT_INTERNAL_TOKEN` 调用 Server。
2. 增加内部鉴权客户端，将 `apollo_token` Cookie 发给 Server 并只接受返回的 `userId`。
3. 增加 Chat repository，负责创建、按用户倒序列表、归属检查、首次标题和更新时间。
4. 增加公开 `/api/agent/chats/**` 路由，替换现有 `/v1/movie/chats/**` 内部路由。
5. 发送消息时依次执行：
   - 验证登录用户和 Chat 归属；
   - 获取该 Chat 的执行锁；
   - 首次发送时写标题；
   - 追加用户消息并运行 Agent；
   - 写完最终助手消息和 `[DONE]` 后更新 `updated_at`。
6. 删除时先删除数据库记录，再删除 JSONL。文件删除失败时记录错误并保留为不可访问的孤儿文件，后续清理，不恢复已删除 Chat。
7. 当前执行锁是进程内状态，因此明确 Agent 只运行一个副本；扩容前改成数据库租约锁。

## Server

1. 删除公开 Chat 路由和 `agent_handler.go`。
2. 删除 `internal/chat`、Agent 转发客户端及其装配代码。
3. 新增 `/internal/auth/verify`，复用现有 JWT 解析和用户查询，只接受有效服务口令。
4. 删除 `AGENT_URL` 配置；保留 `AGENT_INTERNAL_TOKEN`，用于所有 Agent 内部调用。
5. Server 不再接触 `chats` 表、JSONL、SSE 转发或 Chat 错误映射。
6. 将数据库初始化从 Server 启动流程移到 `infra` 的一次性任务。

## 数据库初始化

1. 当前仍在开发阶段，不保留旧库升级路径。
2. 将现有三个 SQL 合并为一个基线文件，直接创建最终的 `users`、`playback` 和 `chats` 结构。
3. 所有表都禁止 MySQL 外键；`playback.user_id` 和 `chats.user_id` 只保存用户 ID，引用完整性与级联清理由业务代码负责。
4. 关联字段保留必要索引；`chats` 保留 `(user_id, updated_at)` 索引和毫秒时间精度。
5. 删除旧 SQL 后重建本地和 E2E MySQL 数据卷，不编写兼容迁移。
6. `infra` 初始化任务执行该基线 SQL，Server 和 Agent 等待成功后启动。

## 网关与本地开发

1. Nginx 将 `/api/agent/` 直接代理到 Agent，其余 `/api/` 继续代理到 Server。
2. SSE 路由关闭缓冲并保留长连接超时。
3. Compose 给 Agent 注入 MySQL 和 Server 内部接口配置，不提供 JWT 密钥；Agent 不再对宿主机公开端口。
4. Web 同时依赖 Server 和 Agent，并增加 `AGENT_PORT` 模板变量。
5. Vite 将 `/api/agent` 代理到本地 Agent，将其他 `/api` 代理到 Server。
6. 前端请求路径和页面状态逻辑不改。

## 实施顺序

1. 合并基线 SQL，建立独立初始化任务，解除 Server 启动时执行迁移。
2. 在 Server 中增加内部鉴权接口及测试。
3. 在 Agent 中接入 MySQL、内部鉴权客户端和 Chat repository。
4. 在 Agent 中实现完整公开 API，并补齐统一错误响应。
5. 切换 Nginx、Vite 和 Compose 路由。
6. 删除 Server 的 Chat、Agent 客户端和代理代码。
7. 更新 `chat-session.md`、配置说明和部署文件。
8. 清理旧 `/v1/movie/chats/**` 接口。

## 验收

- `npm ci && npm run build && npm test` 通过。
- `go vet ./... && go test ./...` 通过。
- Web 构建通过。
- `infra/mysql/sqls` 只保留一个可从空库创建最终结构的基线 SQL。
- 基线 SQL 不包含 `FOREIGN KEY`、`REFERENCES` 或外键 `CONSTRAINT`。
- E2E 从 Web 网关验证未登录 401、用户隔离、创建、列表、打开、删除和 SSE。
- Agent 请求体和查询参数中不再出现 `userId`。
- Agent 环境和代码中不存在 JWT 密钥；伪造 `userId` 或绕过 Server 鉴权均失败。
- Server 中不存在 Chat repository、Chat 路由、SSE 代理和 `AGENT_URL`。
- Agent 不读取 `users`、`playback` 等 Server 业务表。
