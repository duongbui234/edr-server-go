import { CircleArrowUp, CircleCheck, CircleDashed, CircleHelp, CircleSlash, CircleX, Clock, TriangleAlert, type LucideIcon } from "lucide-react";
import { contentFailureText } from "../packages/content-contracts";
import { contentStateLabels, machineTime, type ContentState, type MachineContent, type MachineDetail } from "./contracts";
import { DetailFields } from "./detail-fields";

// Mỗi trạng thái một icon riêng, nên màu không phải nguồn tin duy nhất.
const icons: Readonly<Record<ContentState, LucideIcon>> = {
  current: CircleCheck, ahead: CircleArrowUp, behind: Clock, withdrawn: TriangleAlert, failed: CircleX, unsupported: CircleSlash,
  unknown: CircleHelp, none: CircleDashed,
};
const colors: Readonly<Record<ContentState, string>> = {
  current: "bg-emerald-500/12",
  ahead: "bg-primary/12",
  behind: "bg-foreground/8",
  withdrawn: "bg-amber-500/15",
  failed: "bg-destructive/8 text-destructive",
  unsupported: "bg-foreground/8",
  unknown: "bg-foreground/8",
  none: "bg-foreground/8",
};

// Trạng thái bộ nhận diện của một Máy so với bản đang phát hành (06.20 mục 28).
function ContentBadge({ state }: { state: ContentState }) {
  const Icon = icons[state];
  return <span className={`inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold ${colors[state]}`}>
    <Icon aria-hidden="true" className="size-3.5 shrink-0" />{contentStateLabels[state]}</span>;
}

// Ô "Bộ nhận diện" của danh sách Máy: bản Máy báo đang chạy, rồi trạng thái.
export function ContentCell({ content: { version, state } }: { content: MachineContent }) {
  return <>
    {version && <span className="block">{version}</span>}
    <ContentBadge state={state} />
  </>;
}

// Mục "Bộ nhận diện" của ngăn chi tiết (06.20 mục 33): bản đang chạy, bản để so, trạng thái, lý do lỗi, giờ báo gần nhất.
export function MachineContentSection({ detail: { agent_id, content } }: { detail: MachineDetail }) {
  if (!agent_id) return <p className="text-sm text-muted-foreground">Không còn bản cài nào để nạp bộ nhận diện.</p>;
  if (!content) return <p className="text-sm text-muted-foreground">Chưa biết.</p>; // Server bản cũ hơn trang.
  const { version, state, expected, failure, detail, in_trial, reported_at } = content;
  return <>
    <DetailFields fields={[
      ["Bản đang chạy", version ?? (reported_at ? "Chưa có" : "Chưa biết")],
      ["Bản để so", expected ?? "Chưa phát hành"],
      ["Trạng thái", <ContentBadge state={state} />],
      ["Máy báo lúc", machineTime(reported_at)],
    ]} />
    {in_trial && <p className="text-sm">Máy đang được giao bản đang thử.</p>}
    {failure && <p className="text-sm">Lý do: {contentFailureText(failure)}.</p>}
    {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
    {detail && <div className="text-sm">
      <p className="text-xs text-muted-foreground">Agent giải thích</p>
      <p className="mt-0.5 whitespace-pre-line wrap-anywhere">{detail}</p>
    </div>}
  </>;
}
