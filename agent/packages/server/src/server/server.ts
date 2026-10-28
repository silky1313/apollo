import express from "express";

import { AIRuntimeProvider } from "../client/ai.js";
import { HTTPMainServerClient } from "../client/server.js";
import { loadConfig } from "../config/config.js";
import { MySQLChatMessageRepository } from "../dao/chat-message.js";
import { MySQLChatTransaction } from "../dao/chat-transaction.js";
import { MySQLChatRepository } from "../dao/chat.js";
import { createDatabase } from "../dao/database.js";
import { DefaultAgentFactory } from "../harness/agent-factory.js";
import { AgentJobManager } from "../harness/agent-job-manager.js";
import { AgentJob } from "../harness/agent-job.js";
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
const chats = new MySQLChatRepository(db);
const messages = new MySQLChatMessageRepository(db);
const agentFactory = new DefaultAgentFactory(new AIRuntimeProvider(cfg.ai), new HTTPMainServerClient(cfg.server));
const jobs = new AgentJobManager((request) => new AgentJob(request, chats, messages, agentFactory));
const app = createApp(
	new AuthService(cfg.server),
	new ChatService(chats, messages, jobs, new MySQLChatTransaction(db)),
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
		await jobs.shutdown();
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
