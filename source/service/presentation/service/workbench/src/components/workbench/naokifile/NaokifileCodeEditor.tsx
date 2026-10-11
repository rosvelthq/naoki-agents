import { useMemo } from "react";
import CodeMirror from "@uiw/react-codemirror";
import { yaml } from "@codemirror/lang-yaml";
import { oneDark } from "@codemirror/theme-one-dark";
import { EditorView } from "@codemirror/view";

export type CursorPosition = { line: number; column: number };

type Props = {
  value: string;
  onChange: (value: string) => void;
  onCursorChange?: (position: CursorPosition) => void;
  readOnly?: boolean;
  /** Line numbers to flag in the gutter, from validation diagnostics. */
  errorLines?: number[];
};

const MAX_MINIMAP_LINES = 600;

/**
 * Renders the document at ~2px so the whole file is visible as shape, the way
 * an IDE minimap does. Purely decorative: no click-to-scroll, because
 * CodeMirror owns the scroll position and a second source of truth for it
 * would fight the editor.
 */
function Minimap({ value }: { value: string }) {
  const lines = useMemo(() => value.split("\n").slice(0, MAX_MINIMAP_LINES), [value]);
  return (
    <div
      aria-hidden="true"
      className="hidden w-16 shrink-0 overflow-hidden border-l border-white/10 bg-[#282c34] px-1 py-1 lg:block"
    >
      {lines.map((line, index) => (
        <div
          key={index}
          className="h-[2px] overflow-hidden whitespace-pre text-[2px] leading-[2px] text-white/40"
        >
          {line || " "}
        </div>
      ))}
    </div>
  );
}

export function NaokifileCodeEditor({
  value,
  onChange,
  onCursorChange,
  readOnly = false,
  errorLines = [],
}: Props) {
  const extensions = useMemo(
    () => [yaml(), EditorView.lineWrapping],
    [],
  );

  const errorSet = useMemo(() => new Set(errorLines), [errorLines]);

  return (
    <div className="flex min-h-0 flex-1 overflow-hidden bg-[#282c34]">
      <div className="min-w-0 flex-1 overflow-auto">
        <CodeMirror
          value={value}
          height="100%"
          theme={oneDark}
          extensions={extensions}
          editable={!readOnly}
          basicSetup={{
            lineNumbers: true,
            foldGutter: true,
            highlightActiveLine: true,
            highlightActiveLineGutter: true,
            bracketMatching: true,
            autocompletion: false,
            searchKeymap: true,
          }}
          onChange={onChange}
          onUpdate={(update) => {
            if (!onCursorChange) return;
            if (!update.selectionSet && !update.docChanged && !update.focusChanged) return;
            const head = update.state.selection.main.head;
            const line = update.state.doc.lineAt(head);
            onCursorChange({ line: line.number, column: head - line.from + 1 });
          }}
          aria-label="NAOKIFILE YAML"
        />
      </div>
      <Minimap value={value} />
      {errorSet.size > 0 ? (
        <span className="sr-only">
          Diagnostics on lines {[...errorSet].sort((a, b) => a - b).join(", ")}
        </span>
      ) : null}
    </div>
  );
}
