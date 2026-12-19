import { cva, type VariantProps } from "class-variance-authority";
import type { ComponentProps } from "react";
import { cn } from "./utils";

export const buttonVariants = cva(
  "inline-flex min-h-9 cursor-pointer items-center justify-center gap-2 whitespace-nowrap rounded-[7px] border px-3 text-sm font-semibold transition-colors disabled:cursor-default disabled:opacity-60 [&_svg]:size-4 [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        default: "border-transparent bg-[#155acb] text-white hover:bg-[#104aa9]",
        outline: "border-border bg-card text-foreground hover:border-primary",
        ghost: "border-transparent text-inherit hover:bg-current/10",
      },
    },
    defaultVariants: { variant: "default" },
  },
);

export function Button({
  className, variant, type = "button", ...props
}: ComponentProps<"button"> & VariantProps<typeof buttonVariants>) {
  return <button type={type} className={cn(buttonVariants({ variant }), className)} {...props} />;
}
