---
name: add-ai-model
description: 在 Apollo 的 @apollo/ai 包中引入新模型、Provider 或模型 API，沿用 pi 实现并保持消息、工具调用和流事件协议一致。用户提到新增模型、接入模型厂商、增加 Provider、模型目录、OpenAI 兼容接口或 AI 流式调用时使用。
---

# 在 Apollo AI 包引入模型

## 目标

在 `agent-server/packages/ai` 增加模型能力，同时保持：

- 运行时不依赖 `@earendil-works/pi-ai`
- 请求体、响应解析和流事件协议与 pi 一致
- `@apollo/agent` loop 不感知模型厂商
- agent-server 只选择模型、注入 `streamFn` 和 API Key
- 只复制目标模型调用链需要的代码，不复制其他 Provider 入口或完整 `models.ts`

详细字段和文件职责见 [REFERENCE.md](REFERENCE.md)，具体范例见 [EXAMPLES.md](EXAMPLES.md)。

## 开始前

1. 阅读：
   - `agent-server/packages/ai/src/index.ts`
   - `agent-server/packages/ai/src/types.ts`
   - `agent-server/packages/ai/src/models.ts`
   - `agent-server/packages/ai/package.json`
2. 在参考项目 `../pi/packages/ai/src` 查找目标 Provider、模型目录和 API 实现。
3. 检查 Git 状态，区分用户已有改动；不要覆盖或回退无关文件。
4. 明确本次属于哪一种变更：
   - 已有 Provider 增加模型
   - 新 Provider 复用已有 API
   - 新 Provider 需要新的 API 协议

## 核心原则

### 1. 优先复制 pi，不重写协议

以下实现从 pi 原样复制：

- Provider 请求体
- 消息转换
- SSE、WebSocket 或 SDK 流解析
- tool call 增量解析
- thinking/reasoning 处理
- usage、cost、stop reason 映射
- Provider 错误、重试和 abort 行为

只允许做 Apollo 必需的适配：

- 包名改为 `@apollo/*`
- 调整本地相对路径
- 补齐目标调用链需要的类型
- 将依赖加入 `package.json`
- 将目标能力从 `src/index.ts` 导出

不要为了“简化”改写请求体或流解析。不要删除看似与目标 Provider 无关、但被复制文件静态 import 的分支；否则复制文件将不再与 pi 一致。

### 2. Agent loop 不放 Provider 逻辑

`@apollo/agent` 只依赖统一契约：

```ts
type StreamFn = (
  model: Model<Api>,
  context: TranscriptContext,
  options?: SimpleStreamOptions,
) => AssistantMessageEventStream | Promise<AssistantMessageEventStream>;
```

模型选择、鉴权和 URL 覆盖属于调用方。不要在 agent loop 中增加厂商判断。

### 3. 模型目录与协议实现分离

- `providers/data/<provider>.json`：模型事实和兼容能力
- `providers/<provider>.models.ts`：将 JSON 展平为类型化目录
- `providers/<provider>.ts`：Provider 元数据、鉴权、模型目录、API 绑定
- `api/<api>.ts`：请求和流解析
- `api/<api>.lazy.ts`：延迟加载 API

模型目录不承载网络逻辑；API 实现不硬编码具体模型 ID。

## 决策流程

### 情况 A：已有 Provider 增加模型

只修改 `providers/data/<provider>.json`，前提是新模型使用相同 API。

1. 从 pi 当前模型数据复制完整模型条目。
2. 确认 `id`、`api`、`provider`、`baseUrl`、`input`、`cost`、`contextWindow`、`maxTokens`。
3. 复制 `reasoning`、`thinkingLevelMap`、`compat`、`inputLimits` 等可选字段。
4. 不修改 `<provider>.models.ts` 的展平逻辑。
5. 构建并确认新 key 出现在 `*_MODELS`。

如果模型要求不同请求协议，不属于情况 A，按情况 C 处理。

### 情况 B：新增 Provider，复用已有 API

例如新厂商提供 OpenAI Chat Completions 兼容接口。

1. 复制或创建模型数据：
   - `providers/data/<provider>.json`
   - `providers/<provider>.models.ts`
2. 从 pi 复制 `providers/<provider>.ts`。
3. Provider 绑定已有 lazy API，例如：

```ts
api: openAICompletionsApi()
```

4. 确认鉴权来源与 pi 一致。
5. 在 `src/index.ts` 导出 Provider factory 和模型目录。
6. 不复制新的 API 实现。

### 情况 C：新增 Provider，需要新 API

1. 从 pi 复制：
   - `api/<api>.ts`
   - `api/<api>.lazy.ts`
2. 递归检查每个静态 import，把目标调用链依赖一起复制。
3. 已存在文件先比较，确认是否需要整体同步；不要拼接不同版本实现。
4. 将外部运行依赖加入 `agent-server/packages/ai/package.json`。
5. 补齐 `types.ts` 中 API、options、stream contract 所需类型。
6. Provider 绑定新 API。
7. 从 `src/index.ts` 只导出调用方需要的入口。

