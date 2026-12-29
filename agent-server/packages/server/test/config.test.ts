import assert from "node:assert/strict";
import test from "node:test";

import { loadConfig } from "../src/config/config.ts";

function baseEnv(overrides: NodeJS.ProcessEnv = {}): NodeJS.ProcessEnv {
	return {
		AI_MODEL: "deepseek-flash",
		VIDEO_SERVER_URL: "http://video-server:8080",
		AGENT_INTERNAL_TOKEN: "token",
		MYSQL_HOST: "mysql",
		MYSQL_DATABASE: "apollo",
		MYSQL_USER: "apollo",
		...overrides,
	};
}

test("tmdb config uses defaults and stays disabled without TMDB_API_KEY", () => {
	const config = loadConfig(baseEnv());
	assert.equal(config.tmdb.apiKey, "");
	assert.equal(config.tmdb.baseURL, "https://api.themoviedb.org/3");
	assert.equal(config.tmdb.language, "zh-CN");
});

test("tmdb config reads custom base URL, language, and trims the API key", () => {
	const config = loadConfig(
		baseEnv({
			TMDB_API_KEY: "  secret.token  ",
			TMDB_BASE_URL: "https://tmdb.example/3/",
			TMDB_LANGUAGE: "en-US",
		}),
	);
	assert.equal(config.tmdb.apiKey, "secret.token");
	assert.equal(config.tmdb.baseURL, "https://tmdb.example/3");
	assert.equal(config.tmdb.language, "en-US");
});
