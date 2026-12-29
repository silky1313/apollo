import type { AgentTool } from "@earendil-works/pi-agent-core";
import { Type } from "typebox";

import type { TmdbClient } from "../../client/tmdb.js";

const searchMediaType = Type.Union([Type.Literal("multi"), Type.Literal("movie"), Type.Literal("tv")]);
const detailsMediaType = Type.Union([Type.Literal("movie"), Type.Literal("tv")]);
const discoverSort = Type.Union([Type.Literal("popularity"), Type.Literal("rating"), Type.Literal("release_date")]);

const tmdbSearchParameters = Type.Object({
	query: Type.String({
		minLength: 1,
		description: "Movie or TV title to search for",
	}),
	mediaType: Type.Optional(searchMediaType),
	year: Type.Optional(Type.Integer({ minimum: 1870, maximum: 2100, description: "Release year or first air year" })),
	limit: Type.Optional(
		Type.Integer({ minimum: 1, maximum: 15, description: "Number of results; defaults to 8, maximum 15" }),
	),
});

const tmdbDetailsParameters = Type.Object({
	mediaType: detailsMediaType,
	id: Type.Integer({ minimum: 1, description: "TMDB id returned by tmdb_search or tmdb_discover" }),
});

const tmdbDiscoverParameters = Type.Object({
	mediaType: detailsMediaType,
	genre: Type.Optional(
		Type.String({
			minLength: 1,
			description: "Genre name in Chinese or English, such as 科幻, 悬疑, Science Fiction, or Drama",
		}),
	),
	yearFrom: Type.Optional(Type.Integer({ minimum: 1870, maximum: 2100 })),
	yearTo: Type.Optional(Type.Integer({ minimum: 1870, maximum: 2100 })),
	minRating: Type.Optional(Type.Number({ minimum: 0, maximum: 10 })),
	minVotes: Type.Optional(Type.Integer({ minimum: 0, description: "Minimum vote count; defaults to 200" })),
	sortBy: Type.Optional(discoverSort),
	limit: Type.Optional(
		Type.Integer({ minimum: 1, maximum: 15, description: "Number of results; defaults to 8, maximum 15" }),
	),
});

export function createTmdbSearchTool(tmdb: TmdbClient): AgentTool<typeof tmdbSearchParameters> {
	return {
		name: "tmdb_search",
		label: "Search TMDB",
		description:
			"Search TMDB for movies or TV shows by title. Use this to identify a title before requesting details. Returns id, mediaType, title, originalTitle, year, rating, voteCount, and overview.",
		parameters: tmdbSearchParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [
				{
					type: "text",
					text: await tmdb.search(
						{
							query: params.query,
							mediaType: params.mediaType ?? "multi",
							year: params.year,
							limit: params.limit ?? 8,
						},
						signal,
					),
				},
			],
			details: undefined,
		}),
	};
}

export function createTmdbDetailsTool(tmdb: TmdbClient): AgentTool<typeof tmdbDetailsParameters> {
	return {
		name: "tmdb_details",
		label: "TMDB Details",
		description:
			"Get TMDB details for one movie or TV show by id, including rating, genres, runtime or episode counts, overview, directors or creators, top cast, and related recommendations.",
		parameters: tmdbDetailsParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [
				{ type: "text", text: await tmdb.details({ mediaType: params.mediaType, id: params.id }, signal) },
			],
			details: undefined,
		}),
	};
}

export function createTmdbDiscoverTool(tmdb: TmdbClient): AgentTool<typeof tmdbDiscoverParameters> {
	return {
		name: "tmdb_discover",
		label: "Discover TMDB",
		description:
			"Discover movies or TV shows on TMDB by genre, year range, rating, and vote count. Use this when recommending titles that may be outside the local library.",
		parameters: tmdbDiscoverParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [
				{
					type: "text",
					text: await tmdb.discover(
						{
							mediaType: params.mediaType,
							genre: params.genre,
							yearFrom: params.yearFrom,
							yearTo: params.yearTo,
							minRating: params.minRating,
							minVotes: params.minVotes ?? 200,
							sortBy: params.sortBy ?? "popularity",
							limit: params.limit ?? 8,
						},
						signal,
					),
				},
			],
			details: undefined,
		}),
	};
}

export function createTmdbTools(tmdb: TmdbClient): AgentTool[] {
	return [createTmdbSearchTool(tmdb), createTmdbDetailsTool(tmdb), createTmdbDiscoverTool(tmdb)];
}
