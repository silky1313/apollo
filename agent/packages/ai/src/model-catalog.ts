import type {
	Api,
	ClassifierApi,
	ClassifierModel,
	ImageApi,
	ImageModel,
	Model,
	ModelType,
	ProviderId,
} from "./types.ts";

// 参见agent/packages/ai/src/providers/data/deepseek.json，模型数据结构
// 定义一个类似这样的结构
// type ModelGroups = {
//   [api: string]: {
//     [modelKey: string]: object;
//   };
// };
export type ModelGroups = Record<string, Record<string, object>>;

// keyof是提取一个object的所有key组成的联合类型
// in 是遍历联合类型
// 联合类型： 一个值可以是多个类型中的任意一种，用 | 连接。比如 type ID = string | number;
// 获取所有key: 获取TGroups[TApi]的key
// {
// 	"openai-completions":
// 	  | "chat:deepseek-flash"
// 	  | "chat:deepseek-v4-pro";
//  }
// 再获取临时对象的object[keyof TGroups]的value & string，去掉其他类型
// 最后结果就是 "chat:deepseek-flash" | "chat:deepseek-v4-pro"
type ModelKey<TGroups extends ModelGroups> = {
	[TApi in keyof TGroups]: keyof TGroups[TApi];
}[keyof TGroups] &
	string;

// Extract<T, U> 从T中提取出U类型的子集
// 最后结果就是 "chat:deepseek-flash" | "chat:deepseek-v4-pro"
type KeyForType<TGroups extends ModelGroups, TType extends ModelType> = Extract<
	ModelKey<TGroups>,
	`${TType}:${string}`
>;

// 返回TModelId的类型，如果TKey是"chat:deepseek-flash"，则返回"deepseek-flash"
// 返回的是"deepseek-flash" | "deepseek-v4-pro"
type ModelId<TKey extends string> = TKey extends `${ModelType}:${infer TModelId}` ? TModelId : never;

// 举个例子：type Result = ApiForKey<Groups, "chat:deepseek">;
// type Groups = {
//   "openai-completions": {
//     "chat:deepseek": object;
//   };
//   "anthropic-messages": {
//     "chat:claude": object;
//   };
// };
// [TApi in keyof TGroups] -> "openai-completions" | "anthropic-messages"
// TKey extends keyof TGroups[TApi] ? TApi : never ->
// "chat:deepseek" extends "chat:deepseek"
//   ? "openai-completions"
//   : never -> "openai-completions"
// "chat:deepseek" extends "chat:claude"
//   ? "anthropic-messages"
//   : never -> never
// {
// 	"openai-completions": "openai-completions";
// 	"anthropic-messages": never;
//   }
// 获取所有结果就是 "openai-completions"
type ApiForKey<TGroups extends ModelGroups, TKey extends ModelKey<TGroups>> = {
	[TApi in keyof TGroups]: TKey extends keyof TGroups[TApi] ? TApi : never;
}[keyof TGroups];

// ChatModelCatalog<typeof values, "deepseek">
// TKey in KeyForType<TGroups, "chat"> as ModelId<TKey> -> "deepseek-flash" | "deepseek-v4-pro"
// Model<ApiForKey<TGroups, TKey> & Api> -> Model<"openai-completions">
// 最终转化成
// {
// 	"deepseek-flash": Model<"openai-completions"> & {
// 		id: "deepseek-flash";
// 		provider: "deepseek";
// 	};
// 	"deepseek-v4-pro": Model<"openai-completions"> & {
// 		id: "deepseek-v4-pro";
// 		provider: "deepseek";
// 	};
// }
export type ChatModelCatalog<TGroups extends ModelGroups, TProvider extends ProviderId> = {
	[TKey in KeyForType<TGroups, "chat"> as ModelId<TKey>]: Model<ApiForKey<TGroups, TKey> & Api> & {
		id: ModelId<TKey>;
		provider: TProvider;
	};
};

export type ImageModelCatalog<TGroups extends ModelGroups, TProvider extends ProviderId> = {
	[TKey in KeyForType<TGroups, "image"> as ModelId<TKey>]: ImageModel<ApiForKey<TGroups, TKey> & ImageApi> & {
		id: ModelId<TKey>;
		provider: TProvider;
	};
};

export type ClassifierModelCatalog<TGroups extends ModelGroups, TProvider extends ProviderId> = {
	[TKey in KeyForType<TGroups, "classifier"> as ModelId<TKey>]: ClassifierModel<
		ApiForKey<TGroups, TKey> & ClassifierApi
	> & {
		id: ModelId<TKey>;
		provider: TProvider;
	};
};

function flattenModelCatalog(groups: ModelGroups, type: ModelType): Record<string, object> {
	return Object.fromEntries(
		Object.values(groups)
			.flatMap((models) => Object.values(models))
			.filter((model) => (model as { type?: unknown }).type === type)
			.map((model) => [(model as { id: string }).id, model]),
	);
}

export function flattenChatModelCatalog<const TProvider extends ProviderId, const TGroups extends ModelGroups>(
	_provider: TProvider,
	groups: TGroups,
): ChatModelCatalog<TGroups, TProvider> {
	return flattenModelCatalog(groups, "chat") as ChatModelCatalog<TGroups, TProvider>;
}

export function flattenImageModelCatalog<const TProvider extends ProviderId, const TGroups extends ModelGroups>(
	_provider: TProvider,
	groups: TGroups,
): ImageModelCatalog<TGroups, TProvider> {
	return flattenModelCatalog(groups, "image") as ImageModelCatalog<TGroups, TProvider>;
}

export function flattenClassifierModelCatalog<const TProvider extends ProviderId, const TGroups extends ModelGroups>(
	_provider: TProvider,
	groups: TGroups,
): ClassifierModelCatalog<TGroups, TProvider> {
	return flattenModelCatalog(groups, "classifier") as ClassifierModelCatalog<TGroups, TProvider>;
}
