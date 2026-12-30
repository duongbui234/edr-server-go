import { CircleArrowUp, CircleCheck, CircleSlash, CircleX, Clock, Download, RotateCw, type LucideIcon } from "lucide-react";
import { machineTime, shortMoment, upgradeBlockedText, upgradeFailureText, upgradeStateLabels, type MachineDetail, type MachineUpgrade, type UpgradeState } from "./contracts";
import { DetailFields } from "./detail-fields";

// Mỗi trạng thái một icon riêng, nên màu không phải nguồn tin duy nhất. Trạng thái cùng nghĩa với policy thì cùng icon.
const icons: Readonly<Record<UpgradeState, LucideIcon>> = {
  on_target: CircleCheck, waiting: Clock, downloading: Download, restarting: RotateCw, failed: CircleX, higher: CircleArrowUp, unsupported: CircleSlash,
};
const colors: Readonly<Record<UpgradeState, string>> = {
  on_target: "bg-emerald-500/12",
  waiting: "bg-foreground/8",
  downloading: "bg-primary/12",
  restarting: "bg-primary/12",
  failed: "bg-destructive/8 text-destructive",
  higher: "bg-amber-500/15",
  unsupported: "bg-foreground/8",
};

// Trạng thái nâng cấp Agent của một Máy (06.21 mục 5.2), kèm lý do khi server chưa cho cài.
export function UpgradeBadge({ upgrade: { state, blocked } }: { upgrade: MachineUpgrade }) {
  const Icon = icons[state];
  return <>
    <span className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold whitespace-nowrap ${colors[state]}`}>
      <Icon aria-hidden="true" className="size-3.5 shrink-0" />{upgradeStateLabels[state]}</span>
    {blocked && <span className="mt-1 block text-xs text-muted-foreground">{upgradeBlockedText(blocked)}</span>}
  </>;
}

// Mục "Nâng cấp Agent" của ngăn chi tiết (06.21 mục 15): bản đang chạy, đích, trạng thái, giờ đổi và lý do.
export function MachineUpgradeSection({ detail: { agent_id, agent_version, upgrade } }: { detail: MachineDetail }) {
  if (!agent_id) return <p className="text-sm text-muted-foreground">Không còn bản cài nào để nâng cấp.</p>;
  if (!upgrade) return <p className="text-sm text-muted-foreground">Máy không có phiên bản Agent đích nên giữ bản đang chạy.</p>;
  const { state, target, reason, detail, changed_at, downgrade_confirmed_at } = upgrade;
  return <>
    <DetailFields fields={[
      ["Bản đang chạy", agent_version || "Chưa có"],
      ["Phiên bản đích", target],
      ["Trạng thái", <UpgradeBadge upgrade={upgrade} />],
      ["Đổi trạng thái lúc", machineTime(changed_at)],
    ]} />
    {state === "unsupported" && <p className="text-sm">Cần cài tay bản mới một lần.</p>}
    {state === "failed" && <p className="text-sm">Lý do: {upgradeFailureText(reason ?? "other")}.</p>}
    {state === "higher" && <p className="text-sm">{downgrade_confirmed_at
      ? `Hạ phiên bản đã xác nhận lúc ${shortMoment(downgrade_confirmed_at, new Date())}, chưa áp dụng cho Máy này.`
      : "Máy giữ bản đang chạy cho tới khi việc hạ phiên bản được xác nhận."}</p>}
    {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
    {detail && <div className="text-sm">
      <p className="text-xs text-muted-foreground">Agent giải thích</p>
      <p className="mt-0.5 whitespace-pre-line wrap-anywhere">{detail}</p>
    </div>}
  </>;
}
