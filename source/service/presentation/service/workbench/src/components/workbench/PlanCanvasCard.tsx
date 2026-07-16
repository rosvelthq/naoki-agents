import { useReducer, useState } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import type {
  CreateProjectFromBacklogBody,
  PlanBacklogCard,
  PlanRepository,
} from "@/lib/chatCards";
import { planBacklogRequestBody } from "@/lib/chatCards";

export type CreateProjectResult =
  | {
      ok: true;
      projectId: string;
      name: string;
      tracker: string;
      ticketId: string;
      ticketKind: string;
      ticketsCreated: number;
      repositoriesCreated: number;
    }
  | { ok: false; error: string };

type Props = {
  card: PlanBacklogCard;
  disabled?: boolean;
  onCreateProject: (body: CreateProjectFromBacklogBody) => Promise<CreateProjectResult>;
  /** Open the interactive session created from the plan. */
  onOpenSession?: (projectId: string, trackerId: string, ticketId: string) => void;
  /** Discard the plan canvas and return to normal conversation. */
  onDismiss: () => void;
};

const PRIORITIES = ["Urgent", "High", "Medium", "Low"];

function newId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `tmp-${Math.random().toString(36).slice(2)}`;
}

// ── Reducer ──────────────────────────────────────────────────────────────────

type Action =
  | { type: "meta"; field: "name" | "description" | "productType"; value: string }
  | { type: "section.title"; si: number; value: string }
  | { type: "section.add" }
  | { type: "section.remove"; si: number }
  | { type: "task.field"; si: number; ti: number; field: "title" | "tech" | "priority"; value: string }
  | { type: "task.estimate"; si: number; ti: number; value: number }
  | { type: "task.add"; si: number }
  | { type: "task.remove"; si: number; ti: number }
  | { type: "story.title"; si: number; value: string }
  | { type: "story.add" }
  | { type: "story.remove"; si: number }
  | { type: "storyItem.field"; si: number; ii: number; field: "title" | "description"; value: string }
  | { type: "storyItem.add"; si: number }
  | { type: "storyItem.remove"; si: number; ii: number }
  | { type: "route.title"; si: number; value: string }
  | { type: "route.add" }
  | { type: "route.remove"; si: number }
  | { type: "routeItem.title"; si: number; ii: number; value: string }
  | { type: "routeItem.add"; si: number }
  | { type: "routeItem.remove"; si: number; ii: number }
  | { type: "repo.field"; ri: number; field: keyof PlanRepository; value: string }
  | { type: "repo.add" }
  | { type: "repo.remove"; ri: number };

function mapAt<T>(arr: T[], index: number, fn: (item: T) => T): T[] {
  return arr.map((item, i) => (i === index ? fn(item) : item));
}

