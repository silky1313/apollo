import { randomUUID } from "node:crypto";
import { sql, type Kysely, type Selectable } from "kysely";

import type { ChatTable, Database } from "./database.js";

export type Chat = Selectable<ChatTable>;

export interface ChatRepository {
	create(userId: number): Promise<string>;
	list(userId: number): Promise<Chat[]>;
	isOwned(userId: number, chatId: string): Promise<boolean>;
	setInitialTitle(userId: number, chatId: string, title: string): Promise<void>;
	touch(userId: number, chatId: string): Promise<void>;
	delete(userId: number, chatId: string, deletedAt: Date): Promise<boolean>;
}

export class MySQLChatRepository implements ChatRepository {
	constructor(private readonly db: Kysely<Database>) {}

	async create(userId: number): Promise<string> {
		const id = randomUUID();
		await this.db.insertInto("chats").values({ id, userId }).executeTakeFirstOrThrow();
		return id;
	}

	async list(userId: number): Promise<Chat[]> {
		return this.db
			.selectFrom("chats")
			.selectAll()
			.where("userId", "=", userId)
			.where("deletedAt", "is", null)
			.orderBy("updatedAt", "desc")
			.execute();
	}

	async isOwned(userId: number, chatId: string): Promise<boolean> {
		const row = await this.db
			.selectFrom("chats")
			.select("id")
			.where("id", "=", chatId)
			.where("userId", "=", userId)
			.where("deletedAt", "is", null)
			.executeTakeFirst();
		return row !== undefined;
	}

	async setInitialTitle(userId: number, chatId: string, title: string): Promise<void> {
		await this.db
			.updateTable("chats")
			.set({
				title: titleFrom(title),
				updatedAt: sql<Date>`CURRENT_TIMESTAMP(3)`,
			})
			.where("id", "=", chatId)
			.where("userId", "=", userId)
			.where("deletedAt", "is", null)
			.where("title", "=", "")
			.execute();
	}

	async touch(userId: number, chatId: string): Promise<void> {
		await this.db
			.updateTable("chats")
			.set({ updatedAt: sql<Date>`CURRENT_TIMESTAMP(3)` })
			.where("id", "=", chatId)
			.where("userId", "=", userId)
			.where("deletedAt", "is", null)
			.execute();
	}

	async delete(userId: number, chatId: string, deletedAt: Date): Promise<boolean> {
		return this.db.transaction().execute(async (transaction) => {
			const result = await transaction
				.updateTable("chats")
				.set({ deletedAt })
				.where("id", "=", chatId)
				.where("userId", "=", userId)
				.where("deletedAt", "is", null)
				.executeTakeFirst();
			if (result.numUpdatedRows === 0n) return false;

			await transaction
				.updateTable("chatMessages")
				.set({ deletedAt })
				.where("userId", "=", userId)
				.where("chatId", "=", chatId)
				.where("deletedAt", "is", null)
				.execute();
			return true;
		});
	}
}

export function titleFrom(content: string): string {
	return Array.from(content.trim()).slice(0, 40).join("");
}
