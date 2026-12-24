import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { useCanExport } from "../events/export-dialog";
import {
  exportErrorMessage, exportFailureMessage, exportListSchema, exportsKey, formatLabels, stateLabels, type ExportJob,
} from "../events/exports";
import { machineTime } from "../machines/contracts";

// Một việc đang chờ hay đang chạy thì trang còn phải hỏi lại.
const active = (job: ExportJob) => job.state === "queued" || job.state === "running";

// Danh sách việc xuất của người đang xem (LLD 9.9 mục 8). Trang tự hỏi lại; chỉ bấm tải mới gia hạn phiên.
function ExportList() {
  const { request } = useAuth();
  const { signalActivity } = useSessionActivity();
  const list = useQuery({
    queryKey: exportsKey,
    queryFn: async ({ signal }) => exportListSchema.parse(await request<unknown>("/events/exports", { signal })),
    // Có việc đang chạy thì hỏi dày để số sự kiện nhúc nhích.
    refetchInterval: (query) => query.state.data?.items.some(active) ? 2_000 : 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  if (list.isPending) return <p role="status">Đang tải tệp xuất…</p>;
  if (!list.data) {
    return <div className="space-y-2">
      <FormAlert>{exportErrorMessage(list.error)}</FormAlert>
      <Button variant="outline" onClick={() => void list.refetch()}>Thử lại</Button>
    </div>;
  }
  const items = list.data.items;
  if (items.length === 0) return <p role="status">Chưa có tệp xuất nào trong 24 giờ qua.</p>;
  return <>
    {list.isError && <FormAlert>{exportErrorMessage(list.error)}</FormAlert>}
    {/* Trình đọc màn hình chỉ đọc lại khi câu đổi. */}
    <p role="status" className="sr-only">Việc mới nhất: {stateLabels[items[0].state]}.</p>
    <DetailTable label="Danh sách tệp xuất"
      columns={["Tạo lúc", "Câu", "Khoảng giờ", "Định dạng", "Trạng thái", "Số sự kiện", "Hết hạn", "Tệp"]}
      rows={items.map((job) => ({ key: job.job_id, cells: [
        machineTime(job.created_at),
        job.query ? <code>{job.query}</code> : "Mọi sự kiện",
        <>{machineTime(job.from)} – {machineTime(job.to)}{job.time_basis === "received" && " (giờ nhận)"}</>,
        formatLabels[job.format],
        <>{stateLabels[job.state]}{job.state === "failed" && <span className="block text-destructive">{exportFailureMessage(job.reason)}</span>}</>,
        job.row_count.toLocaleString("vi-VN"),
        job.expires_at ? machineTime(job.expires_at) : "",
        // Liên kết thường để trình duyệt ghi thẳng ra đĩa; tệp tới khoảng 130 MB.
        job.state === "done" && <a className="text-primary underline" download href={`/api/v1/events/exports/${job.job_id}/file`}
          aria-label={`Tải tệp ${formatLabels[job.format]} tạo lúc ${machineTime(job.created_at)}`} onClick={signalActivity}>Tải tệp</a>,
      ] }))} />
  </>;
}

export function ExportsPage() {
  const canExport = useCanExport();
  const [client] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } }));
  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to="/events">Về trang Sự kiện</Link>
    <h1 id="page-heading" tabIndex={-1} className="page-title">Tệp xuất</h1>
    {canExport ? <QueryClientProvider client={client}><ExportList /></QueryClientProvider>
      : <FormAlert>Bạn không có quyền xuất tệp.</FormAlert>}
  </section>;
}
