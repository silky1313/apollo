# Agent 事件复用与 Web 通信协议

## 目标

- `AgentEvent` 是 Agent 生命周期事件的唯一来源。
- 除 system 消息生命周期外，Agent 事件能直接发送的原样发送，不能直接发送的事件才扩展。
- Server 与 Web 只共享 `ChatEvent`；历史 REST DTO 各自定义。
- system message 只属于 Agent 运行上下文，不持久化。
- 接通 `tool_execution_update`，不再维护平行的 `status`。
- 协议包放在 `library/node/packages/chat-protocol`。

不调整 Agent 执行逻辑、MySQL 表结构及 `payload` 格式。调整消息历史 GET 响应和 SSE 格式；其他 REST API DTO 不变。

## 设计

沿用 Pi 的 `AgentSessionEvent` 设计：保留原始 `AgentEvent`，只替换需要增加持久化信息的 `message_end`。

```ts
type ChatMessageEndEvent = Extract<
  AgentEvent,
  { type: 'message_end' }
> & {
  id: string
  parentId: string | null
  createdAt: string
}

export type ChatEvent =
  | Exclude<AgentEvent, { type: 'message_end' }>
  | ChatMessageEndEvent
```

这与 Pi 替换 `agent_end` 的方式一致。`AgentEvent` 新增事件时会自动进入 `ChatEvent`，只有 `message_end` 保持 Apollo 的持久化约束。

协议包仅类型依赖 `@apollo/agent`。Web 只依赖协议包，不再定义同名事件或字段守卫；SSE 数据由同源 Server 产生，JSON 解析后直接按共享类型消费。历史 REST DTO 不属于 Agent 事件协议，Server 与 Web 分别定义。

### 持久化与 REST

数据库仍按列保存：`id`、`parent_id`、`user_id`、`chat_id`、`format_version`、`created_at`、`deleted_at`，其中 `payload JSON` 只保存 `AgentMessage`。因此不修改 DDL 和 `format_version`。Server 历史查询把数据库行映射为自己的 REST DTO：

```ts
type ChatMessageDto = {
  id: string
  parentId: string | null
  createdAt: string
  message: AgentMessage // 来自数据库 payload
}
```

Web 独立定义同形状的 `ChatMessage` 页面模型。

仅以下 REST 响应发生变化：

- `GET /api/agent/chats/:id`：由扁平 `DisplayMessage[]` 改为 `ChatMessageDto[]`。
- 创建、列表、删除和发送消息的请求 DTO 不变。
- Chat 列表、用户、视频等其他 REST API DTO 不变。

Web 将 `id/parentId` 视为不透明分支标识：`id` 用于选择 Fork 起点并作为下一次请求的 `parentId`，`parentId` 用于恢复消息树。流式 `message_start/update` 不携带它们，只有持久化 `message_end` 和历史消息携带。

### System message

- AgentFactory 每次根据当前 Prompt 和工具创建首部 system message。
- AgentJob 忽略 system 的 `message_start/message_end`，不写数据库，也不发送对应 SSE。
- 历史上下文只回放 user、assistant 和 toolResult；Agent 在其前面重新插入当前 system message。
- Prompt 或工具声明变更会在已有对话的下一 Turn 生效。
- `buildContext` 忽略遗留的 system 记录，不新增迁移。

### 事件行为

| 事件 | 行为 |
| --- | --- |
| `agent_start` | 原样发送 |
| `turn_start/end` | 原样发送，Web 当前可以忽略 |
| 非 system `message_start/update` | 原样发送完整 `AgentMessage` 和 `assistantMessageEvent` |
| 非 system `message_end` | 完整 `AgentMessage` 持久化后增加 `id`、`parentId`、`createdAt` 再发送 |
| system `message_start/end` | 忽略 |
| `tool_execution_start/update/end` | 原样发送，包括 `args`、`partialResult`、`result`、`details` 和 `durationMs` |
| `agent_end` | 完成 Server 后置校验后原样发送，作为流成功完成标记 |

工具参数、结果和更新必须可被 `JSON.stringify`；该约束由 `AgentTool` 实现负责。协议层不裁剪字段，也不定义另一套展示载荷。

### 错误

- 模型和工具错误由原始 assistant/toolResult 消息的 `stopReason`、`errorMessage` 和 `isError` 表达。
- SSE 建立前的 Server 错误继续使用 HTTP 状态码。
- SSE 建立后的持久化或 Server 错误直接结束流，不发送 `agent_end`。
- Web 只有收到 `agent_end` 才判定成功；正常 EOF 前没有收到它时按“流异常中断”处理。

因此删除现有 `{ type: 'error'; error: string }`。代价是流建立后的 Server 错误只向用户展示通用错误，详细原因保留在服务端日志；需要向用户暴露服务端错误时再新增独立事件。

## Web 状态

Web 状态参照 Agent 自身的 `processEvents`：

```ts
type ToolExecutionEvent = Extract<
  AgentEvent,
  { type: 'tool_execution_start' | 'tool_execution_update' | 'tool_execution_end' }
>

type ChatState = {
  messages: ChatMessage[]
  streamingMessage?: AgentMessage
  toolExecutions: Map<string, ToolExecutionEvent>
}
```

