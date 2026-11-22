import type { Agent, AgentMessage } from "@earendil-works/pi-agent-core";
import { normalizeContext, type Message, type Usage } from "@earendil-works/pi-ai";

import type { CompactionConfig } from "../config/config.js";
import type { ChatMessage } from "../dao/chat-message.js";
import type { CompactionChatMessagePayload } from "../dao/database.js";
import { buildChatMessagePath, buildModelProjection, type ProjectedRecord } from "./chat-context.js";

export type CompactionPreparation = {
	firstKeptEntryId: string;
	messagesToSummarize: AgentMessage[];
	previousSummary?: string;
	tokensBefore: number;
};

const SUMMARIZATION_SYSTEM_PROMPT = `You are a context summarization assistant. Your task is to read a conversation between a user and an AI assistant, then produce a structured summary following the exact format specified.

Do NOT continue the conversation. Do NOT respond to any questions in the conversation. ONLY output the structured summary.`;

const SUMMARIZATION_PROMPT = `The messages above are a conversation to summarize. Create a structured context checkpoint summary that another LLM will use to continue the work.

Use this EXACT format:

## Goal
[What is the user trying to accomplish? Can be multiple items if the session covers different tasks.]

## Constraints & Preferences
- [Any constraints, preferences, or requirements mentioned by user]
- [Or "(none)" if none were mentioned]

## Progress
### Done
- [x] [Completed tasks/changes]

### In Progress
- [ ] [Current work]

### Blocked
- [Issues preventing progress, if any]

## Key Decisions
- **[Decision]**: [Brief rationale]

## Next Steps
1. [Ordered list of what should happen next]

## Critical Context
- [Any data, examples, or references needed to continue]
- [Or "(none)" if not applicable]

Keep each section concise. Preserve exact error messages.`;

const UPDATE_SUMMARIZATION_PROMPT = `The messages above are NEW conversation messages to incorporate into the existing summary provided in <previous-summary> tags.

Update the existing structured summary with new information. RULES:
- PRESERVE all existing information from the previous summary
- ADD new progress, decisions, and context from the new messages
- UPDATE the Progress section: move items from "In Progress" to "Done" when completed
- UPDATE "Next Steps" based on what was accomplished
- PRESERVE exact file paths, function names, and error messages
- If something is no longer relevant, you may remove it

Use this EXACT format:

## Goal
[Preserve existing goals, add new ones if the task expanded]

## Constraints & Preferences
- [Preserve existing, add new ones discovered]

## Progress
### Done
- [x] [Include previously done items AND newly completed items]

### In Progress
- [ ] [Current work - update based on progress]

### Blocked
- [Current blockers - remove if resolved]

## Key Decisions
- **[Decision]**: [Brief rationale] (preserve all previous, add new)

## Next Steps
1. [Update based on current state]

## Critical Context
- [Preserve important context, add new if needed]

Keep each section concise. Preserve exact error messages.`;

export function shouldCompact(
	messages: AgentMessage[],
	contextWindow: number,
	settings: CompactionConfig,
	compactionCreatedAt?: number,
): boolean {
	if (!settings.enabled || contextWindow <= 0) return false;
	return estimateContextTokens(messages, compactionCreatedAt) > contextWindow - settings.reserveTokens;
}

export function estimateContextTokens(messages: AgentMessage[], compactionCreatedAt?: number): number {
	let usageIndex = -1;
	let usageTokens = 0;
	for (let index = messages.length - 1; index >= 0; index--) {
		const message = messages[index];
		if (
			message.role !== "assistant" ||
			message.stopReason === "error" ||
			message.stopReason === "aborted" ||
			(compactionCreatedAt !== undefined && message.timestamp <= compactionCreatedAt)
		) {
			continue;
		}
		const tokens = contextTokensFromUsage(message.usage);
		if (tokens <= 0) continue;
		usageIndex = index;
		usageTokens = tokens;
		break;
	}
	if (usageIndex < 0) return messages.reduce((total, message) => total + estimateMessageTokens(message), 0);
	return (
		usageTokens +
		messages.slice(usageIndex + 1).reduce((total, message) => total + estimateMessageTokens(message), 0)
	);
}

export function prepareCompaction(
	chatMessages: ChatMessage[],
	leafId: string | null,
	keepRecentTokens: number,
	tokensBefore: number,
): CompactionPreparation | null {
	const projectedRecords = buildModelProjection(chatMessages, leafId).records;
	if (projectedRecords.length < 2) return null;
	const path = buildChatMessagePath(chatMessages, leafId);
	if (path.at(-1)?.payload.type === "compaction") return null;

	// 计算保留位置
	let accumulated = 0;
	let thresholdIndex = -1;
	for (let index = projectedRecords.length - 1; index >= 0; index--) {
		accumulated += projectedRecords[index].messages.reduce(
			(total, message) => total + estimateMessageTokens(message),
			0,
		);
		if (accumulated >= keepRecentTokens) {
			thresholdIndex = index;
			break;
		}
	}
	if (thresholdIndex < 0) return null;

	const firstKeptIndex = findFirstKeptTurnIndex(projectedRecords, thresholdIndex);
	if (firstKeptIndex <= 0) return null;

	const firstRecord = projectedRecords[0].record;
	const activeCompaction = firstRecord.payload.type === "compaction" ? firstRecord.payload : undefined;
	const summaryStart = activeCompaction ? 1 : 0;
	if (firstKeptIndex <= summaryStart) return null;
	const messagesToSummarize = projectedRecords
		.slice(summaryStart, firstKeptIndex)
		.flatMap((projectedRecord) => projectedRecord.messages);
	if (messagesToSummarize.length === 0) return null;

	return {
		firstKeptEntryId: projectedRecords[firstKeptIndex].record.id,
		messagesToSummarize,
		previousSummary: activeCompaction?.summary,
		tokensBefore,
	};
}

