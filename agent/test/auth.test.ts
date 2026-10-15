import assert from "node:assert/strict"
import test from "node:test"

import { ServerAuthVerifier } from "../src/auth/client.ts"
import { HttpError } from "../src/agent/http.ts"

const config = { url: "http://server.test", token: "internal-secret" }

test("auth forwards only apollo_token and accepts a positive user id", async () => {
  let request: { input: string; init?: RequestInit } | undefined
  const verifier = new ServerAuthVerifier(config, (async (input, init) => {
    request = { input: String(input), init }
    return Response.json({ userId: 42 })
  }) as typeof fetch)

  assert.equal(await verifier.verify("theme=dark; apollo_token=jwt.value; ignored=x"), 42)
  assert.equal(request?.input, "http://server.test/internal/auth/verify")
  assert.equal(request?.init?.method, "POST")
  assert.deepEqual(request?.init?.headers, {
    Authorization: "Bearer internal-secret",
    Cookie: "apollo_token=jwt.value",
  })
})

test("auth maps invalid credentials to 401 and server failures to 503", async () => {
  const unauthorized = new ServerAuthVerifier(config, (async () => new Response(null, { status: 401 })) as typeof fetch)
  await assert.rejects(
    unauthorized.verify("apollo_token=bad"),
    (error: unknown) => error instanceof HttpError && error.status === 401 && error.code === "auth.unauthorized",
  )

  const unavailable = new ServerAuthVerifier(config, (async () => {
    throw new Error("connection refused")
  }) as typeof fetch)
  await assert.rejects(
    unavailable.verify("apollo_token=jwt"),
    (error: unknown) => error instanceof HttpError && error.status === 503 && error.code === "agent.unavailable",
  )

  await assert.rejects(
    unavailable.verify(undefined),
    (error: unknown) => error instanceof HttpError && error.status === 401,
  )
})
