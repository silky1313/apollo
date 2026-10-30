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
    const incoming = event.message;
    if (incoming.role !== "assistant") return messages;
    const index = messages.findLastIndex(
      (message) => message.role === "assistant" && message.id === null,
    );
    if (event.type === "message_start") {
      if (index !== -1) return messages;
      return [...messages, incoming];
    }
    if (index === -1) return [...messages, incoming];
    return messages.map((message, i) => {
      if (i !== index || message.role !== "assistant") return message;
      return { ...message, content: incoming.content };
    });
  }

  if (event.type === "message_end") {
    const incoming = event.message;
    if (incoming.role === "user") {
      const index = messages.findLastIndex(
        (message) => message.role === "user" && message.id === null,
      );
      if (index === -1)
        return messages.some((message) => message.id === incoming.id)
          ? messages
          : [...messages, incoming];
      return messages.map((message, i) => (i === index ? incoming : message));
    }
    if (incoming.role === "toolResult") {
      const index = messages.findLastIndex(
        (message) =>
          message.role === "toolResult" &&
          message.toolCallId === incoming.toolCallId,
      );
      const settled = {
        ...incoming,
        status: incoming.isError ? "error" : "success",
      } as const;
      if (index === -1) return [...messages, settled];
      return messages.map((message, i) => (i === index ? settled : message));
    }
    const index = messages.findLastIndex(
      (message) => message.role === "assistant" && message.id === null,
    );
    if (index === -1)
      return messages.some((message) => message.id === incoming.id)
        ? messages
        : [...messages, incoming];
    return messages.map((message, i) => (i === index ? incoming : message));
  }

  if (event.type === "tool_execution_start") {
    if (
      messages.some(
        (message) =>
          message.role === "toolResult" &&
          message.toolCallId === event.toolCallId,
      )
    )
      return messages;
    return [
      ...messages,
      {
        id: null,
        parentId: null,
        role: "toolResult",
        createdAt: new Date().toISOString(),
        toolCallId: event.toolCallId,
        toolName: event.toolName,
        isError: false,
        status: "running",
      },
    ];
  }

  return messages.map((message) => {
    if (
      message.role !== "toolResult" ||
      message.toolCallId !== event.toolCallId
    )
      return message;
    return {
      ...message,
      status: event.isError ? "error" : "success",
      isError: event.isError,
    };
  });
}
