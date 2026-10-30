import type {
  Collection,
  FileItem,
  ChatMessage,
  ChatStreamEvent,
  ChatSummary,
  ChatTurnResult,
  User,
  VideoViewHistory,
  ProgressReport,
} from "../types";
import { useAuthStore } from "../store";

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

function headers(extra?: HeadersInit): Headers {
  const h = new Headers(extra);
  if (!h.has("Accept-Language")) {
    h.set("Accept-Language", navigator.language || "zh-CN");
  }
  return h;
}

async function request(input: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(input, { ...init, headers: headers(init?.headers) });
  if (res.status === 401) {
    useAuthStore.getState().signedOut();
  }
  return res;
}

async function errorFrom(res: Response, fallback: string): Promise<ApiError> {
  const body = await res.json().catch(() => null);
  return new ApiError(res.status, body?.error || fallback);
}

async function postAuth(
  path: string,
  username: string,
  password: string,
): Promise<User> {
  const res = await fetch(path, {
    method: "POST",
    headers: headers({ "Content-Type": "application/json" }),
    body: JSON.stringify({ username, password }),
  });
  if (!res.ok) throw await errorFrom(res, "请求失败");
  return res.json();
}

export function login(username: string, password: string): Promise<User> {
  return postAuth("/api/auth/login", username, password);
}

export function register(username: string, password: string): Promise<User> {
  return postAuth("/api/auth/register", username, password);
}

export async function logout(): Promise<void> {
  await fetch("/api/auth/logout", { method: "POST", headers: headers() });
}

export async function fetchMe(): Promise<User | null> {
  const res = await fetch("/api/auth/me", { headers: headers() });
  if (res.status === 401) return null;
  if (!res.ok) throw await errorFrom(res, "加载用户失败");
  return res.json();
}

export async function fetchCollections(): Promise<Collection[]> {
  const res = await request("/api/videos/collections");
  if (!res.ok) throw new Error("Failed to fetch collections");
  const data = await res.json();
  return data ?? [];
}

export async function fetchFiles(
  collection: string,
  path = "",
): Promise<FileItem[]> {
  const params = new URLSearchParams({ collection });
  if (path) params.set("path", path);
  const res = await request(`/api/videos?${params}`);
  if (!res.ok) throw new Error("Failed to fetch videos");
  const data = await res.json();
  return data ?? [];
}

export async function fetchVideoViewHistory(
  collection: string,
  path: string,
): Promise<VideoViewHistory | null> {
  const params = new URLSearchParams({ collection, path });
  const res = await request(`/api/videos/view_history?${params}`);
  if (res.status === 404) return null;
  if (!res.ok) throw await errorFrom(res, "加载播放进度失败");
  return res.json();
}

// keepalive 让关页面、切走时发出的最后一次进度也能送达。
export async function reportProgress(
  report: ProgressReport,
  keepalive = false,
): Promise<void> {
  const res = await request("/api/videos/view_history", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(report),
    keepalive,
  });
  if (!res.ok) throw await errorFrom(res, "保存进度失败");
}

export function getStreamUrl(collection: string, path: string): string {
  return `/api/videos/stream?${new URLSearchParams({ collection, path })}`;
}

export function getSubtitleUrl(collection: string, path: string): string {
  return `/api/videos/subtitle?${new URLSearchParams({ collection, path })}`;
}

export async function fetchChats(): Promise<ChatSummary[]> {
  const res = await request("/api/agent/chats");
  if (!res.ok) throw await errorFrom(res, "加载对话失败");
  return res.json();
}

export async function createChat(): Promise<{ id: string }> {
  const res = await request("/api/agent/chats", { method: "POST" });
  if (!res.ok) throw await errorFrom(res, "新建对话失败");
  return res.json();
}

export async function fetchChat(id: string): Promise<ChatMessage[]> {
  const res = await request(`/api/agent/chats/${id}`);
  if (!res.ok) throw await errorFrom(res, "加载对话失败");
  return res.json();
}

export async function deleteChat(id: string): Promise<void> {
  const res = await request(`/api/agent/chats/${id}`, { method: "DELETE" });
  if (!res.ok) throw await errorFrom(res, "删除对话失败");
}

function isDisplayMessage(value: unknown): value is ChatMessage {
  if (!value || typeof value !== "object") return false;
  const message = value as {
    id?: unknown;
    parentId?: unknown;
    role?: unknown;
    createdAt?: unknown;
    content?: unknown;
    toolCallId?: unknown;
    toolName?: unknown;
    isError?: unknown;
  };
  const identity =
    (message.id === null || typeof message.id === "string") &&
    (message.parentId === null || typeof message.parentId === "string") &&
    typeof message.createdAt === "string";
  if (!identity) return false;
  if (message.role === "user" || message.role === "assistant")
    return typeof message.content === "string";
  return (
    message.role === "toolResult" &&
    typeof message.toolCallId === "string" &&
    typeof message.toolName === "string" &&
    typeof message.isError === "boolean"
  );
}

function readStreamEvent(
  parsed: Record<string, unknown>,
): ChatStreamEvent | undefined {
  if (
    (parsed.type === "message_start" ||
      parsed.type === "message_update" ||
      parsed.type === "message_end") &&
    isDisplayMessage(parsed.message)
  ) {
    return { type: parsed.type, message: parsed.message };
  }
  if (
    parsed.type === "tool_execution_start" &&
    typeof parsed.toolCallId === "string" &&
    typeof parsed.toolName === "string"
  ) {
    return {
      type: "tool_execution_start",
      toolCallId: parsed.toolCallId,
      toolName: parsed.toolName,
    };
  }
  if (
    parsed.type === "tool_execution_end" &&
    typeof parsed.toolCallId === "string" &&
    typeof parsed.toolName === "string" &&
    typeof parsed.isError === "boolean"
  ) {
    return {
      type: "tool_execution_end",
      toolCallId: parsed.toolCallId,
      toolName: parsed.toolName,
      isError: parsed.isError,
    };
  }
  return undefined;
}

export async function sendChatMessage(
  id: string,
  content: string,
  parentId: string | null,
  onEvent: (event: ChatStreamEvent) => void,
  signal?: AbortSignal,
): Promise<ChatTurnResult> {
  const res = await request(`/api/agent/chats/${id}/messages`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content, parentId }),
    signal,
  });
  if (!res.ok) throw await errorFrom(res, "发送失败");

  const reader = res.body?.getReader();
  if (!reader) throw new Error("响应不支持流式读取");

  const decoder = new TextDecoder();
  let buffer = "";
  let streamError: string | undefined;

  try {
    while (true) {
      const { done, value } = await reader.read();
      buffer += done
        ? decoder.decode()
        : decoder.decode(value, { stream: true });
      const lines = buffer.split("\n");
      buffer = done ? "" : lines.pop() || "";

      for (const line of lines) {
        if (!line.startsWith("data:")) continue;
        const parsed = JSON.parse(line.slice(5).trim());
        if (typeof parsed.error === "string") {
          streamError = parsed.error;
          continue;
        }
        const event = readStreamEvent(parsed);
        if (event) onEvent(event);
      }
      if (done) break;
    }
    return streamError ? { error: streamError } : {};
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
