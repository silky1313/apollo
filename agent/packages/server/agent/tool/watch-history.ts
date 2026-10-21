import type { AgentTool } from "@earendil-works/pi-agent-core"
import { Type } from "@earendil-works/pi-ai"

import type { MainServerClient } from "../../client/server.js"

const watchHistoryParameters = Type.Object({})

export function createWatchHistoryTool(
  userId: number,
  server: MainServerClient,
): AgentTool<typeof watchHistoryParameters> {
  return {
    name: "get_watch_history",
    label: "观影记录",
    description: "读取当前用户的观影记录。watching 是正在看，finished 是已看完，barelyWatched 是点开未看。没有参数。",
    parameters: watchHistoryParameters,
    execute: async (_toolCallId, _params, signal) => ({
      content: [{ type: "text", text: await server.watchHistory(userId, signal) }],
      details: undefined,
    }),
  }
}
