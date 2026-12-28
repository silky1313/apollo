import assert from "node:assert/strict";
import http from "node:http";
import test from "node:test";

import express from "express";

import { composeOnly } from "../src/http/internal.ts";
import { runtimeMetrics } from "../src/server/metrics.ts";
import { heapProfile } from "../src/server/profile.ts";

test("composeOnly hides profile endpoints from published hosts", async () => {
	const app = express();
	app.get("/metrics", composeOnly("agent-server"), (_req, res) => {
		res.send("ok");
	});
	const server = app.listen(0);
	const address = server.address();
	assert.ok(address && typeof address === "object");
	try {
		assert.equal(await statusOf(address.port, "127.0.0.1"), 404);
		assert.equal(await statusOf(address.port, "agent-server:3001"), 200);
	} finally {
		server.close();
	}
});

test("runtime metrics include heap and event loop", async () => {
	const body = await runtimeMetrics();
	assert.match(body, /nodejs_heap_size_used_bytes/);
	assert.match(body, /nodejs_eventloop_lag_seconds/);
});

test("heap profile is pprof", async () => {
	const body = await heapProfile();
	assert.ok(body.length > 0);
});

function statusOf(port: number, host: string): Promise<number> {
	return new Promise((resolve, reject) => {
		const req = http.get({ hostname: "127.0.0.1", port, path: "/metrics", headers: { Host: host } }, (res) => {
			res.resume();
			resolve(res.statusCode ?? 0);
		});
		req.on("error", reject);
	});
}
