import type { AgentMessage } from "@apollo/agent";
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

export interface ChatMessageTable {
	id: Generated<string>;
	parentId: string | null;
	userId: number;
	chatId: string;
	formatVersion: Generated<number>;
	payload: JSONColumnType<AgentMessage>;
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
