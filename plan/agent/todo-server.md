# server

server 去掉 pi，改接 `@apollo/agent` 和 `@apollo/ai`。模型调用只做 DeepSeek。

运行时不依赖 pi 包。缺的实现从 pi 原样拷贝，不改写协议。

`@apollo/agent` 已经只依赖 `@apollo/ai`。剩下要改的是 `packages/server`。

## 边界

| 包              | 职责                                                 |
| --------------- | ---------------------------------------------------- |
| `@apollo/ai`    | DeepSeek 官方模型调用                                |
| `@apollo/agent` | loop 已有。`streamFn` 由调用方注入                   |
| server          | 配置、会话、SSE、工具。`client/ai` 只取模型和 apiKey |

会话、handler、service、dao、主站 client、电影工具的行为保持现状。Go 主服务不改。agent loop 不改。

## 第一步：已完成：ai

全面参考 pi 的 ai 包，只保证支持 DeepSeek 官方模型调用，把需要的部分拷到自己的 ai 包。

## 第二步：未完成：server

1. 换依赖。`package.json` 去掉 `@earendil-works/pi-agent-core`、`@earendil-works/pi-ai`，改为 `@apollo/agent`、`@apollo/ai`。
2. 换 import。`Agent`、`AgentMessage`、`AgentEvent`、`AgentTool` 改从 `@apollo/agent` 引入；`Type` 改从 `@apollo/ai` 引入。工具、会话、SSE 逻辑不动。
3. 重写 `client/ai.ts`。删掉 pi 的 `createModels`、`createProvider`、`openAICompletionsApi`。

```ts
const model = DEEPSEEK_MODELS[config.model];
if (!model) throw new Error(`Unknown DeepSeek model: ${config.model}`);
return {
  model: config.baseURL ? { ...model, baseUrl: config.baseURL } : model,
  streamFn: streamSimple,
  getApiKey: () => config.apiKey || undefined,
};
```

4. 配置。`AI_MODEL` 必填，且必须是 `DEEPSEEK_MODELS` 的 key。`AI_BASE_URL` 缺省时用模型目录里的 `baseUrl`。`AI_API_KEY` 启动不校验。

## 不做

- 再改请求体或 SSE 解析
- 拷 pi 的整份 `models.ts`、其他 provider 的入口
- 改 agent loop
- 改 Go 主服务
- 改、跑 server 测试
