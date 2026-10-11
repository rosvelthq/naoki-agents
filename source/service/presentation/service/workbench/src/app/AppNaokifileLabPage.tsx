import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { WbButton } from "@/components/workbench/WbButton";
import { NaokifileAssistantPanel } from "@/components/workbench/naokifile/NaokifileAssistantPanel";
import { NaokifileCodeEditor, type CursorPosition } from "@/components/workbench/naokifile/NaokifileCodeEditor";
import { NaokifileDiffPanel } from "@/components/workbench/naokifile/NaokifileDiffPanel";
import { NaokifileLabActionsRail } from "@/components/workbench/naokifile/NaokifileLabActionsRail";
import { NaokifileLabConsole } from "@/components/workbench/naokifile/NaokifileLabConsole";
import { NaokifileStatusBar } from "@/components/workbench/naokifile/NaokifileStatusBar";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { apiErrorMessage } from "@/lib/api";
import {
  cancelNaokifileEvaluation,
  createNaokifileEvaluation,
  discardNaokifileDraft,
  getNaokifileEvaluation,
  getNaokifileSnapshot,
  listNaokifileEvaluations,
  promoteNaokifileRevision,
  saveNaokifileDraft,
  validateNaokifile,
  type NaokifileEvaluation,
  type NaokifilePromotion,
  type NaokifileSnapshot,
  type NaokifileValidation,
} from "@/lib/naokifileApi";
import { naokifileDiffRows } from "@/lib/naokifileDiff";
import {
  deriveNextStep,
  EMPTY_NAOKIFILE_STARTER,
  evaluationFailureNote,
  evaluationWaitingOnUser,
  isActiveEvaluationState as isActiveEvaluation,
  operationBlockedReason,
  saveBlockedReason,
  sourceKindLabel,
} from "@/lib/naokifileJourney";
import {
  diagnosticsOf,
  initialNaokifileLabState,
  naokifileLabReducer,
} from "@/lib/naokifileLabState";
import { useWorkbenchStore } from "@/store/workbenchStore";

function asSnapshot(value: unknown): NaokifileSnapshot | null {
  if (!value || typeof value !== "object") return null;
  const record = value as Record<string, unknown>;
  return typeof record.project_id === "string" && typeof record.repository_id === "string"
    ? (record as NaokifileSnapshot)
    : null;
}

function asValidation(value: unknown): NaokifileValidation | null {
  if (!value || typeof value !== "object" || typeof (value as { valid?: unknown }).valid !== "boolean") {
    return null;
  }
  return value as NaokifileValidation;
}

function asEvaluationList(value: unknown): NaokifileEvaluation[] {
  if (Array.isArray(value)) return value as NaokifileEvaluation[];
  if (!value || typeof value !== "object") return [];
  const record = value as Record<string, unknown>;
  if (Array.isArray(record.items)) return record.items as NaokifileEvaluation[];
  if (Array.isArray(record.evaluations)) return record.evaluations as NaokifileEvaluation[];
  return [];
}

function readinessClass(readiness: string): string {
  if (readiness === "READY") return "bg-mint-200 text-mint-900";
  if (readiness === "FAILED") return "bg-red-100 text-red-800";
  if (readiness === "MISSING") return "bg-slate-100 text-slate-700";
  if (readiness === "QUEUED" || readiness === "EVALUATING") return "bg-sky-100 text-sky-900";
  return "bg-amber-100 text-amber-800";
}

function baselineStorageKey(projectId: string, repositoryId: string): string {
  return `naokifile-lab-baseline:${projectId}:${repositoryId}`;
}

function readStashedBaseline(projectId: string, repositoryId: string): string {
  try {
    return sessionStorage.getItem(baselineStorageKey(projectId, repositoryId)) ?? "";
  } catch {
    return "";
  }
}

function stashBaseline(projectId: string, repositoryId: string, content: string) {
  try {
    sessionStorage.setItem(baselineStorageKey(projectId, repositoryId), content);
  } catch {
    // ignore quota / private mode
  }
}

