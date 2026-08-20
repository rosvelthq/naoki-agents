import { useRef } from "react";

import { AttachmentGallery } from "@/components/workbench/AttachmentGallery";
import { WbButton } from "@/components/workbench/WbButton";
import {
  canAddAttachment,
  uploadThreadAttachments,
  type PendingAttachment,
} from "@/lib/threadAttachments";
import type { StorageSession } from "@/lib/storageImages";

type Props = {
  session: StorageSession;
  threadId: string;
  attachments: PendingAttachment[];
  onChange: (next: PendingAttachment[]) => void;
  onError?: (message: string) => void;
  disabled?: boolean;
};

export function ComposerAttachments({
  session,
  threadId,
  attachments,
  onChange,
  onError,
  disabled,
}: Props) {
  const inputRef = useRef<HTMLInputElement>(null);

  async function onFilesSelected(files: FileList | null) {
    if (!files?.length || !threadId.trim()) {
      return;
    }
    const { attachments: next, error } = await uploadThreadAttachments(
      session,
      threadId,
      Array.from(files),
      attachments,
    );
    onChange(next);
    if (error) {
      onError?.(error);
    }
    if (inputRef.current) {
      inputRef.current.value = "";
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <AttachmentGallery
        items={attachments}
        onRemove={(id) => onChange(attachments.filter((a) => a.objectId !== id))}
      />
      <div>
        <input
          ref={inputRef}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          multiple
          className="sr-only"
          disabled={disabled || !canAddAttachment(attachments)}
          onChange={(e) => void onFilesSelected(e.target.files)}
        />
        <WbButton
          type="button"
          variant="default"
          size="sm"
          disabled={disabled || !canAddAttachment(attachments) || !threadId.trim()}
          onClick={() => inputRef.current?.click()}
        >
          Add image
        </WbButton>
      </div>
    </div>
  );
}
