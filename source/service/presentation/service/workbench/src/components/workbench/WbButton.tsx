import type { ComponentProps } from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

type WbButtonVariant = "default" | "primary" | "destructive" | "ghost" | "link";

const shadcnVariant: Record<
  WbButtonVariant,
  NonNullable<ComponentProps<typeof Button>["variant"]>
> = {
  default: "outline",
  primary: "default",
  destructive: "destructive",
  ghost: "ghost",
  link: "link",
};

type WbButtonProps = Omit<ComponentProps<typeof Button>, "variant"> & {
  variant?: WbButtonVariant;
};

/** Workbench button — maps product variants onto shadcn `Button`. */
export function WbButton({ variant = "default", className, ...props }: WbButtonProps) {
  return <Button variant={shadcnVariant[variant]} className={cn(className)} {...props} />;
}
