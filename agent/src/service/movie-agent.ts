import { Agent, type AgentMessage, type AgentTool } from "@earendil-works/pi-agent-core"
import { Type } from "@earendil-works/pi-ai"

import type { SessionStore } from "../agent/session.js"
import type { RuntimeProvider } from "../client/ai.js"
import type { MainServerClient } from "../client/server.js"

export type StreamEvent =
  | { type: "content"; content: string }
  | { type: "error"; error: string }
  | { type: "done" }

export class MovieAgentService {
  constructor(
    private readonly sessions: SessionStore,
    private readonly runtime: RuntimeProvider,
    private readonly server: MainServerClient,
  ) {}

  async stream(
    chatId: string,
    userId: number,
    content: string,
    emit: (event: StreamEvent) => void,
    signal: AbortSignal,
  ): Promise<void> {
    const session = this.sessions.get(userId, chatId) ?? this.sessions.create(userId, chatId)
    session.append({ role: "user", content, timestamp: Date.now() })
    const runtime = this.runtime.get()
    const agent = new Agent({
      initialState: {
        systemPrompt: buildMoviePrompt(),
        model: runtime.model,
        tools: movieTools(userId, this.server),
        messages: session.messages(),
      },
      streamFn: runtime.streamFn,
      getApiKey: runtime.getApiKey,
    })

    agent.subscribe((event) => {
      if (event.type === "message_update" && event.assistantMessageEvent.type === "text_delta") {
        if (!signal.aborted && event.assistantMessageEvent.delta) {
          emit({ type: "content", content: event.assistantMessageEvent.delta })
        }
        return
      }
      if (event.type !== "message_end" || !keepMessage(event.message)) return
      if (
        event.message.role === "assistant" &&
        event.message.stopReason === "error" &&
        event.message.errorMessage &&
        !signal.aborted
      ) {
        emit({ type: "error", error: event.message.errorMessage })
      }
      session.append(event.message)
    })

    const onAbort = () => agent.abort()
    signal.addEventListener("abort", onAbort)
    try {
      await agent.continue()
    } finally {
      signal.removeEventListener("abort", onAbort)
    }
    if (!signal.aborted) emit({ type: "done" })
  }
}

export function keepMessage(message: AgentMessage): boolean {
  if (message.role === "toolResult") return true
  if (message.role !== "assistant") return false
  return message.stopReason !== "aborted"
}

export function buildMoviePrompt(): string {
  return `你是 Apollo 的电影推荐助手。

- 推荐电影，或用户问看过什么时，先调用 get_watch_history
- 用户问库里有没有某部片子时，先调用 search_videos
- 正在看的可以说出上次看到的位置
- 已看完的不要主动再推荐
- 点开未看不算看过
- 查不到就直接说没有`
}

const searchParams = Type.Object({
  query: Type.String({ minLength: 1, description: "文件名子串，大小写不敏感，至少 1 个字符" }),
  limit: Type.Optional(Type.Integer({ minimum: 1, maximum: 30, description: "返回条数，默认 20，最大 30" })),
})
const historyParams = Type.Object({})

export function movieTools(userId: number, server: MainServerClient): AgentTool[] {
  return [searchVideos(server), watchHistory(userId, server)]
}

function searchVideos(server: MainServerClient): AgentTool<typeof searchParams> {
  return {
    name: "search_videos",
    label: "搜索片库",
    description: "按文件名在片库里搜索视频。没有命中时返回空列表。",
    parameters: searchParams,
    execute: async (_toolCallId, params, signal) => ({
      content: [{
        type: "text",
        text: await server.searchVideos(params.query, params.limit, signal),
      }],
      details: undefined,
    }),
  }
}

function watchHistory(userId: number, server: MainServerClient): AgentTool<typeof historyParams> {
  return {
    name: "get_watch_history",
    label: "观影记录",
    description: "读取当前用户的观影记录。watching 是正在看，finished 是已看完，barelyWatched 是点开未看。没有参数。",
    parameters: historyParams,
    execute: async (_toolCallId, _params, signal) => ({
      content: [{ type: "text", text: await server.watchHistory(userId, signal) }],
      details: undefined,
    }),
  }
}
