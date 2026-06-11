import { useCallback } from "react";

import { parseAgents } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

/** Org-scoped agent list for catalog pages and ticket assignee pickers. */
export function useOrgAgents() {
  const { useProxy, apiBaseUrl, bearerToken, signedIn, orgReady, organizationId } =
    useWorkbenchSession();

  const load = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/agents",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseAgents(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items, status, error, refresh, loading } = useAsyncList({
    enabled: signedIn && orgReady,
    load,
  });

  return { agents: items, status, error, refresh, loading };
}
