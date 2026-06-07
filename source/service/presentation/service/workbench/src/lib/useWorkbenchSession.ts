import { useWorkbenchStore } from "@/store/workbenchStore";

/** Shared session + API context for guided app pages and hooks. */
export function useWorkbenchSession() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const userEmail = useWorkbenchStore((s) => s.userEmail);
  const userId = useWorkbenchStore((s) => s.userId);
  const activeAccountId = useWorkbenchStore((s) => s.activeAccountId);
  const savedAccounts = useWorkbenchStore((s) => s.savedAccounts);
  const orgNameById = useWorkbenchStore((s) => s.orgNameById);

  const signedIn = Boolean(bearerToken.trim());
  const orgReady = Boolean(organizationId.trim());
  const orgName = orgReady
    ? orgNameById[organizationId.trim()] || organizationId.trim()
    : "";

  return {
    useProxy,
    apiBaseUrl,
    bearerToken,
    organizationId,
    userEmail,
    userId,
    activeAccountId,
    savedAccounts,
    orgNameById,
    signedIn,
    orgReady,
    orgName,
  };
}
