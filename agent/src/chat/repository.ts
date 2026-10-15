import { randomUUID } from "node:crypto"

import { createPool, type Pool, type ResultSetHeader, type RowDataPacket } from "mysql2/promise"

import type { MySQLConfig } from "../config/config.js"
import { HttpError } from "../agent/http.js"

export type ChatSummary = {
  id: string
  title: string
  createdAt: Date
  updatedAt: Date
}

export interface Chats {
  create(userId: number): Promise<string>
  list(userId: number): Promise<ChatSummary[]>
  assertOwned(userId: number, chatId: string): Promise<void>
  setInitialTitle(userId: number, chatId: string, title: string): Promise<void>
  touch(userId: number, chatId: string): Promise<void>
  delete(userId: number, chatId: string): Promise<void>
}

interface ChatRow extends RowDataPacket {
  id: string
  title: string
  createdAt: Date
  updatedAt: Date
}

interface IDRow extends RowDataPacket {
  id: string
}

export class MySQLChats implements Chats {
  constructor(private readonly db: Pool) {}

  async create(userId: number): Promise<string> {
    const id = randomUUID()
    await this.db.execute(
      "INSERT INTO chats (id, user_id) VALUES (?, ?)",
      [id, userId],
    )
    return id
  }

  async list(userId: number): Promise<ChatSummary[]> {
    const [rows] = await this.db.execute<ChatRow[]>(
      `SELECT id, title, created_at AS createdAt, updated_at AS updatedAt
       FROM chats
       WHERE user_id = ?
       ORDER BY updated_at DESC`,
      [userId],
    )
    return rows.map(({ id, title, createdAt, updatedAt }) => ({ id, title, createdAt, updatedAt }))
  }

  async assertOwned(userId: number, chatId: string): Promise<void> {
    const [rows] = await this.db.execute<IDRow[]>(
      "SELECT id FROM chats WHERE id = ? AND user_id = ? LIMIT 1",
      [chatId, userId],
    )
    if (rows.length === 0) throw new HttpError(404, "chat.not_found")
  }

  async setInitialTitle(userId: number, chatId: string, title: string): Promise<void> {
    await this.db.execute<ResultSetHeader>(
      `UPDATE chats
       SET title = ?, updated_at = CURRENT_TIMESTAMP(3)
       WHERE id = ? AND user_id = ? AND title = ''`,
      [titleFrom(title), chatId, userId],
    )
  }

  async touch(userId: number, chatId: string): Promise<void> {
    await this.db.execute<ResultSetHeader>(
      "UPDATE chats SET updated_at = CURRENT_TIMESTAMP(3) WHERE id = ? AND user_id = ?",
      [chatId, userId],
    )
  }

  async delete(userId: number, chatId: string): Promise<void> {
    const [result] = await this.db.execute<ResultSetHeader>(
      "DELETE FROM chats WHERE id = ? AND user_id = ?",
      [chatId, userId],
    )
    if (result.affectedRows === 0) throw new HttpError(404, "chat.not_found")
  }
}

export function createChatPool(config: MySQLConfig): Pool {
  return createPool({
    ...config,
    waitForConnections: true,
    connectionLimit: 10,
    timezone: "Z",
  })
}

export function titleFrom(content: string): string {
  return Array.from(content.trim()).slice(0, 40).join("")
}
