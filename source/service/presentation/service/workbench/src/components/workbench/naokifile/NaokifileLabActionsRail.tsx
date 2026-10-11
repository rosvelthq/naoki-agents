import { WbButton } from "@/components/workbench/WbButton";

type Busy =
  | "validate"
  | "save"
  | "discard"
  | "run"
  | "cancel"
  | "promote"
  | "seed"
  | "verify"
  | "script"
  | null;

type Props = {
  readiness: string;
  readinessClass: string;
  nextTitle: string;
  nextDetail: string;
  busy: Busy;
  canWrite: boolean;
  canPromote: boolean;
  hasHead: boolean;
  dirty: boolean;
  saveReason: string | null;
  buildReason: string | null;
  verifyReason: string | null;
  promoteReason: string | null;
  activeEvaluation: boolean;
  validationLabel: string | null;
  /** WORKFLOWS.SCRIPTS names declared by the saved head. */
  scripts: string[];
  selectedScript: string;
  onSelectScript: (name: string) => void;
  /** Why RunScript is unavailable, null when it can run. */
  runScriptReason: string | null;
  onSave: () => void;
  onBuild: () => void;
  onShutDown: () => void;
  onVerify: () => void;
  onRunScript: () => void;
  onPublish: () => void;
  onSeed: () => void;
  onDiscard: () => void;
  onToggleAssistant: () => void;
  assistantOpen: boolean;
  showSeed: boolean;
};

function Reason({ text }: { text: string | null }) {
  if (!text) return null;
  return <p className="-mt-1 text-[11px] leading-snug text-ink-muted">{text}</p>;
}

export function NaokifileLabActionsRail({
  readiness,
  readinessClass,
  nextTitle,
  nextDetail,
  busy,
  canWrite,
  canPromote,
  hasHead,
  dirty,
  saveReason,
  buildReason,
  verifyReason,
  promoteReason,
  activeEvaluation,
  validationLabel,
  scripts,
  selectedScript,
  onSelectScript,
  runScriptReason,
  onSave,
  onBuild,
  onShutDown,
  onVerify,
  onRunScript,
  onPublish,
  onSeed,
  onDiscard,
  onToggleAssistant,
  assistantOpen,
  showSeed,
}: Props) {
  return (
    <aside className="flex w-56 shrink-0 flex-col gap-3 overflow-y-auto border-l border-border bg-panel/80 p-3 lg:w-60">
      <div>
        <span className={`inline-flex rounded px-2 py-0.5 text-[11px] font-semibold ${readinessClass}`}>
          {readiness}
        </span>
        <p className="mt-2 text-sm font-semibold text-ink">{nextTitle}</p>
        <p className="mt-1 text-xs leading-snug text-ink-secondary">{nextDetail}</p>
        {validationLabel ? (
          <p className="mt-2 text-[11px] font-medium text-ink-muted">{validationLabel}</p>
        ) : null}
      </div>

      <div className="flex flex-col gap-2">
        <p className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">Pipeline</p>
        {showSeed ? (
          <WbButton type="button" variant="primary" disabled={busy !== null || !canWrite} onClick={onSeed}>
            {busy === "seed" ? "Creating…" : "Create draft"}
          </WbButton>
        ) : null}
        <WbButton
          type="button"
          disabled={busy !== null || Boolean(saveReason)}
          title={saveReason ?? "Save draft"}
          onClick={onSave}
        >
          {busy === "save" || busy === "validate" ? "Saving…" : dirty ? "Save draft" : "Saved"}
        </WbButton>
        {/* One control, two meanings — while something runs, the only useful
            action on it is stopping it. */}
        {activeEvaluation ? (
          <WbButton
            type="button"
            variant="destructive"
            disabled={busy !== null}
            title="Cancel the active evaluation"
            onClick={onShutDown}
          >
            {busy === "cancel" ? "Stopping…" : "Shut down"}
          </WbButton>
        ) : (
          <WbButton
            type="button"
            variant="primary"
            disabled={busy !== null || Boolean(buildReason)}
            title={buildReason ?? "Build image from saved head"}
            onClick={onBuild}
          >
            {busy === "run" ? "Building…" : "Build"}
          </WbButton>
        )}
        <Reason text={activeEvaluation ? null : buildReason} />
        <WbButton
          type="button"
          disabled={busy !== null || Boolean(verifyReason)}
          title={verifyReason ?? "Verify with Smoke"}
          onClick={onVerify}
        >
          {busy === "verify" ? "Verifying…" : "Verify"}
        </WbButton>
        <Reason text={verifyReason} />
        <WbButton
          type="button"
          variant="primary"
          disabled={busy !== null || !canPromote || !hasHead}
          title={promoteReason ?? "Open pull request from Lab head"}
          onClick={onPublish}
        >
          {busy === "promote" ? "Publishing…" : "Publish"}
        </WbButton>
        <Reason text={promoteReason} />
      </div>

      <div className="flex flex-col gap-2 border-t border-border pt-3">
        <p className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
          Actions on built
        </p>
        {scripts.length === 0 ? (
          <p className="text-[11px] leading-snug text-ink-muted">
            The saved head declares no WORKFLOWS.SCRIPTS to run.
          </p>
        ) : (
          <>
            <label className="sr-only" htmlFor="naokifile-script">
              Workflow script
            </label>
            <select
              id="naokifile-script"
              className="w-full rounded border border-border bg-surface px-2 py-1 text-xs text-ink"
              value={selectedScript}
              onChange={(event) => onSelectScript(event.target.value)}
              disabled={busy !== null || Boolean(runScriptReason)}
            >
              {scripts.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
            <WbButton
              type="button"
              disabled={busy !== null || Boolean(runScriptReason)}
              title={runScriptReason ?? `Run ${selectedScript}`}
              onClick={onRunScript}
            >
              {busy === "script" ? "Running…" : `RunScript(${selectedScript || "…"})`}
            </WbButton>
          </>
        )}
        <Reason text={runScriptReason} />
      </div>

      <div className="mt-auto flex flex-col gap-2 border-t border-border pt-3">
        <WbButton type="button" size="sm" onClick={onToggleAssistant}>
          {assistantOpen ? "Hide assistant" : "Assistant"}
        </WbButton>
        <WbButton
          type="button"
          size="sm"
          variant="ghost"
          disabled={busy !== null || !hasHead || !canWrite}
          onClick={onDiscard}
        >
          {busy === "discard" ? "Discarding…" : "Discard draft"}
        </WbButton>
      </div>
    </aside>
  );
}
