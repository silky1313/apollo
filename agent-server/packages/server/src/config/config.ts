import { DEEPSEEK_MODELS } from "@earendil-works/pi-ai/providers/deepseek.models";

export type AIConfig = {
	apiKey: string;
	baseURL: string;
	model: keyof typeof DEEPSEEK_MODELS;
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

export type Config = {
	port: number;
	ai: AIConfig;
	videoServer: VideoServerConfig;
	mysql: MySQLConfig;
};

export function loadConfig(env: NodeJS.ProcessEnv = process.env): Config {
	const port = Number(env.AGENT_SERVER_PORT || 3001);
	const mysqlPort = Number(env.MYSQL_PORT || 3306);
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
