export type ErrorCode =
  | "common.internal"
  | "common.invalid_body"
  | "common.invalid_params"
  | "common.route_not_found"
  | "auth.unauthorized"
  | "agent.unavailable"
  | "chat.not_found"
  | "chat.busy"

export class ApplicationError extends Error {
  constructor(
    readonly code: ErrorCode,
    message: string = code,
  ) {
    super(message)
  }
}
