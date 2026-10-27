import express from "express";

import { AIRuntimeProvider } from "../client/ai.js";
import { HTTPMainServerClient } from "../client/server.js";
import { loadConfig } from "../config/config.js";
import { MySQLChatRepository } from "../dao/chat.js";
import { createDatabase } from "../dao/database.js";
import { AgentSessionFactory } from "../harness/session/agent-session-factory.js";
import { AgentSessionRuntime } from "../harness/session/agent-session-runtime.js";
import { createChatHandler } from "../handler/chat.js";
import { errorHandler, notFoundHandler } from "../handler/errors.js";
import { AuthService } from "../service/auth.js";
import { ChatService } from "../service/chat.js";

const bodyLimit = 1 << 20;

function createApp(auth: AuthService, chats: ChatService): express.Express {
	const app = express();
	app.use(express.json({ limit: bodyLimit }));
	app.get("/health", (_req, res) => {
		res.json({ ok: true });
	});
	app.use("/api/agent/chats", createChatHandler(auth, chats));
	app.use(notFoundHandler);
	app.use(errorHandler);
	return app;
}

const cfg = loadConfig();
const db = createDatabase(cfg.mysql);
const factory = new AgentSessionFactory(new AIRuntimeProvider(cfg.ai), new HTTPMainServerClient(cfg.server));
const runtime = new AgentSessionRuntime(cfg.session.dir, factory, cfg.agentRuntime);
const app = createApp(
	new AuthService(cfg.server),
	new ChatService(new MySQLChatRepository(db), runtime, cfg.session.dir),
);

const httpServer = app.listen(cfg.port, "0.0.0.0", () => {
	console.log(`agent listening on :${cfg.port}`);
});

let shuttingDown = false;
async function shutdown(signal: NodeJS.Signals): Promise<void> {
	if (shuttingDown) return;
	shuttingDown = true;
	console.log(`received ${signal}, shutting down`);
	const httpClosed = new Promise<void>((resolve, reject) => {
		httpServer.close((error) => (error ? reject(error) : resolve()));
	});
	try {
		await runtime.shutdown();
		await httpClosed;
	} catch (error) {
		process.exitCode = 1;
		console.error("failed to shut down agent", error);
	} finally {
		try {
			await db.destroy();
		} catch (error) {
			process.exitCode = 1;
			console.error("failed to close database", error);
		}
	}
}

process.once("SIGINT", () => void shutdown("SIGINT"));
process.once("SIGTERM", () => void shutdown("SIGTERM"));
