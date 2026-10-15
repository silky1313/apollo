import { ServerAuthVerifier } from "../auth/client.js"
import { createChatPool, MySQLChats } from "../chat/repository.js"
import { loadConfig } from "../config/config.js"
import { createApp } from "./app.js"

const cfg = loadConfig()
const pool = createChatPool(cfg.mysql)
const app = createApp({
  config: cfg,
  auth: new ServerAuthVerifier(cfg.server),
  chats: new MySQLChats(pool),
})

app.listen(cfg.port, "0.0.0.0", () => {
  console.log(`agent listening on :${cfg.port}`)
})
