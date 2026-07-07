import { useCallback, useEffect, useRef, useState } from "react";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { WbButton } from "@/components/workbench/WbButton";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { parseImageUrl, uploadImageBytes, type StorageSession } from "@/lib/storageImages";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { cn } from "@/lib/utils";

type ImageManagerProps = {
  title: string;
  description?: string;
  /** Base path shared by GET / PUT / DELETE, e.g. "/v1/me/avatar". */
  basePath: string;
  withOrgHeader: boolean;
  /** Organization id to send as X-Organization-Id (org-scoped images). */
  organizationId?: string;
  /** Rendered preview shape. */
  shape?: "circle" | "square";
};

/**
 * ImageManager wires a single storage image (avatar or logo) to the
 * `{ hasImage, signedUrl }` API: it reads the current signed URL on mount,
 * uploads a replacement, and removes it — mirroring the dedicated GET/PUT/DELETE
 * handlers (D-27).
 */
export function ImageManager({
  title,
  description,
  basePath,
  withOrgHeader,
  organizationId,
  shape = "circle",
}: ImageManagerProps) {
  const { useProxy, apiBaseUrl, bearerToken } = useWorkbenchSession();
  const [signedUrl, setSignedUrl] = useState("");
  const [hasImage, setHasImage] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  const session: StorageSession = { useProxy, apiBaseUrl, bearerToken, organizationId, withOrgHeader };

  const load = useCallback(async () => {
    setLoading(true);
    setMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: basePath,
      bearerToken,
      organizationId,
      withOrgHeader,
    });
    setLoading(false);
    if (!res.ok) {
      setHasImage(false);
      setSignedUrl("");
      setMsg(apiErrorMessage(res));
      return;
    }
    const parsed = parseImageUrl(res.json);
    setHasImage(parsed.hasImage);
    setSignedUrl(parsed.signedUrl);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId, withOrgHeader, basePath]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onFile(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (!file) return;
    setBusy(true);
    setMsg(null);
    const result = await uploadImageBytes(session, basePath, file);
    setBusy(false);
    if (fileRef.current) fileRef.current.value = "";
    if (!result.ok) {
      setMsg(result.error);
      return;
    }
    setMsg("Uploaded.");
    if (result.signedUrl) {
      setSignedUrl(result.signedUrl);
      setHasImage(true);
    } else {
      await load();
    }
  }

  async function onRemove() {
    if (!window.confirm("Remove this image?")) return;
    setBusy(true);
    setMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: basePath,
      bearerToken,
      organizationId,
      withOrgHeader,
    });
    setBusy(false);
    if (!res.ok && res.status !== 204) {
      setMsg(apiErrorMessage(res));
      return;
    }
    setHasImage(false);
    setSignedUrl("");
    setMsg("Removed.");
  }

  const rounded = shape === "circle" ? "rounded-full" : "rounded-md";

  return (
    <GuidedSection title={title} description={description} divided>
      <div className="flex flex-wrap items-center gap-4">
        <div
          className={cn(
            "flex h-20 w-20 shrink-0 items-center justify-center overflow-hidden border border-mint-200 bg-mint-50 text-xs text-ink-muted",
            rounded,
          )}
        >
          {signedUrl ? (
            <img src={signedUrl} alt={title} className="h-full w-full object-cover" />
          ) : (
            <span>{loading ? "…" : "None"}</span>
          )}
        </div>

        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap gap-2">
            <WbButton
              type="button"
              size="sm"
              variant="primary"
              disabled={busy || loading}
              onClick={() => fileRef.current?.click()}
            >
              {busy ? "Uploading…" : hasImage ? "Replace" : "Upload"}
            </WbButton>
            {hasImage ? (
              <WbButton
                type="button"
                size="sm"
                variant="destructive"
                disabled={busy || loading}
                onClick={() => void onRemove()}
              >
                Remove
              </WbButton>
            ) : null}
          </div>
          <p className="text-xs text-ink-muted">PNG, JPEG, GIF, or WebP.</p>
          <input
            ref={fileRef}
            type="file"
            accept="image/png,image/jpeg,image/gif,image/webp"
            className="hidden"
            onChange={(e) => void onFile(e)}
          />
        </div>
      </div>
      {msg ? <p className="text-sm text-ink-secondary">{msg}</p> : null}
    </GuidedSection>
  );
}
