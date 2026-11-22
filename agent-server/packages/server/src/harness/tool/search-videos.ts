import type { AgentTool } from "@earendil-works/pi-agent-core";
import { Type } from "typebox";

import type { VideoServerClient } from "../../client/video-server.js";

const searchVideosParameters = Type.Object({
	query: Type.String({
		minLength: 1,
		description: "Case-insensitive filename substring; must contain at least one character",
	}),
	limit: Type.Optional(
		Type.Integer({
			minimum: 1,
			maximum: 30,
			description: "Number of results to return; defaults to 20, maximum 30",
		}),
	),
});

export function createSearchVideosTool(videoServer: VideoServerClient): AgentTool<typeof searchVideosParameters> {
	return {
		name: "search_videos",
		label: "Search Library",
		description: "Search the video library by filename. Returns an empty array when no matches are found.",
		parameters: searchVideosParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [
				{
					type: "text",
					text: await videoServer.searchVideos(params.query, params.limit, signal),
				},
			],
			details: undefined,
		}),
	};
}
