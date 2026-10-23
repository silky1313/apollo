import { type Static, type TSchemaOptions, Type } from "typebox";

export const MODEL_INPUT_MODALITIES = ["text", "image"] as const;

export const ModelInputModalitySchema = Type.Enum(MODEL_INPUT_MODALITIES);

function modelImageResizeOptions(options?: TSchemaOptions) {
	return Type.Object(
		{
			maxWidth: Type.Optional(Type.Integer({ minimum: 1 })),
			maxHeight: Type.Optional(Type.Integer({ minimum: 1 })),
			maxBytes: Type.Optional(
				Type.Integer({ minimum: 1, description: "Maximum base64-encoded payload size in bytes." }),
			),
			/** jepg的图片质量 */
			jpegQuality: Type.Optional(Type.Integer({ minimum: 1, maximum: 100 })),
		},
		options,
	);
}

export const ModelImageInputLimitsSchema = Type.Object({
	resize: Type.Optional(
		modelImageResizeOptions({
			description: "Cache-safe resize profile applied before a new image enters conversation history.",
		}),
	),
	/** 限制每条消息的图片数量上限 */
	maxPerMessage: Type.Optional(
		Type.Integer({ minimum: 1, description: "Maximum images accepted in one provider message." }),
	),
	/** 限制请求的图片数量上限 */
	maxPerRequest: Type.Optional(
		Type.Integer({ minimum: 1, description: "Maximum images accepted across one provider request." }),
	),
});

export const ModelInputLimitsSchema = Type.Object({
	/** 最大请求字节数， Type.Optional 表示为可选配置 */
	maxRequestBytes: Type.Optional(
		Type.Integer({ minimum: 1, description: "Maximum serialized provider request size in bytes." }),
	),
	images: Type.Optional(ModelImageInputLimitsSchema),
});

const ModelCostRatesProperties = {
	input: Type.Number({ description: "Input cost in USD per million tokens." }),
	output: Type.Number({ description: "Output cost in USD per million tokens." }),
	cacheRead: Type.Number({ description: "Cache-read cost in USD per million tokens." }),
	cacheWrite: Type.Number({ description: "Cache-write cost in USD per million tokens." }),
};
export const ModelCostTierSchema = Type.Object({
	/** 输入token数量超过多少时使用该阶梯 */
	inputTokensAbove: Type.Number({
		description: "Use this tier when total request input exceeds this token count.",
	}),
	...ModelCostRatesProperties,
});

export const ModelCostSchema = Type.Object({
	...ModelCostRatesProperties,
	/** 价格分级，某些模型存在阶梯价格 */
	tiers: Type.Optional(
		Type.Array(ModelCostTierSchema, {
			description:
				"Request-wide pricing tiers. The highest matching input threshold applies to the full request.",
		}),
	),
});

export const THINKING_LEVELS = ["minimal", "low", "medium", "high", "xhigh", "max"] as const;
export const MODEL_THINKING_LEVELS = ["off", ...THINKING_LEVELS] as const;
export const ThinkingLevelSchema = Type.Enum(THINKING_LEVELS);
export const ModelThinkingLevelSchema = Type.Enum(MODEL_THINKING_LEVELS);
const ThinkingLevelMapValueSchema = Type.Union([Type.String(), Type.Null()]);
export const ThinkingLevelMapSchema = Type.Partial(Type.Record(ModelThinkingLevelSchema, ThinkingLevelMapValueSchema));

export const MODEL_PROMPT_CACHE_RETENTIONS = ["short", "long"] as const;
export const ModelPromptCacheSchema = Type.Partial(
	Type.Record(Type.Enum(MODEL_PROMPT_CACHE_RETENTIONS), Type.Number({ exclusiveMinimum: 0 })),
	{
		description:
			"Best-effort prompt cache lifetime in seconds for each retention tier. A missing tier means the lifetime is unknown, so Pi does not warm it.",
	},
);

export const CACHE_RETENTIONS = ["none", "short", "long"] as const;
export const CacheRetentionSchema = Type.Enum(CACHE_RETENTIONS);

/** 模型输入的模态 */
export type ModelInputModality = Static<typeof ModelInputModalitySchema>;
/** 模型输入的限制 */
export type ModelInputLimits = Static<typeof ModelInputLimitsSchema>;
/** 模型价格 */
export type ModelCost = Static<typeof ModelCostSchema>;
/** 推理级别映射 */
export type ThinkingLevelMap = Static<typeof ThinkingLevelMapSchema>;
export type ModelThinkingLevel = Static<typeof ModelThinkingLevelSchema>;
export type ThinkingLevel = Static<typeof ThinkingLevelSchema>;
/** 模型提示缓存时长 单位：秒 */
export type ModelPromptCache = Static<typeof ModelPromptCacheSchema>;
export type CacheRetention = Static<typeof CacheRetentionSchema>;