export function AppNaokifileLabPage() {
  const { projectId = "", repositoryId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const env = useMemo(
    () => ({ useProxy, apiBaseUrl, bearerToken, organizationId }),
    [useProxy, apiBaseUrl, bearerToken, organizationId],
  );
  const [state, dispatch] = useReducer(naokifileLabReducer, initialNaokifileLabState);
  const [evaluations, setEvaluations] = useState<NaokifileEvaluation[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<
    "validate" | "save" | "discard" | "run" | "cancel" | "promote" | "seed" | "verify" | "script" | null
  >(null);
  const [promotion, setPromotion] = useState<NaokifilePromotion | null>(null);
  const [promoteOpen, setPromoteOpen] = useState(false);
  const [liveNote, setLiveNote] = useState<string | null>(null);
  const [showAssistant, setShowAssistant] = useState(false);
  const [mainTab, setMainTab] = useState<"main" | "diff">("main");
  const [logTails, setLogTails] = useState<Record<string, string>>({});
  const [repoBaseline, setRepoBaseline] = useState("");
  const [cursor, setCursor] = useState<CursorPosition>({ line: 1, column: 1 });
  const [selectedScript, setSelectedScript] = useState("");
  const [diffView, setDiffView] = useState<"raw" | "normalized">("raw");
  const validateTimer = useRef<number | null>(null);
  const stateRef = useRef(state);
  stateRef.current = state;

  const rememberBaseline = useCallback(
    (snapshot: NaokifileSnapshot) => {
      const committed =
        snapshot.base?.authored_content ||
        (snapshot.effective?.source_kind === "REPO_BLOB" ? snapshot.effective.authored_content : "");
      if (committed) {
        stashBaseline(projectId, repositoryId, committed);
        setRepoBaseline(committed);
        return;
      }
      // Dev builds can skip the repo blob transport; fall back to the last one seen.
      const stashed = readStashedBaseline(projectId, repositoryId);
      if (stashed) setRepoBaseline(stashed);
    },
    [projectId, repositoryId],
  );

  const load = useCallback(async (quiet = false) => {
    if (!projectId || !repositoryId) return;
    if (!quiet) setLoading(true);
    setError(null);
    try {
      const [snapshotResult, evaluationsResult] = await Promise.all([
        getNaokifileSnapshot(env, projectId, repositoryId),
        listNaokifileEvaluations(env, projectId, repositoryId),
      ]);
      if (!snapshotResult.ok) {
        setError(apiErrorMessage(snapshotResult));
        return;
      }
      const snapshot = asSnapshot(snapshotResult.json);
      if (!snapshot) {
        setError("Unexpected NAOKIFILE snapshot response.");
        return;
      }
      dispatch({ type: "loaded", snapshot });
      rememberBaseline(snapshot);
      if (evaluationsResult.ok) setEvaluations(asEvaluationList(evaluationsResult.json));
      else if (!quiet) setLiveNote(`Evaluations list failed: ${apiErrorMessage(evaluationsResult)}`);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Unable to load NAOKIFILE Lab.");
    } finally {
      if (!quiet) setLoading(false);
    }
  }, [env, projectId, rememberBaseline, repositoryId]);

  useEffect(() => {
    void load();
  }, [load]);

  // Keep the script picker on a name the current head still declares.
  const availableScripts = state.snapshot?.capabilities?.scripts;
  useEffect(() => {
    const names = availableScripts ?? [];
    setSelectedScript((current) => (names.includes(current) ? current : (names[0] ?? "")));
  }, [availableScripts]);

  useEffect(() => {
    function onBeforeUnload(event: BeforeUnloadEvent) {
      if (!stateRef.current.dirty) return;
      event.preventDefault();
      event.returnValue = "";
    }
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, []);

  const runValidate = useCallback(async (content: string, opts?: { quiet?: boolean }) => {
    if (!opts?.quiet) setBusy("validate");
    if (!opts?.quiet) setError(null);
    try {
      const result = await validateNaokifile(
        env,
        projectId,
        repositoryId,
        content,
        stateRef.current.snapshot?.effective?.base_commit_sha ?? stateRef.current.snapshot?.repository?.head_commit_sha,
      );
      if (!result.ok) {
        if (!opts?.quiet) setError(apiErrorMessage(result));
        return null;
      }
      const validation = asValidation(result.json);
      if (!validation) {
        if (!opts?.quiet) setError("Unexpected validation response.");
        return null;
      }
      dispatch({ type: "validated", validation });
      if (!opts?.quiet) {
        setLiveNote(validation.valid ? "Valid — ready to save." : "Invalid — fix diagnostics before save.");
      }
      return validation;
    } catch (cause) {
      if (!opts?.quiet) setError(cause instanceof Error ? cause.message : "Validation failed.");
      return null;
    } finally {
      if (!opts?.quiet) setBusy(null);
    }
  }, [env, projectId, repositoryId]);

  useEffect(() => {
    if (!state.dirty) return;
    if (validateTimer.current) window.clearTimeout(validateTimer.current);
    validateTimer.current = window.setTimeout(() => {
      void runValidate(state.localContent, { quiet: true });
    }, 450);
    return () => {
      if (validateTimer.current) window.clearTimeout(validateTimer.current);
    };
  }, [state.dirty, state.localContent, runValidate]);

  const handleSave = useCallback(async (content: string, validation: NaokifileValidation | null) => {
    if (!validation?.valid) {
      setError("Cannot save: content is not valid. Validate first.");
      return false;
    }
    setBusy("save");
    setError(null);
    try {
      const result = await saveNaokifileDraft(env, projectId, repositoryId, {
        content,
        idempotencyKey: crypto.randomUUID(),
        expectedHeadVersion: stateRef.current.snapshot?.head?.version,
        baseBranch: stateRef.current.snapshot?.repository?.branch,
        baseCommitSha:
          stateRef.current.snapshot?.effective?.base_commit_sha ??
          stateRef.current.snapshot?.repository?.head_commit_sha,
      });
      if (!result.ok) {
        setError(apiErrorMessage(result));
        setLiveNote(`Save failed: ${apiErrorMessage(result)}`);
        return false;
      }
      const snapshot = asSnapshot(result.json);
      if (snapshot) {
        dispatch({ type: "saved", snapshot });
        rememberBaseline(snapshot);
      } else {
        const again = await getNaokifileSnapshot(env, projectId, repositoryId);
        const snap = again.ok ? asSnapshot(again.json) : null;
        if (snap) {
          dispatch({ type: "saved", snapshot: snap });
          rememberBaseline(snap);
        }
      }
      setLiveNote("Draft saved. Build runs against this Lab head.");
      return true;
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not save draft.");
      return false;
    } finally {
      setBusy(null);
    }
  }, [env, projectId, rememberBaseline, repositoryId]);

  const handleValidateThenMaybeSave = useCallback(async (alsoSave: boolean) => {
    const validation = await runValidate(stateRef.current.localContent);
    if (!validation) return;
    if (alsoSave && validation.valid) {
      await handleSave(stateRef.current.localContent, validation);
    }
  }, [handleSave, runValidate]);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        if (busy) return;
        void handleValidateThenMaybeSave(true);
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [busy, handleValidateThenMaybeSave]);

  // Kept out of the polling effect's deps: `evaluations` changes on every tick,
  // which would tear the interval down and rebuild it each time.
  const activeEvaluation =
    evaluations.some((item) => isActiveEvaluation(item.state)) || Boolean(state.activeEvaluationId);

  useEffect(() => {
    if (!activeEvaluation) return;
    const timer = window.setInterval(() => {
      void (async () => {
        const listed = await listNaokifileEvaluations(env, projectId, repositoryId);
        if (!listed.ok) {
          setLiveNote(`Poll failed: ${apiErrorMessage(listed)}`);
          return;
        }
        const items = asEvaluationList(listed.json);
        setEvaluations(items);
        const current = state.activeEvaluationId
          ? items.find((item) => item.id === state.activeEvaluationId)
          : items.find((item) => isActiveEvaluation(item.state));
        if (!current) return;
        if (!isActiveEvaluation(current.state)) {
          const failure = evaluationFailureNote(current);
          setLiveNote(
            failure
              ? `${current.operation} failed · ${failure}`
              : `${current.operation} finished · ${current.state}${current.phase ? ` · ${current.phase}` : ""}`,
          );
          // Only the single-evaluation endpoint carries the smoke log tail.
          if (failure) {
            const detail = await getNaokifileEvaluation(env, projectId, repositoryId, current.id);
            const tail =
              detail.ok && detail.json && typeof detail.json === "object"
                ? (detail.json as NaokifileEvaluation).log_tail
                : undefined;
            if (tail) setLogTails((previous) => ({ ...previous, [current.id]: tail }));
          }
          dispatch({ type: "evaluationCleared" });
          await load(true);
          return;
        }
        const detail = await getNaokifileEvaluation(env, projectId, repositoryId, current.id);
        const fresh =
          detail.ok && detail.json && typeof detail.json === "object"
            ? (detail.json as NaokifileEvaluation)
            : current;
        const st = fresh.state ?? current.state;
        const phase = fresh.phase ?? current.phase;
        setLiveNote(
          evaluationWaitingOnUser(st) ?? `${current.operation} · ${st}${phase ? ` · ${phase}` : ""}`,
        );
      })();
    }, 1500);
    return () => window.clearInterval(timer);
  }, [activeEvaluation, env, load, projectId, repositoryId, state.activeEvaluationId]);

  const handleDiscard = async () => {
    setBusy("discard");
    setError(null);
    try {
      const result = await discardNaokifileDraft(env, projectId, repositoryId, state.snapshot?.head?.version);
      if (!result.ok) {
        setError(apiErrorMessage(result));
        return;
      }
      await load(true);
      setLiveNote("Server draft discarded.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not discard draft.");
    } finally {
      setBusy(null);
    }
  };

  const handleSeedDraft = async () => {
    setBusy("seed");
    setError(null);
    try {
      const content = state.localContent.trim() ? state.localContent : EMPTY_NAOKIFILE_STARTER;
      dispatch({ type: "contentChanged", content });
      const validation = await runValidate(content);
      if (!validation?.valid) {
        setLiveNote("Starter loaded — fix diagnostics, then save.");
        return;
      }
      const saved = await handleSave(content, validation);
      if (saved) setLiveNote("Draft created. Ready to Build.");
    } finally {
      setBusy(null);
    }
  };

  const startEvaluation = async (
    operation: "BUILD" | "SMOKE" | "RUN",
    busyKind: "run" | "verify" | "script",
  ) => {
    const revisionId = state.snapshot?.head?.revision_id;
    if (!revisionId) {
      setError("Save a draft first — Build needs a Lab head revision.");
      return;
    }
    setBusy(busyKind);
    setError(null);
    setLiveNote(`Starting ${operation}…`);
    try {
      const result = await createNaokifileEvaluation(env, projectId, repositoryId, {
        revisionId,
        idempotencyKey: crypto.randomUUID(),
        operation,
        expectedHeadVersion: state.snapshot?.head?.version,
      });
      if (!result.ok) {
        const message = apiErrorMessage(result);
        setError(message);
        setLiveNote(`${operation} failed: ${message}`);
        return;
      }
      const response = result.json as {
        id?: unknown;
        evaluation_id?: unknown;
        evaluation?: { id?: unknown };
        state?: string;
        phase?: string;
      };
      const evaluationId =
        typeof response?.id === "string"
          ? response.id
          : typeof response?.evaluation_id === "string"
            ? response.evaluation_id
            : typeof response?.evaluation?.id === "string"
              ? response.evaluation.id
              : null;
      if (evaluationId) {
        dispatch({ type: "evaluationStarted", evaluationId });
        setLiveNote(`${operation} accepted · ${response.state ?? "QUEUED"}${response.phase ? ` · ${response.phase}` : ""}`);
      } else {
        setLiveNote(`${operation} accepted (no evaluation id in response).`);
      }
      await load(true);
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : `Could not start ${operation}.`;
      setError(message);
      setLiveNote(`${operation} failed: ${message}`);
    } finally {
      setBusy(null);
    }
  };

  const handleBuild = async () => {
    await startEvaluation("BUILD", "run");
  };

  const handleVerify = async () => {
    await startEvaluation("SMOKE", "verify");
  };

  const handleRunScript = async () => {
    await startEvaluation("RUN", "script");
  };

  const handleCancel = async () => {
    if (!state.activeEvaluationId) return;
    setBusy("cancel");
    try {
      const result = await cancelNaokifileEvaluation(env, projectId, repositoryId, state.activeEvaluationId);
      if (!result.ok) {
        setError(apiErrorMessage(result));
        setLiveNote(`Shut down failed: ${apiErrorMessage(result)}`);
        return;
      }
      setLiveNote("Shut down requested.");
      await load(true);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not shut down evaluation.");
    } finally {
      setBusy(null);
    }
  };

  const handlePromote = async () => {
    const revisionId = state.snapshot?.head?.revision_id;
    if (!revisionId) return;
    setBusy("promote");
    setError(null);
    try {
      const result = await promoteNaokifileRevision(env, projectId, repositoryId, revisionId);
      if (!result.ok) {
        setError(apiErrorMessage(result));
        return;
      }
      setPromotion(result.json as NaokifilePromotion);
      setPromoteOpen(false);
      setLiveNote("Publish opened a pull request.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Publish failed.");
    } finally {
      setBusy(null);
    }
  };

  const snapshot = state.snapshot;
  const readiness = snapshot?.readiness?.overall ?? "UNKNOWN";
  const canWrite = snapshot?.capabilities?.can_write === true;
  const canEvaluate = snapshot?.capabilities?.can_evaluate === true;
  // Authoritative: the server evaluates the same gate promote enforces.
  const canPromote = snapshot?.capabilities?.can_promote === true;
  const promoteReason = canPromote ? null : (snapshot?.promotion_blocked_reason ?? "Publish is not available yet.");
  // Declared by the document vs actually executable by the pipeline. Gate on
  // the second; explain with the first.
  const declaredOperations = snapshot?.capabilities?.operations ?? [];
  const runnableOperations = snapshot?.capabilities?.runnable_operations ?? [];
  const scripts = snapshot?.capabilities?.scripts ?? [];
  const diagnostics = diagnosticsOf(state.validation);
  const nextStep = deriveNextStep({
    snapshot,
    dirty: state.dirty,
    validation: state.validation,
    canWrite,
    canEvaluate,
    canPromote,
  });
  const saveReason = saveBlockedReason({ dirty: state.dirty, validation: state.validation, canWrite });
  const operationGate = (operation: string) =>
    operationBlockedReason({
      operation,
      dirty: state.dirty,
      headRevisionId: snapshot?.head?.revision_id,
      canEvaluate,
      declared: declaredOperations,
      runnable: runnableOperations,
    });
  const buildReason = operationGate("BUILD");
  const verifyReason = operationGate("SMOKE");
  const runScriptReason = operationGate("RUN");
  const repoName = snapshot?.repository?.full_name || repositoryId;
  const showSeed = !snapshot?.head?.revision_id && !state.localContent.trim();

  // Diff baseline is always the repository file. The right side is either what
  // the user typed or the parser's canonical rendering of the saved head.
  const incoming =
    diffView === "normalized"
      ? (snapshot?.effective?.normalized_content ?? state.localContent)
      : state.localContent;
  const diffRows = useMemo(() => naokifileDiffRows(repoBaseline, incoming), [repoBaseline, incoming]);
  const eol = state.localContent.includes("\r\n") ? "CRLF" : "LF";
  const totalLines = state.localContent === "" ? 1 : state.localContent.split("\n").length;
  const readinessTone: "ok" | "busy" | "warn" | "bad" | "idle" = activeEvaluation
    ? "busy"
    : readiness === "READY"
      ? "ok"
      : readiness === "FAILED"
        ? "bad"
        : readiness === "MISSING"
          ? "idle"
          : "warn";

  const validationLabel = state.validation
    ? state.validation.valid
      ? "YAML valid"
      : `${diagnostics.length} diagnostic${diagnostics.length === 1 ? "" : "s"}`
    : null;

  if (loading) {
    return <p className="text-sm text-ink-secondary">Loading NAOKIFILE Lab…</p>;
  }

  return (
    <div className="flex h-[calc(100vh-7.5rem)] min-h-[32rem] flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <GuidedBreadcrumb
          items={[
            { label: "Projects", to: "/app/projects" },
            { label: "Project", to: `/app/projects/${encodeURIComponent(projectId)}` },
            { label: repoName, current: true },
          ]}
        />
        <div className="flex flex-wrap items-center gap-2 text-xs text-ink-muted">
          <span>
            {sourceKindLabel(snapshot)}
            {snapshot?.repository?.branch ? ` · ${snapshot.repository.branch}` : ""}
            {snapshot?.head?.version != null ? ` · head v${snapshot.head.version}` : ""}
            {state.dirty ? " · unsaved" : ""}
          </span>
          <WbButton type="button" size="sm" onClick={() => void load()}>
            Refresh
          </WbButton>
          <Link className="underline" to={`/app/projects/${encodeURIComponent(projectId)}`}>
            Project
          </Link>
        </div>
      </div>

      {error ? (
        <p role="alert" className="shrink-0 rounded-md border border-red-300 bg-red-50 px-3 py-2 text-sm font-medium text-red-900">
          {error}
        </p>
      ) : null}

      {promotion?.pull_request_url ? (
        <div className="shrink-0 rounded-md border border-mint-200 bg-mint-50 px-3 py-2 text-sm text-mint-900">
          {/* The ticket is the artifact a non-technical user acts on. The pull
              request is how it gets merged — real, but a detail underneath. */}
          {promotion.review_ticket_id && promotion.review_tracker_id ? (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="min-w-0">
                <p className="font-medium">Your change is ready for review.</p>
                <p className="text-xs text-mint-900/80">
                  We filed a ticket in review with the change attached. Track it from there.
                </p>
              </div>
              <Link
                className="shrink-0 rounded-md bg-mint-700 px-3 py-1.5 text-sm font-semibold text-white hover:bg-mint-800"
                to={`/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(
                  promotion.review_tracker_id,
                )}/tickets/${encodeURIComponent(promotion.review_ticket_id)}`}
              >
                Open review ticket
              </Link>
            </div>
          ) : (
            <p className="font-medium">Your change is ready for review.</p>
          )}
          <p className="mt-1.5 border-t border-mint-200/70 pt-1.5 text-xs text-mint-900/70">
            Pull request{" "}
            <a className="underline" href={promotion.pull_request_url} target="_blank" rel="noreferrer">
              #{promotion.pull_request_number ?? "—"}
            </a>{" "}
            on {snapshot?.repository?.full_name ?? "the repository"}
          </p>
          {promotion.review_ticket_error ? (
            <p className="mt-1 text-xs text-amber-800">
              The change is up for review, but no ticket was filed: {promotion.review_ticket_error}
            </p>
          ) : null}
        </div>
      ) : null}

      {promoteOpen ? (
        <div className="shrink-0 rounded-md border border-border bg-panel px-3 py-2" role="dialog" aria-labelledby="promote-title">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p id="promote-title" className="text-sm font-semibold text-ink">Publish NAOKIFILE</p>
              <p className="text-xs text-ink-secondary">Opens a branch + PR from the Lab head. Lab never merges.</p>
            </div>
            <div className="flex gap-2">
              <WbButton type="button" variant="primary" disabled={busy !== null} onClick={() => void handlePromote()}>
                {busy === "promote" ? "Publishing…" : "Confirm Publish"}
              </WbButton>
              <WbButton type="button" disabled={busy !== null} onClick={() => setPromoteOpen(false)}>
                Cancel
              </WbButton>
            </div>
          </div>
        </div>
      ) : null}

      <div className="flex min-h-0 flex-1 overflow-hidden rounded-lg border border-border bg-white shadow-sm">
        <div className="flex min-w-0 flex-1 flex-col">
          <Tabs
            value={mainTab}
            onValueChange={(value) => setMainTab(value === "diff" ? "diff" : "main")}
            className="flex min-h-0 flex-1 flex-col gap-0"
          >
            <div className="flex items-center justify-between gap-2 border-b border-border px-3 py-1.5">
              <TabsList className="w-auto max-w-xs">
                <TabsTrigger value="main">Main</TabsTrigger>
                <TabsTrigger value="diff">Diff</TabsTrigger>
              </TabsList>
              {diagnostics.length > 0 ? (
                <span className="truncate text-[11px] text-red-700">
                  {diagnostics[0]?.path || diagnostics[0]?.code}: {diagnostics[0]?.message}
                  {diagnostics.length > 1 ? ` (+${diagnostics.length - 1})` : ""}
                </span>
              ) : (
                <span className="text-[11px] text-ink-muted">Cmd/Ctrl+S validates and saves</span>
              )}
            </div>

            <TabsContent value="main" className="flex min-h-0 flex-1 flex-col data-[state=inactive]:hidden">
              <NaokifileCodeEditor
                value={state.localContent}
                readOnly={!canWrite}
                onChange={(content) => dispatch({ type: "contentChanged", content })}
                onCursorChange={setCursor}
                errorLines={diagnostics.map((item) => item.line ?? 0).filter((line) => line > 0)}
              />
            </TabsContent>

            <TabsContent value="diff" className="flex min-h-0 flex-1 flex-col overflow-hidden data-[state=inactive]:hidden">
              <div className="flex shrink-0 items-center gap-2 border-b border-border px-3 py-1.5">
                <WbButton
                  type="button"
                  size="sm"
                  variant={diffView === "raw" ? "primary" : "ghost"}
                  onClick={() => setDiffView("raw")}
                  title="Compare the repository file against exactly what you typed"
                >
                  ViewRaw
                </WbButton>
                <WbButton
                  type="button"
                  size="sm"
                  variant={diffView === "normalized" ? "primary" : "ghost"}
                  disabled={!snapshot?.effective?.normalized_content}
                  onClick={() => setDiffView("normalized")}
                  title={
                    snapshot?.effective?.normalized_content
                      ? "Compare against the parser's canonical rendering of the saved head"
                      : "No saved head to normalize yet"
                  }
                >
                  ViewNormalized
                </WbButton>
                <span className="ml-auto text-[11px] text-ink-muted">
                  {diffView === "normalized"
                    ? "Right side is the saved head, normalized — not your unsaved edits."
                    : "Right side is your editor buffer."}
                </span>
              </div>
              <NaokifileDiffPanel
                className="flex h-full min-h-0 flex-col"
                rows={diffRows}
                baseLabel="Base (repository)"
                incomingLabel={diffView === "normalized" ? "Incoming (normalized head)" : "Incoming (draft)"}
                emptyHint={
                  repoBaseline
                    ? "No differences against the committed NAOKIFILE."
                    : "Nothing to compare: the repository has no committed NAOKIFILE and the draft is empty."
                }
              />
            </TabsContent>
          </Tabs>

          <div className="flex h-44 shrink-0 flex-col">
            <NaokifileLabConsole
              liveNote={liveNote}
              evaluations={evaluations}
              activeEvaluationId={state.activeEvaluationId}
              isActive={isActiveEvaluation}
              logTails={logTails}
            />
          </div>

          <NaokifileStatusBar
            readiness={readiness}
            readinessTone={readinessTone}
            repository={repoName}
            branch={snapshot?.repository?.branch}
            path=".naoki/NAOKIFILE"
            line={cursor.line}
            column={cursor.column}
            totalLines={totalLines}
            eol={eol}
            dirty={state.dirty}
          />
        </div>

        <NaokifileLabActionsRail
          readiness={readiness}
          readinessClass={readinessClass(readiness)}
          nextTitle={nextStep.title}
          nextDetail={nextStep.detail}
          busy={busy}
          canWrite={canWrite}
          canPromote={canPromote}
          hasHead={Boolean(snapshot?.head?.revision_id)}
          dirty={state.dirty}
          saveReason={saveReason}
          buildReason={buildReason}
          verifyReason={verifyReason}
          promoteReason={promoteReason}
          activeEvaluation={activeEvaluation}
          validationLabel={validationLabel}
          scripts={scripts}
          selectedScript={selectedScript}
          onSelectScript={setSelectedScript}
          runScriptReason={runScriptReason}
          showSeed={showSeed}
          assistantOpen={showAssistant}
          onSave={() => void handleValidateThenMaybeSave(true)}
          onBuild={() => void handleBuild()}
          onShutDown={() => void handleCancel()}
          onVerify={() => void handleVerify()}
          onRunScript={() => void handleRunScript()}
          onPublish={() => setPromoteOpen(true)}
          onSeed={() => void handleSeedDraft()}
          onDiscard={() => void handleDiscard()}
          onToggleAssistant={() => setShowAssistant((value) => !value)}
        />

        {showAssistant ? (
          <aside className="flex w-80 shrink-0 flex-col overflow-auto border-l border-border bg-panel p-3">
            <NaokifileAssistantPanel env={env} projectId={projectId} repositoryId={repositoryId} />
          </aside>
        ) : null}
      </div>
    </div>
  );
}
