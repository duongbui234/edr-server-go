import { useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { machineHostname, machineTime } from "../machines/contracts";
import {
  alertCount, alertEntity, alertErrorMessage, alertIDSchema, dispositionLabel, nextStatuses, observableLabels, showsOldData, sinceClosed,
  sourceLabels, statusLabels, type AlertDetail as Detail, type GroupNames,
} from "./contracts";
import { Severity, Status } from "./labels";
import { AlertPulses } from "./pulses";
import { alertDetailQuery } from "./queries";
import { ChangedNotice, StatusForm, useCanChangeStatus } from "./status";

// Sự kiện mẫu của cảnh báo, kèm việc lớp bảo vệ trên máy đã làm với từng sự kiện. Không có gì để bày khi
// cảnh báo không có sự kiện trong phạm vi người xem, ví dụ cảnh báo về tài khoản quản trị.
function SampleEvents({ detail }: { detail: Detail }) {
  if (detail.events.length === 0) return null;
  // Telemetry không nói gì về việc xử lý: bày cột đó chỉ để toàn "Chưa biết". Phát hiện do Agent báo thì luôn
  // bày, vì "chưa biết" ở đó là thông tin người trực cần.
  const handled = detail.source === "endpoint" || detail.events.some((event) => event.disposition_id !== null);
  const hostnames = new Map(detail.agents.map((agent) => [agent.agent_id, agent.hostname]));
  return <section aria-labelledby="alert-events" className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id="alert-events" className="text-base font-semibold">Sự kiện mẫu</h2>
    <DetailTable label="Bảng sự kiện mẫu" columns={["Phát sinh lúc", "Máy", ...(handled ? ["Xử lý tại máy"] : []), "ID sự kiện"]}
      rows={detail.events.map((event) => ({ key: event.event_id, cells: [
        machineTime(event.time), machineHostname(hostnames.get(event.agent_id) ?? ""),
        ...(handled ? [dispositionLabel(event.disposition_id)] : []), <code>{event.event_id}</code>,
      ] }))} />
    {/* Cảnh báo chỉ giữ vài sự kiện mẫu; phải nói ra, nếu không bảng trông như đã đủ. */}
    {detail.event_count > detail.events.length && <p className="text-sm">Hiện {detail.events.length.toLocaleString("vi-VN")} sự kiện mẫu
      trong {detail.event_count.toLocaleString("vi-VN")} lần.</p>}
  </section>;
}

// Hồ sơ đã đọc được: tóm tắt, biểu mẫu đổi trạng thái, lịch sử, nhịp xuất hiện, Máy và đối tượng. Mọi giá
// trị do Agent khai đều hiện dưới dạng chữ. actions là phần ghi, không có với người chỉ được xem.
function AlertRecord({ detail, groups, actions }: { detail: Detail; groups: GroupNames; actions: ReactNode }) {
  const entity = alertEntity(detail, groups);
  const closed = sinceClosed(detail);
  const fields: [string, ReactNode][] = [
    ["Mức độ", <Severity id={detail.severity_id} />],
    ["Điểm rủi ro", detail.risk_score],
    ["Trạng thái", <><Status status={detail.status} />{closed && <span className="block text-xs">{closed}</span>}</>],
    ["Thực thể", <>{entity.value}<span className="block text-xs text-muted-foreground">{entity.label}</span>
      {/* Cảnh báo "Tình trạng phát hiện" về một luật ghi ID luật đang lỗi làm thực thể; rule_id của nó là
          luật tình trạng, mở ra không giúp gì. Loại cảnh báo "Hệ thống" khác không dùng trường này. */}
      {detail.source === "system" && detail.entity_fields.join() === "edr.rule_id" &&
        <Link className="block text-primary underline" to={`/rules/${detail.entity_value}`}>Mở luật đang gặp sự cố</Link>}</>],
    ["Số lần", alertCount(detail.event_count, detail.partial)],
    ["Lần đầu", machineTime(detail.first_seen_at)],
    ["Lần cuối", machineTime(detail.last_seen_at)],
    ["Nhận gần nhất", machineTime(detail.last_received_at)],
    ["Nơi phát hiện", sourceLabels[detail.source]],
    ["MITRE ATT&CK", detail.attack.join(", ") || "Không có"],
    ["ID luật", <><code>{detail.rule_id}</code> · phiên bản {detail.rule_version}
      {/* Chỉ cảnh báo do một luật quét kho sinh ra mới có luật trên trang Luật. Cảnh báo "Hệ thống" về Agent
          hay tài khoản mang ID cố định của một loại cảnh báo nằm trong mã, mở ra sẽ không thấy gì. Riêng
          "Can thiệp Agent" là nguồn "Hệ thống" mà có luật, nhận ra qua trường gộp của nó. */}
      {(detail.source === "rule" || detail.source === "endpoint" || detail.entity_fields.includes("edr.tamper_type")) &&
        <Link className="block text-primary underline" to={`/rules/${detail.rule_id}`}>Mở luật này</Link>}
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
    {actions}
    <SampleEvents detail={detail} />
    <section aria-labelledby="alert-history" className="space-y-3 rounded-lg border border-border bg-card p-4">
      <h2 id="alert-history" className="text-base font-semibold">Lịch sử trạng thái</h2>
      {detail.history.length === 0 ? <p className="text-sm">Chưa ai đổi trạng thái.</p>
        : <DetailTable label="Bảng lịch sử" columns={["Lúc", "Người đổi", "Chuyển", "Lý do"]}
          rows={detail.history.map((entry, index) => ({ key: `${detail.history.length - index}`, cells: [
            machineTime(entry.changed_at), entry.changed_by, `${statusLabels[entry.from]} → ${statusLabels[entry.to]}`,
            entry.reason || "Không ghi",
          ] }))} />}
    </section>
    <AlertPulses pulses={detail.pulses} />
    <section aria-labelledby="alert-machines" className="space-y-3 rounded-lg border border-border bg-card p-4">
      <h2 id="alert-machines" className="text-base font-semibold">Máy</h2>
      {detail.agents.length > 0 && <DetailTable label="Bảng các bản cài"
        columns={["Tên Máy", "Nhóm", "ID bản cài", "IP kết nối", "Lần thấy cuối"]}
        rows={detail.agents.map((agent) => ({ key: agent.agent_id, cells: [
          machineHostname(agent.hostname), groups.get(agent.group_id) ?? (agent.group_id || "Chưa biết"),
          <code>{agent.agent_id}</code>,
          // null: lần này không đọc được; rỗng: máy chủ chưa biết IP của bản cài.
          agent.connection_ip === null ? "Chưa đọc được" : agent.connection_ip || "Chưa biết",
          machineTime(agent.last_seen_at),
        ] }))} />}
      {/* Nói rõ IP này từ đâu ra, để không ai đọc nó như IP trong mạng nội bộ của Máy. */}
      {detail.agents.length > 0 && <p className="text-sm text-muted-foreground">IP kết nối là địa chỉ máy chủ thấy ở đường nối
        gần nhất. Máy đứng sau NAT thì đây là IP của NAT.</p>}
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
  const detail = useQuery({ ...alertDetailQuery(request, alertID), enabled: valid });
  const record = showsOldData(detail.error) ? detail.data : undefined;
  const canChange = useCanChangeStatus();
  const [notice, setNotice] = useState<{ text: string } | null>(null);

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
      {notice && <ChangedNotice notice={notice} />}
      {record && <AlertRecord detail={record} groups={groups} actions={canChange && <StatusForm heading="Đổi trạng thái"
        targets={[{ alert_id: record.alert_id, status_seq: record.status_seq, label: record.title }]}
        options={nextStatuses(record.status)}
        onSend={() => setNotice(null)}
        onChanged={(_, status) => {
          setNotice({ text: `Đã chuyển 1 cảnh báo sang ${statusLabels[status]}.` });
          void detail.refetch(); // Trạng thái, số thứ tự và lịch sử mới.
        }}
        onRefused={() => void detail.refetch()} />} />}
    </>}
  </section>;
}
