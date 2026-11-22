import type { AgentTool } from "@earendil-works/pi-agent-core";
import { Type } from "typebox";

import type { VideoServerClient } from "../../client/video-server.js";

const watchHistoryParameters = Type.Object({});

export function createWatchHistoryTool(
	userId: number,
	videoServer: VideoServerClient,
): AgentTool<typeof watchHistoryParameters> {
	return {
		name: "get_watch_history",
		label: "Viewing History",
		description:
			"Get the current user's viewing history. watching means in progress, finished means completed, and barelyWatched means opened but not meaningfully watched. Takes no parameters.",
		parameters: watchHistoryParameters,
		execute: async (_toolCallId, _params, signal) => ({
			content: [{ type: "text", text: await videoServer.watchHistory(userId, signal) }],
			details: undefined,
		}),
	};
}
