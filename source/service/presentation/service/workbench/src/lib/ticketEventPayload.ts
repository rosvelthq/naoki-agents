/** Legacy payload cleanup for Activity UI (pre–payload-cleanup events). */

export function sanitizeLegacyEvaluatedDisplay(text: string): string {
  let out = text;
  out = out.replace(/\*\*Complexity:\*\*[^\n]*\n?/g, "");
  out = out.replace(/\*\*Confidence:\*\*[^\n]*\n?/g, "");
  out = out.replace(/\*\*Next step:\*\*[^\n]*\n?/g, "");
  out = out.replace(/&nbsp;/g, " ");
  return out.replace(/\n{3,}/g, "\n\n").trim();
}

export function sanitizeLegacyExecutionDisplay(text: string, attemptStatus?: string): string {
  let out = text;
  if (attemptStatus === "SUCCEEDED") {
    out = stripFailureSection(out);
  }
  out = out.replace(/\*\*Stop reason:\*\*[^\n]*\n?/g, "");
  out = out.replace(/\*\*Pull request:\*\*[^\n]*\n?/g, "");
  out = out.replace(/\*\*Pull requests:\*\*[\s\S]*?(?=\n#{2,3}\s|\n\*\*|$)/gi, "");
  return out.replace(/\n{3,}/g, "\n\n").trim();
}

export function sanitizeLegacyExecutionTechnical(text: string, attemptStatus?: string): string {
  if (attemptStatus !== "SUCCEEDED") {
    return text;
  }
  let out = stripFailureSection(text);
  out = out.replace(/\*\*Attempt:\*\*[^\n]*\n/g, "");
  out = out.replace(/\*\*Status:\*\*[^\n]*\n/g, "");
  out = out.replace(/### Workspaces[\s\S]*$/m, "").trim();
  return out.trim();
}

function stripFailureSection(text: string): string {
  return text.replace(/\n?#{2,3}\s*Failure\s*\n[\s\S]*?(?=\n#{2,3}\s|\n\*\*|$)/gi, "").trim();
}
