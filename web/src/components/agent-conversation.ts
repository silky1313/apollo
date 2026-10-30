import type { ChatMessage } from "../types";

export interface ConversationGroup {
  user?: ChatMessage;
  items: ChatMessage[];
  completed: boolean;
  generating: boolean;
}

function isAssistant(
  message: ChatMessage,
): message is Extract<ChatMessage, { role: "assistant" }> {
  return message.role === "assistant";
}

function nearestUser(
  message: ChatMessage,
  byId: Map<string, ChatMessage>,
): ChatMessage | undefined {
  const seen = new Set<string>();
  let current: ChatMessage | undefined = message;
  while (current?.parentId) {
    if (seen.has(current.parentId)) return undefined;
    seen.add(current.parentId);
    const parent = byId.get(current.parentId);
    if (!parent) return undefined;
    if (parent.role === "user") return parent;
    current = parent;
  }
  return undefined;
}

export function groupConversation(
  messages: ChatMessage[],
  generating = false,
): ConversationGroup[] {
  const byId = new Map<string, ChatMessage>();
  for (const message of messages) {
    if (message.id) byId.set(message.id, message);
  }
  const groups: ConversationGroup[] = [];
  const owners = new Map<ConversationGroup, ChatMessage | undefined>();
  const activeUser = messages.findLast((message) => message.role === "user");

  for (const message of messages) {
    if (message.role === "user") {
      const group: ConversationGroup = {
        user: message,
        items: [],
        completed: false,
        generating: false,
      };
      groups.push(group);
      owners.set(group, message);
      continue;
    }
    const owner = message.parentId ? nearestUser(message, byId) : undefined;
    const group = owner
      ? groups.findLast((candidate) => owners.get(candidate) === owner)
      : message.id === null
        ? groups.at(-1)
        : undefined;
    if (group) group.items.push(message);
    else {
      const branch: ConversationGroup = {
        items: [message],
        completed: false,
        generating: false,
      };
      groups.push(branch);
      owners.set(branch, owner);
    }
  }

  for (const group of groups) {
    const lastAssistant = group.items.findLast(isAssistant);
    group.generating = generating && owners.get(group) === activeUser;
    group.completed = lastAssistant?.stopReason === "stop" && !group.generating;
  }
  return groups;
}

export function assistantStatus(
  message: ChatMessage,
  generating = false,
): string | null {
  if (message.role !== "assistant") return null;
  if (message.stopReason === "error") return message.errorMessage || "生成失败";
  if (message.stopReason === "aborted") return "生成已中断";
  if (message.stopReason === "length") return "达到生成长度限制，回答未完成";
  if (generating && !message.stopReason && !message.content) return "正在生成…";
  if (!generating && !message.stopReason && !message.content)
    return "未完成的回复";
  return null;
}
