import { Agent, type AgentMessage } from "@apollo/agent";

import type { RuntimeProvider } from "../client/ai.js";
import type { MainServerClient } from "../client/server.js";
import { createMovieTools } from "./tool/index.js";

export interface AgentFactory {
	create(userId: number, messages: AgentMessage[]): Agent;
}

export class DefaultAgentFactory implements AgentFactory {
	constructor(
		private readonly runtime: RuntimeProvider,
		private readonly server: MainServerClient,
	) {}

	create(userId: number, messages: AgentMessage[]): Agent {
		const runtime = this.runtime.get();
		return new Agent({
			initialState: {
				systemPrompt: moviePrompt,
				model: runtime.model,
				tools: createMovieTools(userId, this.server),
				messages,
			},
			streamFn: runtime.streamFn,
			getApiKey: runtime.getApiKey,
		});
	}
}

const moviePrompt = `You are Apollo's movie recommendation assistant.

- Call get_watch_history before recommending movies or answering what the user has watched
- Call search_videos before answering whether a movie exists in the library
- Mention the last playback position for movies currently being watched
- Do not proactively recommend completed movies
- Opening an unwatched movie does not mean the user has watched it
- If no result is found, say so directly`;
