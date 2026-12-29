import "./telemetry.js";

import express from "express";

import { HTTPTmdbClient } from "../client/tmdb.js";
import { HTTPVideoServerClient } from "../client/video-server.js";
import { loadConfig } from "../config/config.js";
import { MySQLChatMessageRepository } from "../dao/chat-message.js";
import { MySQLChatRepository } from "../dao/chat.js";
import { createDatabase } from "../dao/database.js";
import { DefaultAgentFactory } from "../harness/agent-factory.js";
import { AgentJobManager } from "../harness/agent-job-manager.js";
import { ChatHandler } from "../handler/chat.js";
import { errorHandler, notFoundHandler } from "../handler/errors.js";
import { composeOnly } from "../http/internal.js";
import { traceRequests } from "../http/mid/trace.js";
import { AuthService } from "../service/auth.js";
import { ChatService } from "../service/chat.js";
import { logger } from "./log.js";
import { runtimeMetrics, runtimeMetricsType } from "./metrics.js";
import { cpuProfile, heapProfile } from "./profile.js";
import { chatRouter } from "./router.js";
import { stopTelemetry } from "./telemetry.js";

const bodyLimit = 1 << 20;

const cfg = loadConfig();
const db = createDatabase(cfg.mysql);
const chats = new MySQLChatRepository(db);
const messages = new MySQLChatMessageRepository(db);
const tmdb = cfg.tmdb.apiKey === "" ? undefined : new HTTPTmdbClient(cfg.tmdb);
const agentFactory = new DefaultAgentFactory(cfg.ai, new HTTPVideoServerClient(cfg.videoServer), tmdb);
const jobManager = new AgentJobManager(chats, messages, agentFactory, cfg.ai.compaction);
const auth = new AuthService(cfg.videoServer);
const app = createApp(new ChatHandler(new ChatService(chats, messages, jobManager)), auth);

const httpServer = app.listen(cfg.port, "0.0.0.0", () => {
	logger.info(`agent-server listening on :${cfg.port}`);
});

process.once("SIGINT", () => void shutdown("SIGINT"));
process.once("SIGTERM", () => void shutdown("SIGTERM"));

function createApp(handler: ChatHandler, auth: AuthService): express.Express {
	const app = express();
	app.use(traceRequests());
	app.use(express.json({ limit: bodyLimit }));
	app.get("/health", (_req, res) => {
		res.json({ ok: true });
	});
	const internal = composeOnly("agent-server");
	app.get("/metrics", internal, async (_req, res, next) => {
		try {
			res.setHeader("Content-Type", runtimeMetricsType());
			res.send(await runtimeMetrics());
		} catch (error) {
			next(error);
		}
	});
	app.get("/debug/pprof/profile", internal, async (req, res, next) => {
		try {
			const seconds = Number(req.query.seconds ?? 5);
			res.setHeader("Content-Type", "application/octet-stream");
			res.send(await cpuProfile(Number.isFinite(seconds) ? seconds : 5));
		} catch (error) {
			next(error);
		}
	});
	app.get("/debug/pprof/allocs", internal, async (_req, res, next) => {
		try {
			res.setHeader("Content-Type", "application/octet-stream");
			res.send(await heapProfile());
		} catch (error) {
			next(error);
		}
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
	logger.info(`received ${signal}, shutting down`);
	const httpClosed = new Promise<void>((resolve, reject) => {
		httpServer.close((error) => (error ? reject(error) : resolve()));
	});
	try {
		// 需要wait所有的agent和http server都关闭后，再关闭数据库
		await jobManager.shutdown();
		await httpClosed;
	} catch (error) {
		process.exitCode = 1;
		logger.error({ error: String(error) }, "failed to shut down agent or http server");
	} finally {
		try {
			await db.destroy();
		} catch (error) {
			process.exitCode = 1;
			logger.error({ error: String(error) }, "failed to close database");
		}
		await stopTelemetry();
	}
}
