import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import type { ChatMessage, ToolResultMessage } from "../types";
import { assistantStatus } from "./agent-conversation";

const toolLabels: Record<string, string> = {
  get_watch_history: "观影记录",
  search_videos: "搜索片库",
};

function toolState(
  message: ToolResultMessage,
): "running" | "success" | "error" {
  if (message.status) return message.status;
  return message.isError ? "error" : "success";
}

function ToolLine({ message }: { message: ToolResultMessage }) {
  const status = toolState(message);
  const label = toolLabels[message.toolName] ?? message.toolName;
  const text =
    status === "running"
      ? `正在使用${label}`
      : status === "success"
        ? `已使用${label}`
        : `${label}调用失败`;
  return (
    <div
      className={`flex w-fit items-center gap-1.5 rounded-md border px-2 py-1 text-xs ${
        status === "error"
          ? "border-red-500/20 text-red-500"
          : "border-black/10 text-[var(--text-secondary)]"
      }`}
      role="status"
    >
      {status === "running" ? (
        <span className="h-3 w-3 animate-spin rounded-full border border-current border-t-transparent" />
      ) : (
        <span aria-hidden="true">{status === "success" ? "✓" : "!"}</span>
      )}
      <span>{text}</span>
    </div>
  );
}

function AssistantMarkdown({ content }: { content: string }) {
  return (
    <div className="min-w-0 overflow-x-auto">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={{
          h1: ({ children }) => (
            <h1 className="mb-2 mt-4 text-xl font-bold first:mt-0">
              {children}
            </h1>
          ),
          h2: ({ children }) => (
            <h2 className="mb-2 mt-4 text-lg font-bold first:mt-0">
              {children}
            </h2>
          ),
          h3: ({ children }) => (
            <h3 className="mb-1.5 mt-3 font-semibold first:mt-0">{children}</h3>
          ),
          p: ({ children }) => <p className="mb-2 last:mb-0">{children}</p>,
          ul: ({ children }) => (
            <ul className="mb-2 list-disc space-y-1 pl-5 last:mb-0">
              {children}
            </ul>
          ),
          ol: ({ children }) => (
            <ol className="mb-2 list-decimal space-y-1 pl-5 last:mb-0">
              {children}
            </ol>
          ),
          blockquote: ({ children }) => (
            <blockquote className="mb-2 border-l-2 border-[var(--accent)] pl-3 text-[var(--text-secondary)] last:mb-0">
              {children}
            </blockquote>
          ),
          a: ({ children, ...props }) => (
            <a
              {...props}
              className="text-[var(--accent)] underline underline-offset-2"
              target="_blank"
              rel="noreferrer"
            >
              {children}
            </a>
          ),
          pre: ({ children }) => (
            <pre className="mb-2 overflow-x-auto rounded-lg bg-black/80 p-3 text-xs text-white last:mb-0">
              {children}
            </pre>
          ),
          code: ({ children, className }) => (
            <code
              className={`${className ?? ""} rounded bg-black/10 px-1 py-0.5 font-mono text-xs`}
            >
              {children}
            </code>
          ),
          table: ({ children }) => (
            <table className="mb-2 min-w-full border-collapse text-left text-xs last:mb-0">
              {children}
            </table>
          ),
          th: ({ children }) => (
            <th className="border border-black/10 bg-black/5 px-2 py-1.5">
              {children}
            </th>
          ),
          td: ({ children }) => (
            <td className="border border-black/10 px-2 py-1.5">{children}</td>
          ),
          hr: () => <hr className="my-3 border-black/10" />,
        }}
      >
        {content}
      </ReactMarkdown>
    </div>
  );
}

export function AgentMessage({
  message,
  generating = false,
}: {
  message: ChatMessage;
  generating?: boolean;
}) {
  if (message.role === "user")
    return <div className="whitespace-pre-wrap">{message.content}</div>;
  if (message.role === "toolResult") return <ToolLine message={message} />;

  const status = assistantStatus(message, generating);
  if (!message.content && !status) return null;
  return (
    <div className="space-y-2 text-sm leading-relaxed">
      {message.content && <AssistantMarkdown content={message.content} />}
      {status && (
        <p role="status" className="text-[var(--text-secondary)]">
          {status}
        </p>
      )}
    </div>
  );
}
