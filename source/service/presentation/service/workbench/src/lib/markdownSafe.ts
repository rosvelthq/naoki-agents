import DOMPurify from "dompurify";
import { marked } from "marked";

marked.use({ gfm: true, breaks: true });

let linkHookInstalled = false;

function ensureLinkHook(): void {
  if (linkHookInstalled || typeof document === "undefined") {
    return;
  }
  linkHookInstalled = true;
  DOMPurify.addHook("afterSanitizeAttributes", (node) => {
    if (node.tagName === "A") {
      node.setAttribute("rel", "noopener noreferrer");
      node.setAttribute("target", "_blank");
    }
  });
}

/** Render Markdown to HTML and sanitize (XSS-safe for innerHTML). */
export function markdownToSafeHtml(markdown: string): string {
  ensureLinkHook();
  const raw = marked.parse(markdown ?? "", { async: false });
  if (typeof raw !== "string") {
    throw new Error("markdown: expected synchronous parse");
  }
  return DOMPurify.sanitize(raw, { USE_PROFILES: { html: true } });
}
