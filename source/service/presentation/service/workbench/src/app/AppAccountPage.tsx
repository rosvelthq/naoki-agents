import { Link } from "react-router-dom";

import { Callout } from "@/components/workbench/Callout";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { ImageManager } from "@/components/workbench/ImageManager";
import { Button } from "@/components/ui/button";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { useWorkbenchStore } from "@/store/workbenchStore";

export function AppAccountPage() {
  const { signedIn, orgReady, orgName, organizationId, userEmail, userId, activeAccountId, savedAccounts } =
    useWorkbenchSession();
  const openAuthDialog = useWorkbenchStore((s) => s.openAuthDialog);
  const switchToAccount = useWorkbenchStore((s) => s.switchToAccount);

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Account"
        description="Saved accounts and quick switches. Sign-in and org live in the workspace bar."
        actions={
          signedIn ? (
            <Button type="button" size="sm" variant="outline" asChild>
              <Link to="/app/organizations">Organizations →</Link>
            </Button>
          ) : (
            <Button type="button" size="sm" onClick={openAuthDialog}>
              Sign in
            </Button>
          )
        }
      />

      {!signedIn ? (
        <Callout tone="warning" title="Not signed in">
          Use the workspace bar or sign in here to call authenticated routes.
          <Button type="button" size="sm" className="mt-3" onClick={openAuthDialog}>
            Open sign-in
          </Button>
        </Callout>
      ) : null}

      {signedIn ? (
        <ImageManager
          title="Avatar"
          description="Your account avatar, served as a short-lived signed URL (D-27)."
          basePath="/v1/me/avatar"
          withOrgHeader={false}
        />
      ) : null}

      <GuidedSection
        title="Saved accounts"
        divided={signedIn}
        actions={
          <Button type="button" size="sm" variant="outline" onClick={openAuthDialog}>
            Add account
          </Button>
        }
      >
        {savedAccounts.length === 0 ? (
          <p className="text-sm text-ink-secondary">
            No saved accounts — sign in from the workspace bar to persist one.
          </p>
        ) : (
          <ul className="space-y-4">
            {savedAccounts.map((account) => {
              const label = account.userEmail || account.userId || account.id;
              const isActive = activeAccountId === account.id;
              const orgLabel = account.organizationName || account.organizationId;

              return (
                <li key={account.id} className="flex flex-wrap items-center justify-between gap-3 text-sm">
                  <div className="min-w-0">
                    <div className="font-medium text-ink">
                      {label}
                      {isActive ? (
                        <span className="ml-2 text-xs font-normal text-primary">active</span>
                      ) : null}
                    </div>
                    <div className="mt-0.5 truncate text-xs text-ink-muted">
                      {orgLabel ? `Org: ${orgLabel}` : "No org saved"}
                    </div>
                  </div>
                  {!isActive ? (
                    <Button type="button" size="sm" variant="ghost" onClick={() => switchToAccount(account.id)}>
                      Switch
                    </Button>
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
      </GuidedSection>

      {signedIn ? (
        <details className="wb-details text-sm text-ink-secondary">
          <summary>Session details</summary>
          <dl className="mt-4 grid gap-4 sm:grid-cols-2">
            <div className="space-y-1">
              <dt className="text-xs text-ink-muted">User</dt>
              <dd>{userEmail || userId || "—"}</dd>
            </div>
            <div className="space-y-1">
              <dt className="text-xs text-ink-muted">Slot</dt>
              <dd className="font-mono text-xs">{activeAccountId === "anonymous" ? "anonymous" : activeAccountId}</dd>
            </div>
            <div className="space-y-1 sm:col-span-2">
              <dt className="text-xs text-ink-muted">Organization</dt>
              <dd>
                {orgReady ? (
                  <>
                    {orgName}{" "}
                    <span className="font-mono text-xs text-ink-muted">({organizationId})</span>
                  </>
                ) : (
                  "Not selected — pick one in the workspace bar"
                )}
              </dd>
            </div>
          </dl>
        </details>
      ) : null}
    </div>
  );
}
