# Apollo AI 模型接入参考

## 目录边界

```text
agent-server/packages/ai/
├── package.json
├── src/
│   ├── index.ts
│   ├── types.ts
│   ├── models.ts
│   ├── model-catalog.ts
│   ├── api/
│   ├── auth/
│   ├── providers/
│   │   └── data/
│   └── utils/
└── dist/
```

### `index.ts`

包公共入口。只暴露 Apollo 调用方需要的模型目录、Provider factory、流函数和公共类型。

### `types.ts`

定义与 Provider 无关的统一协议：

- Model
- Message
- Tool
- TranscriptContext
- StreamOptions
- AssistantMessage
- AssistantMessageEvent
- ProviderStreams

新增协议时只补充该协议需要的类型，不把 Provider 业务逻辑放入这里。

### `models.ts`

保存 Provider 调用链需要的最小运行能力，例如：

- Provider 接口
- `createProvider`
- cost 计算
- thinking level 限制

不要复制 pi 完整的 Provider 注册中心、凭证仓库、刷新流程、图片和分类模型调度，除非 Apollo 确实开始使用这些能力。

### `model-catalog.ts`

把按 API 分组的 JSON 模型数据展平为按模型 ID 索引的类型化目录。

输入示意：

```json
{
  "openai-completions": {
    "chat:model-a": {
      "id": "model-a",
      "type": "chat"
    }
  }
}
```

输出示意：

```ts
{
  "model-a": {
    id: "model-a",
    type: "chat"
  }
}
```

### `providers/data`

保存模型能力事实。这里的数据决定：

- API 类型
- 默认 URL
- 支持模态
- 上下文窗口
- 输出上限
- 价格
- reasoning 能力
- Provider 兼容开关

### `providers/*.models.ts`

通常是生成文件，只做 JSON 导入和目录展平。不要手工添加请求逻辑。

### `providers/*.ts`

绑定四件事：

1. Provider ID 和名称
2. 默认 URL
3. 鉴权方式
4. 模型目录与 API 实现

### `api`

实现厂商协议。一个 API 实现可被多个 Provider 复用。

例如 `openai-completions.ts` 可服务：

- OpenAI Chat Completions
- DeepSeek 官方 OpenAI 兼容接口
- 其他兼容 Provider

Provider 差异通过 Model 的 `compat` 表达，不在 agent loop 中判断。

### `auth`

声明 API Key 或 OAuth 的解析方式。Apollo agent-server 直接注入 API Key 时，可以不使用 Provider auth resolver；Provider factory 仍可保留与 pi 一致的鉴权声明。

### `utils`

只放 API 实现真实依赖的协议工具，例如：

- event stream
- transcript
- 增量 JSON
- retry
- error normalization
- headers
- token estimate

## 模型数据字段

### 通用字段

`id`

发送给 Provider 的模型 ID，也是模型目录的 key。必须与上游接口接受的值一致。

`name`

展示名称，不参与请求路由。

`type`

模型用途：

- `chat`
- `image`
- `classifier`

当前 Agent loop 使用 chat 模型。

`api`

选择协议实现。例如：

- `openai-completions`
- `anthropic-messages`
- `google-generative-ai`

它不是 Provider ID。同一 Provider 可以拥有多种 API。

`provider`

Provider ID，用于模型归属、鉴权和兼容判断。

`baseUrl`

默认 API 根地址。API 实现负责追加具体路径。agent-server 可以通过复制 Model 并覆盖 `baseUrl` 支持代理。

不要在模型目录和 Provider factory 中写相互冲突的默认地址。

`input`

支持的输入模态：

```json
["text"]
```

或：

```json
["text", "image"]
```

非视觉模型收到图片时，消息转换层会按协议规则降级；目录不得虚报视觉能力。

`cost`

每百万 token 的美元价格：

```json
{
  "input": 0.3,
  "output": 1.2,
  "cacheRead": 0.006,
  "cacheWrite": 0
}
```

可选 `tiers` 表示按总输入 token 量切换的阶梯价格。`calculateCost` 根据 usage 回填：

- input cost
- output cost
- cache read cost
- cache write cost
- total cost

`contextWindow`

请求总上下文窗口。简单流调用会用它限制可用输出 token。

`maxTokens`

模型最大输出 token。实际请求值还受调用方配置和上下文剩余空间限制。

`headers`

模型级静态 header。只在上游明确要求时使用，敏感凭证不能写进模型目录。

### Chat 字段

`reasoning`

模型是否支持 reasoning。为 `false` 时，thinking level 只能落到 `off`。

`thinkingLevelMap`

将 Apollo/pi 统一档位映射到 Provider 值：

```json
{
  "minimal": null,
  "low": "low",
  "medium": null,
  "high": "high",
  "max": "max"
}
```

含义：

- 字符串：Provider 接受的具体值
- `null`：明确不支持
- 缺失：使用通用默认映射

