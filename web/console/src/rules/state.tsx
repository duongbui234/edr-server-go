import { CircleAlert, CircleCheck, CircleSlash, Clock } from "lucide-react";
import { machineTime } from "../machines/contracts";
import { roughly, ruleState, type Rule, type RuleState } from "./contracts";

// Nền của dòng có vấn đề. Nhãn chữ và icon luôn nói rõ tình trạng, nên màu không phải nguồn tin duy nhất.
export const stateRowClasses: Readonly<Record<RuleState, string>> = {
  error: "bg-destructive/10", behind: "bg-amber-500/10", gaps: "", ok: "", idle: "",
};

// Tình trạng chạy của một luật, dùng chung cho danh sách và chi tiết. Mã lỗi, số đoạn và thời gian chưa quét đi
// kèm nhãn, để người xem không phải mở luật mới biết nó hỏng thế nào.
export function RuleStateBadge({ rule }: { rule: Pick<Rule, "mode" | "health"> }) {
  const state = ruleState(rule);
  const health = rule.health;
  const gaps = health?.open_gaps ? `${health.open_gaps} đoạn chưa quét` : "";
  return <span className="block">
    {state === "error" && <span className="flex items-center gap-1.5 font-semibold text-destructive">
      <CircleAlert aria-hidden="true" className="size-4 shrink-0" />Đang lỗi
    </span>}
    {state === "behind" && <span className="flex items-center gap-1.5 font-semibold">
      <Clock aria-hidden="true" className="size-4 shrink-0 text-amber-600" />Chậm lịch
    </span>}
    {state === "ok" && <span className="flex items-center gap-1.5 text-muted-foreground">
      <CircleCheck aria-hidden="true" className="size-4 shrink-0" />Bình thường
    </span>}
    {state === "idle" && <span className="flex items-center gap-1.5 text-muted-foreground">
      <CircleSlash aria-hidden="true" className="size-4 shrink-0" />Không quét
    </span>}
    {state === "error" && health && <span className="block text-xs">
      Lỗi liên tiếp: {health.failures}. {health.last_error}
    </span>}
    {state === "behind" && health?.scanned_to && <span className="block text-xs">Mới quét tới {machineTime(health.scanned_to)}</span>}
    {gaps && <span className={`block text-xs ${state === "gaps" ? "font-semibold" : ""}`}>{gaps}</span>}
    {/* 0 khi chỉ còn đoạn người dùng tự yêu cầu quét lại: dữ liệu đó đã được xét một lần. */}
    {Boolean(health?.unscanned_seconds) && <span className="block text-xs">
      Còn {roughly(health?.unscanned_seconds ?? 0)} chưa quét
    </span>}
  </span>;
}
