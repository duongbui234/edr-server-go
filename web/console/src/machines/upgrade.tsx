import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CircleArrowUp, CircleCheck, CircleSlash, CircleX, Clock, Download, RotateCw, type LucideIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { ChangedNotice } from "../alerts/status";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import {
  machineTime, shortMoment, upgradeBlockedText, upgradeFailureText, upgradeRetryError, upgradeStateLabels,
  type MachineDetail, type MachineUpgrade, type UpgradeState,
} from "./contracts";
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

// Nút Thử lại (06.21 mục 9.4) và kết quả của lần bấm. Chỉ Administrator thấy nút (agents.retry_upgrade); nơi chặn thật là server.
//
// - machineID, agentID: Máy và bản cài hiện hành của nó.
// - upgrade:            việc nâng cấp đang hiện; version gửi lên là đích người dùng đang thấy, nên đích vừa đổi thì server từ chối.
function RetryUpgrade({ machineID, agentID, upgrade: { target, blocked, retryable } }: { machineID: string; agentID: string; upgrade: MachineUpgrade }) {
  const { request, session } = useAuth();
  const queryClient = useQueryClient();
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const alert = useRef<HTMLDivElement>(null);
  const retry = useMutation({
    mutationFn: () => request(`/machines/${machineID}/agents/${agentID}/retry-upgrade`, { method: "POST", body: { version: target } }),
    // Chờ đọc lại xong rồi mới coi là xong: nút còn khoá tới lúc trang biết Máy đã về Đang chờ, nên không bấm được lần thứ hai.
    // Bị từ chối cũng đọc lại, vì khi đó trang đang hiện điều đã cũ.
    onSettled: () => Promise.all((["list", "detail"] as const).map((view) => queryClient.invalidateQueries({ queryKey: ["machines", view] }))),
    onSuccess: () => setNotice({ text: `Đã cho Máy thử lại ${target}. Máy tải lại khi online.` }),
  });
  // Nút bị khoá lúc chờ nên mất tiêu điểm, và sau khi bị từ chối thì có thể không còn nút; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (retry.isError) alert.current?.focus();
  }, [retry.isError]);
  if (session?.role !== "administrator") return null;
  return <>
    {notice && !retryable && <ChangedNotice notice={notice} />}
    {retry.isError && <div ref={alert} tabIndex={-1}><FormAlert>{upgradeRetryError(retry.error)}</FormAlert></div>}
    {retryable && <>
      {blocked === "halted" && <p className="text-sm">Server đang ngừng phiên bản này. Bấm Thử lại thì chỉ Máy này tải lại.</p>}
      <Button variant="outline" disabled={retry.isPending} onClick={() => retry.mutate()}>
        {retry.isPending ? "Đang gửi…" : "Thử lại"}<span className="sr-only"> nâng cấp lên {target}</span></Button>
    </>}
  </>;
}

// Mục "Nâng cấp Agent" của ngăn chi tiết (06.21 mục 15): bản đang chạy, đích, trạng thái, giờ đổi, lý do và nút Thử lại.
export function MachineUpgradeSection({ detail: { machine_id, agent_id, agent_version, upgrade } }: { detail: MachineDetail }) {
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
    {/* key: sang bản cài khác hay đích khác thì bỏ lời báo của lần bấm trước. */}
    <RetryUpgrade key={`${agent_id}/${target}`} machineID={machine_id} agentID={agent_id} upgrade={upgrade} />
  </>;
}
