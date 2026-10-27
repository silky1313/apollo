import { Agent } from "@apollo/agent";

import type { RuntimeProvider } from "../../client/ai.js";
import type { MainServerClient } from "../../client/server.js";
import { AgentSession } from "./agent-session.js";
import type { SessionManager } from "./session-manager.js";
import { createMovieTools } from "../tool/index.js";

export class AgentSessionFactory {
	constructor(
		private readonly runtime: RuntimeProvider,
		private readonly server: MainServerClient,
	) {}

	create(userId: number, sessionManager: SessionManager): AgentSession {
		const runtime = this.runtime.get();
		const agent = new Agent({
			initialState: {
				systemPrompt: "",
				model: runtime.model,
				tools: createMovieTools(userId, this.server),
				messages: sessionManager.messages(),
			},
			streamFn: runtime.streamFn,
			getApiKey: runtime.getApiKey,
		});
		return new AgentSession(agent, sessionManager);
	}
}
