import type { ComponentProps, ReactNode } from "react";

import { cn } from "@/lib/utils";

type FormFieldProps = {
  label: string;
  htmlFor: string;
  hint?: ReactNode;
  children?: ReactNode;
  className?: string;
};

/** Label + control slot — pair with `wb-input` or custom controls. */
export function FormField({ label, htmlFor, hint, children, className }: FormFieldProps) {
  return (
    <div className={cn("space-y-1", className)}>
      <label className="text-xs font-medium text-ink-secondary" htmlFor={htmlFor}>
        {label}
      </label>
      {children}
      {hint ? <p className="text-xs text-ink-muted">{hint}</p> : null}
    </div>
  );
}

type WbInputProps = ComponentProps<"input">;

export function WbInput({ className, ...props }: WbInputProps) {
  return <input className={cn("wb-input w-full", className)} {...props} />;
}
