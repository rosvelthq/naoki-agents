import { cn } from "@/lib/utils";

type RefreshButtonProps = {
  loading?: boolean;
  disabled?: boolean;
  onClick: () => void;
  label?: string;
  className?: string;
};

export function RefreshButton({
  loading = false,
  disabled = false,
  onClick,
  label = "Refresh",
  className,
}: RefreshButtonProps) {
  return (
    <button
      type="button"
      className={cn("wb-button", className)}
      disabled={disabled || loading}
      onClick={onClick}
    >
      {loading ? "Refreshing…" : label}
    </button>
  );
}