`samplingParams`

模型默认采样参数。请求级参数覆盖模型默认值。

`samplingParamsByThinkingLevel`

按实际 thinking level 增加采样参数。

`promptCache`

描述缓存保留时长能力，不代表 Provider 一定接受所有缓存字段。

`inputLimits`

Provider 输入限制。例如图片缩放尺寸、数量和请求字节上限。预处理必须在进入长期会话历史前保持确定性。

## `compat` 字段

`compat` 只用于描述 OpenAI 兼容接口与标准行为的差异。

### 请求字段

`supportsStore`

是否发送 OpenAI `store`。为 `false` 时不发送。

`supportsDeveloperRole`

reasoning 模型是否使用 `developer` 角色承载系统指令。为 `false` 时使用 `system`。

`maxTokensField`

输出上限字段：

- `max_tokens`
- `max_completion_tokens`

`supportsUsageInStreaming`

是否发送：

```json
{
  "stream_options": {
    "include_usage": true
  }
}
```

`supportsFinishReason`

流是否可靠返回 `finish_reason`。为 `false` 时，API 实现根据内容推断 `stop` 或 `toolUse`。

### Reasoning

`thinkingFormat`

决定 reasoning 请求字段结构。DeepSeek 使用：

```json
{
  "thinking": {
    "type": "enabled"
  }
}
```

关闭时：

```json
{
  "thinking": {
    "type": "disabled"
  }
}
```

`supportsReasoningEffort`

是否同时支持 `reasoning_effort`。

`requiresReasoningContentOnAssistantMessages`

回放 reasoning 模型生成的历史 assistant 消息时，是否必须携带 `reasoning_content`。这影响历史消息转换，不是当前响应解析。

`requiresThinkingAsText`

是否不能使用 Provider 原生 reasoning 字段，而要将 thinking 作为普通文本回放。

`thinkingTokenBudgetField`

Provider 使用哪个顶层字段限制 reasoning token。

`supportsThinkingTokenBudget`

兼容旧目录的布尔能力声明。优先使用明确的 `thinkingTokenBudgetField`。

### Tools

`supportsStrictMode`

Provider 是否支持 function tool 的 strict JSON Schema。它只允许 strict，不会自动把所有工具变为 strict。

工具还必须声明：

```ts
constrainedSampling: {
  type: "json_schema",
  strict: "prefer"
}
```

或：

```ts
constrainedSampling: {
  type: "json_schema",
  strict: "require"
}
```

`supportsOpenAIGrammarTools`

是否支持 OpenAI custom grammar tools。

`requiresToolResultName`

tool result 是否必须携带工具名称。

`requiresAssistantAfterToolResult`

tool result 后接 user message 前是否必须插入 assistant 过渡消息。

### 动态 transcript

`supportsMidConvoSystemMessages`

是否允许在对话中途发送 system message。

`supportsMidConvoToolAdditions`

是否允许在对话中途增加工具定义。

只有两项都允许时，API 才能按原位置发送动态工具变化。

### 缓存和路由

`cacheControlFormat`

Provider 缓存控制格式。

`supportsLongCacheRetention`

是否允许长缓存保留。

`sendSessionAffinityHeaders`

是否发送 session affinity header。

`sessionAffinityFormat`

决定 session header 的具体格式。

路由字段只适用于对应网关，例如 OpenRouter 或 Vercel AI Gateway；官方 Provider 不应携带无关路由配置。

## Provider 创建

典型 Provider：

```ts
import { someApi } from "../api/some-api.lazy.ts";
import { envApiKeyAuth } from "../auth/helpers.ts";
import { createProvider, type Provider } from "../models.ts";
import { PROVIDER_MODELS } from "./provider.models.ts";

export function providerFactory(): Provider<"some-api"> {
  return createProvider({
    id: "provider",
    name: "Provider",
    baseUrl: "https://api.example.com",
    auth: {
      apiKey: envApiKeyAuth("Provider API key", ["PROVIDER_API_KEY"])
    },
    models: Object.values(PROVIDER_MODELS),
    api: someApi()
  });
}
```

Provider factory 不发起网络请求。它只创建描述和转发对象。

## Lazy API

`api/<api>.lazy.ts` 返回 `ProviderStreams`：

```ts
export const someApi = (): ProviderStreams =>
  lazyApi(() => import("./some-api.ts"));
```

目的：

- 创建 Provider 时不加载大型 SDK
- 第一次调用 stream 时再加载实现
- 动态 import 失败也转换为统一 error stream

不要在 lazy wrapper 中复制业务逻辑。

## Stream 实现契约

### 输入

API stream 接受：

- `Model`
- `TranscriptContext`
- `StreamOptions` 或 `SimpleStreamOptions`

`TranscriptContext` 必须已经过 `normalizeContext`。system prompt 和工具声明都记录在 transcript 的 system messages 中。

