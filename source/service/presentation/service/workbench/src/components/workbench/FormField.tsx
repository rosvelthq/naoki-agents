import { forwardRef, type ComponentProps, type ReactNode } from "react";

import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";

type FormFieldProps = {
  label: string;
  htmlFor: string;
  hint?: ReactNode;
  children?: ReactNode;
  className?: string;
};

/** Label + control slot — pair with `WbInput` / `WbTextarea` or custom controls. */
export function FormField({ label, htmlFor, hint, children, className }: FormFieldProps) {
  return (
    <div className={cn("space-y-1.5", className)}>
      <Label className="text-xs font-medium text-ink-secondary" htmlFor={htmlFor}>
        {label}
      </Label>
      {children}
      {hint ? <p className="text-xs text-ink-muted">{hint}</p> : null}
    </div>
  );
}

type WbInputProps = ComponentProps<typeof Input>;

export const WbInput = forwardRef<HTMLInputElement, WbInputProps>(function WbInput(
  { className, ...props },
  ref,
) {
  return <Input ref={ref} className={cn("w-full", className)} {...props} />;
});

type WbTextareaProps = ComponentProps<typeof Textarea>;

export const WbTextarea = forwardRef<HTMLTextAreaElement, WbTextareaProps>(function WbTextarea(
  { className, ...props },
  ref,
) {
  return <Textarea ref={ref} className={cn("w-full", className)} {...props} />;
});

const selectClassName =
  "h-8 w-full min-w-0 rounded-lg border border-input bg-transparent px-2.5 text-sm text-foreground outline-none transition-colors focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50";

type WbSelectProps = ComponentProps<"select">;

export function WbSelect({ className, ...props }: WbSelectProps) {
  return <select className={cn(selectClassName, className)} {...props} />;
}
