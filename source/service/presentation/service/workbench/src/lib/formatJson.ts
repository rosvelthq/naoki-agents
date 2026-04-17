/** Pretty-print JSON when the payload parses; otherwise return the original string. */
export function formatBodyText(raw: string): string {
  const t = raw.trim();
  if (!t) {
    return "";
  }
  try {
    return JSON.stringify(JSON.parse(t), null, 2);
  } catch {
    return raw;
  }
}
