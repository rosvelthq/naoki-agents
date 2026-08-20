import type { PendingAttachment } from "@/lib/threadAttachments";

type Props = {
  items: PendingAttachment[];
  onRemove?: (objectId: string) => void;
  className?: string;
};

export function AttachmentGallery({ items, onRemove, className }: Props) {
  if (items.length === 0) {
    return null;
  }
  return (
    <div className={className ?? "flex flex-wrap gap-2"}>
      {items.map((item) => (
        <figure
          key={item.objectId}
          className="relative overflow-hidden rounded-md border border-border bg-surface-elevated"
        >
          {item.signedUrl ? (
            <img
              src={item.signedUrl}
              alt=""
              className="h-20 w-20 object-cover"
              loading="lazy"
            />
          ) : (
            <div className="flex h-20 w-20 items-center justify-center text-xs text-ink-muted">
              image
            </div>
          )}
          {onRemove ? (
            <button
              type="button"
              className="absolute right-0.5 top-0.5 rounded bg-black/60 px-1 text-xs text-white"
              aria-label="Remove attachment"
              onClick={() => onRemove(item.objectId)}
            >
              ×
            </button>
          ) : null}
        </figure>
      ))}
    </div>
  );
}

export function MessageAttachmentGallery({
  attachments,
}: {
  attachments: Array<{ objectId: string; signedUrl?: string; contentType?: string }>;
}) {
  if (!attachments.length) {
    return null;
  }
  return (
    <AttachmentGallery
      items={attachments.map((a) => ({
        objectId: a.objectId,
        signedUrl: a.signedUrl ?? "",
        contentType: a.contentType ?? "image/jpeg",
      }))}
      className="mt-2 flex flex-wrap gap-2"
    />
  );
}
