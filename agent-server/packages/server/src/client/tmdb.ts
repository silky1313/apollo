import type { TmdbConfig } from "../config/config.js";

export type TmdbMediaType = "movie" | "tv";
export type TmdbSearchMediaType = "multi" | TmdbMediaType;
export type TmdbDiscoverSort = "popularity" | "rating" | "release_date";

export type TmdbSearchParams = {
	query: string;
	mediaType: TmdbSearchMediaType;
	year?: number;
	limit: number;
};

export type TmdbDetailsParams = {
	mediaType: TmdbMediaType;
	id: number;
};

export type TmdbDiscoverParams = {
	mediaType: TmdbMediaType;
	genre?: string;
	yearFrom?: number;
	yearTo?: number;
	minRating?: number;
	minVotes: number;
	sortBy: TmdbDiscoverSort;
	limit: number;
};

export type TmdbTitleResult = {
	id: number;
	mediaType: TmdbMediaType;
	title: string;
	originalTitle: string;
	year: string;
	rating: number;
	voteCount: number;
	overview: string;
};

export type TmdbCastResult = {
	name: string;
	character: string;
};

export type TmdbDetailsResult = TmdbTitleResult & {
	genres: string[];
	runtime?: number;
	seasons?: number;
	episodes?: number;
	directors?: string[];
	creators?: string[];
	cast: TmdbCastResult[];
	recommendations: TmdbTitleResult[];
};

export interface TmdbClient {
	search(params: TmdbSearchParams, signal?: AbortSignal): Promise<string>;
	details(params: TmdbDetailsParams, signal?: AbortSignal): Promise<string>;
	discover(params: TmdbDiscoverParams, signal?: AbortSignal): Promise<string>;
}

type Fetch = typeof fetch;

const REQUEST_TIMEOUT_MS = 10_000;
const CAST_LIMIT = 8;
const RECOMMENDATION_LIMIT = 6;

const MOVIE_GENRES: Record<string, number> = {
	action: 28,
	动作: 28,
	adventure: 12,
	冒险: 12,
	animation: 16,
	动画: 16,
	comedy: 35,
	喜剧: 35,
	crime: 80,
	犯罪: 80,
	documentary: 99,
	纪录: 99,
	纪录片: 99,
	drama: 18,
	剧情: 18,
	family: 10751,
	家庭: 10751,
	fantasy: 14,
	奇幻: 14,
	幻想: 14,
	history: 36,
	历史: 36,
	horror: 27,
	恐怖: 27,
	music: 10402,
	音乐: 10402,
	mystery: 9648,
	悬疑: 9648,
	romance: 10749,
	爱情: 10749,
	"science fiction": 878,
	"sci-fi": 878,
	scifi: 878,
	科幻: 878,
	"tv movie": 10770,
	电视电影: 10770,
	thriller: 53,
	惊悚: 53,
	war: 10752,
	战争: 10752,
	western: 37,
	西部: 37,
};

const TV_GENRES: Record<string, number> = {
	"action & adventure": 10759,
	"action and adventure": 10759,
	动作冒险: 10759,
	animation: 16,
	动画: 16,
	comedy: 35,
	喜剧: 35,
	crime: 80,
	犯罪: 80,
	documentary: 99,
	纪录: 99,
	纪录片: 99,
	drama: 18,
	剧情: 18,
	family: 10751,
	家庭: 10751,
	kids: 10762,
	儿童: 10762,
	mystery: 9648,
	悬疑: 9648,
	news: 10763,
	新闻: 10763,
	reality: 10764,
	真人秀: 10764,
	"sci-fi & fantasy": 10765,
	"sci-fi and fantasy": 10765,
	科幻奇幻: 10765,
	soap: 10766,
	肥皂剧: 10766,
	talk: 10767,
	脱口秀: 10767,
	"war & politics": 10768,
	"war and politics": 10768,
	战争政治: 10768,
	western: 37,
	西部: 37,
};

