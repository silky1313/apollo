import type { ErrorRequestHandler, Request, RequestHandler } from "express"

import { ApplicationError, type ErrorCode } from "../service/errors.js"

type Language = "en" | "zh"

const statuses: Record<ErrorCode, number> = {
  "common.internal": 500,
  "common.invalid_body": 400,
  "common.invalid_params": 400,
  "common.route_not_found": 404,
  "auth.unauthorized": 401,
  "agent.unavailable": 503,
  "chat.not_found": 404,
  "chat.busy": 409,
}

const messages: Record<Language, Record<string, string>> = {
  zh: {
    "common.internal": "服务器内部错误，请稍后重试",
    "common.invalid_body": "请求格式错误",
    "common.invalid_params": "请求参数不合法",
    "common.route_not_found": "接口不存在",
    "content.required": "内容为必填字段",
    "auth.unauthorized": "请先登录",
    "agent.unavailable": "AI 服务暂时不可用，请稍后重试",
    "chat.not_found": "对话不存在",
    "chat.busy": "这条对话正在回复",
  },
  en: {
    "common.internal": "Internal server error, please try again later",
    "common.invalid_body": "Malformed request",
    "common.invalid_params": "Invalid request parameters",
    "common.route_not_found": "Route not found",
    "content.required": "Content is required",
    "auth.unauthorized": "Please sign in first",
    "agent.unavailable": "AI service is temporarily unavailable, please try again later",
    "chat.not_found": "Chat not found",
    "chat.busy": "This chat is still replying",
  },
}

export const notFoundHandler: RequestHandler = (req, res) => {
  const code: ErrorCode = "common.route_not_found"
  res.status(statuses[code]).json({ code, error: localizedError(code, languageOf(req)) })
}

export const errorHandler: ErrorRequestHandler = (error, req, res, next) => {
  if (res.headersSent) {
    next(error)
    return
  }
  const normalized = normalizeError(error)
  res.status(statuses[normalized.code]).json({
    code: normalized.code,
    error: localizedError(normalized.message, languageOf(req)),
  })
}

function normalizeError(error: unknown): { code: ErrorCode; message: string } {
  if (error instanceof ApplicationError) return { code: error.code, message: error.message }
  const type = errorType(error)
  if (type === "entity.parse.failed" || type === "entity.too.large") {
    return { code: "common.invalid_body", message: "common.invalid_body" }
  }
  return { code: "common.internal", message: "common.internal" }
}

function languageOf(req: Request): Language {
  const values = [req.query.lang, req.headers["accept-language"]]
  for (const value of values) {
    const raw = Array.isArray(value) ? value[0] : value
    if (typeof raw === "string" && raw.trim() !== "") {
      return raw.trim().toLowerCase().startsWith("en") ? "en" : "zh"
    }
  }
  return "zh"
}

function localizedError(key: string, language: Language): string {
  return messages[language][key] ?? messages[language]["common.internal"]
}

function errorType(error: unknown): string | undefined {
  if (!error || typeof error !== "object" || !("type" in error) || typeof error.type !== "string") return undefined
  return error.type
}
