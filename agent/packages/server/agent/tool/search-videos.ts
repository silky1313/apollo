import type { AgentTool } from "@earendil-works/pi-agent-core"
import { Type } from "@earendil-works/pi-ai"

import type { MainServerClient } from "../../client/server.js"

const searchVideosParameters = Type.Object({
  query: Type.String({ minLength: 1, description: "文件名子串，大小写不敏感，至少 1 个字符" }),
  limit: Type.Optional(Type.Integer({ minimum: 1, maximum: 30, description: "返回条数，默认 20，最大 30" })),
})

export function createSearchVideosTool(server: MainServerClient): AgentTool<typeof searchVideosParameters> {
  return {
    name: "search_videos",
    label: "搜索片库",
    description: "按文件名在片库里搜索视频。没有命中时返回空列表。",
    parameters: searchVideosParameters,
    execute: async (_toolCallId, params, signal) => ({
      content: [
        {
          type: "text",
          text: await server.searchVideos(params.query, params.limit, signal),
        },
      ],
      details: undefined,
    }),
  }
}
