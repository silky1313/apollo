import { Agent, type AgentMessage } from "@earendil-works/pi-agent-core"
import type { Usage } from "@earendil-works/pi-ai"

import type { Config } from "./config.js"
import type { Runtime } from "./model.js"
import { buildMoviePrompt } from "./prompt.js"
import { contentEvent, doneEvent, errorEvent } from "./sse.js"
import { movieTools } from "./tools.js"
import type { Message } from "./types.js"

const emptyUsage: Usage = {
  input: 0,
  output: 0,
  cacheRead: 0,
  cacheWrite: 0,
  totalTokens: 0,
  cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, total: 0 },
}

export async function streamMovieChat(
  runtime: Runtime,
  cfg: Config,
  messages: Message[],
  userId: number,
  write: (chunk: string) => void,
  signal: AbortSignal,
): Promise<void> {
  const agent = new Agent({
    initialState: {
      systemPrompt: buildMoviePrompt(),
      model: runtime.model,
      tools: movieTools(userId, cfg.server),
      messages: toAgentMessages(messages, runtime.model),
    },
    streamFn: runtime.streamFn,
    getApiKey: runtime.getApiKey,
  })

  // 只把正文增量写给浏览器，工具调用留在 agent 进程里。
  agent.subscribe((event) => {
    if (signal.aborted) return
    if (event.type === "message_update" && event.assistantMessageEvent.type === "text_delta") {
      if (event.assistantMessageEvent.delta) write(contentEvent(event.assistantMessageEvent.delta))
      return
    }
    if (
      event.type === "message_end" &&
      event.message.role === "assistant" &&
      event.message.stopReason === "error" &&
      event.message.errorMessage
    ) {
      write(errorEvent(event.message.errorMessage))
    }
  })

  const onAbort = () => agent.abort()
  signal.addEventListener("abort", onAbort)
  try {
    await agent.continue()
  } catch (err) {
    if (signal.aborted) return
    write(errorEvent(err instanceof Error ? err.message : String(err)))
  } finally {
    signal.removeEventListener("abort", onAbort)
  }
  if (signal.aborted) return
  write(doneEvent())
}

function toAgentMessages(messages: Message[], model: Runtime["model"]): AgentMessage[] {
  return messages.map((message) => {
    if (message.role === "user") {
      return { role: "user" as const, content: message.content, timestamp: Date.now() }
    }
    return {
      role: "assistant" as const,
      content: [{ type: "text" as const, text: message.content }],
      api: model.api,
      provider: model.provider,
      model: model.id,
      stopReason: "stop" as const,
      usage: emptyUsage,
      timestamp: Date.now(),
    }
  })
}