## 模型数据要求

每个 chat 模型至少包含：

```json
{
  "id": "model-id",
  "name": "Display Name",
  "type": "chat",
  "api": "openai-completions",
  "provider": "provider-id",
  "baseUrl": "https://api.example.com",
  "reasoning": false,
  "input": ["text"],
  "cost": {
    "input": 0,
    "output": 0,
    "cacheRead": 0,
    "cacheWrite": 0
  },
  "contextWindow": 128000,
  "maxTokens": 8192
}
```

约束：

- `cost` 单位为每百万 token 的美元价格。
- `input` 只能声明真实支持的模态。
- `contextWindow` 是输入与输出共享的总窗口。
- `maxTokens` 是最大输出上限。
- `reasoning: true` 时检查 thinking 协议和档位映射。
- `compat` 只描述真实协议差异，不用作业务开关。
- 数据文件若被根 `.gitignore` 的 `data/` 命中，添加精确的反向规则，不放宽其他 data 目录。

## 兼容配置

OpenAI 兼容 Provider 必须核对：

- 是否支持 `store`
- system 指令使用 `system` 还是 `developer`
- token 上限字段是 `max_tokens` 还是 `max_completion_tokens`
- 是否要求 assistant 历史携带 reasoning 字段
- thinking 的请求格式
- 是否支持 strict JSON Schema tools
- 是否返回 streaming usage 和 finish reason
- tool result 是否要求 `name`
- 是否支持会话中途新增 system message 或工具

不要根据厂商名称猜测。以 pi 模型目录、厂商文档和现有实现为准。

## 复制依赖闭包

从 API 主文件开始递归检查：

```bash
rg '^import ' ../pi/packages/ai/src/api/<api>.ts
rg '^import ' ../pi/packages/ai/src/api/<dependency>.ts
rg '^import ' ../pi/packages/ai/src/utils/<dependency>.ts
```

依赖按职责放置：

- 协议实现：`src/api`
- Provider：`src/providers`
- 鉴权：`src/auth`
- 通用协议工具：`src/utils`
- 模型运行最小能力：`src/models.ts`
- 模型目录展平：`src/model-catalog.ts`

复制后逐个比较：

```bash
diff -q \
  agent-server/packages/ai/src/api/<file>.ts \
  ../pi/packages/ai/src/api/<file>.ts
```

预期原样复制的文件必须无差异。有差异时记录原因；不要无说明地“顺手优化”。

## 公共入口

`src/index.ts` 只导出实际调用方需要的能力：

```ts
export { streamSimple } from "./api/<api>.ts";
export { providerFactory } from "./providers/<provider>.ts";
export { PROVIDER_MODELS } from "./providers/<provider>.models.ts";
```

同时保留 Agent 和工具层需要的：

- `Model`
- `Message`
- `TranscriptContext`
- `SimpleStreamOptions`
- `AssistantMessageEventStream`
- `Type`、`Static`、`TSchema`
- transcript 和参数校验函数

不要从入口导出其他 Provider。

## 验证

### 1. 类型检查

```bash
cd agent-server
./node_modules/.bin/tsc --noEmit -p packages/ai/tsconfig.build.json
./node_modules/.bin/tsc --noEmit -p tsconfig.json
```

### 2. 构建

```bash
cd agent-server
npm run build --workspace=@apollo/ai
npm run build
```

确认模型 JSON 被复制到 `dist/providers/data`。

### 3. Mock 流验证

不得调用真实模型 API。使用自定义 `fetch` 或 mock SDK 响应，至少验证：

- URL 和鉴权 header
- model ID
- system、user、assistant、toolResult 转换
- thinking 开启和关闭
- text delta
- reasoning delta
- tool call 参数增量
- usage 和 cost
- `stop`、`length`、`toolUse`
- HTTP 错误
- 流中断
- abort

### 4. 协议一致性

检查事件顺序：

```text
start
text_start / thinking_start / toolcall_start
对应的 *_delta*
对应的 *_end
done
```

具体事件名以 `AssistantMessageEvent` 为准。失败必须以 `error` 事件结束，并携带最终 `AssistantMessage`；不要在流已创建后向调用方抛出普通异常。

### 5. 改动范围

完成前确认：

- 未修改 `@apollo/agent` loop
- 未修改 agent-server，除非用户明确要求继续接入
- 未引入 pi 运行时依赖
- 未复制无关 Provider 入口
- 未复制完整 `models.ts`
- 未访问真实 API
- `git diff --check` 通过

## 交付说明

最终只说明：

- 新增了哪个 Provider 和哪些模型
- 复用了哪个 API 协议
- 哪些文件从 pi 原样复制
- 做了哪些 Apollo 适配
- 构建和 mock 验证结果
- 未完成或明确排除的工作