export function resolveTmdbGenreId(mediaType: TmdbMediaType, genre: string): number {
	const table = mediaType === "movie" ? MOVIE_GENRES : TV_GENRES;
	const key = genre.trim();
	const id = table[key] ?? table[key.toLowerCase()];
	if (id === undefined) {
		throw new Error(`Unknown genre "${genre}". Use one of: ${availableGenres(table)}`);
	}
	return id;
}

export class HTTPTmdbClient implements TmdbClient {
	constructor(
		private readonly config: TmdbConfig,
		private readonly request: Fetch = fetch,
		private readonly timeoutMs = REQUEST_TIMEOUT_MS,
	) {}

	async search(params: TmdbSearchParams, signal?: AbortSignal): Promise<string> {
		const query: Record<string, string> = { query: params.query };
		if (params.year !== undefined) {
			if (params.mediaType === "movie") query.year = String(params.year);
			if (params.mediaType === "tv") query.first_air_date_year = String(params.year);
		}
		const payload = await this.get(`/search/${params.mediaType}`, query, signal);
		const results = asArray(asRecord(payload)?.results)
			.map((item) => trimTitle(item, params.mediaType === "multi" ? undefined : params.mediaType))
			.filter((item): item is TmdbTitleResult => item !== undefined)
			.filter(
				(item) =>
					params.mediaType !== "multi" || params.year === undefined || item.year === String(params.year),
			)
			.slice(0, params.limit);
		return JSON.stringify(results);
	}

	async details(params: TmdbDetailsParams, signal?: AbortSignal): Promise<string> {
		const payload = await this.get(
			`/${params.mediaType}/${params.id}`,
			{ append_to_response: "credits,recommendations" },
			signal,
		);
		const record = asRecord(payload);
		const title = trimTitle(record, params.mediaType);
		if (!record || !title) throw new Error("TMDB details response is invalid");
		const credits = asRecord(record.credits);
		const details: TmdbDetailsResult = {
			...title,
			genres: asArray(record.genres)
				.map((item) => asString(asRecord(item)?.name))
				.filter((name) => name !== ""),
			overview: asString(record.overview),
			cast: asArray(credits?.cast)
				.map((item) => {
					const person = asRecord(item);
					const name = asString(person?.name);
					if (name === "") return undefined;
					return { name, character: asString(person?.character) };
				})
				.filter((item): item is TmdbCastResult => item !== undefined)
				.slice(0, CAST_LIMIT),
			recommendations: asArray(asRecord(record.recommendations)?.results)
				.map((item) => trimTitle(item, params.mediaType))
				.filter((item): item is TmdbTitleResult => item !== undefined)
				.slice(0, RECOMMENDATION_LIMIT),
		};
		if (params.mediaType === "movie") {
			details.runtime = asNumber(record.runtime);
			details.directors = asArray(credits?.crew)
				.filter((item) => asString(asRecord(item)?.job) === "Director")
				.map((item) => asString(asRecord(item)?.name))
				.filter((name) => name !== "");
		} else {
			details.seasons = asNumber(record.number_of_seasons);
			details.episodes = asNumber(record.number_of_episodes);
			details.creators = asArray(record.created_by)
				.map((item) => asString(asRecord(item)?.name))
				.filter((name) => name !== "");
		}
		return JSON.stringify(details);
	}

