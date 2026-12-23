import { useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import type { ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineHostname, machineTime } from "../machines/contracts";
import {
  alertCount, alertDetailSchema, alertEntity, alertErrorMessage, alertIDSchema, observableLabels, showsOldData, sourceLabels,
  type AlertDetail as Detail, type GroupNames,
} from "./contracts";
import { Severity, Status } from "./labels";
import { AlertPulses } from "./pulses";

// Bảng của một phần chi tiết. Khung cuộn nhận tiêu điểm để cuộn được bằng bàn phím, vì cảnh báo lớn nhất
// có 1.000 Máy.
function DetailTable({ label, columns, rows }: { label: string; columns: string[]; rows: { key: string; cells: ReactNode[] }[] }) {
  return <div role="group" aria-label={label} tabIndex={0} className="max-h-96 overflow-auto rounded-lg border border-border">
    <table className="w-full min-w-[36rem] text-left text-sm">
      <thead className="sticky top-0 bg-muted text-muted-foreground"><tr>
        {columns.map((column) => <th key={column} scope="col" className="px-3 py-2 text-xs font-semibold">{column}</th>)}
      </tr></thead>
      <tbody>{rows.map(({ key, cells }) => <tr key={key} className="border-t border-border align-top">
        {cells.map((cell, index) => <td key={columns[index]} className="px-3 py-2 wrap-anywhere">{cell}</td>)}
      </tr>)}</tbody>
    </table>
  </div>;
}

// Hồ sơ đã đọc được: tóm tắt, nhịp xuất hiện, Máy và đối tượng. Mọi giá trị do Agent khai đều hiện dưới
// dạng chữ.
function AlertRecord({ detail, groups }: { detail: Detail; groups: GroupNames }) {
  const entity = alertEntity(detail, groups);
  const fields: [string, ReactNode][] = [
    ["Mức độ", <Severity id={detail.severity_id} />],
    ["Điểm rủi ro", detail.risk_score],
    ["Trạng thái", <Status status={detail.status} />],
    ["Thực thể", <>{entity.value}<span className="block text-xs text-muted-foreground">{entity.label}</span></>],
    ["Số lần", alertCount(detail.event_count, detail.partial)],
    ["Lần đầu", machineTime(detail.first_seen_at)],
    ["Lần cuối", machineTime(detail.last_seen_at)],
    ["Nhận gần nhất", machineTime(detail.last_received_at)],
    ["Nơi phát hiện", sourceLabels[detail.source]],
    ["MITRE ATT&CK", detail.attack.join(", ") || "Không có"],
    ["ID luật", <><code>{detail.rule_id}</code> · phiên bản {detail.rule_version}
      <Link className="block text-primary underline" to={`/alerts?${new URLSearchParams({ rule_id: detail.rule_id, status: "all" })}`}>
        Cảnh báo cùng luật này</Link></>],
    ["ID cảnh báo", <code>{detail.alert_id}</code>],
  ];
  return <>
    <section aria-labelledby="alert-title" className="space-y-4 rounded-lg border border-border bg-card p-4">
      <h2 id="alert-title" className="text-lg font-semibold wrap-anywhere">{detail.title}</h2>
      {detail.description && <p className="text-sm whitespace-pre-line wrap-anywhere">{detail.description}</p>}
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {fields.map(([label, value]) => <div key={label} className="min-w-0">
          <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
          <dd className="mt-1 text-sm wrap-anywhere">{value}</dd>
        </div>)}
      </dl>
    </section>
    <AlertPulses pulses={detail.pulses} />
    <section aria-labelledby="alert-machines" className="space-y-3 rounded-lg border border-border bg-card p-4">
      <h2 id="alert-machines" className="text-base font-semibold">Máy</h2>
      {detail.agents.length > 0 && <DetailTable label="Bảng các bản cài" columns={["Tên Máy", "Nhóm", "ID bản cài", "Lần thấy cuối"]}
        rows={detail.agents.map((agent) => ({ key: agent.agent_id, cells: [
          machineHostname(agent.hostname), groups.get(agent.group_id) ?? (agent.group_id || "Chưa biết"),
          <code>{agent.agent_id}</code>, machineTime(agent.last_seen_at),
        ] }))} />}
      {detail.agents.length === 0 && !detail.agents_outside_scope && <p className="text-sm">Cảnh báo không gắn với Máy nào.</p>}
      {/* API trả tối đa 1.000 bản cài; phải nói ra, nếu không bảng trông như đã đủ. */}
      {detail.agent_count > detail.agents.length && <p className="text-sm">Hiện {detail.agents.length.toLocaleString("vi-VN")} Máy thấy gần nhất
        trong {detail.agent_count.toLocaleString("vi-VN")} Máy.</p>}
      {detail.agents_outside_scope && <p className="text-sm">Còn Máy ngoài phạm vi của bạn. Số lần ở trên tính cả các Máy đó.</p>}
    </section>
    <section aria-labelledby="alert-observables" className="space-y-3 rounded-lg border border-border bg-card p-4">
      <h2 id="alert-observables" className="text-base font-semibold">Đối tượng</h2>
      {detail.observables.length === 0 ? <p className="text-sm">Không có đối tượng nào.</p>
        : <DetailTable label="Bảng đối tượng" columns={["Loại", "Giá trị", "Trường"]}
          rows={detail.observables.map((item) => ({ key: `${item.type_id}/${item.name}/${item.value}`, cells: [
            observableLabels[item.type_id] ?? `OCSF ${item.type_id}`, <code>{item.value}</code>, <code>{item.name}</code>,
          ] }))} />}
    </section>
  </>;
}

// Trang chi tiết mở theo ID trên URL, nên backend kiểm quyền cả khi người dùng dán đường dẫn. Không tự
// làm mới: mỗi lần hỏi một ID không thấy được đều ghi một dòng kiểm toán.
export function AlertDetail({ alertID, groups }: { alertID: string; groups: GroupNames }) {
  const { request } = useAuth();
  const [params] = useSearchParams();
  const valid = alertIDSchema.safeParse(alertID).success;
  const detail = useQuery({
    queryKey: ["alert", alertID],
    enabled: valid,
    queryFn: async ({ signal }) => {
      const item = alertDetailSchema.parse(await request<unknown>(`/alerts/${alertID}`, { signal }));
      if (item.alert_id !== alertID) throw new Error("Chi tiết trả về sai ID cảnh báo.");
      return item;
    },
  });
  const record = showsOldData(detail.error) ? detail.data : undefined;

  // Nút Thử lại biến mất khi đọc được, nên đưa tiêu điểm về tiêu đề trước.
  function retry() {
    document.getElementById("page-heading")?.focus({ preventScroll: true });
    void detail.refetch();
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to={{ pathname: "/alerts", search: params.toString() }}>Về danh sách cảnh báo</Link>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Chi tiết cảnh báo</h1>
      {record && <Button variant="outline" onClick={() => void detail.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>}
    </div>
    {!valid ? <FormAlert>Mã cảnh báo không hợp lệ.</FormAlert> : <>
      {detail.isPending && <p role="status">Đang tải chi tiết cảnh báo…</p>}
      {detail.isError && <div className="space-y-2">
        <FormAlert>{alertErrorMessage(detail.error)}</FormAlert>
        {!record && <Button variant="outline" onClick={retry}>Thử lại</Button>}
      </div>}
      {record && <AlertRecord detail={record} groups={groups} />}
    </>}
  </section>;
}
