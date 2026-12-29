import { DEEPSEEK_MODELS } from "@earendil-works/pi-ai/providers/deepseek.models";

export type CompactionConfig = {
	enabled: boolean;
	reserveTokens: number; // 预留的token数量，放置系统提示词，压缩上下文上的
	keepRecentTokens: number;
};

export const DEFAULT_COMPACTION_CONFIG: CompactionConfig = {
	enabled: true,
	reserveTokens: 16_384,
	keepRecentTokens: 20_000,
};

export type AIConfig = {
	apiKey: string;
	baseURL: string;
	model: keyof typeof DEEPSEEK_MODELS;
	compaction: CompactionConfig;
};

export type VideoServerConfig = {
	url: string;
	token: string;
};

export type MySQLConfig = {
	host: string;
	port: number;
	database: string;
	user: string;
	password: string;
};

export type TmdbConfig = {
	apiKey: string;
	baseURL: string;
	language: string;
};

export type Config = {
	port: number;
	ai: AIConfig;
	videoServer: VideoServerConfig;
	mysql: MySQLConfig;
	tmdb: TmdbConfig;
};

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
	const port = Number(env.AGENT_SERVER_PORT || 3001);
	const mysqlPort = Number(env.MYSQL_PORT || 3306);
	const aiModel = env.AI_MODEL?.trim() ?? "";
	if (aiModel === "") throw new Error("AI_MODEL is not set");
	if (!isDeepSeekModel(aiModel)) throw new Error(`Unknown DeepSeek model: ${aiModel}`);
	const compaction = {
		enabled: readBoolean(env.AI_COMPACTION_ENABLED, DEFAULT_COMPACTION_CONFIG.enabled),
		reserveTokens: readPositiveInteger(
			env.AI_COMPACTION_RESERVE_TOKENS,
			DEFAULT_COMPACTION_CONFIG.reserveTokens,
			"AI_COMPACTION_RESERVE_TOKENS",
		),
		keepRecentTokens: readPositiveInteger(
			env.AI_COMPACTION_KEEP_RECENT_TOKENS,
			DEFAULT_COMPACTION_CONFIG.keepRecentTokens,
			"AI_COMPACTION_KEEP_RECENT_TOKENS",
		),
	} satisfies CompactionConfig;
	const contextWindow = DEEPSEEK_MODELS[aiModel].contextWindow;
	if (compaction.reserveTokens >= contextWindow) {
		throw new Error("AI_COMPACTION_RESERVE_TOKENS must be smaller than the model context window");
	}
	if (compaction.keepRecentTokens >= contextWindow) {
		throw new Error("AI_COMPACTION_KEEP_RECENT_TOKENS must be smaller than the model context window");
	}
	const config: Config = {
		port: Number.isInteger(port) && port > 0 ? port : 3001,
		ai: {
			apiKey: env.AI_API_KEY ?? "",
			baseURL: (env.AI_BASE_URL ?? "").replace(/\/$/, ""),
			model: aiModel,
			compaction,
		},
		videoServer: {
			url: (env.VIDEO_SERVER_URL ?? "").replace(/\/$/, ""),
			token: env.AGENT_INTERNAL_TOKEN ?? "",
		},
		mysql: {
			host: env.MYSQL_HOST?.trim() ?? "",
			port: Number.isInteger(mysqlPort) && mysqlPort > 0 ? mysqlPort : 3306,
			database: env.MYSQL_DATABASE?.trim() ?? "",
			user: env.MYSQL_USER?.trim() ?? "",
			password: env.MYSQL_PASSWORD ?? "",
		},
		tmdb: {
			apiKey: env.TMDB_API_KEY?.trim() ?? "",
			baseURL: (env.TMDB_BASE_URL?.trim() || "https://api.themoviedb.org/3").replace(/\/$/, ""),
			language: env.TMDB_LANGUAGE?.trim() || "zh-CN",
		},
	};
	if (config.videoServer.url === "") throw new Error("VIDEO_SERVER_URL is not set");
	if (config.videoServer.token === "") throw new Error("AGENT_INTERNAL_TOKEN is not set");
	if (config.mysql.host === "") throw new Error("MYSQL_HOST is not set");
	if (config.mysql.database === "") throw new Error("MYSQL_DATABASE is not set");
	if (config.mysql.user === "") throw new Error("MYSQL_USER is not set");
	return config;
}

function isDeepSeekModel(model: string): model is keyof typeof DEEPSEEK_MODELS {
	return Object.hasOwn(DEEPSEEK_MODELS, model);
}

function readBoolean(value: string | undefined, fallback: boolean): boolean {
	if (value === undefined || value.trim() === "") return fallback;
	if (value === "1" || value.toLowerCase() === "true") return true;
	if (value === "0" || value.toLowerCase() === "false") return false;
	throw new Error(`Invalid boolean value: ${value}`);
}

function readPositiveInteger(value: string | undefined, fallback: number, name: string): number {
	if (value === undefined || value.trim() === "") return fallback;
	const parsed = Number(value);
	if (!Number.isInteger(parsed) || parsed <= 0) throw new Error(`${name} must be a positive integer`);
	return parsed;
}
