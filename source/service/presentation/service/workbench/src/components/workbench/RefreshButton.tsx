import { WbButton } from "@/components/workbench/WbButton";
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
    <WbButton
      type="button"
      className={cn(className)}
      disabled={disabled || loading}
      onClick={onClick}
    >
      {loading ? "Refreshing…" : label}
    </WbButton>
  );
}
