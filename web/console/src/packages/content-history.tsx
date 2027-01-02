import { useInfiniteQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Link } from "react-router";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { machineHostname, shortMoment } from "../machines/contracts";
import {
  contentFailureText, contentLoadPageSchema, loadFilters, loadStateLabels, numberText, originText, releaseStageText, unsureText,
  type ContentRelease, type LoadFilter,
} from "./content-contracts";

const moment = (value: string | null) => value ? <time dateTime={value}>{shortMoment(value, new Date())}</time> : "—";

// Lịch sử các lần phát hành của một phiên bản, và danh sách Máy của lần đang chọn (06.20 mục 33).
export function ContentHistoryDialog({ version, name, releases, initial, more, onClose }: {
  version: string; // Phiên bản đang xem.
  name: string; // Tên gói đầy đủ, cho tiêu đề.
  releases: ContentRelease[]; // Các lần của phiên bản này, mới trước.
  initial?: { releaseID: string; filter: LoadFilter }; // Mở sẵn Máy của một lần, lọc sẵn: đường dẫn của dải cảnh báo.
  more?: () => void; // Còn lần cũ hơn chưa đọc.
  onClose: () => void;
}) {
  const headingId = useId();
  const [picked, setPicked] = useState(initial?.releaseID ?? ""); // release_id đang xem Máy; rỗng là chưa chọn.
  const release = releases.find((item) => item.release_id === picked);
  return <ModalDialog labelledBy={headingId} busy={false} onClose={onClose} className="w-full max-w-4xl space-y-3 text-sm">
    <h2 id={headingId} className="text-base font-bold wrap-anywhere">Lịch sử phát hành {name}</h2>
    <DetailTable label={`Các lần phát hành ${version}`} columns={["Bấm lúc", "Cách", "Người bấm", "Lý do", "Trạng thái", "Đã nạp", "Lỗi", "Máy"]}
      rows={releases.map((item) => {
        // Số Máy đếm theo bản đang được giao lúc này, nên lần đã kết thúc không có số.
        const counted = item.stage === "trial" || item.stage === "released";
        return {
          key: item.release_id,
          cells: [
            moment(item.started_at), originText(item.origin), item.started_by_name, item.reason ?? "—",
            <>{releaseStageText(item)}{item.bad && <span className="block text-muted-foreground">Đã đánh dấu lỗi{item.ended_note ? `: ${item.ended_note}` : ""}</span>}</>,
            counted ? `${numberText(item.loaded)}/${numberText(item.machines)}` : "—",
            counted ? numberText(item.failed) : "—",
            <Button variant="outline" aria-pressed={picked === item.release_id}
              aria-label={`Xem Máy của lần ${originText(item.origin)} lúc ${item.started_at ? shortMoment(item.started_at, new Date()) : "không rõ"}`}
              onClick={() => setPicked(item.release_id)}>Xem Máy</Button>,
          ],
        };
      })} />
    {more && <Button variant="outline" onClick={more}>Xem lần cũ hơn</Button>}
    {release && <ReleaseMachines key={release.release_id} release={release}
      filter={initial?.releaseID === release.release_id ? initial.filter : ""} />}
    <div className="flex justify-end"><Button variant="outline" onClick={onClose}>Đóng</Button></div>
  </ModalDialog>;
}

// Các Máy đã được phép nạp một lần phát hành, lọc theo trạng thái. Máy ngoài phạm vi của người xem chỉ có số.
function ReleaseMachines({ release, filter }: { release: ContentRelease; filter: LoadFilter }) {
  const { request } = useAuth();
  const filterId = useId();
  const [state, setState] = useState<LoadFilter>(filter);
  const loads = useInfiniteQuery({
    queryKey: ["content-releases", "machines", release.release_id, state],
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam, signal }) => {
      const params = new URLSearchParams();
      if (state) params.set("state", state);
      if (pageParam) params.set("cursor", pageParam);
      const suffix = params.size ? `?${params}` : "";
      return contentLoadPageSchema.parse(await request<unknown>(`/content-releases/${release.release_id}/machines${suffix}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  const items = loads.data?.pages.flatMap((page) => page.items) ?? [];
  const outside = loads.data?.pages[0]?.outside_scope ?? 0;
  return <div className="space-y-2">
    <FormField id={filterId} label="Lọc Máy">
      <select id={filterId} value={state} onChange={(event) => setState(event.target.value as LoadFilter)}
        className="min-h-10 w-full max-w-xs rounded-[7px] border border-input bg-card px-3 text-sm text-foreground">
        {loadFilters.map(([id, label]) => <option key={id} value={id}>{label}</option>)}
      </select>
    </FormField>
    {loads.isPending && <p role="status">Đang tải danh sách Máy…</p>}
    {loads.isError && <FormAlert>{apiErrorMessage(loads.error)}</FormAlert>}
    {loads.isSuccess && (items.length === 0 ? <p role="status">Không có Máy nào.</p>
      : <DetailTable label="Máy của lần phát hành" columns={["Máy", "Nhóm", "Tình trạng", "Lý do", "Lúc"]} rows={items.map((item) => ({
        key: `${item.machine_id}-${item.changed_at}-${item.gone}`,
        cells: [
          <>
            <Link className="text-primary underline" to={`/machines?machine_id=${item.machine_id}`}>{machineHostname(item.hostname)}</Link>
            {item.gone && <span className="block text-muted-foreground">Bản cài này đã gỡ, đã cài lại hoặc đã rời nhóm thử</span>}
          </>,
          item.group?.name ?? "—",
          <>
            {loadStateLabels[item.state]}
            {item.unsure_reason && <span className="block text-muted-foreground">{unsureText(item, new Date())}</span>}
            {item.crashes > 0 && item.unsure_reason !== "crashed"
              && <span className="block text-muted-foreground">Chết đột ngột {item.crashes} lần khi chạy bản này</span>}
            {item.quarantined_files > 0 && <span className="block text-muted-foreground">{numberText(item.quarantined_files)} tệp bị cách ly</span>}
          </>,
          item.failure ? <>
            {contentFailureText(item.failure)}
            {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
            {item.detail && <span className="mt-1 block whitespace-pre-line text-muted-foreground">Agent giải thích: {item.detail}</span>}
          </> : "—",
          moment(item.changed_at),
        ],
      }))} />)}
    {loads.hasNextPage && <Button variant="outline" disabled={loads.isFetchingNextPage} onClick={() => void loads.fetchNextPage()}>Tải thêm Máy</Button>}
    {outside > 0 && <p>Và {numberText(outside)} Máy ngoài phạm vi của bạn.</p>}
  </div>;
}
