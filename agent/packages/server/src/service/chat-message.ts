import type { AgentMessage } from "@apollo/agent";

import type { ChatMessage } from "../dao/chat-message.js";

export type DisplayMessage = {
	id: string | null;
	parentId: string | null;
	role: "user" | "assistant" | "toolResult";
	content: string;
	createdAt: string;
	toolCallId?: string;
	toolName?: string;
	isError?: boolean;
	stopReason?: "stop" | "length" | "toolUse" | "error" | "aborted";
	errorMessage?: string;
};

export function toDisplayMessage(
	id: string | null,
	parentId: string | null,
	payload: AgentMessage,
	createdAt: Date,
): DisplayMessage | undefined {
	if (payload.role !== "user" && payload.role !== "assistant" && payload.role !== "toolResult") return undefined;
	const message: DisplayMessage = {
		id,
		parentId,
		role: payload.role,
		content: payload.role === "toolResult" ? "" : textOf(payload),
		createdAt:
			typeof payload.timestamp === "number" ? new Date(payload.timestamp).toISOString() : createdAt.toISOString(),
	};
	if (payload.role === "toolResult") {
		message.toolCallId = payload.toolCallId;
		message.toolName = payload.toolName;
		message.isError = payload.isError === true;
	}
	if (payload.role === "assistant") {
		message.stopReason = displayStopReason(payload.stopReason);
		if (payload.errorMessage !== undefined) message.errorMessage = payload.errorMessage;
		else if (message.stopReason === "error" && payload.stopReason !== "error") {
			message.errorMessage = `agent stopped with ${payload.stopReason}`;
		}
	}
	return message;
}

function displayStopReason(reason: string): NonNullable<DisplayMessage["stopReason"]> {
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

export function textOf(payload: AgentMessage): string {
	if (payload.role === "toolResult") return "";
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