### 请求构建

简单流通常执行：

1. 校验 API Key
2. 根据模型限制 token
3. 映射 thinking level
4. 合并 sampling params
5. 解析当前 system prompt 和工具
6. 转换历史消息
7. 构造 SDK client
8. 调用 `onPayload`
9. 发起流请求
10. 调用 `onResponse`

`onPayload` 返回新对象时，用返回值替换请求体。

### 消息转换

必须处理：

- leading system message
- mid-conversation system update
- user text
- user image
- assistant text
- assistant thinking
- assistant tool calls
- tool results
- 不完整或失败的历史 assistant 消息
- orphaned tool calls
- 跨模型 reasoning metadata

不能把 Provider 专属 reasoning signature 发送给另一个模型。

### 流事件

成功响应遵守：

```text
start
text_start
text_delta*
text_end
thinking_start
thinking_delta*
thinking_end
toolcall_start
toolcall_delta*
toolcall_end
done
```

事件按上游实际内容出现，不要求文本、thinking 和工具三类全部存在。

`partial` 是同一个持续增长的 AssistantMessage，不是事件时刻的深拷贝。

### 工具参数

tool call 参数通常以 JSON 字符串增量到达。处理中间片段时使用容错解析；`toolcall_end` 时执行最终解析。

最终文本不是 JSON object 时：

- `arguments` 使用空对象
- `argumentsError` 记录错误和原始文本
- 由 Agent 工具参数校验产生可见错误

不要在流解析层执行工具。

### 完成原因

Provider finish reason 映射到：

- `stop`
- `length`
- `toolUse`
- `error`
- `aborted`
- `deferred`

未知 reason 不应静默映射为成功；保存到 `rawStopReason` 并产生 error。

### usage

标准化为：

```ts
{
  input,
  output,
  cacheRead,
  cacheWrite,
  reasoning,
  totalTokens,
  cost
}
```

注意不同 Provider 对 cached tokens 的字段位置不同。复用 pi 的解析，不自行推断。

### 错误

调用前缺少必需鉴权可以同步抛出。

一旦返回 `AssistantMessageEventStream`：

- 网络错误转为 `error` 事件
- abort 转为 `aborted`
- 保留已产生的 partial content
- `errorMessage` 使用统一 Provider 错误格式
- stream 必须结束
- `result()` 必须得到最终 AssistantMessage

## 依赖同步

复制 API 时检查外部依赖：

- SDK
- 增量 JSON parser
- proxy client
- Provider 官方库

版本与 pi 对齐，写入 `agent-server/packages/ai/package.json`，随后在 `agent-server` 目录执行：

```bash
npm install --workspace=@apollo/ai
```

确认 `package-lock.json` 只包含预期变化。

运行时不得出现 `@earendil-works/pi-ai` 依赖。

## 导出策略

调用方直接接 Agent 时，通常只需要：

```ts
import {
  PROVIDER_MODELS,
  streamSimple
} from "@apollo/ai";
```

agent-server 组装：

```ts
const model = PROVIDER_MODELS[config.model];
if (!model) throw new Error(`Unknown model: ${config.model}`);

return {
  model: config.baseURL ? { ...model, baseUrl: config.baseURL } : model,
  streamFn: streamSimple,
  getApiKey: () => config.apiKey || undefined
};
```

这种路径绕过 Provider auth resolver，由 agent-server 直接提供 API Key。

Provider factory 适用于需要模型枚举和 Provider 自带鉴权解析的调用方。

## 常见错误

### 自己重写“更简单”的流实现

会遗漏：

- reasoning replay
- tool call 增量
- orphaned tool result
- usage cache 字段
- retry delay
- abort
- Provider error body

处理：复制 pi 目标 API 和依赖闭包。

### 只复制 Provider 文件

Provider 只是绑定层，不包含实际 HTTP 和 SSE 实现。

处理：继续追踪 lazy API、API 主文件和全部静态 import。

### 把 Provider ID 当作 API

`provider: "deepseek"` 与 `api: "openai-completions"` 是两个维度。

处理：Provider 决定归属和鉴权；API 决定协议实现。

### 随意修改生成的 `.models.ts`

生成文件应保持通用展平逻辑。

处理：模型变化写入 JSON 数据。

### 模型 JSON 未进入 Git 或 dist

根目录 `data/` ignore 规则可能命中嵌套目录。

处理：

1. `git check-ignore -v <file>`
2. 添加精确反向规则
3. 构建后检查 `dist/providers/data/<provider>.json`

### 只验证 TypeScript

类型通过不代表 SSE 事件顺序正确。

处理：增加 mock stream，检查 payload、事件和最终 result。

### 用真实 API 做验收

会引入密钥、成本和不稳定结果。

处理：用自定义 fetch 或 SDK mock。

