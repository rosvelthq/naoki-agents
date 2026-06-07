import type { ReactNode } from "react";

import { Callout } from "@/components/workbench/Callout";
import { WbButton } from "@/components/workbench/WbButton";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { useWorkbenchStore } from "@/store/workbenchStore";

export type SessionRequirement = "bearer" | "org";

type SessionGateProps = {
  requirement: SessionRequirement;
  /** inline: show banner when blocked; block: hide children until requirements met */
  mode?: "inline" | "block";
  children?: ReactNode;
  className?: string;
};

export function SessionGate({ requirement, mode = "inline", children, className }: SessionGateProps) {
  const { signedIn, orgReady } = useWorkbenchSession();
  const openAuthDialog = useWorkbenchStore((s) => s.openAuthDialog);

  const needsBearer = !signedIn;
  const needsOrg = requirement === "org" && signedIn && !orgReady;
  const blocked = needsBearer || needsOrg;

  if (!blocked) {
    return mode === "block" ? <>{children}</> : null;
  }

  const message = needsBearer
    ? "Sign in to use this page. Use Impersonate for seeded users (password = email)."
    : "Pick an organization in the workspace bar (session menu) before loading org-scoped data.";

  const banner = (
    <Callout tone="warning" title={needsBearer ? "Authentication required" : "Organization required"} className={className}>
      <p>{message}</p>
      {needsBearer ? (
        <WbButton type="button" size="sm" className="mt-3" onClick={openAuthDialog}>
          Open sign-in
        </WbButton>
      ) : (
        <p className="mt-2 text-xs opacity-90">
          Workspace bar → session button → choose an org under your account.
        </p>
      )}
    </Callout>
  );

  if (mode === "block") {
    return banner;
  }

  return (
    <>
      {banner}
      {children}
    </>
  );
}
