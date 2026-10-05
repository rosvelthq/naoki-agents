import { MessageAttachmentGallery } from "@/components/workbench/AttachmentGallery";
import type { ChatMessageRole } from "@/app/types";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import type { LiveToolCall } from "@/lib/threadV2";
import { chatToolKind, chatToolLabel } from "@/lib/chatTools";
import type { MessageAttachmentView } from "@/lib/threadAttachments";

type Props = {
  role: ChatMessageRole | "assistant-stream";
  content: string;
  createdAt?: string;
  interrupted?: boolean;
  streaming?: boolean;
  toolCalls?: LiveToolCall[];
  author?: string;
  error?: string | null;
  attachments?: MessageAttachmentView[];
};

function formatWhen(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

function roleLabel(role: Props["role"]): string {
  switch (role) {
    case "user":
      return "You";
    case "assistant":
    case "assistant-stream":
      return "Assistant";
    case "tool_result":
      return "Tool";
    default:
      return role;
  }
}

export function ChatMessageBubble({
  role,
  content,
  createdAt,
  interrupted,
  streaming,
  toolCalls,
  error,
  attachments,
  author,
}: Props) {
  const isUser = role === "user";
  const isTool = role === "tool_result";
  const rowClass = isUser ? "wb-chat-row wb-chat-row-user" : "wb-chat-row wb-chat-row-agent";
  const bubbleClass = isUser
    ? "wb-chat-bubble wb-chat-bubble-user"
    : isTool
      ? "wb-chat-bubble wb-chat-bubble-tool"
      : "wb-chat-bubble wb-chat-bubble-assistant";

  return (
    <div className={rowClass}>
      <div className={bubbleClass}>
        <div className="wb-chat-bubble-meta">
          <span className="wb-chat-bubble-author">{author || roleLabel(role)}</span>
          {streaming ? <span className="wb-chat-streaming-dot" aria-hidden /> : null}
          {createdAt ? (
            <time className="wb-chat-bubble-time" dateTime={createdAt}>
              {formatWhen(createdAt)}
            </time>
          ) : null}
          {interrupted ? <span className="wb-chat-interrupted">interrupted</span> : null}
        </div>

        {isTool ? (
          <pre className="wb-chat-tool-body">{content}</pre>
        ) : content ? (
          <div
            className="ticket-md-preview wb-chat-md"
            dangerouslySetInnerHTML={{ __html: markdownToSafeHtml(content) }}
          />
        ) : streaming ? (
          <p className="wb-chat-thinking">Thinking…</p>
        ) : null}

        {attachments?.length ? <MessageAttachmentGallery attachments={attachments} /> : null}

        {toolCalls && toolCalls.length > 0 ? (
          <ul className="wb-chat-tools">
            {toolCalls.map((tc) => {
              const kind = chatToolKind(tc.name);
              return (
                <li key={tc.id} className="wb-chat-tool-item">
                  <span className={`wb-chat-tool-kind wb-chat-tool-kind-${kind}`}>{kind}</span>
                  <span className="wb-chat-tool-name">{chatToolLabel(tc.name)}</span>
                  {tc.status ? <span className="wb-chat-tool-status">{tc.status}</span> : null}
                  {tc.preview ? <pre className="wb-chat-tool-preview">{tc.preview}</pre> : null}
                </li>
              );
            })}
          </ul>
        ) : null}

        {error ? (
          <p className="wb-chat-error" role="alert">
            {error}
          </p>
        ) : null}
      </div>
    </div>
  );
}
