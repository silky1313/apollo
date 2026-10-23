import type { AgentTool } from "@earendil-works/pi-agent-core";

import type { MainServerClient } from "../../client/server.js";
import { createSearchVideosTool } from "./search-videos.js";
import { createWatchHistoryTool } from "./watch-history.js";

export { createSearchVideosTool } from "./search-videos.js";
export { createWatchHistoryTool } from "./watch-history.js";

export function createMovieTools(userId: number, server: MainServerClient): AgentTool[] {
	return [createSearchVideosTool(server), createWatchHistoryTool(userId, server)];
}
