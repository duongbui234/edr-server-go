import { severityLabels, statusLabels, type Alert } from "./contracts";

// Màu chấm của từng mức độ. Chữ luôn nói rõ mức độ, nên màu không phải nguồn tin duy nhất.
const severityDots: Readonly<Record<number, string>> = {
  2: "before:bg-slate-400", 3: "before:bg-amber-500", 4: "before:bg-orange-600", 5: "before:bg-red-600",
};

// Nhãn mức độ, dùng chung cho danh sách và chi tiết. Mức lạ hiện nguyên số để không bị che mất.
export function Severity({ id }: { id: number }) {
  return <span className={`inline-flex items-center gap-1.5 font-semibold whitespace-nowrap before:size-2 before:shrink-0 before:rounded-full ${severityDots[id] ?? "before:bg-current"}`}>
    {severityLabels[id] ?? `OCSF ${id}`}
  </span>;
}

// Nhãn trạng thái xử lý. Mới có nền màu chính để dễ thấy việc chưa ai nhận.
export function Status({ status }: { status: Alert["status"] }) {
  return <span className={`inline-block rounded-full px-2 py-1 text-xs font-semibold whitespace-nowrap ${status === "new" ? "bg-primary/12 text-primary" : "bg-foreground/8 text-foreground"}`}>
    {statusLabels[status]}
  </span>;
}
