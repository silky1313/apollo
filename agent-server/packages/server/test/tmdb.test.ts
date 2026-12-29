import assert from "node:assert/strict";
import test from "node:test";

import { HTTPTmdbClient, resolveTmdbGenreId, type TmdbClient } from "../src/client/tmdb.ts";
import type { VideoServerClient } from "../src/client/video-server.ts";
import { createMovieTools } from "../src/harness/tool/index.ts";

const tmdbConfig = {
	apiKey: "plain-key",
	baseURL: "https://api.themoviedb.org/3",
	language: "zh-CN",
};

class FakeVideoServer implements VideoServerClient {
	searchVideos(): Promise<string> {
		return Promise.resolve("[]");
	}
	watchHistory(): Promise<string> {
		return Promise.resolve("{}");
	}
	getMemories(): Promise<string> {
		return Promise.resolve("[]");
	}
	saveMemory(): Promise<string> {
		return Promise.resolve("[]");
	}
	deleteMemory(): Promise<string> {
		return Promise.resolve("[]");
	}
}

class FakeTmdb implements TmdbClient {
	search(): Promise<string> {
		return Promise.resolve("[]");
	}
	details(): Promise<string> {
		return Promise.resolve("{}");
	}
	discover(): Promise<string> {
		return Promise.resolve("[]");
	}
}

function jsonResponse(body: unknown, status = 200): Response {
	return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

test("createMovieTools registers TMDB tools only when a client is provided", () => {
	const withoutTmdb = createMovieTools(1, new FakeVideoServer()).map((tool) => tool.name);
	assert.deepEqual(withoutTmdb, [
		"search_videos",
		"get_memories",
		"get_watch_history",
		"save_memory",
		"delete_memory",
	]);

	const withTmdb = createMovieTools(1, new FakeVideoServer(), new FakeTmdb()).map((tool) => tool.name);
	assert.deepEqual(withTmdb.slice(-3), ["tmdb_search", "tmdb_details", "tmdb_discover"]);
});

test("HTTPTmdbClient uses api_key query auth for a v3 key", async () => {
	let requested: URL | undefined;
	const client = new HTTPTmdbClient(tmdbConfig, async (input) => {
		requested = new URL(String(input));
		return jsonResponse({ results: [] });
	});
	await client.search({ query: "Dune", mediaType: "movie", limit: 8 });
	assert.equal(requested?.searchParams.get("api_key"), "plain-key");
	assert.equal(requested?.searchParams.get("language"), "zh-CN");
	assert.equal(requested?.pathname, "/3/search/movie");
});

test("HTTPTmdbClient uses bearer auth for a read access token", async () => {
	let authorization = "";
	let requested: URL | undefined;
	const client = new HTTPTmdbClient({ ...tmdbConfig, apiKey: "aaa.bbb.ccc" }, async (input, init) => {
		requested = new URL(String(input));
		authorization = new Headers(init?.headers).get("Authorization") ?? "";
		return jsonResponse({ results: [] });
	});
	await client.search({ query: "Dune", mediaType: "movie", limit: 8 });
	assert.equal(authorization, "Bearer aaa.bbb.ccc");
	assert.equal(requested?.searchParams.get("api_key"), null);
});

test("tmdb_search multi filters people and trims title fields", async () => {
	const client = new HTTPTmdbClient(tmdbConfig, async () =>
		jsonResponse({
			results: [
				{ media_type: "person", id: 1, name: "Denis Villeneuve" },
				{
					media_type: "movie",
					id: 438631,
					title: "沙丘",
					original_title: "Dune",
					release_date: "2021-09-15",
					vote_average: 7.8,
					vote_count: 12000,
					overview: "保罗的故事",
					poster_path: "/dune.jpg",
				},
			],
		}),
	);
	const results = JSON.parse(await client.search({ query: "沙丘", mediaType: "multi", limit: 8 })) as Array<
		Record<string, unknown>
	>;
	assert.equal(results.length, 1);
	assert.deepEqual(results[0], {
		id: 438631,
		mediaType: "movie",
		title: "沙丘",
		originalTitle: "Dune",
		year: "2021",
		rating: 7.8,
		voteCount: 12000,
		overview: "保罗的故事",
	});
});

test("tmdb_details truncates cast and recommendations", async () => {
	const client = new HTTPTmdbClient(tmdbConfig, async () =>
		jsonResponse({
			id: 438631,
			title: "沙丘",
			original_title: "Dune",
			release_date: "2021-09-15",
			vote_average: 7.8,
			vote_count: 12000,
			overview: "保罗的故事",
			runtime: 155,
			genres: [{ name: "科幻" }, { name: "冒险" }],
			credits: {
				crew: [
					{ job: "Director", name: "Denis Villeneuve" },
					{ job: "Writer", name: "Jon Spaihts" },
				],
				cast: Array.from({ length: 10 }, (_, index) => ({
					name: `Actor ${index + 1}`,
					character: `Role ${index + 1}`,
				})),
			},
			recommendations: {
				results: Array.from({ length: 8 }, (_, index) => ({
					id: index + 1,
					title: `Movie ${index + 1}`,
					original_title: `Movie ${index + 1}`,
					release_date: "2020-01-01",
					vote_average: 7,
					vote_count: 100,
					overview: "",
				})),
			},
		}),
	);
	const details = JSON.parse(await client.details({ mediaType: "movie", id: 438631 })) as {
		directors: string[];
		cast: unknown[];
		recommendations: unknown[];
		runtime: number;
	};
	assert.deepEqual(details.directors, ["Denis Villeneuve"]);
	assert.equal(details.runtime, 155);
	assert.equal(details.cast.length, 8);
	assert.equal(details.recommendations.length, 6);
});

test("resolveTmdbGenreId maps Chinese and English names", () => {
	assert.equal(resolveTmdbGenreId("movie", "科幻"), 878);
	assert.equal(resolveTmdbGenreId("movie", "Science Fiction"), 878);
	assert.equal(resolveTmdbGenreId("tv", "悬疑"), 9648);
	assert.throws(() => resolveTmdbGenreId("movie", "unknown-genre"), /Unknown genre/);
});

test("HTTPTmdbClient maps HTTP errors and timeouts", async () => {
	const unauthorized = new HTTPTmdbClient(tmdbConfig, async () =>
		jsonResponse({ status_message: "Invalid API key" }, 401),
	);
	await assert.rejects(
		() => unauthorized.search({ query: "Dune", mediaType: "movie", limit: 8 }),
		/authentication failed/,
	);

	const missing = new HTTPTmdbClient(tmdbConfig, async () => jsonResponse({}, 404));
	await assert.rejects(() => missing.details({ mediaType: "movie", id: 1 }), /not found/);

	const limited = new HTTPTmdbClient(tmdbConfig, async () => jsonResponse({}, 429));
	await assert.rejects(
		() => limited.discover({ mediaType: "movie", minVotes: 200, sortBy: "popularity", limit: 8 }),
		/rate limited/,
	);

	const timedOut = new HTTPTmdbClient(
		tmdbConfig,
		(_input, init) =>
			new Promise((_resolve, reject) => {
				init?.signal?.addEventListener("abort", () => reject(init.signal?.reason ?? new Error("aborted")));
			}),
		20,
	);
	await assert.rejects(() => timedOut.search({ query: "Dune", mediaType: "movie", limit: 8 }), /timed out/);
});