function reducer(state: PlanBacklogCard, action: Action): PlanBacklogCard {
  switch (action.type) {
    case "meta":
      return { ...state, [action.field]: action.value };

    case "section.title":
      return { ...state, sections: mapAt(state.sections, action.si, (s) => ({ ...s, title: action.value })) };
    case "section.add":
      return {
        ...state,
        sections: [...state.sections, { id: newId(), title: "New section", icon: "", children: [] }],
      };
    case "section.remove":
      return { ...state, sections: state.sections.filter((_, i) => i !== action.si) };
    case "task.field":
      return {
        ...state,
        sections: mapAt(state.sections, action.si, (s) => ({
          ...s,
          children: mapAt(s.children, action.ti, (t) => ({ ...t, [action.field]: action.value })),
        })),
      };
    case "task.estimate":
      return {
        ...state,
        sections: mapAt(state.sections, action.si, (s) => ({
          ...s,
          children: mapAt(s.children, action.ti, (t) => ({ ...t, estimateTickets: action.value })),
        })),
      };
    case "task.add":
      return {
        ...state,
        sections: mapAt(state.sections, action.si, (s) => ({
          ...s,
          children: [
            ...s.children,
            { id: newId(), title: "New task", tech: "", priority: "Medium", estimateTickets: 1 },
          ],
        })),
      };
    case "task.remove":
      return {
        ...state,
        sections: mapAt(state.sections, action.si, (s) => ({
          ...s,
          children: s.children.filter((_, i) => i !== action.ti),
        })),
      };

    case "story.title":
      return { ...state, stories: mapAt(state.stories, action.si, (s) => ({ ...s, title: action.value })) };
    case "story.add":
      return { ...state, stories: [...state.stories, { id: newId(), title: "New group", children: [] }] };
    case "story.remove":
      return { ...state, stories: state.stories.filter((_, i) => i !== action.si) };
    case "storyItem.field":
      return {
        ...state,
        stories: mapAt(state.stories, action.si, (s) => ({
          ...s,
          children: mapAt(s.children, action.ii, (it) => ({ ...it, [action.field]: action.value })),
        })),
      };
    case "storyItem.add":
      return {
        ...state,
        stories: mapAt(state.stories, action.si, (s) => ({
          ...s,
          children: [...s.children, { id: newId(), title: "New story", description: "" }],
        })),
      };
    case "storyItem.remove":
      return {
        ...state,
        stories: mapAt(state.stories, action.si, (s) => ({
          ...s,
          children: s.children.filter((_, i) => i !== action.ii),
        })),
      };

    case "route.title":
      return { ...state, routes: mapAt(state.routes, action.si, (s) => ({ ...s, title: action.value })) };
    case "route.add":
      return { ...state, routes: [...state.routes, { id: newId(), title: "New group", children: [] }] };
    case "route.remove":
      return { ...state, routes: state.routes.filter((_, i) => i !== action.si) };
    case "routeItem.title":
      return {
        ...state,
        routes: mapAt(state.routes, action.si, (s) => ({
          ...s,
          children: mapAt(s.children, action.ii, (it) => ({ ...it, title: action.value })),
        })),
      };
    case "routeItem.add":
      return {
        ...state,
        routes: mapAt(state.routes, action.si, (s) => ({
          ...s,
          children: [...s.children, { id: newId(), title: "/new-route" }],
        })),
      };
    case "routeItem.remove":
      return {
        ...state,
        routes: mapAt(state.routes, action.si, (s) => ({
          ...s,
          children: s.children.filter((_, i) => i !== action.ii),
        })),
      };

    case "repo.field":
      return {
        ...state,
        repositories: mapAt(state.repositories, action.ri, (repo) => ({ ...repo, [action.field]: action.value })),
      };
    case "repo.add":
      return {
        ...state,
        repositories: [
          ...state.repositories,
          {
            name: "New repository",
            role: "",
            description: "",
            productType: "web",
            templateHint: "",
          },
        ],
      };
    case "repo.remove":
      return { ...state, repositories: state.repositories.filter((_, i) => i !== action.ri) };

    default:
      return state;
  }
}

// ── Component ────────────────────────────────────────────────────────────────

/**
 * PlanCanvasCard renders a generated product plan as an editable canvas. The
 * user can tweak the backlog, user stories, and routes inline and then create a
 * real project from the edited plan via POST /v1/projects/from-backlog.
 */
