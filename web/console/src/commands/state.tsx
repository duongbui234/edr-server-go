import {
  Ban, CircleCheck, CircleQuestionMark, CircleX, Clock, Inbox, LoaderCircle, Send, TimerOff, Unplug, type LucideIcon,
} from "lucide-react";
import { stateLabels, type CommandState } from "./contracts";

const neutral = "bg-foreground/8";
// Icon và nền của từng trạng thái. Mỗi trạng thái một icon riêng, nên màu không phải nguồn tin duy nhất.
const looks: Readonly<Record<CommandState, { icon: LucideIcon; className: string }>> = {
  pending: { icon: Clock, className: neutral },
  sent: { icon: Send, className: neutral },
  received: { icon: Inbox, className: neutral },
  running: { icon: LoaderCircle, className: "bg-primary/12 text-primary" },
  succeeded: { icon: CircleCheck, className: "bg-emerald-500/12" },
  failed: { icon: CircleX, className: "bg-destructive/8 text-destructive" },
  interrupted: { icon: Unplug, className: "bg-amber-500/15" },
  expired: { icon: TimerOff, className: neutral },
  cancelled: { icon: Ban, className: neutral },
  unknown: { icon: CircleQuestionMark, className: "bg-amber-500/15" },
};

// Nhãn trạng thái của một lệnh: icon và chữ.
export function CommandStateBadge({ state }: { state: CommandState }) {
  const { icon: Icon, className } = looks[state];
  return <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-sm font-semibold whitespace-nowrap ${className}`}>
    <Icon aria-hidden="true" className={`size-4 shrink-0 ${state === "running" ? "motion-safe:animate-spin" : ""}`} />
    {stateLabels[state]}
  </span>;
}
