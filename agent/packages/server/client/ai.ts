import type { StreamFn } from "@earendil-works/pi-agent-core"
import { createModels, createProvider, hasApi, type Model } from "@earendil-works/pi-ai"
import { openAICompletionsApi } from "@earendil-works/pi-ai/api/openai-completions.lazy"

import type { AIConfig } from "../config/config.js"

export type AIRuntime = {
  model: Model<"openai-completions">
  streamFn: StreamFn
  getApiKey: () => string | undefined
}

export interface RuntimeProvider {
  get(): AIRuntime
}

export class AIRuntimeProvider implements RuntimeProvider {
  private runtime?: AIRuntime

  constructor(private readonly config: AIConfig) {}

  get(): AIRuntime {
    return (this.runtime ??= createRuntime(this.config))
  }
}

function createRuntime(config: AIConfig): AIRuntime {
  const providerID = "apollo"
  const model: Model<"openai-completions"> = {
    id: config.model,
    name: config.model,
    api: "openai-completions",
    provider: providerID,
    baseUrl: config.baseURL,
    reasoning: false,
    input: ["text"],
    cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
    contextWindow: 128000,
    maxTokens: 8192,
  }

  const models = createModels()
  models.setProvider(
    createProvider({
      id: providerID,
      baseUrl: config.baseURL,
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
  const resolved = models.getModel(providerID, config.model)
  if (!resolved || !hasApi(resolved, "openai-completions")) {
    throw new Error("model is not configured")
  }
  return {
    model: resolved,
    streamFn: (selected, context, options) => models.streamSimple(selected, context, options),
    getApiKey: () => config.apiKey || undefined,
  }
}
