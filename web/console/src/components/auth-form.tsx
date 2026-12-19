import { useState } from "react";
import type { ComponentProps, ReactNode } from "react";
import { AlertCircle, Eye, EyeOff } from "lucide-react";
import { Input } from "./ui/input";
import { cn } from "./ui/utils";

export function AuthCard({ title, subtitle, icon, children }: {
  title: string;
  subtitle: string;
  icon: ReactNode;
  children: ReactNode;
}) {
  return (
    <section aria-labelledby="page-heading" className="auth-card mx-auto w-full max-w-[410px] rounded-lg border border-border bg-card p-6 shadow-sm sm:p-7">
      <div aria-hidden="true" className="mb-4 flex size-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
        {icon}
      </div>
      <h1 id="page-heading" tabIndex={-1} className="page-title">{title}</h1>
      <p className="mt-1.5 text-sm text-muted-foreground">{subtitle}</p>
      {children}
    </section>
  );
}

export function FormAlert({ children }: { children: ReactNode }) {
  return <div role="alert" className="flex items-start gap-2 rounded-[7px] border border-destructive/25 bg-destructive/8 px-3 py-2.5 text-sm text-destructive">
    <AlertCircle aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
    {children}
  </div>;
}

export function FormNotice({ children }: { children: ReactNode }) {
  return <p role="status" className="rounded-[7px] bg-primary/8 px-3 py-2.5 text-sm text-primary">{children}</p>;
}

export function FormField({ id, label, error, children }: {
  id: string;
  label: string;
  error?: string;
  children: ReactNode;
}) {
  return <div className="grid gap-1.5">
    <label htmlFor={id} className="text-sm font-semibold">{label}</label>
    {children}
    {error && <p id={`${id}-error`} className="text-sm text-destructive">{error}</p>}
  </div>;
}

export function PasswordInput({ id, className, ...props }: ComponentProps<"input">) {
  const [visible, setVisible] = useState(false);
  return <div className="relative">
    <Input id={id} type={visible ? "text" : "password"} spellCheck={false} autoCapitalize="none" className={cn("pr-11", className)} {...props} />
    <button
      type="button"
      aria-label="Hiện mật khẩu"
      aria-pressed={visible}
      aria-controls={id}
      disabled={props.disabled}
      onClick={() => setVisible(!visible)}
      className="absolute inset-y-0 right-0 grid w-10 cursor-pointer place-items-center rounded-r-[7px] text-muted-foreground hover:text-primary disabled:cursor-default"
    >
      {visible ? <EyeOff aria-hidden="true" size={17} /> : <Eye aria-hidden="true" size={17} />}
    </button>
  </div>;
}
