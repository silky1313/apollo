import express from "express"

import { AIRuntimeProvider } from "../client/ai.js"
import { HTTPMainServerClient } from "../client/server.js"
import { loadConfig } from "../config/config.js"
import { MySQLChatRepository } from "../dao/chat.js"
import { createDatabase } from "../dao/database.js"
import { createChatHandler } from "../handler/chat.js"
import { errorHandler, notFoundHandler } from "../handler/errors.js"
import { AuthService } from "../service/auth.js"
import { ChatService } from "../service/chat.js"
import { MovieAgentService } from "../service/movie-agent.js"
import { TurnLock } from "../service/turn-lock.js"
import { JSONLSessionStore } from "../store/session.js"

const bodyLimit = 1 << 20

function createApp(auth: AuthService, chats: ChatService): express.Express {
  const app = express()
  app.use(express.json({ limit: bodyLimit }))
  app.get("/health", (_req, res) => {
    res.json({ ok: true })
  })
  app.use("/api/agent/chats", createChatHandler(auth, chats))
  app.use(notFoundHandler)
  app.use(errorHandler)
  return app
}

const cfg = loadConfig()
const db = createDatabase(cfg.mysql)
const sessions = new JSONLSessionStore(cfg.session.dir)
const agent = new MovieAgentService(
  sessions,
  new AIRuntimeProvider(cfg.ai),
  new HTTPMainServerClient(cfg.server),
)
const app = createApp(
  new AuthService(cfg.server),
  new ChatService(
    new MySQLChatRepository(db),
    sessions,
    agent,
    new TurnLock(),
  ),
)

app.listen(cfg.port, "0.0.0.0", () => {
  console.log(`agent listening on :${cfg.port}`)
})
