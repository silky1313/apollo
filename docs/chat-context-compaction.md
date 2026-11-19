# Apollo 对话上下文压缩

## 1. 当前现状

### 数据如何存

- `agent-server/packages/server/src/dao/database.ts` 规定 `chat_messages.payload` 是一个 `AgentMessage`。
- `agent-server/packages/server/src/dao/chat-message.ts` 每收到一条 user、assistant 或 toolResult，就追加一行；`parent_id` 把这些行连成可分支的消息树。
- `format_version` 始终为 `1`。当前没有摘要、checkpoint 或 append-only context edit 类型。

### 一次请求如何构造上下文

1. `agent-server/packages/server/src/harness/agent-job.ts` 读取该 chat 的全部消息。
2. `buildContext` 从请求的 `parentId` 一直向根回溯，得到当前分支；只过滤 system 和 aborted assistant。
3. `agent-server/packages/server/src/harness/agent-factory.ts` 给完整分支重新加上当前 system prompt 和工具声明，然后调用模型。
4. 每个 `message_end` 再追加到数据库并原样通过 SSE 发给前端。
5. `agent-server/packages/server/src/service/chat.ts` 的历史接口把所有数据库行原样返回前端。

### 目前缺什么

- 分支越长，每次请求发送给模型的历史越大，直到 provider 拒绝 context overflow。
- assistant 消息已经带 `usage`，模型目录也有 `contextWindow`，但 Apollo 没有使用它们做预算判断。
- `library/node/packages/agent/src/agent.ts` 已有 `prepareRequest`/`transformContext` 扩展点，但 server 没有接入压缩。
- 当前没有“摘要旧历史、保留近期原文、原始记录仍可查看”的投影层。

## 2. 为支持压缩需要引入什么

目标行为：

```text
数据库原始分支：m1 ... m70 m71 ... m100
模型实际看到：summary(m1 ... m70) + m71 ... m100
前端仍然看到：m1 ... m70 m71 ... m100
```

### 2.1 Entry 协议

将 `chat_messages.payload` 从单一 `AgentMessage` 改为：

```ts
type NormalChatMessagePayload = { type: "message"; message: AgentMessage };

type CompactionChatMessagePayload = {
	type: "compaction";
	summary: string;
	firstKeptEntryId: string;
	tokensBefore: number;
	usage?: Usage;
};

type ContextEditChatMessagePayload = {
	type: "context_edit";
	targetId: string;
	replacement: { content: ContextEditableContent } | null;
};

type ChatMessagePayload = NormalChatMessagePayload | CompactionChatMessagePayload | ContextEditChatMessagePayload;
```

- `message` 保存现有原始消息。
- `compaction` 是 Pi 式 checkpoint：保存摘要，并指出从哪条 entry 开始继续保留原文。
- `context_edit` 是追加到当前分支的 patch，原 entry 始终不修改。它有两个功能：
    1. `replacement: null`：目标消息不再进入模型上下文。首版用它排除 overflow 产生的失败 assistant/toolResult。
    2. `replacement: { content: ... }`：模型看到替换后的 content，但 role、toolCallId、timestamp 等结构保持不变。首版保留协议能力，但不自动产生这种 edit。
- edit 只影响经过它的分支。同一目标存在多次 edit 时，以当前分支最后一条为准。非空 replacement 只影响模型；overflow 恢复产生的 null edit还会让前端投影隐藏对应的失败消息。
- 三种 entry 继续使用相同的 `id/parent_id` 分支树。`format_version` 仍为 `1`，不改 DDL、不兼容旧开发数据。
- DAO 只按 chat 读取全部 entry，以及按 `parentId` 追加一条 entry。活动分支、投影和压缩规则放在 `harness`。

### 2.2 模型与前端投影

新增 `agent-server/packages/server/src/harness/chat-context.ts`：

- `buildModelProjection(entries, leafId)`：找到当前分支最新的 compaction，生成“摘要 + 近期原文 + checkpoint 后消息”，再应用当前分支最后一条 context edit。
- `buildFrontendProjection(entries)`：过滤 compaction/context_edit，并隐藏 overflow null edit 指向的失败 message；把后继消息的 `parentId` 折叠到最近的可见祖先。

`AgentJob` 同时维护：

- raw cursor：数据库真实父节点，包含隐藏 entry。
- visible cursor：SSE 返回给前端的父消息，不包含隐藏 entry。

system prompt 和工具声明保持现状，每次请求重新生成，不写进摘要。

### 2.3 Compactor

