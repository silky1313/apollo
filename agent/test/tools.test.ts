import assert from "node:assert/strict"
import test from "node:test"

import type { Config } from "../src/config.ts"
import { movieTools } from "../src/tools.ts"

const cfg: Config = {
  port: 3001,
  apiKey: "",
  baseURL: "http://example.test/v1",
  model: "m",
  serverURL: "http://127.0.0.1:8080",
  internalToken: "t",
}

test("userId is not a tool parameter", () => {
  const tools = movieTools(7, cfg)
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
