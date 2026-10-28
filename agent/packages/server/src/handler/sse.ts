import type { StreamEvent } from "../harness/agent-request-queue.js";

export function encodeSSE(event: StreamEvent): string {
	if (event.type === "message_start" || event.type === "message_end") {
		return `data: ${JSON.stringify(event)}\n\n`;
	}
	if (event.type === "content") {
		return `data: ${JSON.stringify({ content: event.content, streamId: event.streamId })}\n\n`;
	}
	if (event.type === "tool") {
		return `data: ${JSON.stringify({
			tool: {
				id: event.toolCallId,
				name: event.toolName,
				status: event.status,
			},
			streamId: event.streamId,
		})}\n\n`;
	}
	if (event.type === "error") return `data: ${JSON.stringify({ error: event.error })}\n\n`;
	if (event.type === "done") {
		return `data: ${JSON.stringify({
			done: true,
			userMessageId: event.userMessageId,
			assistantMessageId: event.assistantMessageId,
		})}\n\n`;
	}
	const unexpected: never = event;
	throw new Error(`unexpected stream event: ${JSON.stringify(unexpected)}`);
}
