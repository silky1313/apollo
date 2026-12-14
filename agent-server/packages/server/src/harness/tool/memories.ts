import type { AgentTool } from "@earendil-works/pi-agent-core";
import { Type } from "typebox";

import type { VideoServerClient } from "../../client/video-server.js";

const getMemoriesParameters = Type.Object({});

const saveMemoryParameters = Type.Object({
	topic: Type.String({
		pattern: "^[a-z][a-z0-9_]{0,63}$",
		description:
			"Stable key matching ^[a-z][a-z0-9_]{0,63}$. Reuse the existing topic when updating the same preference.",
	}),
	content: Type.String({
		minLength: 1,
		maxLength: 200,
		description:
			"One sentence stating the current preference, at most 200 characters. When it changes, replace the old preference; do not keep the previous one in the sentence. Do not write an inferred preference as if the user explicitly said it.",
	}),
});

const deleteMemoryParameters = Type.Object({
	topic: Type.String({
		pattern: "^[a-z][a-z0-9_]{0,63}$",
		description: "Topic to remove. Use the topic returned by get_memories.",
	}),
});

export function createGetMemoriesTool(
	userId: number,
	videoServer: VideoServerClient,
): AgentTool<typeof getMemoriesParameters> {
	return {
		name: "get_memories",
		label: "Viewing Preferences",
		description:
			"Get all of the current user's long-term viewing preferences. Each entry has a topic and one sentence of content. Takes no parameters.",
		parameters: getMemoriesParameters,
		execute: async (_toolCallId, _params, signal) => ({
			content: [{ type: "text", text: await videoServer.getMemories(userId, signal) }],
			details: undefined,
		}),
	};
}

export function createDeleteMemoryTool(
	userId: number,
	videoServer: VideoServerClient,
): AgentTool<typeof deleteMemoryParameters> {
	return {
		name: "delete_memory",
		label: "Delete Viewing Preference",
		description:
			"Delete one long-term viewing preference by topic. Use it when the user drops a preference, or when another topic already covers the same subject.",
		parameters: deleteMemoryParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [{ type: "text", text: await videoServer.deleteMemory(userId, params.topic, signal) }],
			details: undefined,
		}),
	};
}

export function createSaveMemoryTool(
	userId: number,
	videoServer: VideoServerClient,
): AgentTool<typeof saveMemoryParameters> {
	return {
		name: "save_memory",
		label: "Save Viewing Preference",
		description:
			"Save or update one long-term viewing preference for the current user. Reuse the existing topic when the same preference changes.",
		parameters: saveMemoryParameters,
		execute: async (_toolCallId, params, signal) => ({
			content: [
				{
					type: "text",
					text: await videoServer.saveMemory(userId, params.topic, params.content, signal),
				},
			],
			details: undefined,
		}),
	};
}
