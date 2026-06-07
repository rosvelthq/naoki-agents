import { useEffect, useId, useRef } from "react";

import { FormField, WbInput } from "@/components/workbench/FormField";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

export type SearchSelectOption = {
  id: string;
  label: string;
  hint?: string;
};

type SearchSelectFieldProps = {
  label: string;
  displayValue: string;
  placeholder?: string;
  options: SearchSelectOption[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDisplayChange: (value: string) => void;
  onSelect: (option: SearchSelectOption) => void;
  onFocus?: () => void;
  className?: string;
  inputClassName?: string;
};

/** Filterable dropdown input used for member/role pickers in guided app forms. */
export function SearchSelectField({
  label,
  displayValue,
  placeholder,
  options,
  open,
  onOpenChange,
  onDisplayChange,
  onSelect,
  onFocus,
  className,
  inputClassName,
}: SearchSelectFieldProps) {
  const inputId = useId();
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function onClick(e: MouseEvent) {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        onOpenChange(false);
      }
    }
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [onOpenChange]);

  return (
    <FormField label={label} htmlFor={inputId} className={className}>
      <div ref={rootRef} className="relative">
        <WbInput
          id={inputId}
          value={displayValue}
          placeholder={placeholder}
          autoComplete="off"
          className={inputClassName}
          onChange={(e) => {
            onDisplayChange(e.target.value);
            onOpenChange(true);
          }}
          onFocus={() => {
            onFocus?.();
            onOpenChange(true);
          }}
        />
        {open ? (
          <div className="absolute z-10 mt-1 max-h-44 w-full overflow-auto rounded-md border border-border-strong bg-panel shadow-lg">
            {options.length > 0 ? (
              options.map((option) => (
                <button
                  key={option.id}
                  type="button"
                  className="w-full px-3 py-2 text-left text-sm text-ink-secondary hover:bg-mint-50"
                  onClick={() => {
                    onSelect(option);
                    onOpenChange(false);
                  }}
                >
                  <span className="font-medium text-ink">{option.label}</span>
                  {option.hint ? <span className="ml-2 text-xs text-ink-muted">{option.hint}</span> : null}
                </button>
              ))
            ) : (
              <p className="px-3 py-2 text-xs text-ink-muted">No matches</p>
            )}
          </div>
        ) : null}
      </div>
    </FormField>
  );
}

type StatusBadgeProps = {
  status: string;
  className?: string;
};

const STATUS_CLASS: Record<string, string> = {
  active: "bg-emerald-100 text-emerald-800",
  invited: "bg-amber-100 text-amber-800",
};

export function StatusBadge({ status, className }: StatusBadgeProps) {
  return (
    <Badge
      variant="secondary"
      className={cn(
        "rounded-full px-2 py-0.5 text-xs font-medium",
        STATUS_CLASS[status] ?? "bg-red-100 text-red-800",
        className,
      )}
    >
      {status}
    </Badge>
  );
}
