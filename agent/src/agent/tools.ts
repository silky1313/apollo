import type { AgentTool } from "@earendil-works/pi-agent-core"
import { Type } from "@earendil-works/pi-ai"

import type { ServerConfig } from "../config/config.js"

const searchParams = Type.Object({
  query: Type.String({ minLength: 1, description: "文件名子串，大小写不敏感，至少 1 个字符" }),
  limit: Type.Optional(Type.Integer({ minimum: 1, maximum: 30, description: "返回条数，默认 20，最大 30" })),
})

const historyParams = Type.Object({})

export function movieTools(userId: number, server: ServerConfig): AgentTool[] {
  return [searchVideos(server), watchHistory(userId, server)]
}

function searchVideos(server: ServerConfig): AgentTool<typeof searchParams> {
  return {
    name: "search_videos",
    label: "搜索片库",
    description: "按文件名在片库里搜索视频。没有命中时返回空列表。",
    parameters: searchParams,
    execute: async (_toolCallId, params, signal) => {
      const query: Record<string, string> = { query: params.query }
      if (params.limit !== undefined) query.limit = String(params.limit)
      const text = await internalGet(server, "/internal/agent/videos/search", query, signal)
      return { content: [{ type: "text", text }], details: undefined }
    },
  }
}

// userId 只来自这次对话的登录用户，不交给模型填写。
function watchHistory(userId: number, server: ServerConfig): AgentTool<typeof historyParams> {
  return {
    name: "get_watch_history",
    label: "观影记录",
    description: "读取当前用户的观影记录。watching 是正在看，finished 是已看完，barelyWatched 是点开未看。没有参数。",
    parameters: historyParams,
    execute: async (_toolCallId, _params, signal) => {
      const text = await internalGet(server, "/internal/agent/history", { userId: String(userId) }, signal)
      return { content: [{ type: "text", text }], details: undefined }
    },
  }
}

async function internalGet(
  server: ServerConfig,
  path: string,
  query: Record<string, string>,
  signal?: AbortSignal,
): Promise<string> {
  if (!server.url) throw new Error("AGENT_SERVER_URL is not set")
  if (!server.token) throw new Error("AGENT_INTERNAL_TOKEN is not set")
  const url = new URL(path, server.url.endsWith("/") ? server.url : `${server.url}/`)
  for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value)
  const res = await fetch(url, {
    headers: { Authorization: `Bearer ${server.token}` },
    signal,
  })
  const text = await res.text()
  if (!res.ok) throw new Error(`${path} failed (${res.status}): ${text.slice(0, 500)}`)
  return text
}
