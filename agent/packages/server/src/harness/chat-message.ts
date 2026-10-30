import type { AgentMessage } from "@apollo/agent";

import type { ChatMessage } from "../dao/chat-message.js";

// 发送给前端的渲染消息格式
type DisplayIdentity = {
	id: string | null;
	parentId: string | null;
	createdAt: string;
};

export type DisplayUserMessage = DisplayIdentity & {
	role: "user";
	content: string;
};

export type DisplayAssistantMessage = DisplayIdentity & {
	role: "assistant";
	content: string;
	stopReason?: "stop" | "length" | "toolUse" | "error" | "aborted";
	errorMessage?: string;
};

export type DisplayToolResultMessage = DisplayIdentity & {
	role: "toolResult";
	toolCallId: string;
	toolName: string;
	isError: boolean;
};

export type DisplayMessage = DisplayUserMessage | DisplayAssistantMessage | DisplayToolResultMessage;

export function toDisplayMessage(
	id: string | null,
	parentId: string | null,
	payload: AgentMessage,
	createdAt: Date,
): DisplayMessage | undefined {
	const at =
		typeof payload.timestamp === "number" ? new Date(payload.timestamp).toISOString() : createdAt.toISOString();
	if (payload.role === "user") {
		return { id, parentId, role: "user", content: textOf(payload), createdAt: at };
	}
	if (payload.role === "assistant") {
		const stopReason = displayStopReason(payload.stopReason);
		return {
			id,
			parentId,
			role: "assistant",
			content: textOf(payload),
			createdAt: at,
			stopReason,
			...(payload.errorMessage !== undefined
				? { errorMessage: payload.errorMessage }
				: stopReason === "error" && payload.stopReason !== "error"
					? { errorMessage: `agent stopped with ${payload.stopReason}` }
					: {}),
		};
	}
	if (payload.role === "toolResult") {
		return {
			id,
			parentId,
			role: "toolResult",
			createdAt: at,
			toolCallId: payload.toolCallId,
			toolName: payload.toolName,
			isError: payload.isError === true,
		};
	}
	return undefined;
}

function displayStopReason(reason: string): NonNullable<DisplayAssistantMessage["stopReason"]> {
	if (
		reason === "stop" ||
		reason === "length" ||
		reason === "toolUse" ||
		reason === "error" ||
		reason === "aborted"
	) {
		return reason;
	}
	return "error";
}

export function textOf(payload: Extract<AgentMessage, { role: "user" | "assistant" }>): string {
	if (typeof payload.content === "string") return payload.content;
	return payload.content.map((part) => (part.type === "text" ? part.text : "")).join("");
}

export function displayMessages(messages: ChatMessage[]): DisplayMessage[] {
	const known = new Set(messages.map((message) => message.id));
	const out: DisplayMessage[] = [];
	for (const message of messages) {
		if (message.parentId !== null && !known.has(message.parentId)) {
			throw new Error(`chat message ${message.id} has an invalid parent`);
		}
		const visible = toDisplayMessage(message.id, message.parentId, message.payload, message.createdAt);
		if (visible) out.push(visible);
	}
	return out;
}
