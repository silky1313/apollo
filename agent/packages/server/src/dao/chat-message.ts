import type { AgentMessage } from "@apollo/agent";
import { sql, type Kysely, type Selectable, type Transaction } from "kysely";

import type { ChatMessageTable, Database } from "./database.js";

export type ChatMessage = Selectable<ChatMessageTable>;

export interface ChatMessageRepository {
	list(userId: number, chatId: string): Promise<ChatMessage[]>;
	append(userId: number, chatId: string, parentId: string | null, message: AgentMessage): Promise<string>;
	softDelete(userId: number, chatId: string, deletedAt: Date): Promise<void>;
}

export class MySQLChatMessageRepository implements ChatMessageRepository {
	constructor(private readonly db: Kysely<Database> | Transaction<Database>) {}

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
			.orderBy("id", "asc")
			.execute();
	}

	async append(userId: number, chatId: string, parentId: string | null, message: AgentMessage): Promise<string> {
		const result = await this.db
			.insertInto("chatMessages")
			.values({ userId, chatId, parentId, payload: JSON.stringify(message) })
			.executeTakeFirstOrThrow();
		if (result.insertId === undefined) throw new Error("chat message insert did not return an id");
		return result.insertId.toString();
	}

	async softDelete(userId: number, chatId: string, deletedAt: Date): Promise<void> {
		await this.db
			.updateTable("chatMessages")
			.set({ deletedAt })
			.where("userId", "=", userId)
			.where("chatId", "=", chatId)
			.where("deletedAt", "is", null)
			.execute();
	}
}
