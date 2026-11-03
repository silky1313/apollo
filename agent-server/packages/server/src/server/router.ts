import { Router } from "express";

import type { ChatHandler } from "../handler/chat.js";
import { requireToken } from "../http/mid/auth.js";
import type { AuthService } from "../service/auth.js";

export function chatRouter(handler: ChatHandler, auth: AuthService): Router {
	const router = Router();
	router.use(requireToken(auth));
	router.post("/", handler.create);
	router.get("/", handler.list);
	router.get("/:id", handler.get);
	router.delete("/:id", handler.delete);
	router.post("/:id/messages", handler.sendMessage);
	return router;
}
