import { useState } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import type { ChatCard as ChatCardModel } from "@/lib/chatCards";

type Props = {
  card: ChatCardModel;
  disabled?: boolean;
  onAnswer: (text: string) => void;
};

/**
 * ChatCard renders the rich, tool-driven cards used by the guided
 * project-creation flow: a GitHub connect button, an MCP connect button, a
 * repository picker, and a created-project preview. The repository picker is
 * interactive and reports the chosen repo back through onAnswer (as the next
 * chat message); the others are informational.
 */
export function ChatCard({ card, disabled, onAnswer }: Props) {
  switch (card.kind) {
    case "github_connect":
      return <ConnectGitHubCard url={card.url} label={card.label} />;
    case "mcp_connect":
      return (
        <ConnectMCPCard
          url={card.url}
          label={card.label}
          authorizationServer={card.authorizationServer}
        />
      );
    case "github_repos":
      return <RepoPickerCard card={card} disabled={disabled} onAnswer={onAnswer} />;
    case "project_preview":
      return <ProjectPreviewCard card={card} />;
    default:
      return null;
  }
}

function ConnectGitHubCard({ url, label }: { url: string; label: string }) {
  return (
    <div className="wb-chat-ask" role="group" aria-label="Connect GitHub">
      <p className="wb-chat-ask-question">Connect your GitHub account to pick a repository.</p>
      <div className="wb-chat-ask-actions">
        <WbButton asChild variant="primary">
          <a href={url} target="_blank" rel="noreferrer">
            {label}
          </a>
        </WbButton>
      </div>
      <p className="wb-chat-card-hint">After authorizing, come back and send a message to continue.</p>
    </div>
  );
}

function ConnectMCPCard({
  url,
  label,
  authorizationServer,
}: {
  url: string;
  label: string;
  authorizationServer: string;
}) {
  return (
    <div className="wb-chat-ask" role="group" aria-label="Connect MCP server">
      <p className="wb-chat-ask-question">
        {authorizationServer
          ? `Sign in at ${authorizationServer} to connect this tool.`
          : "Sign in to connect this tool."}
      </p>
      <div className="wb-chat-ask-actions">
        <WbButton variant="primary" onClick={() => { window.location.href = url; }}>
          {label}
        </WbButton>
      </div>
      <p className="wb-chat-card-hint">After authorizing, come back and send a message to continue.</p>
    </div>
  );
}

const CUSTOM = "__custom__";

function RepoPickerCard({
  card,
  disabled,
  onAnswer,
}: {
  card: Extract<ChatCardModel, { kind: "github_repos" }>;
  disabled?: boolean;
  onAnswer: (text: string) => void;
}) {
  const [selected, setSelected] = useState<string | null>(null);
  const canSend = !disabled && selected !== null && selected !== CUSTOM;

  return (
    <div className="wb-chat-ask" role="group" aria-label="Choose a repository">
      <p className="wb-chat-ask-question">Which repository should I connect?</p>
      <div className="wb-chat-ask-options">
        {card.repos.map((repo) => (
          <label key={repo.repoId} className="wb-chat-ask-option">
            <input
              type="radio"
              name="chat-repo"
              checked={selected === repo.fullName}
              disabled={disabled}
              onChange={() => setSelected(repo.fullName)}
            />
            <span>
              {repo.fullName}
              {repo.private ? <span className="wb-chat-card-tag">private</span> : null}
            </span>
          </label>
        ))}
      </div>
      <div className="wb-chat-ask-actions">
        <WbButton
          type="button"
          variant="primary"
          disabled={!canSend}
          onClick={() => {
            if (selected) {
              onAnswer(`Connect the repository ${selected}.`);
            }
          }}
        >
          Connect repository
        </WbButton>
      </div>
    </div>
  );
}

function ProjectPreviewCard({
  card,
}: {
  card: Extract<ChatCardModel, { kind: "project_preview" }>;
}) {
  return (
    <div className="wb-chat-ask" role="group" aria-label="Project created">
      <p className="wb-chat-ask-question">Project created</p>
      <dl className="wb-chat-card-meta">
        {card.name ? (
          <div>
            <dt>Name</dt>
            <dd>{card.name}</dd>
          </div>
        ) : null}
        <div>
          <dt>Project id</dt>
          <dd>{card.projectId}</dd>
        </div>
        {card.tracker ? (
          <div>
            <dt>Tracker</dt>
            <dd>{card.tracker}</dd>
          </div>
        ) : null}
        {card.repoFullName ? (
          <div>
            <dt>Repository</dt>
            <dd>{card.repoFullName}</dd>
          </div>
        ) : null}
      </dl>
    </div>
  );
}

