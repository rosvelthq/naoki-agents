import type { NaokifileDiagnostic, NaokifileSnapshot, NaokifileValidation } from "@/lib/naokifileApi";

export type NaokifileLabState = {
  snapshot: NaokifileSnapshot | null;
  localContent: string;
  dirty: boolean;
  validation: NaokifileValidation | null;
  activeEvaluationId: string | null;
};

export type NaokifileLabAction =
  | { type: "loaded"; snapshot: NaokifileSnapshot }
  | { type: "contentChanged"; content: string }
  | { type: "validated"; validation: NaokifileValidation }
  | { type: "saved"; snapshot: NaokifileSnapshot }
  | { type: "evaluationStarted"; evaluationId: string }
  | { type: "evaluationCleared" };

export const initialNaokifileLabState: NaokifileLabState = {
  snapshot: null,
  localContent: "",
  dirty: false,
  validation: null,
  activeEvaluationId: null,
};

function contentOf(snapshot: Pick<NaokifileSnapshot, "effective">): string {
  return snapshot.effective?.authored_content ?? "";
}

export function naokifileLabReducer(
  state: NaokifileLabState,
  action: NaokifileLabAction,
): NaokifileLabState {
  switch (action.type) {
    case "loaded":
      return {
        ...state,
        snapshot: action.snapshot,
        localContent: state.dirty ? state.localContent : contentOf(action.snapshot),
      };
    case "contentChanged":
      return {
        ...state,
        localContent: action.content,
        dirty: action.content !== contentOf(state.snapshot ?? {}),
        validation: null,
      };
    case "validated":
      return { ...state, validation: action.validation };
    case "saved":
      return {
        ...state,
        snapshot: action.snapshot,
        localContent: contentOf(action.snapshot),
        dirty: false,
        validation: null,
      };
    case "evaluationStarted":
      return { ...state, activeEvaluationId: action.evaluationId };
    case "evaluationCleared":
      return { ...state, activeEvaluationId: null };
  }
}

export function diagnosticsOf(validation: NaokifileValidation | null): NaokifileDiagnostic[] {
  return validation?.diagnostics ?? [];
}
