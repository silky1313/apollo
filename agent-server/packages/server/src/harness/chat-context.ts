import type { AgentMessage } from "@earendil-works/pi-agent-core";
import type { TextContent } from "@earendil-works/pi-ai";

import type { ChatMessage } from "../dao/chat-message.js";
import type { ContextEditChatMessagePayload, ContextEditableContent } from "../dao/database.js";
import { ApplicationError } from "../http/apperr/apperr.js";

const COMPACTION_SUMMARY_PREFIX = "The conversation history before this point was compacted:\n\n<summary>\n";
const COMPACTION_SUMMARY_SUFFIX = "\n</summary>";

/** 保留单条持久化记录对模型上下文的贡献，供压缩器回溯切点来源。 */
export type ProjectedRecord = {
	record: ChatMessage;
	messages: AgentMessage[];
};

/** 同时提供带来源的投影记录和可直接发送给模型的扁平消息。 */
export type ModelProjection = {
	records: ProjectedRecord[];
	messages: AgentMessage[];
};

export type FrontendChatMessage = {
	id: string;
	parentId: string | null;
	createdAt: Date;
	message: AgentMessage;
};

export function buildChatMessagePath(chatMessages: ChatMessage[], leafId: string | null): ChatMessage[] {
	if (leafId === null) return [];
	const byId = new Map(chatMessages.map((message) => [message.id, message]));
	const seen = new Set<string>();
	const path: ChatMessage[] = [];
	let currentId: string | null = leafId;

	while (currentId !== null) {
		if (seen.has(currentId)) throw new ApplicationError("common.invalid_params");
		seen.add(currentId);
		const message = byId.get(currentId);
		if (!message) throw new ApplicationError("common.invalid_params");
		path.push(message);
		currentId = message.parentId;
	}
	return path.reverse();
}

export function buildModelProjection(chatMessages: ChatMessage[], leafId: string | null): ModelProjection {
	const path = buildChatMessagePath(chatMessages, leafId);
	const contextMessages = buildContextMessages(path);
	const edits = new Map<string, ContextEditChatMessagePayload>();
	for (const message of contextMessages) {
		if (message.payload.type === "context_edit") edits.set(message.payload.targetId, message.payload);
	}

	const records = contextMessages.map((message, index) => ({
		record: message,
		messages: convertChatToAgentMessages(message, index === 0, edits.get(message.id)),
	}));
	return {
		records,
		messages: records.flatMap((record) => record.messages),
	};
}

export function buildFrontendProjection(chatMessages: ChatMessage[]): FrontendChatMessage[] {
	const byId = new Map(chatMessages.map((message) => [message.id, message]));
	for (const message of chatMessages) {
		if (message.parentId !== null && !byId.has(message.parentId)) {
			throw new Error(`chat message ${message.id} has an invalid parent`);
		}
	}

	const latestEdits = new Map<string, ContextEditChatMessagePayload>();
	for (const message of chatMessages) {
		if (message.payload.type === "context_edit") latestEdits.set(message.payload.targetId, message.payload);
	}
	const hiddenMessageIds = new Set(
		[...latestEdits.entries()].flatMap(([targetId, edit]) => (edit.replacement === null ? [targetId] : [])),
	);
	const visibleIds = new Set(
		chatMessages.flatMap((message) =>
			message.payload.type === "message" ? (hiddenMessageIds.has(message.id) ? [] : [message.id]) : [],
		),
	);

	return chatMessages.flatMap((message): FrontendChatMessage[] => {
		if (message.payload.type !== "message" || !visibleIds.has(message.id)) return [];
		return [
			{
				id: message.id,
				parentId: nearestVisibleParent(message.parentId, byId, visibleIds),
				createdAt: message.createdAt,
				message: message.payload.message,
			},
		];
	});
}

function buildContextMessages(path: ChatMessage[]): ChatMessage[] {
	const compactionIndex = path.findLastIndex((entry) => entry.payload.type === "compaction");
	if (compactionIndex < 0) return path;

	const compaction = path[compactionIndex];
	if (compaction.payload.type !== "compaction") return path;

	const firstKeptEntryId = compaction.payload.firstKeptEntryId;
	if (firstKeptEntryId === compaction.id) {
		return [compaction, ...path.slice(compactionIndex + 1)];
	}

	const firstKeptIndex = path.findIndex((entry, index) => index < compactionIndex && entry.id === firstKeptEntryId);
	if (firstKeptIndex < 0) {
		throw new Error(`compaction ${compaction.id} has an invalid firstKeptEntryId`);
	}
	// 拆成两个是为了方便理解！
	const retainedMessages = path.slice(firstKeptIndex, compactionIndex);
	const messagesAfterCompaction = path.slice(compactionIndex + 1);
	return [compaction, ...retainedMessages, ...messagesAfterCompaction];
}

function convertChatToAgentMessages(
	chatMessage: ChatMessage,
	isActiveCompaction: boolean,
	edit: ContextEditChatMessagePayload | undefined,
): AgentMessage[] {
	switch (chatMessage.payload.type) {
		case "compaction":
			if (!isActiveCompaction) return [];
			return [
				{
					role: "user",
					content: [
						{
							type: "text",
							text: COMPACTION_SUMMARY_PREFIX + chatMessage.payload.summary + COMPACTION_SUMMARY_SUFFIX,
						},
					],
					timestamp: chatMessage.createdAt.getTime(),
				},
			];
		case "context_edit":
			return [];
		case "message": {
			const message = chatMessage.payload.message;
			if (message.role === "system") return [];
			if (message.role === "assistant" && message.stopReason === "aborted") return [];
			if (!edit) return [message];
			if (edit.replacement === null) return [];
			return [replaceContent(message, edit.replacement.content)];
		}
	}
}

function replaceContent(message: AgentMessage, content: ContextEditableContent): AgentMessage {
	switch (message.role) {
		case "user":
			return { ...message, content: content as typeof message.content };
		case "assistant":
		case "toolResult": {
			const normalized =
				typeof content === "string" ? [{ type: "text", text: content } satisfies TextContent] : content;
			return { ...message, content: normalized } as AgentMessage;
		}
		default:
			return message;
	}
}

function nearestVisibleParent(
	parentId: string | null,
	byId: Map<string, ChatMessage>,
	visibleIds: Set<string>,
): string | null {
	const seen = new Set<string>();
	let currentId = parentId;
	while (currentId !== null) {
		if (seen.has(currentId)) throw new Error(`chat message parent cycle at ${currentId}`);
		seen.add(currentId);
		if (visibleIds.has(currentId)) return currentId;
		const message = byId.get(currentId);
		if (!message) throw new Error(`chat message ${currentId} does not exist`);
		currentId = message.parentId;
	}
	return null;
}
