/** Reads `name` from typical GET /v1/projects and GET /v1/ticket-trackers JSON bodies. */
export function nameField(json: unknown): string | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const n = (json as Record<string, unknown>).name;
  return typeof n === "string" && n.trim() !== "" ? n : null;
}
