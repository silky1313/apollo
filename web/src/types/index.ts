export interface Collection {
  name: string;
}

export interface FileItem {
  name: string;
  size: number;
  modified: string;
  path: string;
  isDir?: boolean;
}

type ChatIdentity = {
  id: string | null;
  parentId: string | null;
  createdAt: string;
};

export type UserMessage = ChatIdentity & {
  role: "user";
  content: string;
};

export type AssistantMessage = ChatIdentity & {
  role: "assistant";
  content: string;
  stopReason?: "stop" | "length" | "toolUse" | "error" | "aborted";
  errorMessage?: string;
};

export type ToolResultMessage = ChatIdentity & {
  role: "toolResult";
  toolCallId: string;
  toolName: string;
  isError: boolean;
  status?: "running" | "success" | "error";
};

export type ChatMessage = UserMessage | AssistantMessage | ToolResultMessage;

export type ChatStreamEvent =
  | { type: "message_start"; message: ChatMessage }
  | { type: "message_update"; message: ChatMessage }
  | { type: "message_end"; message: ChatMessage }
  | { type: "tool_execution_start"; toolCallId: string; toolName: string }
  | {
      type: "tool_execution_end";
      toolCallId: string;
      toolName: string;
      isError: boolean;
    };

export interface ChatTurnResult {
  error?: string;
}

export interface ChatSummary {
  id: string;
  title: string;
  createdAt: string;
  updatedAt: string;
}

export type NavSection = "video" | "agent";

export interface User {
  id: number;
  username: string;
}

export interface VideoViewHistory {
  collection: string;
  path: string;
  positionSec: number;
  durationSec: number;
  createdAt: string;
  updatedAt: string;
  resumeSec: number;
}

export interface ProgressReport {
  collection: string;
  path: string;
  positionSec: number;
  durationSec: number;
  ended: boolean;
}
