import type { StreamFn } from "@apollo/agent";
import type { Model } from "@earendil-works/pi-ai";
import { deepseekProvider } from "@earendil-works/pi-ai/providers/deepseek";
import { DEEPSEEK_MODELS } from "@earendil-works/pi-ai/providers/deepseek.models";

import type { AIConfig } from "../config/config.js";

const DEEPSEEK_PROVIDER = deepseekProvider();

export type AIRuntime = {
	model: Model<"openai-completions">;
	streamFn: StreamFn;
	getApiKey: () => string | undefined;
};

export interface RuntimeProvider {
	get(): AIRuntime;
}

export class AIRuntimeProvider implements RuntimeProvider {
	private runtime?: AIRuntime;

	constructor(private readonly config: AIConfig) {}

	get(): AIRuntime {
		return (this.runtime ??= createRuntime(this.config));
	}
}

// TODO: 当前先仅支持deepseek，后续再支持更多模型
function createRuntime(config: AIConfig): AIRuntime {
	const catalogModel = DEEPSEEK_MODELS[config.model];
	if (!catalogModel) throw new Error(`Unknown DeepSeek model: ${config.model}`);
	const model = config.baseURL ? { ...catalogModel, baseUrl: config.baseURL } : catalogModel;
	return {
		model,
		// Server 只会注入 DeepSeek Chat Completions 模型，收窄 Agent 的通用 StreamFn。
		streamFn: DEEPSEEK_PROVIDER.streamSimple as StreamFn,
		getApiKey: () => config.apiKey || undefined,
	};
}