新增 `agent-server/packages/server/src/harness/context-compaction.ts`：

- 触发条件：`contextTokens > contextWindow - reserveTokens`。
- 默认 `reserveTokens=16384`、`keepRecentTokens=20000`，配置放在 `ai.compaction` 子结构。
- token 优先使用最近有效 assistant usage；缺失或已过期时保守估算。
- 从后向前保留近期消息；切点只选 user，完整保留回合并保证 tool call/result 成对。
- 摘要使用当前模型、关闭 reasoning 和 cache 写入；提示词沿用 Pi 的 `SUMMARIZATION_SYSTEM_PROMPT`、`SUMMARIZATION_PROMPT`、`UPDATE_SUMMARIZATION_PROMPT`。
- 再次压缩不重读全部原始前缀，而是用“上一份摘要 + 本轮新移出近期保留区的消息”生成新摘要；新摘要在语义上覆盖全部已压缩前缀。
- 摘要失败不写 checkpoint，自动场景继续使用原上下文。

模型投影遇到 compaction entry 时，临时生成一条标准 user message，以 `<summary>...</summary>` 包住摘要后发送给 LLM。该合成消息不落库、不发 SSE、不返回前端。

### 2.4 接入与 overflow 恢复

- 阈值检查有三处：新 run 开始前由 `AgentJob` 检查一次；后续 turn 开始前由 `prepareNextTurnWithContext` 检查；run 结束后再检查一次。第一次 provider 请求不在 `prepareRequest` 中检查。
- 普通自动压缩只改变之后的模型投影，不删除或改写 message entry。run 结束后的压缩不 `continue`。
- context overflow 时执行：`失败 assistant → context_edit(replacement: null) → compaction → continue`。
- 失败 assistant 仅保留在数据库，不进入摘要、后续模型上下文或成功恢复后的前端历史；continue 不重复 user message。
- `AgentJob` 暂不向 SSE 提交第一次 overflow assistant 的最终消息。恢复成功只发送成功 assistant；最终失败只发送最终失败结果。
- 将 `Agent` 现有私有 continuation 能力暴露为受生命周期保护的 `continue()`。
- 第二次仍 overflow 就停止，不循环重试；持久化失败沿用当前 broken-queue 语义。

## 3. 验证

### 3.1 单元与 harness 集成测试

纯函数测试覆盖：

1. 没有 checkpoint 时，模型投影等于当前完整分支。
2. 有 checkpoint 时，只投影摘要和 `firstKeptEntryId` 之后的原文；原始 message entry 不丢失。
3. 多次压缩只使用当前分支最新 checkpoint，上一份摘要滚入新摘要。
4. 从 checkpoint 之前重新分支时，不使用其他分支摘要。
5. 切点始终位于 user，不留下孤立 toolResult；超大单回合允许保留量超过 `keepRecentTokens`。
6. null replacement 排除目标；非空 replacement 仅替换 content。
7. 前端投影不包含隐藏 entry 和成功恢复前的失败消息，所有 `parentId` 都指向可见消息。

`AgentJob` 集成测试覆盖：

1. 低于阈值不调用摘要模型、不追加 checkpoint。
2. 已有上下文超过阈值时，新 run 开始前追加一个 compaction；本次 provider 输入为“摘要 + 近期原文 + 新用户消息”。后续 turn 和 run 结束后也会各自检查。
3. GET 与 SSE 不泄漏隐藏 entry，前端父链连续。
4. 摘要失败不产生半截 checkpoint。
5. overflow 只压缩并 continue 一次，不重复 user message；成功时只显示成功 assistant，最终失败只显示一次。
6. abort 能取消摘要；entry 持久化失败会中断并标记当前 chat 队列损坏。

### 3.2 HTTP/SSE 接口集成测试

- 扩展 `agent-server/packages/server/test/app.test.ts`，通过真实 Express 路由调用 GET 与发送消息接口，底层使用可控 fake repository/agent。
- 验证 GET 与 SSE 不泄漏 compaction/context_edit/已恢复的失败 assistant，折叠后的 `parentId` 有效，刷新历史与流式结果一致。
- 不调用真实模型，也不依赖浏览器或 Compose。

### 3.3 前端验证

- 扩展 `web/src/store/chat-stream.test.ts`，验证折叠后的消息链能正常归约。
- 不新增浏览器自动化；页面做一次人工 smoke。
- `E2E_AGENT=0 make e2e` 会跳过 agent 真实模型用例，不作为本功能验收项。

### 完成标准

- 运行 `npm test`、`npm run lint`、`npm run build`。
