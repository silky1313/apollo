import assert from "node:assert/strict"
import test from "node:test"

import { loadConfig } from "../src/config/config.ts"

test("loadConfig rejects a missing AI provider", () => {
  assert.throws(() => loadConfig({}), /AI_BASE_URL is not set/)
  assert.throws(() => loadConfig({ AI_BASE_URL: "http://example.test/v1" }), /AI_MODEL is not set/)
})

test("loadConfig reads env and strips trailing slashes", () => {
  const cfg = loadConfig({
    AGENT_PORT: "4000",
    AI_BASE_URL: "http://example.test/v1/",
    AI_MODEL: "m",
    AGENT_SERVER_URL: "http://127.0.0.1:8080/",
    SESSION_DIR: " /tmp/sessions ",
  })
  assert.equal(cfg.port, 4000)
  assert.equal(cfg.ai.baseURL, "http://example.test/v1")
  assert.equal(cfg.ai.model, "m")
  assert.equal(cfg.ai.apiKey, "")
  assert.equal(cfg.server.url, "http://127.0.0.1:8080")
  assert.equal(cfg.session.dir, "/tmp/sessions")
})
