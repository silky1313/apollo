import type { Kysely } from "kysely";

import { MySQLChatMessageRepository, type ChatMessageRepository } from "./chat-message.js";
import { MySQLChatRepository, type ChatRepository } from "./chat.js";
import type { Database } from "./database.js";

export type ChatRepositories = {
	chats: ChatRepository;
	messages: ChatMessageRepository;
};

export interface ChatTransaction {
	execute<T>(callback: (repositories: ChatRepositories) => Promise<T>): Promise<T>;
}

export class MySQLChatTransaction implements ChatTransaction {
	constructor(private readonly db: Kysely<Database>) {}

	execute<T>(callback: (repositories: ChatRepositories) => Promise<T>): Promise<T> {
		return this.db.transaction().execute((transaction) =>
			callback({
				chats: new MySQLChatRepository(transaction),
				messages: new MySQLChatMessageRepository(transaction),
			}),
		);
	}
}
