import { Agent, type AgentMessage } from "@earendil-works/pi-agent-core"

import type { Config } from "../config/config.js"
import type { Runtime } from "./model.js"
import { buildMoviePrompt } from "./prompt.js"
import { loadSession } from "./session.js"
import { contentEvent, doneEvent, errorEvent } from "./sse.js"
import { movieTools } from "./tools.js"

export async function streamMovieChat(
  runtime: Runtime,
  cfg: Config,
  chatId: string,
  userId: number,
  content: string,
  write: (chunk: string) => void,
  signal: AbortSignal,
): Promise<void> {
  const session = await loadSession(cfg.session.dir, userId, chatId)
  await session.append({ role: "user", content, timestamp: Date.now() })

  const agent = new Agent({
    initialState: {
      systemPrompt: buildMoviePrompt(),
      model: runtime.model,
      tools: movieTools(userId, cfg.server),
      messages: session.messages(),
    },
    streamFn: runtime.streamFn,
    getApiKey: runtime.getApiKey,
  })

  // 正文增量不落盘。助手消息在 message_end 才写入，中断不会留下半条。
  agent.subscribe(async (event) => {
    if (event.type === "message_update" && event.assistantMessageEvent.type === "text_delta") {
      if (signal.aborted || !event.assistantMessageEvent.delta) return
      write(contentEvent(event.assistantMessageEvent.delta))
      return
    }
    if (event.type !== "message_end") return
    if (!keepMessage(event.message)) return
    if (
      event.message.role === "assistant" &&
      event.message.stopReason === "error" &&
      event.message.errorMessage &&
      !signal.aborted
    ) {
      write(errorEvent(event.message.errorMessage))
    }
    await session.append(event.message)
  })

  const onAbort = () => agent.abort()
  signal.addEventListener("abort", onAbort)
  try {
    await agent.continue()
  } finally {
    signal.removeEventListener("abort", onAbort)
  }
  if (signal.aborted) return
  write(doneEvent())
}

export function keepMessage(message: AgentMessage): boolean {
  if (message.role === "toolResult") return true
  if (message.role !== "assistant") return false
  return message.stopReason !== "aborted"
}
