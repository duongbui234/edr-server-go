import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Undo2 } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Link } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { machineName } from "../commands/contracts";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { eventClasses, eventDetailPath, eventErrorMessage, processTreePath } from "../events/contracts";
import { machineHostname, machineTime } from "../machines/contracts";
import { useMachineOfAgent } from "../machines/of-agent";
import { useCanManageQuarantine } from "../quarantine/access";
import { RestoreDialog, type RestoreTarget } from "../quarantine/restore-dialog";
import {
  alertEventsSchema, alertMatchesSchema, dispositionLabel, hasRule, quarantinedDisposition, sourceStateLabels, type AlertDetail as Detail,
  type SampleEvent, type SourceEvent,
} from "./contracts";

// Dung sai khi so hạn lưu (giờ server) với đồng hồ của trình duyệt. Chỉ dùng lúc chưa đọc được nội dung: trong
// khoảng này nói "chưa đọc được", không kết luận dữ liệu đã hết hạn chỉ vì đồng hồ máy người xem chạy nhanh.
const expirySkewMs = 5 * 60_000;

// Ô "Nội dung": đọc được thì mở được, không thì nói đúng lý do. content vắng mặt khi chưa đọc được tuyến nội
// dung: lúc đó chỉ hạn lưu trong hồ sơ cho biết được gì thêm.
function content(row: SampleEvent, content: SourceEvent | undefined, pending: boolean): ReactNode {
  if (content?.event) {
    return <>
      <Link className="text-primary underline" to={eventDetailPath(row.event_id, row.time)}>
        Mở sự kiện {eventClasses[content.event.class_uid] ?? `OCSF ${content.event.class_uid}`}
      </Link>
      {/* Danh sách chỉ biết loại: mở cây từ đây cho sự kiện tiến trình, loại khác mở từ trang chi tiết. */}
      {content.event.class_uid === 1007 &&
        <Link className="block text-primary underline" to={processTreePath(row.event_id, row.time)}>Cây tiến trình</Link>}
    </>;
  }
  if (content) return sourceStateLabels[content.state];
  if (pending) return "Đang đọc…";
  return Date.parse(row.expires_at) <= Date.now() - expirySkewMs ? sourceStateLabels.expired : sourceStateLabels.unreadable;
}

// Đường dẫn sang tệp cách ly của một Máy. Cảnh báo chỉ biết bản cài nên phải hỏi thêm nó thuộc Máy nào; không tìm được thì
// dẫn tới trang Máy.
function QuarantineLink({ agentID, hostname }: { agentID: string; hostname: string }) {
  const machine = useMachineOfAgent(agentID, hostname);
  const name = machineName(hostname);
  if (machine.isPending) return <span className="block text-muted-foreground">Đang tìm {name}…</span>;
  return <Link className="block text-primary underline"
    to={machine.data ? `/machines?${new URLSearchParams({ machine_id: machine.data.machine_id })}` : "/machines"}>
    {machine.data ? `Xem tệp cách ly của ${name}` : `Mở trang Máy để xem tệp cách ly của ${name}`}</Link>;
}

// Việc làm được với tệp mà sự kiện nói Agent đã cách ly (LLD 9.4 mục 10): nút mở hộp khôi phục khi biết mã mục, còn lại dẫn
// sang trang Máy. Còn lại gồm Agent bản cũ không gửi mã mục, lần này chưa đọc được nội dung, và người chỉ được xem. Sự kiện
// không cách ly tệp nào thì không hiện gì.
function QuarantineAction({ row, content, hostname, onRestore }: {
  row: SampleEvent; content: SourceEvent | undefined; hostname: string; onRestore?: (target: RestoreTarget) => void;
}) {
  const itemID = content?.quarantine_item_id;
  if (itemID && onRestore) return <div className="mt-1.5">
    <Button variant="outline" onClick={() => onRestore({ agentID: row.agent_id, hostname, itemID, alertID: null, seenAt: row.time })}>
      <Undo2 aria-hidden="true" />Khôi phục tệp<span className="sr-only"> của {machineName(hostname)}, sự kiện {machineTime(row.time)}</span></Button>
  </div>;
  return itemID || row.disposition_id === quarantinedDisposition ? <QuarantineLink agentID={row.agent_id} hostname={hostname} /> : null;
}

// Bảng dùng chung cho sự kiện mẫu và "Xem tất cả". handled bật cột việc lớp bảo vệ trên máy đã làm. onRestore mở hộp khôi
// phục; vắng với người chỉ được xem.
function SourceTable({ label, rows, contents, pending, handled, hostnames, onRestore }: {
  label: string; rows: SampleEvent[]; contents: ReadonlyMap<string, SourceEvent>; pending: boolean; handled: boolean;
  hostnames: ReadonlyMap<string, string>; onRestore?: (target: RestoreTarget) => void;
}) {
  return <DetailTable label={label} columns={["Phát sinh lúc", "Máy", ...(handled ? ["Xử lý tại máy"] : []), "Nội dung", "ID sự kiện"]}
    rows={rows.map((row) => ({ key: row.event_id, cells: [
      machineTime(row.time), machineHostname(hostnames.get(row.agent_id) ?? ""),
      ...(handled ? [dispositionLabel(row.disposition_id)] : []),
      <>{content(row, contents.get(row.event_id), pending)}
        {!pending && <QuarantineAction row={row} content={contents.get(row.event_id)} hostname={hostnames.get(row.agent_id) ?? ""} onRestore={onRestore} />}</>,
      <code>{row.event_id}</code>,
    ] }))} />;
}

const byID = (items: SourceEvent[]) => new Map(items.map((item) => [item.event_id, item]));