- `message_start/update` 更新 `streamingMessage`。
- 持久化 `message_end` 清理 `streamingMessage` 并追加 `ChatMessage`。
- 三种工具事件按 `toolCallId` 保存最新原始事件，状态由事件 `type` 推导。
- toolResult 的持久化 `message_end` 移除对应工具事件。
- abort、异常 EOF、切换 Chat 和 reset 清理临时状态。

历史接口返回 Server 自己的 `ChatMessageDto[]`；Web 接收后使用本地 `ChatMessage`，并从原始 `AgentMessage.content` 提取展示内容。Server 删除 `DisplayMessage` 转换。

## Workspace 与构建

新增根 npm workspace：

```text
apollo/
├── package.json
├── package-lock.json
├── agent/
├── web/
└── library/node/packages/chat-protocol/
```

根 workspace 直接包含：

- `agent`
- `agent/packages/*`
- `web`
- `library/node/packages/*`

`library/node` 不再创建嵌套 workspace。删除 Agent、Web 各自的 lockfile，保留各 package 的脚本；构建顺序为 `@apollo/agent -> @apollo/chat-protocol -> @apollo/server/apollo-web`。

根包固定 npm 10；根包同时声明 `mysql2`，避免父子 workspace 下该依赖被锁到不可安装的嵌套位置，Server 仍保留真实依赖声明。

同步修改两个 Dockerfile，使用根 lockfile 和 workspace 范围安装、构建，避免把无关 Web 依赖带入 Agent 运行镜像。更新 README 中的安装、检查和构建命令。

## 文件变更

### 新增

- `package.json`
- `package-lock.json`
- `library/node/packages/chat-protocol/package.json`
- `library/node/packages/chat-protocol/tsconfig.build.json`
- `library/node/packages/chat-protocol/src/event.ts`
- `library/node/packages/chat-protocol/src/index.ts`
- 事件类型编译测试

### Agent Server

- `agent/packages/server/src/harness/types.ts`
  - 删除重复 `ChatEvent`、`DisplayMessage` 及转换函数。
- `agent/packages/server/src/harness/agent-job.ts`
  - 除 `message_end/agent_end` 外原样转发 `AgentEvent`。
  - 忽略 system 消息生命周期。
  - 其他 `message_end` 持久化后补充消息标识。
  - `agent_end` 延迟到 AgentJob 后置校验完成后发送。
- `agent/packages/server/src/harness/agent-request-queue.ts`
- `agent/packages/server/src/service/chat.ts`
  - 自行定义历史 REST DTO。
- `agent/packages/server/src/handler/chat.ts`
  - 统一使用共享事件类型。
- `agent/packages/server/test/agent-job.test.ts`
- `agent/packages/server/test/app.test.ts`
  - 覆盖 system 过滤、完整事件透传、持久化消息标识、事件顺序和异常流缺少 `agent_end`。

### Web

- `web/src/types/index.ts`
  - 重新导出共享事件类型，自行定义历史消息模型。
- `web/src/api/index.ts`
  - 删除本地事件守卫。
  - 记录是否收到 `agent_end`，异常 EOF 返回通用错误。
- `web/src/store/chat-stream.ts`
  - 按原始 `AgentEvent` 更新 `streamingMessage` 和 `toolExecutions`。
- `web/src/store/index.ts`
- `web/src/pages/AgentPage.tsx`
- `web/src/components/AgentMessage.tsx`
  - 从原始 Agent 消息和工具事件渲染内容。
- 新增 reducer 单元测试。

### 构建与文档

- `agent/package.json`
- `agent/packages/server/package.json`
- `web/package.json`
- `agent/Dockerfile`
- `web/Dockerfile`
- `.gitignore`
- `README.md`

## 实施顺序

1. 建立根 workspace 和 `@apollo/chat-protocol` 构建骨架，保证现有 Agent、Web 构建不变。
2. 定义共享 `ChatEvent`，Server 与 Web 分别定义历史消息类型。
3. Server 忽略 system 消息生命周期，扩展其他持久化 `message_end` 并延迟 `agent_end`。
4. Web 按 Agent 的状态模型消费事件，接通原始 `tool_execution_update`。
5. 删除 `DisplayMessage`、本地事件守卫和 `status`，增加 Server、reducer 与 UI 测试。
6. 更新 Docker、README 和 E2E；确认历史加载与流式完成后的消息一致。

每一步单独保持可构建，workspace 改造与事件行为改造不在同一次提交中混合。

## 验收

- Server 与 Web 不再分别定义 SSE 事件 union；历史 REST 模型保持独立。
- 除持久化 `message_end` 外，SSE 事件保持原始 `AgentEvent` 结构。
- `args`、`result/partialResult`、`details` 和 Provider 流事件完整进入 SSE。
- system message 不进入数据库、历史 REST 和对应 SSE，首条 user message 是持久化根节点。
- start → 多次 update → end → toolResult message_end 在并行工具下正确归并。
- 只有收到 `agent_end` 才判定流成功，服务端异常不再依赖自定义 `error` 事件。
- 协议和 Store 不再定义独立 `status` 字段；刷新页面后消息展示与流式完成态一致。
- Agent build/test、Web build/test、Docker build 和 Agent E2E 全部通过。
