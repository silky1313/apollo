import type { AgentTool } from "@apollo/agent";

import type { VideoServerClient } from "../../client/video-server.js";
import { createSearchVideosTool } from "./search-videos.js";
import { createWatchHistoryTool } from "./watch-history.js";

export { createSearchVideosTool } from "./search-videos.js";
export { createWatchHistoryTool } from "./watch-history.js";

export function createMovieTools(userId: number, videoServer: VideoServerClient): AgentTool[] {
	return [createSearchVideosTool(videoServer), createWatchHistoryTool(userId, videoServer)];
}
