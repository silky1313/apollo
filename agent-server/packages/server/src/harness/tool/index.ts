import type { AgentTool } from "@earendil-works/pi-agent-core";

import type { VideoServerClient } from "../../client/video-server.js";
import { createSearchVideosTool } from "./search-videos.js";
import { createWatchHistoryTool } from "./watch-history.js";

export { createSearchVideosTool } from "./search-videos.js";
export { createWatchHistoryTool } from "./watch-history.js";

export function createMovieTools(userId: number, videoServer: VideoServerClient): AgentTool[] {
	return [createSearchVideosTool(videoServer), createWatchHistoryTool(userId, videoServer)];
}
