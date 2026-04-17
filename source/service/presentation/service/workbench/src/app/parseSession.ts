export type ParsedAuthSession = {
  accessToken: string;
  refreshToken: string;
  userId: string;
  userEmail: string;
};

export function parseAuthSession(json: unknown): ParsedAuthSession | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  const accessToken = typeof o.accessToken === "string" ? o.accessToken : "";
  const refreshToken = typeof o.refreshToken === "string" ? o.refreshToken : "";
  const user =
    o.user && typeof o.user === "object" ? (o.user as Record<string, unknown>) : null;
  const userId = user && typeof user.id === "string" ? user.id : "";
  const userEmail = user && typeof user.email === "string" ? user.email : "";
  if (!accessToken || !userId) {
    return null;
  }
  return { accessToken, refreshToken, userId, userEmail };
}
