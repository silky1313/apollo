import type { RequestHandler, Response } from "express";

import type { AuthService } from "../../service/auth.js";
import { ApplicationError } from "../../service/errors.js";

// requireToken 校验登录态，并把 userId 放进当前请求。
export function requireToken(auth: AuthService): RequestHandler {
	return async (req, res, next) => {
		try {
			res.locals.userId = await auth.authenticate(req.headers.cookie);
			next();
		} catch (error) {
			next(error);
		}
	};
}

export function userID(res: Response): number {
	const value = res.locals.userId;
	if (!Number.isSafeInteger(value) || value <= 0) {
		throw new ApplicationError("auth.unauthorized");
	}
	return value;
}
