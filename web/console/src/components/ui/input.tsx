import type { ComponentProps } from "react";
import { cn } from "./utils";

export function Input({ className, ...props }: ComponentProps<"input">) {
  return <input className={cn(
    "block min-h-10 w-full min-w-0 rounded-[7px] border border-input bg-card px-3 py-2 text-sm text-foreground aria-invalid:border-destructive disabled:opacity-60",
    className,
  )} {...props} />;
}