export function PlanCanvasCard({ card, disabled, onCreateProject, onOpenSession, onDismiss }: Props) {
  const [plan, dispatch] = useReducer(reducer, card);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<Extract<CreateProjectResult, { ok: true }> | null>(null);

  const locked = disabled || creating || created !== null;

  async function handleCreate() {
    if (locked) {
      return;
    }
    setCreating(true);
    setError(null);
    const result = await onCreateProject(planBacklogRequestBody(plan));
    setCreating(false);
    if (result.ok) {
      setCreated(result);
      // A plan yields a live interactive session — drop the user straight into it.
      if (result.ticketId && onOpenSession) {
        onOpenSession(result.projectId, result.tracker, result.ticketId);
      }
    } else {
      setError(result.error);
    }
  }

  if (created) {
    return (
      <div className="wb-chat-canvas wb-chat-canvas-done" role="group" aria-label="Session created">
        <p className="wb-chat-canvas-done-title">{created.name || plan.name} is ready</p>
        <p className="wb-chat-canvas-desc">
          Your project and its live session are set up. Open the session to iterate on it.
        </p>
        <dl className="wb-chat-card-meta">
          <div>
            <dt>Project id</dt>
            <dd>{created.projectId}</dd>
          </div>
          <div>
            <dt>Repositories</dt>
            <dd>{created.repositoriesCreated > 0 ? created.repositoriesCreated : plan.repositories.length || 1}</dd>
          </div>
        </dl>
        {created.ticketId && onOpenSession ? (
          <div className="wb-chat-canvas-actions">
            <WbButton
              type="button"
              variant="primary"
              onClick={() => onOpenSession(created.projectId, created.tracker, created.ticketId)}
            >
              Open session
            </WbButton>
          </div>
        ) : null}
      </div>
    );
  }

  return (
    <div className="wb-chat-canvas" role="group" aria-label="Edit product plan">
      <header className="wb-chat-canvas-head">
        <input
          className="wb-chat-canvas-name"
          value={plan.name}
          disabled={locked}
          aria-label="Product name"
          placeholder="Product name"
          onChange={(e) => dispatch({ type: "meta", field: "name", value: e.target.value })}
        />
        <textarea
          className="wb-chat-canvas-desc"
          value={plan.description}
          disabled={locked}
          aria-label="Product description"
          placeholder="Describe the product"
          rows={2}
          onChange={(e) => dispatch({ type: "meta", field: "description", value: e.target.value })}
        />
      </header>

      <section className="wb-chat-canvas-block">
        <div className="wb-chat-canvas-block-head">
          <h4>Repositories</h4>
          <WbButton
            type="button"
            variant="ghost"
            disabled={locked}
            onClick={() => dispatch({ type: "repo.add" })}
          >
            + Repository
          </WbButton>
        </div>
        {plan.repositories.length === 0 ? (
          <p className="wb-chat-canvas-desc">One repository will be created from the best matching template.</p>
        ) : null}
        {plan.repositories.map((repo, ri) => (
          <div key={`${repo.name}-${ri}`} className="wb-chat-canvas-section">
            <div className="wb-chat-canvas-section-head">
              <input
                className="wb-chat-canvas-section-title"
                value={repo.name}
                disabled={locked}
                aria-label="Repository name"
                onChange={(e) => dispatch({ type: "repo.field", ri, field: "name", value: e.target.value })}
              />
              <button
                type="button"
                className="wb-chat-canvas-remove"
                disabled={locked}
                aria-label="Remove repository"
                onClick={() => dispatch({ type: "repo.remove", ri })}
              >
                ×
              </button>
            </div>
            <div className="wb-chat-canvas-task">
              <input
                className="wb-chat-canvas-task-title"
                value={repo.role}
                disabled={locked}
                aria-label="Repository responsibility"
                placeholder="responsibility"
                onChange={(e) => dispatch({ type: "repo.field", ri, field: "role", value: e.target.value })}
              />
              <select
                className="wb-chat-canvas-task-priority"
                value={repo.productType || "web"}
                disabled={locked}
                aria-label="Repository product type"
                onChange={(e) => dispatch({ type: "repo.field", ri, field: "productType", value: e.target.value })}
              >
                {["web", "api", "fullstack", "mobile", "desktop"].map((value) => (
                  <option key={value} value={value}>
                    {value}
                  </option>
                ))}
              </select>
              <input
                className="wb-chat-canvas-task-tech"
                value={repo.templateHint}
                disabled={locked}
                aria-label="Repository template hint"
                placeholder="template hint"
                onChange={(e) => dispatch({ type: "repo.field", ri, field: "templateHint", value: e.target.value })}
              />
            </div>
            <textarea
              className="wb-chat-canvas-desc"
              value={repo.description}
              disabled={locked}
              aria-label="Repository description"
              placeholder="Describe what belongs in this repository and how it communicates with the others"
              rows={2}
              onChange={(e) => dispatch({ type: "repo.field", ri, field: "description", value: e.target.value })}
            />
          </div>
        ))}
      </section>

      <section className="wb-chat-canvas-block">
        <div className="wb-chat-canvas-block-head">
          <h4>Backlog</h4>
          <WbButton
            type="button"
            variant="ghost"
            disabled={locked}
            onClick={() => dispatch({ type: "section.add" })}
          >
            + Section
          </WbButton>
        </div>
        {plan.sections.map((section, si) => (
          <div key={section.id} className="wb-chat-canvas-section">
            <div className="wb-chat-canvas-section-head">
              <input
                className="wb-chat-canvas-section-title"
                value={section.title}
                disabled={locked}
                aria-label="Section title"
                onChange={(e) => dispatch({ type: "section.title", si, value: e.target.value })}
              />
              <button
                type="button"
                className="wb-chat-canvas-remove"
                disabled={locked}
                aria-label="Remove section"
                onClick={() => dispatch({ type: "section.remove", si })}
              >
                ×
              </button>
            </div>
            {section.children.map((task, ti) => (
              <div key={task.id} className="wb-chat-canvas-task">
                <input
                  className="wb-chat-canvas-task-title"
                  value={task.title}
                  disabled={locked}
                  aria-label="Task title"
                  onChange={(e) =>
                    dispatch({ type: "task.field", si, ti, field: "title", value: e.target.value })
                  }
                />
                <input
                  className="wb-chat-canvas-task-tech"
                  value={task.tech}
                  disabled={locked}
                  aria-label="Task tech"
                  placeholder="tech"
                  onChange={(e) =>
                    dispatch({ type: "task.field", si, ti, field: "tech", value: e.target.value })
                  }
                />
                <select
                  className="wb-chat-canvas-task-priority"
                  value={task.priority}
                  disabled={locked}
                  aria-label="Task priority"
                  onChange={(e) =>
                    dispatch({ type: "task.field", si, ti, field: "priority", value: e.target.value })
                  }
                >
                  {PRIORITIES.map((p) => (
                    <option key={p} value={p}>
                      {p}
                    </option>
                  ))}
                </select>
                <input
                  className="wb-chat-canvas-task-estimate"
                  type="number"
                  min={1}
                  value={task.estimateTickets}
                  disabled={locked}
                  aria-label="Estimated tickets"
                  onChange={(e) =>
                    dispatch({ type: "task.estimate", si, ti, value: Math.max(1, Number(e.target.value) || 1) })
                  }
                />
                <button
                  type="button"
                  className="wb-chat-canvas-remove"
                  disabled={locked}
                  aria-label="Remove task"
                  onClick={() => dispatch({ type: "task.remove", si, ti })}
                >
                  ×
                </button>
              </div>
            ))}
            <button
              type="button"
              className="wb-chat-canvas-add"
              disabled={locked}
              onClick={() => dispatch({ type: "task.add", si })}
            >
              + Task
            </button>
          </div>
        ))}
      </section>

      <section className="wb-chat-canvas-block">
        <div className="wb-chat-canvas-block-head">
          <h4>User stories</h4>
          <WbButton
            type="button"
            variant="ghost"
            disabled={locked}
            onClick={() => dispatch({ type: "story.add" })}
          >
            + Group
          </WbButton>
        </div>
        {plan.stories.map((group, si) => (
          <div key={group.id} className="wb-chat-canvas-section">
            <div className="wb-chat-canvas-section-head">
              <input
                className="wb-chat-canvas-section-title"
                value={group.title}
                disabled={locked}
                aria-label="Story group title"
                onChange={(e) => dispatch({ type: "story.title", si, value: e.target.value })}
              />
              <button
                type="button"
                className="wb-chat-canvas-remove"
                disabled={locked}
                aria-label="Remove story group"
                onClick={() => dispatch({ type: "story.remove", si })}
              >
                ×
              </button>
            </div>
            {group.children.map((story, ii) => (
              <div key={story.id} className="wb-chat-canvas-story">
                <input
                  className="wb-chat-canvas-task-title"
                  value={story.title}
                  disabled={locked}
                  aria-label="Story title"
                  onChange={(e) =>
                    dispatch({ type: "storyItem.field", si, ii, field: "title", value: e.target.value })
                  }
                />
                <input
                  className="wb-chat-canvas-story-desc"
                  value={story.description}
                  disabled={locked}
                  aria-label="Story description"
                  placeholder="As a …, I want … so that …"
                  onChange={(e) =>
                    dispatch({ type: "storyItem.field", si, ii, field: "description", value: e.target.value })
                  }
                />
                <button
                  type="button"
                  className="wb-chat-canvas-remove"
                  disabled={locked}
                  aria-label="Remove story"
                  onClick={() => dispatch({ type: "storyItem.remove", si, ii })}
                >
                  ×
                </button>
              </div>
            ))}
            <button
              type="button"
              className="wb-chat-canvas-add"
              disabled={locked}
              onClick={() => dispatch({ type: "storyItem.add", si })}
            >
              + Story
            </button>
          </div>
        ))}
      </section>

      <section className="wb-chat-canvas-block">
        <div className="wb-chat-canvas-block-head">
          <h4>Routes</h4>
          <WbButton
            type="button"
            variant="ghost"
            disabled={locked}
            onClick={() => dispatch({ type: "route.add" })}
          >
            + Group
          </WbButton>
        </div>
        {plan.routes.map((group, si) => (
          <div key={group.id} className="wb-chat-canvas-section">
            <div className="wb-chat-canvas-section-head">
              <input
                className="wb-chat-canvas-section-title"
                value={group.title}
                disabled={locked}
                aria-label="Route group title"
                onChange={(e) => dispatch({ type: "route.title", si, value: e.target.value })}
              />
              <button
                type="button"
                className="wb-chat-canvas-remove"
                disabled={locked}
                aria-label="Remove route group"
                onClick={() => dispatch({ type: "route.remove", si })}
              >
                ×
              </button>
            </div>
            {group.children.map((route, ii) => (
              <div key={route.id} className="wb-chat-canvas-route">
                <input
                  className="wb-chat-canvas-task-title"
                  value={route.title}
                  disabled={locked}
                  aria-label="Route"
                  onChange={(e) => dispatch({ type: "routeItem.title", si, ii, value: e.target.value })}
                />
                <button
                  type="button"
                  className="wb-chat-canvas-remove"
                  disabled={locked}
                  aria-label="Remove route"
                  onClick={() => dispatch({ type: "routeItem.remove", si, ii })}
                >
                  ×
                </button>
              </div>
            ))}
            <button
              type="button"
              className="wb-chat-canvas-add"
              disabled={locked}
              onClick={() => dispatch({ type: "routeItem.add", si })}
            >
              + Route
            </button>
          </div>
        ))}
      </section>

      {error ? <p className="wb-chat-canvas-error">{error}</p> : null}

      <footer className="wb-chat-canvas-actions">
        <WbButton type="button" variant="ghost" disabled={creating} onClick={onDismiss}>
          Cancel
        </WbButton>
        <WbButton
          type="button"
          variant="primary"
          disabled={locked || plan.name.trim() === ""}
          onClick={() => void handleCreate()}
        >
          {creating ? "Creating…" : "Create project"}
        </WbButton>
      </footer>
    </div>
  );
}
