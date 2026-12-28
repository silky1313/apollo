import type { RequestHandler } from "express";

export function composeOnly(service: string): RequestHandler {
	return (req, res, next) => {
		const host = req.headers.host ?? "";
		if (host === service || host.startsWith(`${service}:`)) {
			next();
			return;
		}
		res.status(404).end();
	};
}
