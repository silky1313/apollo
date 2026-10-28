import type { AgentMessage } from "@apollo/agent";

import type { ChatMessage } from "../dao/chat-message.js";

export type ToolUse = {
	id: string;
	name: string;
	status: "running" | "success" | "error";
};

export type VisibleMessage = {
	id: string;
	parentId: string | null;
	role: "user" | "assistant";
	content: string;
	createdAt: Date;
	tools?: ToolUse[];
	stopReason?: "stop" | "length" | "toolUse" | "error" | "aborted";
	errorMessage?: string;
};

export type StreamMessage = Omit<VisibleMessage, "createdAt"> & { createdAt: string };

export function projectMessage(
	id: string,
	parentId: string | null,
	payload: AgentMessage,
	createdAt: Date,
): VisibleMessage | undefined {
	if (payload.role !== "user" && payload.role !== "assistant") return undefined;
	const tools = toolsOf(payload);
	return {
		id,
		parentId,
		role: payload.role,
		content:
			typeof payload.content === "string"
				? payload.content
				: payload.content.map((part) => (part.type === "text" ? part.text : "")).join(""),
		createdAt: typeof payload.timestamp === "number" ? new Date(payload.timestamp) : createdAt,
		...(tools.length > 0 ? { tools } : {}),
		...(payload.role === "assistant"
			? {
					stopReason:
						payload.stopReason === "deferred" || payload.stopReason === "pending"
							? "error"
							: payload.stopReason,
					...(payload.errorMessage !== undefined
						? { errorMessage: payload.errorMessage }
						: payload.stopReason === "deferred" || payload.stopReason === "pending"
							? { errorMessage: `agent stopped with ${payload.stopReason}` }
							: {}),
				}
			: {}),
	};
}

export function toolsOf(payload: AgentMessage): ToolUse[] {
	if (payload.role !== "assistant") return [];
	return payload.content.flatMap((part) =>
		part.type === "toolCall" ? [{ id: part.id, name: part.name, status: "running" as const }] : [],
	);
}

export function visibleMessages(messages: ChatMessage[]): VisibleMessage[] {
	const out: VisibleMessage[] = [];
	const byId = new Map<string, ChatMessage>();
	const visibleById = new Map<string, VisibleMessage>();
	const nearestVisible = new Map<string, string | null>();
	for (const message of messages) {
		const parentId = message.parentId === null ? null : nearestVisible.get(message.parentId);
		if (parentId === undefined) throw new Error(`chat message ${message.id} has an invalid parent`);
		byId.set(message.id, message);
		const visible = projectMessage(message.id, parentId, message.payload, message.createdAt);
		nearestVisible.set(message.id, visible ? message.id : parentId);
		if (visible) {
			out.push(visible);
			visibleById.set(message.id, visible);
			continue;
		}
		if (message.payload.role !== "toolResult") continue;
		const result = message.payload;
		let ownerId = message.parentId;
		while (ownerId !== null) {
			const owner = byId.get(ownerId)!;
			const tool = visibleById.get(ownerId)?.tools?.find((tool) => tool.id === result.toolCallId);
			if (tool) {
				tool.status = result.isError ? "error" : "success";
				break;
			}
			if (owner.payload.role === "user") break;
			ownerId = owner.parentId;
		}
	}
	return out;
}
