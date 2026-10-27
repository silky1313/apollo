import type { StreamEvent } from "../harness/session/agent-session.js";

export function encodeSSE(event: StreamEvent): string {
	if (event.type === "content") return `data: ${JSON.stringify({ content: event.content })}\n\n`;
	if (event.type === "error") return `data: ${JSON.stringify({ error: event.error })}\n\n`;
	return "data: [DONE]\n\n";
}
