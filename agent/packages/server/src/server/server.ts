import express from "express";

import { AIRuntimeProvider } from "../client/ai.js";
import { HTTPMainServerClient } from "../client/server.js";
import { loadConfig } from "../config/config.js";
import { MySQLChatMessageRepository } from "../dao/chat-message.js";
import { MySQLChatRepository } from "../dao/chat.js";
import { createDatabase } from "../dao/database.js";
import { DefaultAgentFactory } from "../harness/agent-factory.js";
import { AgentJobManager } from "../harness/agent-job-manager.js";
import { AgentJob } from "../harness/agent-job.js";
import { ChatHandler } from "../handler/chat.js";
import { errorHandler, notFoundHandler } from "../handler/errors.js";
import { AuthService } from "../service/auth.js";
import { ChatService } from "../service/chat.js";
import { chatRouter } from "./router.js";

const bodyLimit = 1 << 20;

const cfg = loadConfig();
const db = createDatabase(cfg.mysql);
const chats = new MySQLChatRepository(db);
const messages = new MySQLChatMessageRepository(db);
const agentFactory = new DefaultAgentFactory(new AIRuntimeProvider(cfg.ai), new HTTPMainServerClient(cfg.server));
const jobs = new AgentJobManager((request) => new AgentJob(request, chats, messages, agentFactory));
const auth = new AuthService(cfg.server);
const app = createApp(new ChatHandler(new ChatService(chats, messages, jobs)), auth);

const httpServer = app.listen(cfg.port, "0.0.0.0", () => {
	console.log(`agent listening on :${cfg.port}`);
});

process.once("SIGINT", () => void shutdown("SIGINT"));
process.once("SIGTERM", () => void shutdown("SIGTERM"));

function createApp(handler: ChatHandler, auth: AuthService): express.Express {
	const app = express();
	app.use(express.json({ limit: bodyLimit }));
	app.get("/health", (_req, res) => {
		res.json({ ok: true });
	});
	app.use("/api/agent/chats", chatRouter(handler, auth));
	app.use(notFoundHandler);
	app.use(errorHandler);
	return app;
}

let shuttingDown = false;
async function shutdown(signal: NodeJS.Signals): Promise<void> {
	if (shuttingDown) return;
	shuttingDown = true;
	console.log(`received ${signal}, shutting down`);
	const httpClosed = new Promise<void>((resolve, reject) => {
		httpServer.close((error) => (error ? reject(error) : resolve()));
	});
	try {
		// 需要wait所有的agent和http server都关闭后，再关闭数据库
		await jobs.shutdown();
		await httpClosed;
	} catch (error) {
		process.exitCode = 1;
		console.error("failed to shut down agent or http server", error);
	} finally {
		try {
			await db.destroy();
		} catch (error) {
			process.exitCode = 1;
			console.error("failed to close database", error);
		}
	}
}