export async function generateCompaction(
	agent: Agent,
	preparation: CompactionPreparation,
	settings: CompactionConfig,
	signal?: AbortSignal,
): Promise<CompactionChatMessagePayload> {
	// 1.准备prompt和压缩message
	const conversation = serializeConversation(preparation.messagesToSummarize);
	let promptText = `<conversation>\n${conversation}\n</conversation>\n\n`;
	if (preparation.previousSummary) {
		promptText += `<previous-summary>\n${preparation.previousSummary}\n</previous-summary>\n\n`;
	}
	const basePrompt = preparation.previousSummary ? UPDATE_SUMMARIZATION_PROMPT : SUMMARIZATION_PROMPT;
	promptText += basePrompt;

	// 2.调用模型压缩
	const messages: Message[] = [
		{ role: "system", content: SUMMARIZATION_SYSTEM_PROMPT, timestamp: Date.now() },
		{ role: "user", content: promptText, timestamp: Date.now() },
	];
	const apiKey = await agent.getApiKey?.(agent.state.model.provider);
	const maxTokens = Math.max(
		1,
		Math.min(
			agent.state.model.maxTokens > 0 ? agent.state.model.maxTokens : Number.MAX_SAFE_INTEGER,
			Math.floor(settings.reserveTokens * 0.8),
		),
	);
	const response = await agent.streamFunction(agent.state.model, normalizeContext({ messages }), {
		apiKey,
		signal,
		maxTokens,
		cacheRetention: "none",
	});
	const result = await response.result();
	if (
		result.stopReason === "error" ||
		result.stopReason === "aborted" ||
		result.stopReason === "length" ||
		result.content.some((content) => content.type === "toolCall")
	) {
		throw new Error(result.errorMessage || `compaction failed with stop reason ${result.stopReason}`);
	}
	const summary = result.content
		.flatMap((content) => (content.type === "text" ? [content.text] : []))
		.join("")
		.trim();
	if (summary === "") throw new Error("compaction returned an empty summary");

	return {
		type: "compaction",
		summary,
		firstKeptEntryId: preparation.firstKeptEntryId,
		tokensBefore: preparation.tokensBefore,
		usage: result.usage,
	};
}

export function getLatestCompactionCreatedAt(chatMessages: ChatMessage[], leafId: string | null): number | undefined {
	const entry = buildChatMessagePath(chatMessages, leafId).findLast(
		(candidate) => candidate.payload.type === "compaction",
	);
	return entry?.createdAt.getTime();
}

function findFirstKeptTurnIndex(projectedRecords: ProjectedRecord[], thresholdIndex: number): number {
	for (let index = thresholdIndex; index < projectedRecords.length; index++) {
		if (startsUserTurn(projectedRecords[index])) return index;
	}
	for (let index = thresholdIndex - 1; index >= 0; index--) {
		if (startsUserTurn(projectedRecords[index])) return index;
	}
	return -1;
}

function startsUserTurn(projectedRecord: ProjectedRecord): boolean {
	if (projectedRecord.record.payload.type !== "message") return false;
	return projectedRecord.messages.some((message) => message.role === "user");
}

function contextTokensFromUsage(usage: Usage): number {
	if (usage.totalTokens > 0) return usage.totalTokens;
	return usage.input + usage.output + usage.cacheRead + usage.cacheWrite;
}

function estimateMessageTokens(message: AgentMessage): number {
	return Math.max(1, Math.ceil(JSON.stringify(message).length / 4));
}

// 去掉AgentMessage中不需要的东西，just 保存content
function serializeConversation(messages: AgentMessage[]): string {
	return messages
		.flatMap((message) => {
			switch (message.role) {
				case "system":
					return [];
				case "user":
					return [`User: ${contentText(message.content)}`];
				case "assistant": {
					const content = message.content.flatMap((part) => {
						if (part.type === "text") return [part.text];
						if (part.type === "toolCall") {
							return [`Tool call ${part.name}: ${JSON.stringify(part.arguments)}`];
						}
						return [];
					});
					return [`Assistant: ${content.join("\n")}`];
				}
				case "toolResult":
					return [
						`Tool result ${message.toolName} (${message.toolCallId}): ${truncate(contentText(message.content), 4_000)}`,
					];
				default:
					return [];
			}
		})
		.join("\n\n");
}

// just保存text内容，image内容丢弃，用于处理user和toolResult的content
function contentText(content: unknown): string {
	if (typeof content === "string") return content;
	if (!Array.isArray(content)) return String(content);
	return content
		.flatMap((part) =>
			typeof part === "object" && part !== null && "type" in part && part.type === "text" && "text" in part
				? [String(part.text)]
				: [],
		)
		.join("\n");
}

function truncate(value: string, maxLength: number): string {
	return value.length <= maxLength ? value : `${value.slice(0, maxLength)}\n[truncated]`;
}
