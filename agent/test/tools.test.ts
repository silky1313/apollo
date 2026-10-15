import assert from "node:assert/strict"
import test from "node:test"

import type { Config } from "../src/config/config.ts"
import { movieTools } from "../src/agent/tools.ts"

const cfg: Config = {
  port: 3001,
  ai: { apiKey: "", baseURL: "http://example.test/v1", model: "m" },
  server: { url: "http://127.0.0.1:8080", token: "t" },
  session: { dir: "./data/sessions" },
  mysql: { host: "mysql", port: 3306, database: "apollo", user: "apollo", password: "secret" },
}

test("userId is not a tool parameter", () => {
  const tools = movieTools(7, cfg.server)
  assert.deepEqual(
    tools.map((tool) => tool.name).sort(),
    ["get_watch_history", "search_videos"],
  )
  for (const tool of tools) {
    const props = (tool.parameters as { properties?: Record<string, unknown> }).properties ?? {}
    assert.equal("userId" in props, false)
  }
  const history = tools.find((tool) => tool.name === "get_watch_history")
  const props = (history?.parameters as { properties?: Record<string, unknown> }).properties ?? {}
  assert.equal(Object.keys(props).length, 0)
})
