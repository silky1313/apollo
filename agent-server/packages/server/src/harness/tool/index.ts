import type { AgentTool } from "@earendil-works/pi-agent-core";

import type { TmdbClient } from "../../client/tmdb.js";
import type { VideoServerClient } from "../../client/video-server.js";
import { createDeleteMemoryTool, createGetMemoriesTool, createSaveMemoryTool } from "./memories.js";
import { createSearchVideosTool } from "./search-videos.js";
import { createTmdbTools } from "./tmdb.js";
import { createWatchHistoryTool } from "./watch-history.js";

export { createDeleteMemoryTool, createGetMemoriesTool, createSaveMemoryTool } from "./memories.js";
export { createSearchVideosTool } from "./search-videos.js";
export { createTmdbDetailsTool, createTmdbDiscoverTool, createTmdbSearchTool, createTmdbTools } from "./tmdb.js";
export { createWatchHistoryTool } from "./watch-history.js";

export function createMovieTools(userId: number, videoServer: VideoServerClient, tmdb?: TmdbClient): AgentTool[] {
	const tools: AgentTool[] = [
		createSearchVideosTool(videoServer),
		createGetMemoriesTool(userId, videoServer),
		createWatchHistoryTool(userId, videoServer),
		createSaveMemoryTool(userId, videoServer),
		createDeleteMemoryTool(userId, videoServer),
	];
	if (tmdb) tools.push(...createTmdbTools(tmdb));
	return tools;
}
