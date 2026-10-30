import type { ChatMessage, ChatStreamEvent } from "../types";

export function failChatStream(
  messages: ChatMessage[],
  reason: "error" | "aborted",
  errorMessage: string,
): ChatMessage[] {
  return messages.map((message) => {
    if (message.id !== null) return message;
    if (message.role === "assistant")
      return { ...message, stopReason: reason, errorMessage };
    if (message.role === "toolResult" && message.status === "running") {
      return { ...message, status: "error", isError: true };
    }
    return message;
  });
}

export function applyChatStreamEvent(
  messages: ChatMessage[],
  event: ChatStreamEvent,
): ChatMessage[] {
  if (event.type === "message_start" || event.type === "message_update") {
    if (event.message.role !== "assistant") return messages;
    const index = messages.findLastIndex(
      (message) => message.role === "assistant" && message.id === null,
    );
    if (event.type === "message_start") {
      if (index !== -1) return messages;
      return [...messages, event.message];
    }
    if (index === -1) return [...messages, event.message];
    return messages.map((message, i) =>
      i === index ? { ...message, content: event.message.content } : message,
    );
  }

  if (event.type === "message_end") {
    if (event.message.role === "user") {
      const index = messages.findLastIndex(
        (message) => message.role === "user" && message.id === null,
      );
      if (index === -1)
        return messages.some((message) => message.id === event.message.id)
          ? messages
          : [...messages, event.message];
      return messages.map((message, i) =>
        i === index ? event.message : message,
      );
    }
    if (event.message.role === "toolResult") {
      const index = messages.findLastIndex(
        (message) =>
          message.role === "toolResult" &&
          message.toolCallId === event.message.toolCallId,
      );
      if (index === -1)
        return [
          ...messages,
          {
            ...event.message,
            status: event.message.isError ? "error" : "success",
          },
        ];
      return messages.map((message, i) =>
        i === index
          ? {
              ...event.message,
              status: event.message.isError ? "error" : "success",
            }
          : message,
      );
    }
    const index = messages.findLastIndex(
      (message) => message.role === "assistant" && message.id === null,
    );
    if (index === -1)
      return messages.some((message) => message.id === event.message.id)
        ? messages
        : [...messages, event.message];
    return messages.map((message, i) =>
      i === index ? event.message : message,
    );
  }

  if (event.type === "tool_execution_start") {
    if (messages.some((message) => message.toolCallId === event.toolCallId))
      return messages;
    return [
      ...messages,
      {
        id: null,
        parentId: null,
        role: "toolResult",
        content: "",
        createdAt: new Date().toISOString(),
        toolCallId: event.toolCallId,
        toolName: event.toolName,
        status: "running",
      },
    ];
  }

  return messages.map((message) =>
    message.toolCallId === event.toolCallId
      ? {
          ...message,
          status: event.isError ? "error" : "success",
          isError: event.isError,
        }
      : message,
  );
}
