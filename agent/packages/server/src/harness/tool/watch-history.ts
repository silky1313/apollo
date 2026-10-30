import type { AgentTool } from "@apollo/agent";
import { Type } from "@earendil-works/pi-ai";

import type { MainServerClient } from "../../client/server.js";

const watchHistoryParameters = Type.Object({});

export function createWatchHistoryTool(
	userId: number,
	server: MainServerClient,
): AgentTool<typeof watchHistoryParameters> {
	return {
		name: "get_watch_history",
		label: "Viewing History",
		description:
			"Get the current user's viewing history. watching means in progress, finished means completed, and barelyWatched means opened but not meaningfully watched. Takes no parameters.",
		parameters: watchHistoryParameters,
		execute: async (_toolCallId, _params, signal) => ({
			content: [{ type: "text", text: await server.watchHistory(userId, signal) }],
			details: undefined,
		}),
	};
}
