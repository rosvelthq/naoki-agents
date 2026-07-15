import { WbSelect } from "@/components/workbench/FormField";

type Props = {
  valueTarget: string;
  runMode: string;
  busy: boolean;
  onValueTargetChange: (value: string) => void;
  onRunModeChange: (value: string) => void;
};

/** Compact ticket boot prefs — one toolbar row, not a nested section. */
export function TicketRuntimePrefs({
  valueTarget,
  runMode,
  busy,
  onValueTargetChange,
  onRunModeChange,
}: Props) {
  return (
    <div className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
      <label className="flex items-center gap-2">
        <span className="text-xs text-ink-muted">Active target</span>
        <WbSelect
          value={valueTarget}
          disabled={busy}
          className="w-auto min-w-[9rem]"
          onChange={(e) => onValueTargetChange(e.target.value)}
        >
          <option value="development">development</option>
          <option value="preview">preview</option>
          <option value="production">production</option>
        </WbSelect>
      </label>
      <label className="flex items-center gap-2">
        <span className="text-xs text-ink-muted">Run mode</span>
        <WbSelect
          value={runMode}
          disabled={busy}
          className="w-auto min-w-[8rem]"
          onChange={(e) => onRunModeChange(e.target.value)}
        >
          <option value="run">run</option>
          <option value="build_start">build_start</option>
        </WbSelect>
      </label>
    </div>
  );
}
