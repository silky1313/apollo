import assert from "node:assert/strict"
import test from "node:test"

import { loadConfig } from "../src/config/config.ts"

const required = {
  AGENT_SERVER_URL: "http://127.0.0.1:8080",
  AGENT_INTERNAL_TOKEN: "internal",
  MYSQL_HOST: "mysql",
  MYSQL_DATABASE: "apollo",
  MYSQL_USER: "apollo",
}

test("loadConfig rejects a missing AI provider", () => {
  assert.throws(() => loadConfig({}), /AI_BASE_URL is not set/)
  assert.throws(() => loadConfig({ ...required, AI_BASE_URL: "http://example.test/v1" }), /AI_MODEL is not set/)
})

test("loadConfig reads env and strips trailing slashes", () => {
  const cfg = loadConfig({
    ...required,
    AGENT_PORT: "4000",
    AI_BASE_URL: "http://example.test/v1/",
    AI_MODEL: "m",
    AGENT_SERVER_URL: "http://127.0.0.1:8080/",
    AGENT_INTERNAL_TOKEN: "internal",
    SESSION_DIR: " /tmp/sessions ",
    MYSQL_PORT: "3307",
    MYSQL_PASSWORD: "secret",
  })
  assert.equal(cfg.port, 4000)
  assert.equal(cfg.ai.baseURL, "http://example.test/v1")
  assert.equal(cfg.ai.model, "m")
  assert.equal(cfg.ai.apiKey, "")
  assert.equal(cfg.server.url, "http://127.0.0.1:8080")
  assert.equal(cfg.session.dir, "/tmp/sessions")
  assert.deepEqual(cfg.mysql, {
    host: "mysql",
    port: 3307,
    database: "apollo",
    user: "apollo",
    password: "secret",
  })
})
