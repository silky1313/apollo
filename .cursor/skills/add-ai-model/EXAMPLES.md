# 模型接入示例

## 示例一：DeepSeek 当前接入

### 模型目录

`src/providers/data/deepseek.json` 按 API 分组：

```json
{
  "openai-completions": {
    "chat:deepseek-flash": {
      "id": "deepseek-flash",
      "name": "DeepSeek V4.1 Flash",
      "type": "chat",
      "api": "openai-completions",
      "provider": "deepseek",
      "baseUrl": "https://api.deepseek.com",
      "reasoning": true,
      "input": ["text", "image"],
      "cost": {
        "input": 0.3,
        "output": 1.2,
        "cacheRead": 0.006,
        "cacheWrite": 0
      },
      "contextWindow": 1000000,
      "maxTokens": 384000,
      "compat": {
        "supportsStore": false,
        "supportsDeveloperRole": false,
        "maxTokensField": "max_tokens",
        "requiresReasoningContentOnAssistantMessages": true,
        "thinkingFormat": "deepseek",
        "supportsStrictMode": true
      }
    }
  }
}
```

### 类型化目录

`src/providers/deepseek.models.ts` 从 JSON 生成：

```ts
export const DEEPSEEK_MODELS =
  flattenChatModelCatalog("deepseek", values);
```

调用方最终按模型 ID 获取：

```ts
const model = DEEPSEEK_MODELS["deepseek-flash"];
```

### Provider

`src/providers/deepseek.ts` 绑定模型和 OpenAI Completions：

```ts
export function deepseekProvider(): Provider<"openai-completions"> {
  return createProvider({
    id: "deepseek",
    name: "DeepSeek",
    baseUrl: "https://api.deepseek.com",
    auth: {
      apiKey: envApiKeyAuth(
        "DeepSeek API key",
        ["DEEPSEEK_API_KEY"]
      )
    },
    models: Object.values(DEEPSEEK_MODELS),
    api: openAICompletionsApi()
  });
}
```

### API 选择

`openAICompletionsApi()` 只做懒加载：

```ts
export const openAICompletionsApi = (): ProviderStreams =>
  lazyApi(() => import("./openai-completions.ts"));
```

实际请求和流解析都在 `openai-completions.ts`。

### 直接注入 Agent

Apollo agent-server 不需要 Provider registry：

```ts
const model = DEEPSEEK_MODELS[config.model];
if (!model) {
  throw new Error(`Unknown DeepSeek model: ${config.model}`);
}

return {
  model: config.baseURL
    ? { ...model, baseUrl: config.baseURL }
    : model,
  streamFn: streamSimple,
  getApiKey: () => config.apiKey || undefined
};
```

## 示例二：给 DeepSeek 增加同协议模型

假设 pi 已新增 `deepseek-example`，且仍使用 `openai-completions`。

只复制该模型 JSON 条目：

```json
{
  "openai-completions": {
    "chat:deepseek-example": {
      "id": "deepseek-example",
      "name": "DeepSeek Example",
      "type": "chat",
      "api": "openai-completions",
      "provider": "deepseek",
      "baseUrl": "https://api.deepseek.com",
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
  }
}
```

不需要修改：

- `deepseek.models.ts`
- `deepseek.ts`
- `openai-completions.ts`
- Agent loop

验证：

```ts
if (!DEEPSEEK_MODELS["deepseek-example"]) {
  throw new Error("model was not loaded");
}
```

## 示例三：增加 OpenAI 兼容 Provider

假设目标 Provider 为 `example-ai`，使用 API Key 和 `/chat/completions`。

需要增加：

```text
src/providers/data/example-ai.json
src/providers/example-ai.models.ts
src/providers/example-ai.ts
```

不需要复制新的 API，因为可复用：

```ts
import { openAICompletionsApi } from "../api/openai-completions.lazy.ts";
```

模型数据必须根据真实协议设置 `compat`。例如上游只接受 `max_tokens`：

```json
{
  "compat": {
    "maxTokensField": "max_tokens",
    "supportsStore": false,
    "supportsDeveloperRole": false
  }
}
```

Provider：

```ts
export function exampleAIProvider(): Provider<"openai-completions"> {
  return createProvider({
    id: "example-ai",
    name: "Example AI",
    baseUrl: "https://api.example.ai",
    auth: {
      apiKey: envApiKeyAuth(
        "Example AI API key",
        ["EXAMPLE_AI_API_KEY"]
      )
    },
    models: Object.values(EXAMPLE_AI_MODELS),
    api: openAICompletionsApi()
  });
}
```

入口：

```ts
export { exampleAIProvider } from "./providers/example-ai.ts";
export { EXAMPLE_AI_MODELS } from "./providers/example-ai.models.ts";
```

## 示例四：增加新协议

假设 pi 中 Provider 使用 `example-messages`，Apollo 尚未包含。

先确定 pi 调用链：

```text
providers/example.ts
  → api/example-messages.lazy.ts
  → api/example-messages.ts
  → utils/...
  → SDK
```

工作顺序：

1. 复制 Provider、模型目录和模型数据。
2. 复制 lazy API。
3. 复制 API 主文件。
4. 递归复制主文件静态依赖。
5. 将 SDK 版本写入 `package.json`。
6. 在 `types.ts` 增加 `KnownApi` 和 options 类型。
7. 在 `models.ts` 补目标链路必需的最小能力。
8. 从 `index.ts` 导出目录、Provider 和 stream 入口。
9. 使用 mock SDK 流验证事件。

不要先写一个“临时精简版”协议。先保持 pi 行为一致，再由独立需求决定是否重构。

## Mock 流验证示例

OpenAI 兼容 API 可注入自定义 fetch：

```ts
import {
  DEEPSEEK_MODELS,
  normalizeContext,
  streamSimple
} from "@apollo/ai";

const model = DEEPSEEK_MODELS["deepseek-flash"];
const context = normalizeContext({
  messages: [{
    role: "user",
    content: "ping",
    timestamp: Date.now()
  }]
});

const fetch = async (_url: string, init?: RequestInit) => {
  const body = JSON.parse(String(init?.body));
  if (body.model !== model.id) {
    throw new Error("unexpected model");
  }

  const chunk = {
    id: "chatcmpl_test",
    model: model.id,
    choices: [{
      index: 0,
      delta: { content: "ok" },
      finish_reason: "stop"
    }],
    usage: {
      prompt_tokens: 2,
      completion_tokens: 1
    }
  };

  return new Response(
    `data: ${JSON.stringify(chunk)}\n\ndata: [DONE]\n\n`,
    {
      status: 200,
      headers: {
        "content-type": "text/event-stream"
      }
    }
  );
};

const response = await streamSimple(model, context, {
  apiKey: "test",
  fetch,
  reasoning: "high"
}).result();

if (response.stopReason !== "stop") {
  throw new Error("unexpected stop reason");
}
```

这个验证不访问真实 Provider，仍覆盖：

- 请求体构造
- SDK 流消费
- SSE 解析
- text block
- usage
- finish reason
- 最终 result

