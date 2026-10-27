import { DEEPSEEK_MODELS } from "@earendil-works/pi-ai/providers/deepseek.models";

export type AIConfig = {
	apiKey: string;
	baseURL: string;
	model: keyof typeof DEEPSEEK_MODELS;
};

export type ServerConfig = {
	url: string;
	token: string;
};

export type SessionConfig = {
	dir: string;
};

export type AgentRuntimeConfig = {
	idleTtlMs: number; // 会话空闲时间
	maxIdle: number; // 最大空闲会话数
	sweepIntervalMs: number; // 清理过期会话间隔时间
};

export type MySQLConfig = {
	host: string;
	port: number;
	database: string;
	user: string;
	password: string;
};

export type Config = {
	port: number;
	ai: AIConfig;
	server: ServerConfig;
	session: SessionConfig;
	agentRuntime: AgentRuntimeConfig;
	mysql: MySQLConfig;
};

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
	const port = Number(env.AGENT_PORT || 3001);
	const mysqlPort = Number(env.MYSQL_PORT || 3306);
	const idleTtlMs = Number(env.AGENT_SESSION_IDLE_TTL_MS || 1_800_000);
	const maxIdle = Number(env.AGENT_SESSION_MAX_IDLE || 100);
	const sweepIntervalMs = Number(env.AGENT_SESSION_SWEEP_INTERVAL_MS || 60_000);
	const aiModel = env.AI_MODEL?.trim() ?? "";
	if (aiModel === "") throw new Error("AI_MODEL is not set");
	if (!isDeepSeekModel(aiModel)) throw new Error(`Unknown DeepSeek model: ${aiModel}`);
	const config: Config = {
		port: Number.isInteger(port) && port > 0 ? port : 3001,
		ai: {
			apiKey: env.AI_API_KEY ?? "",
			baseURL: (env.AI_BASE_URL ?? "").replace(/\/$/, ""),
			model: aiModel,
		},
		server: {
			url: (env.AGENT_SERVER_URL ?? "").replace(/\/$/, ""),
			token: env.AGENT_INTERNAL_TOKEN ?? "",
		},
		session: {
			dir: env.SESSION_DIR?.trim() || "./data/sessions",
		},
		agentRuntime: {
			idleTtlMs: Number.isSafeInteger(idleTtlMs) && idleTtlMs > 0 ? idleTtlMs : 1_800_000,
			maxIdle: Number.isSafeInteger(maxIdle) && maxIdle >= 0 ? maxIdle : 100,
			sweepIntervalMs: Number.isSafeInteger(sweepIntervalMs) && sweepIntervalMs > 0 ? sweepIntervalMs : 60_000,
		},
		mysql: {
			host: env.MYSQL_HOST?.trim() ?? "",
			port: Number.isInteger(mysqlPort) && mysqlPort > 0 ? mysqlPort : 3306,
			database: env.MYSQL_DATABASE?.trim() ?? "",
			user: env.MYSQL_USER?.trim() ?? "",
			password: env.MYSQL_PASSWORD ?? "",
		},
	};
	if (config.server.url === "") throw new Error("AGENT_SERVER_URL is not set");
	if (config.server.token === "") throw new Error("AGENT_INTERNAL_TOKEN is not set");
	if (config.mysql.host === "") throw new Error("MYSQL_HOST is not set");
	if (config.mysql.database === "") throw new Error("MYSQL_DATABASE is not set");
	if (config.mysql.user === "") throw new Error("MYSQL_USER is not set");
	return config;
}

function isDeepSeekModel(model: string): model is keyof typeof DEEPSEEK_MODELS {
	return Object.hasOwn(DEEPSEEK_MODELS, model);
}