	async discover(params: TmdbDiscoverParams, signal?: AbortSignal): Promise<string> {
		const query: Record<string, string> = {
			include_adult: "false",
			sort_by: discoverSort(params.mediaType, params.sortBy),
			"vote_count.gte": String(params.minVotes),
		};
		if (params.genre) query.with_genres = String(resolveTmdbGenreId(params.mediaType, params.genre));
		if (params.minRating !== undefined) query["vote_average.gte"] = String(params.minRating);
		if (params.mediaType === "movie") {
			if (params.yearFrom !== undefined) query["primary_release_date.gte"] = `${params.yearFrom}-01-01`;
			if (params.yearTo !== undefined) query["primary_release_date.lte"] = `${params.yearTo}-12-31`;
		} else {
			if (params.yearFrom !== undefined) query["first_air_date.gte"] = `${params.yearFrom}-01-01`;
			if (params.yearTo !== undefined) query["first_air_date.lte"] = `${params.yearTo}-12-31`;
		}
		const payload = await this.get(`/discover/${params.mediaType}`, query, signal);
		const results = asArray(asRecord(payload)?.results)
			.map((item) => trimTitle(item, params.mediaType))
			.filter((item): item is TmdbTitleResult => item !== undefined)
			.slice(0, params.limit);
		return JSON.stringify(results);
	}

	private async get(path: string, query: Record<string, string>, signal?: AbortSignal): Promise<unknown> {
		const url = this.endpoint(path);
		url.searchParams.set("language", this.config.language);
		for (const [key, value] of Object.entries(query)) url.searchParams.set(key, value);
		const headers: Record<string, string> = { Accept: "application/json" };
		if (this.config.apiKey.includes(".")) headers.Authorization = `Bearer ${this.config.apiKey}`;
		else url.searchParams.set("api_key", this.config.apiKey);

		const timeout = AbortSignal.timeout(this.timeoutMs);
		const combined = signal ? AbortSignal.any([signal, timeout]) : timeout;
		let response: Response;
		try {
			response = await this.request(url, { headers, signal: combined });
		} catch (error) {
			if (timeout.aborted && !signal?.aborted) throw new Error("TMDB request timed out", { cause: error });
			throw error;
		}
		if (response.status === 401) throw new Error("TMDB authentication failed");
		if (response.status === 404) throw new Error("TMDB resource not found");
		if (response.status === 429) throw new Error("TMDB rate limited");
		if (!response.ok) throw new Error(`TMDB request failed (${response.status})`);
		return response.json();
	}

	private endpoint(path: string): URL {
		const base = this.config.baseURL.endsWith("/") ? this.config.baseURL : `${this.config.baseURL}/`;
		return new URL(path.replace(/^\//, ""), base);
	}
}

function discoverSort(mediaType: TmdbMediaType, sortBy: TmdbDiscoverSort): string {
	if (sortBy === "rating") return "vote_average.desc";
	if (sortBy === "release_date") return mediaType === "movie" ? "primary_release_date.desc" : "first_air_date.desc";
	return "popularity.desc";
}

function trimTitle(value: unknown, fallbackType?: TmdbMediaType): TmdbTitleResult | undefined {
	const record = asRecord(value);
	if (!record) return undefined;
	const mediaType = readMediaType(record.media_type) ?? fallbackType;
	if (!mediaType) return undefined;
	const id = asNumber(record.id);
	if (id === undefined) return undefined;
	const title = mediaType === "movie" ? asString(record.title) : asString(record.name);
	if (title === "") return undefined;
	const originalTitle = mediaType === "movie" ? asString(record.original_title) : asString(record.original_name);
	const date = mediaType === "movie" ? asString(record.release_date) : asString(record.first_air_date);
	return {
		id,
		mediaType,
		title,
		originalTitle,
		year: date.slice(0, 4),
		rating: asNumber(record.vote_average) ?? 0,
		voteCount: asNumber(record.vote_count) ?? 0,
		overview: asString(record.overview),
	};
}

function readMediaType(value: unknown): TmdbMediaType | undefined {
	return value === "movie" || value === "tv" ? value : undefined;
}

function availableGenres(table: Record<string, number>): string {
	return [...new Set(Object.keys(table))].join(", ");
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
	return value !== null && typeof value === "object" && !Array.isArray(value)
		? (value as Record<string, unknown>)
		: undefined;
}

function asArray(value: unknown): unknown[] {
	return Array.isArray(value) ? value : [];
}

function asString(value: unknown): string {
	return typeof value === "string" ? value : "";
}

function asNumber(value: unknown): number | undefined {
	return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}
