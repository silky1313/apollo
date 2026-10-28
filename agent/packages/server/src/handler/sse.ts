import type { StreamEvent } from "../harness/agent-request-queue.js";

export function encodeSSE(event: StreamEvent): string {
	if (event.type === "content") return `data: ${JSON.stringify({ content: event.content })}\n\n`;
	if (event.type === "error") return `data: ${JSON.stringify({ error: event.error })}\n\n`;
	return `data: ${JSON.stringify({
		done: true,
		userMessageId: event.userMessageId,
		assistantMessageId: event.assistantMessageId,
	})}\n\n`;
}
