import type { AgentEvent } from "@earendil-works/pi-agent-core";

export type ChatMessageEndEvent = Extract<
  AgentEvent,
  { type: "message_end" }
> & {
  id: string;
  parentId: string | null;
  createdAt: string;
};

export type ChatEvent =
  Exclude<AgentEvent, { type: "message_end" }> | ChatMessageEndEvent;
