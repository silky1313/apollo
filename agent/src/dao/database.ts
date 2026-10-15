import { CamelCasePlugin, Kysely, MysqlDialect, type Generated } from "kysely"
import { createPool } from "mysql2"

import type { MySQLConfig } from "../config/config.js"

export interface ChatTable {
  id: string
  userId: number
  title: Generated<string>
  createdAt: Generated<Date>
  updatedAt: Generated<Date>
}

export interface Database {
  chats: ChatTable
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
  })
}
