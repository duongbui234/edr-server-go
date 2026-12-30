import { ShieldAlert, ShieldCheck, ShieldOff, ShieldQuestionMark, type LucideIcon } from "lucide-react";
import type { MachineDetail, MachineProtection } from "./contracts";
import { protectionStateLabels, protectionText } from "./protection-text";

// Mỗi trạng thái một icon riêng và luôn có chữ, nên màu không phải nguồn tin duy nhất.
const icons: Readonly<Record<MachineProtection["state"], LucideIcon>> = {
  on: ShieldCheck, off: ShieldOff, error: ShieldAlert, unknown: ShieldQuestionMark,
};
const colors: Readonly<Record<MachineProtection["state"], string>> = {
  on: "bg-emerald-500/12",
  off: "bg-destructive/8 text-destructive",
  error: "bg-destructive/8 text-destructive",
  unknown: "bg-foreground/8",
};

// Lớp bảo vệ của một Máy ở danh sách (LLD 9.4 mục 24).
export function ProtectionBadge({ state }: { state: MachineProtection["state"] }) {
  const Icon = icons[state];
  return <span className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold whitespace-nowrap ${colors[state]}`}>
    <Icon aria-hidden="true" className="size-3.5 shrink-0" />{protectionStateLabels[state]}</span>;
}

// Mục "Lớp bảo vệ" của ngăn chi tiết: một câu nói lúc này ra sao, hoặc lần cuối biết được, kèm lời của Agent. Đường dẫn tới
// cảnh báo của Máy đã có ở mục Tổng quan.
export function MachineProtectionSection({ detail: { agent_id, protection, connection, last_seen_at } }: { detail: MachineDetail }) {
  if (!agent_id) return <p className="text-sm text-muted-foreground">Không còn bản cài nào báo lớp bảo vệ.</p>;
  return <>
    <p className="text-sm">{protectionText(protection, { connection, lastSeen: last_seen_at }, new Date())}</p>
    {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
    {protection?.detail && <div className="text-sm">
      <p className="text-xs text-muted-foreground">Agent giải thích</p>
      <p className="mt-0.5 whitespace-pre-line wrap-anywhere">{protection.detail}</p>
    </div>}
  </>;
}
