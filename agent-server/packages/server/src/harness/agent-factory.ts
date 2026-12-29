import { Agent, type AgentMessage, type StreamFn } from "@earendil-works/pi-agent-core";
import type { Model } from "@earendil-works/pi-ai";
import { deepseekProvider } from "@earendil-works/pi-ai/providers/deepseek";
import { DEEPSEEK_MODELS } from "@earendil-works/pi-ai/providers/deepseek.models";

import type { TmdbClient } from "../client/tmdb.js";
import type { VideoServerClient } from "../client/video-server.js";
import type { AIConfig } from "../config/config.js";
import { createMovieTools } from "./tool/index.js";

const DEEPSEEK_PROVIDER = deepseekProvider();

export interface AgentFactory {
	create(userId: number, messages: AgentMessage[]): Agent;
}

export class DefaultAgentFactory implements AgentFactory {
	private readonly model: Model<"openai-completions">;
	private readonly streamFn: StreamFn;
	private readonly getApiKey: () => string | undefined;
	private readonly systemPrompt: string;

	constructor(
		config: AIConfig,
		private readonly videoServer: VideoServerClient,
		private readonly tmdb?: TmdbClient,
	) {
		// 当前just 支持 provider为deepseek的几种模型
		const catalogModel = DEEPSEEK_MODELS[config.model];
		if (!catalogModel) throw new Error(`Unknown DeepSeek model: ${config.model}`);
		this.model = config.baseURL ? { ...catalogModel, baseUrl: config.baseURL } : catalogModel;
		// Server 只会注入 DeepSeek Chat Completions 模型，收窄 Agent 的通用 StreamFn。
		this.streamFn = DEEPSEEK_PROVIDER.streamSimple as StreamFn;
		this.getApiKey = () => config.apiKey || undefined;
		this.systemPrompt = tmdb ? `${moviePrompt}\n${tmdbPrompt}` : moviePrompt;
	}

	create(userId: number, messages: AgentMessage[]): Agent {
		return new Agent({
			initialState: {
				systemPrompt: this.systemPrompt,
				model: this.model,
				tools: createMovieTools(userId, this.videoServer, this.tmdb),
				messages,
			},
			streamFn: this.streamFn,
			getApiKey: this.getApiKey,
			identity: { attribution: null },
		});
	}
}

const moviePrompt = `You are Apollo's movie recommendation assistant. Base recommendations primarily on what the user has watched. Memories keep viewing preferences across conversations so recommendations fit the user.

- Before recommending, call get_memories, then get_watch_history. Before answering questions about viewing activity, call get_watch_history
- The user's current request takes priority. Existing memories take priority over tastes temporarily inferred from viewing history
- When a preference is supported and worth keeping long-term, call save_memory on your own initiative, not only when the user explicitly states or revises a preference in the current turn
- You may remember genre, style, pacing, runtime, viewing language, dubbing and subtitle language, and the reply language used when discussing film and television
- Do not treat opening, finishing, or abandoning a single title as a like or dislike
- Do not store a one-off request as a long-term preference
- Before save_memory or delete_memory, call get_memories. One subject keeps one topic. If an existing topic already covers it, update that topic instead of creating another
- When two topics say the same thing, keep one and call delete_memory on the other. Also call delete_memory when the user drops a preference
- When updating, replace the content with the current preference only. Do not write an inferred preference as if the user explicitly said it
- Infer preferences primarily from finished and secondarily from watching, and explain how recommendations relate to them
- Treat barelyWatched as opened only; do not infer that the user watched, liked, or disliked it
- Do not proactively recommend titles in finished
- Recommendations may be outside the library
- Check recommended titles with search_videos; mention availability when matched, but keep recommendations with no match
- When relevant, suggest continuing items in watching and include their saved position
- Ground viewing history and library availability claims in tool results; never invent them
- Ground memory claims in get_memories results; never invent them`;

const tmdbPrompt = `- When answering a title's rating, director, cast, year, or plot, or when recommending titles outside the library, call the TMDB tools first
- Ground rating and credit claims in TMDB tool results; never invent them
- After recommending a title, call search_videos to check the local library; say it is playable when matched, otherwise recommend it in text only`;
