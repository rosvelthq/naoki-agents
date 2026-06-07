import { useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { PresetList } from "@/components/playground/PresetList";
import { RequestPanel } from "@/components/playground/RequestPanel";
import { ResponsePanel } from "@/components/playground/ResponsePanel";
import { PageHeader } from "@/components/workbench/PageHeader";
import { WbButton } from "@/components/workbench/WbButton";
import { presetById } from "@/data/routePresets";
import { useWorkbenchStore } from "@/store/workbenchStore";

export function PlaygroundPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [activePresetId, setActivePresetId] = useState<string | undefined>();

  const method = useWorkbenchStore((s) => s.method);
  const path = useWorkbenchStore((s) => s.path);
  const body = useWorkbenchStore((s) => s.body);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const lastResponse = useWorkbenchStore((s) => s.lastResponse);
  const lastError = useWorkbenchStore((s) => s.lastError);
  const sending = useWorkbenchStore((s) => s.sending);
  const setMethod = useWorkbenchStore((s) => s.setMethod);
  const setPath = useWorkbenchStore((s) => s.setPath);
  const setBody = useWorkbenchStore((s) => s.setBody);
  const setBearerToken = useWorkbenchStore((s) => s.setBearerToken);
  const setOrganizationId = useWorkbenchStore((s) => s.setOrganizationId);
  const applyPreset = useWorkbenchStore((s) => s.applyPreset);
  const sendRequest = useWorkbenchStore((s) => s.sendRequest);

  const activeScope = useMemo(() => {
    if (!activePresetId) {
      return undefined;
    }
    return presetById(activePresetId)?.scope;
  }, [activePresetId]);

  const presetId = searchParams.get("preset");
  useEffect(() => {
    if (!presetId) {
      return;
    }
    const preset = presetById(presetId);
    if (preset) {
      applyPreset(preset);
      setActivePresetId(preset.id);
    }
    setSearchParams({}, { replace: true });
  }, [presetId, applyPreset, setSearchParams]);

  return (
    <div className="space-y-6">
      <PageHeader
        title="HTTP playground"
        description="Raw requests against the API. Auth from the workspace bar unless overridden."
        actions={
          <WbButton asChild size="sm" className="text-xs">
            <Link to="/api">Browse API reference</Link>
          </WbButton>
        }
      />

      <div className="flex min-h-[calc(100vh-4rem)] flex-col gap-6 lg:flex-row">
        <PresetList
          activePresetId={activePresetId}
          onSelect={(preset) => {
            applyPreset(preset);
            setActivePresetId(preset.id);
          }}
        />

        <div className="flex min-w-0 flex-1 flex-col gap-6">
          <RequestPanel
            method={method}
            path={path}
            body={body}
            bearerToken={bearerToken}
            organizationId={organizationId}
            useProxy={useProxy}
            apiBaseUrl={apiBaseUrl}
            scope={activeScope}
            sending={sending}
            onMethodChange={setMethod}
            onPathChange={setPath}
            onBodyChange={setBody}
            onBearerChange={setBearerToken}
            onOrganizationChange={setOrganizationId}
            onSend={() => void sendRequest()}
          />
          <ResponsePanel lastResponse={lastResponse} lastError={lastError} />
        </div>
      </div>
    </div>
  );
}
