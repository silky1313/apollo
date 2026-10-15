import type { StreamFn } from "@earendil-works/pi-agent-core"
import { createModels, createProvider, hasApi, type Model } from "@earendil-works/pi-ai"
import { openAICompletionsApi } from "@earendil-works/pi-ai/api/openai-completions.lazy"

import type { Config } from "../config/config.js"

const providerID = "apollo"

export type Runtime = {
  model: Model<"openai-completions">
  streamFn: StreamFn
  getApiKey: () => string | undefined
}

export function createRuntime(cfg: Config): Runtime {
  // 注册一个model
  const model: Model<"openai-completions"> = {
    id: cfg.ai.model,
    name: cfg.ai.model,
    api: "openai-completions",
    provider: providerID,
    baseUrl: cfg.ai.baseURL,
    reasoning: false,
    input: ["text"],
    // 只填 Model 必填；请求不带 max_tokens，长度仍由服务商决定。
    cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    contextWindow: 128000,
    maxTokens: 8192,
  }

  // 创建一个models设置provider，provider提供model列表
  const models = createModels()
  models.setProvider(
    createProvider({
      id: providerID,
      baseUrl: cfg.ai.baseURL,
      auth: {
        apiKey: {
          name: "AI_API_KEY",
          resolve: async ({ credential }) => {
            const apiKey = credential?.key
            return apiKey ? { auth: { apiKey } } : { auth: {} }
          },
        },
      },
      models: [model],
      api: openAICompletionsApi(),
    }),
  )
  const resolved = models.getModel(providerID, cfg.ai.model)
  if (!resolved || !hasApi(resolved, "openai-completions")) {
    throw new Error("model is not configured")
  }
  return {
    model: resolved,
    streamFn: (model, context, options) => models.streamSimple(model, context, options),
    getApiKey: () => cfg.ai.apiKey || undefined,
  }
}
