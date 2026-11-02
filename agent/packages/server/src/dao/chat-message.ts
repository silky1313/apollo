import type { AgentMessage } from "@apollo/agent";
import { sql, type Kysely, type Selectable } from "kysely";

import type { ChatMessageTable, Database } from "./database.js";

export type ChatMessage = Selectable<ChatMessageTable>;

export type AppendedChatMessage = {
	id: string;
	createdAt: Date;
};

export interface ChatMessageRepository {
	list(userId: number, chatId: string): Promise<ChatMessage[]>;
	append(
		userId: number,
		chatId: string,
		parentId: string | null,
		message: AgentMessage,
	): Promise<AppendedChatMessage>;
}

export class MySQLChatMessageRepository implements ChatMessageRepository {
	constructor(private readonly db: Kysely<Database>) {}

	list(userId: number, chatId: string): Promise<ChatMessage[]> {
		return this.db
			.selectFrom("chatMessages")
			.select([
				sql<string>`CAST(id AS CHAR)`.as("id"),
				sql<string | null>`CAST(parent_id AS CHAR)`.as("parentId"),
				"userId",
				"chatId",
				"formatVersion",
				"payload",
				"createdAt",
				"deletedAt",
			])
			.where("userId", "=", userId)
			.where("chatId", "=", chatId)
			.where("deletedAt", "is", null)
			.orderBy("chatMessages.id", "asc")
			.execute();
	}

	async append(
		userId: number,
		chatId: string,
		parentId: string | null,
		message: AgentMessage,
	): Promise<AppendedChatMessage> {
		const createdAt = new Date();
		const result = await this.db
			.insertInto("chatMessages")
			.values({ userId, chatId, parentId, payload: JSON.stringify(message), createdAt })
			.executeTakeFirstOrThrow();
		if (result.insertId === undefined) throw new Error("chat message insert did not return an id");
		return { id: result.insertId.toString(), createdAt };
	}
}
