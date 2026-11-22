import type { AgentMessage } from "@earendil-works/pi-agent-core";
import type { AssistantMessage, ToolResultMessage, Usage, UserMessage } from "@earendil-works/pi-ai";
import { CamelCasePlugin, Kysely, MysqlDialect, type Generated, type JSONColumnType } from "kysely";
import { createPool } from "mysql2";

import type { MySQLConfig } from "../config/config.js";

export interface ChatTable {
	id: string;
	userId: number;
	title: Generated<string>;
	createdAt: Generated<Date>;
	updatedAt: Generated<Date>;
	deletedAt: Generated<Date | null>;
}

export type ContextEditableContent =
	UserMessage["content"] | AssistantMessage["content"] | ToolResultMessage["content"];

export type NormalChatMessagePayload = {
	type: "message";
	message: AgentMessage;
};

export type CompactionChatMessagePayload = {
	type: "compaction";
	summary: string;
	firstKeptEntryId: string;
	tokensBefore: number;
	usage?: Usage;
};

export type ContextEditChatMessagePayload = {
	type: "context_edit";
	targetId: string;
	replacement: { content: ContextEditableContent } | null;
};

export type ChatMessagePayload =
	NormalChatMessagePayload | CompactionChatMessagePayload | ContextEditChatMessagePayload;

export interface ChatMessageTable {
	id: Generated<string>;
	parentId: string | null;
	userId: number;
	chatId: string;
	formatVersion: Generated<number>;
	payload: JSONColumnType<ChatMessagePayload>;
	createdAt: Generated<Date>;
	deletedAt: Generated<Date | null>;
}

export interface Database {
	chats: ChatTable;
	chatMessages: ChatMessageTable;
}

export function createDatabase(config: MySQLConfig): Kysely<Database> {
	return new Kysely<Database>({
		dialect: new MysqlDialect({
			pool: createPool({
				...config,
				waitForConnections: true,
				connectionLimit: 10,
				timezone: "Z",
			}),
		}),
		plugins: [new CamelCasePlugin()],
	});
}