// Mọi sự kiện của cảnh báo, lấy từ sổ khớp của Detection engine, 50 dòng một trang. Chỉ dựng khi người dùng
// bấm "Xem tất cả", vì mỗi trang là một lượt đọc kho có ghi kiểm toán.
function AllEvents({ alertID, hostnames, onRestore }: {
  alertID: string; hostnames: ReadonlyMap<string, string>; onRestore?: (target: RestoreTarget) => void;
}) {
  const { request } = useAuth();
  const list = useInfiniteQuery({
    queryKey: ["alert", alertID, "matches"],
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const query = pageParam ? `?${new URLSearchParams({ cursor: pageParam })}` : "";
      return alertMatchesSchema.parse(await request<unknown>(`/alerts/${alertID}/matches${query}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  const items = list.data?.pages.flatMap((page) => page.items) ?? [];
  return <section aria-labelledby="alert-all-events" className="space-y-3">
    <h3 id="alert-all-events" className="text-sm font-semibold">Tất cả sự kiện</h3>
    {list.isPending && <p role="status">Đang tải danh sách sự kiện…</p>}
    {list.isError && <div className="space-y-2">
      <FormAlert>{eventErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" onClick={() => void (items.length === 0 ? list.refetch() : list.fetchNextPage())}>Đọc lại danh sách</Button>
    </div>}
    {list.isSuccess && items.length === 0 && <p className="text-sm">Sổ khớp không còn sự kiện nào của cảnh báo này trong phạm vi của bạn.</p>}
    {items.length > 0 && <SourceTable label="Bảng tất cả sự kiện" rows={items} contents={byID(items)}
      pending={false} handled={false} hostnames={hostnames} onRestore={onRestore} />}
    {list.hasNextPage && !list.isError && <Button variant="outline" disabled={list.isFetchingNextPage}
      onClick={() => void list.fetchNextPage()}>{list.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}</Button>}
    {/* Sổ khớp dọn dòng một ngày sau khi sự kiện hết hạn, nên danh sách không phải toàn bộ lịch sử. */}
    <p className="text-sm text-muted-foreground">Sự kiện quá hạn lưu hơn một ngày được dọn khỏi danh sách này.</p>
  </section>;
}

// Sự kiện mẫu của cảnh báo, kèm tình trạng đọc và việc lớp bảo vệ trên máy đã làm với từng sự kiện. Không bày
// gì khi cảnh báo không có sự kiện nào, ví dụ cảnh báo về tài khoản quản trị. Hồ sơ giữ tối đa 50 mẫu tính
// trên mọi nhóm, nên người bị giới hạn nhóm có thể không thấy mẫu nào: cảnh báo có luật vẫn mời "Xem tất cả".
export function SampleEvents({ detail }: { detail: Detail }) {
  const { request } = useAuth();
  const [all, setAll] = useState(false);
  const canRestore = useCanManageQuarantine();
  const [restoring, setRestoring] = useState<RestoreTarget | null>(null); // Tệp của hộp khôi phục đang mở.
  const read = useQuery({
    // Mã của các mẫu nằm trong khoá: hồ sơ đổi mẫu sau khi đổi trạng thái thì đọc lại nội dung.
    queryKey: ["alert", detail.alert_id, "events", detail.events.map((event) => event.event_id).join()],
    enabled: detail.events.length > 0,
    queryFn: async ({ signal }) => alertEventsSchema.parse(await request<unknown>(`/alerts/${detail.alert_id}/events`, { signal })),
  });
  const sampled = detail.events.length > 0;
  if (!sampled && !(hasRule(detail) && detail.event_count > 0)) return null;
  // Telemetry không nói gì về việc xử lý: bày cột đó chỉ để toàn "Chưa biết". Phát hiện do Agent báo thì luôn
  // bày, vì "chưa biết" ở đó là thông tin người trực cần.
  const handled = detail.source === "endpoint" || detail.events.some((event) => event.disposition_id !== null);
  const hostnames = new Map(detail.agents.map((agent) => [agent.agent_id, agent.hostname]));
  const onRestore = canRestore ? (target: RestoreTarget) => setRestoring({ ...target, alertID: detail.alert_id }) : undefined;
  return <section aria-labelledby="alert-events" className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id="alert-events" className="text-base font-semibold">Sự kiện mẫu</h2>
    {read.isError && <div className="space-y-2">
      <FormAlert>{eventErrorMessage(read.error)}</FormAlert>
      <Button variant="outline" onClick={() => void read.refetch()}>Đọc lại sự kiện</Button>
    </div>}
    {sampled && <SourceTable label="Bảng sự kiện mẫu" rows={detail.events} contents={byID(read.data?.items ?? [])}
      pending={read.isFetching} handled={handled} hostnames={hostnames} onRestore={onRestore} />}
    {/* Cảnh báo chỉ giữ vài sự kiện mẫu; phải nói ra, nếu không bảng trông như đã đủ. */}
    {detail.event_count > detail.events.length && <>
      <p className="text-sm">{sampled ? `Hiện ${detail.events.length.toLocaleString("vi-VN")} sự kiện mẫu`
        : "Không có sự kiện mẫu nào trong phạm vi của bạn,"} trong {detail.event_count.toLocaleString("vi-VN")} lần.</p>
      {!all && <Button variant="outline" onClick={() => setAll(true)}>Xem tất cả</Button>}
      {all && <AllEvents alertID={detail.alert_id} hostnames={hostnames} onRestore={onRestore} />}
    </>}
    {restoring && <RestoreDialog target={restoring} onClose={() => setRestoring(null)} />}
  </section>;
}
