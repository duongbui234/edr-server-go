import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "./access";
import { matchListSchema, ruleErrorMessage, scanListSchema, type RuleDetail, type Scan } from "./contracts";

const dayChoices = [1, 2, 3, 4, 5, 6, 7]; // Một lượt thử đọc tối đa 7 ngày (06.16 mục 3.2).
const sampleColumns = ["Giờ phát sinh", "Thực thể", "Sự kiện"];
const selectClass = "rounded-lg border border-border bg-card px-3 py-2 text-sm";
const number = new Intl.NumberFormat("vi-VN");

// Phần khoảng đã xét, từ 0 tới 100. Làm tròn xuống để chỉ lượt đã đọc hết mới hiện 100.
function progress({ range_from, from, to }: Scan): number {
  const start = Date.parse(range_from ?? from);
  const length = Date.parse(to) - start;
  return length > 0 ? Math.floor((Date.parse(from) - start) / length * 100) : 100;
}

// Tình trạng của một lượt thử. skipped mà không có mã lỗi là người dùng huỷ.
function stateLabel({ state, last_error }: Scan): string {
  if (state === "active") return "Đang chạy";
  if (state === "done") return "Đã xong";
  return last_error ? `Dừng vì lỗi (${last_error})` : "Đã huỷ";
}

// Vài kết quả mẫu của lượt scan. Đọc lại khi số khớp đổi, để lượt đang chạy hiện dần.
function Samples({ scan }: { scan: Scan }) {
  const { request } = useAuth();
  const samples = useQuery({
    queryKey: ["scan-matches", scan.scan_id, scan.matches],
    queryFn: async ({ signal }) => matchListSchema.parse(await request<unknown>(`/scans/${scan.scan_id}/matches`, { signal })),
  });
  if (samples.isError) return <FormAlert>{ruleErrorMessage(samples.error)}</FormAlert>;
  if (!samples.data) return <p className="text-sm">Đang tải kết quả mẫu…</p>;
  // Người chỉ được cấp vài nhóm Máy có thể không thấy dòng nào dù luật có khớp.
  if (!samples.data.items.length) return <p className="text-sm">Không có kết quả mẫu nào trong nhóm Máy bạn được xem.</p>;
  return <>
    <h3 className="text-sm font-semibold">Kết quả mẫu</h3>
    <DetailTable label="Kết quả mẫu" columns={sampleColumns} rows={samples.data.items.map((match) => ({
      key: match.event_id,
      cells: [
        machineTime(match.event_time),
        <span className="wrap-anywhere">{match.entity}</span>,
        <Link className="text-primary underline" to={`/events/${match.event_id}`}>Mở sự kiện</Link>,
      ],
    }))} />
  </>;
}

// Tiến độ và kết quả của một lượt thử.
function Result({ scan }: { scan: Scan }) {
  const done = progress(scan);
  return <div className="space-y-3">
    <p className="text-sm">
      Phiên bản {scan.rule_version}, sự kiện lưu từ {machineTime(scan.range_from ?? scan.from)} đến {machineTime(scan.to)}.
    </p>
    <p role="status" className="text-sm font-semibold">{stateLabel(scan)}</p>
    <div className="flex flex-wrap items-center gap-3">
      <progress aria-label="Tiến độ lượt thử" max={100} value={done} className="w-64 accent-primary" />
      <span className="text-sm">Đã xét {done}%</span>
    </div>
    <dl className="grid gap-4 sm:grid-cols-2">
      {[["Cảnh báo dự kiến", scan.alerts], ["Số lần khớp", scan.matches]].map(([label, value]) => <div key={label}>
        <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
        <dd className="mt-1 text-lg font-semibold">{number.format(Number(value))}</dd>
      </div>)}
    </dl>
    {scan.partial && <p className="text-sm font-semibold">
      Chưa đủ: lượt thử không xét được hết kết quả trong khoảng này, nên số thật có thể cao hơn.
    </p>}
    {scan.matches > 0 ? <Samples scan={scan} />
      : scan.state === "done" && !scan.partial && <p className="text-sm">Không sự kiện nào khớp.</p>}
  </div>;
}

// Thử luật trên 1 đến 7 ngày sự kiện đã lưu, để biết nó sẽ báo bao nhiêu trước khi bật. Lượt thử chạy ở
// Detection engine; trang chỉ tạo, huỷ và hỏi tiến độ. Ai xem được luật thì xem được lượt thử gần nhất;
// Administrator và SOC Analyst mới bắt đầu và huỷ được.
export function PreviewSection({ rule }: { rule: RuleDetail }) {
  const { request } = useAuth();
  const client = useQueryClient();
  const canWrite = useCanWriteRules();
  const [days, setDays] = useState(1);
  // Chưa chọn thì theo phiên bản đang dùng, kể cả khi người khác vừa lưu bản mới trong lúc trang mở.
  const [picked, setVersion] = useState<number>();
  const version = picked ?? rule.version;
  const outcome = useRef<HTMLDivElement>(null); // Chỗ báo kết quả của lần bấm.
  const titleID = useId();
  const daysID = useId();
  const versionID = useId();

  const key = ["rule-scans", rule.rule_id];
  const scans = useQuery({
    queryKey: key,
    queryFn: async ({ signal }) => scanListSchema.parse(await request<unknown>(`/rules/${rule.rule_id}/scans`, { signal })),
    // Lượt đang chạy thì hỏi dày để tiến độ nhúc nhích; không thì như các trang khác.
    refetchInterval: (query) => query.state.data?.items.some((s) => s.kind === "preview" && s.state === "active") ? 2_000 : 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  // Server xếp việc chưa xong trước rồi mới nhất trước, nên lượt thử đầu tiên là lượt cần xem.
  const latest = scans.data?.items.find((s) => s.kind === "preview");
  const running = latest?.state === "active";

  // Trả Promise để nút còn khoá tới khi có danh sách mới.
  const reload = () => client.invalidateQueries({ queryKey: key });
  const start = useMutation({
    mutationFn: () => request<unknown>(`/rules/${rule.rule_id}/previews`, { method: "POST", body: { days, version } }),
    onSettled: reload,
  });
  const cancel = useMutation({
    mutationFn: (scanID: string) => request<unknown>(`/scans/${scanID}/cancel`, { method: "POST" }),
    onSettled: reload,
  });
  const failure = start.error ?? cancel.error;
  // Câu dùng chung cho mã này nói về việc bật luật.
  const failureText = failure instanceof ApiError && failure.code === "RULE_NOT_RUNNABLE"
    ? "Truy vấn của luật không chạy được nên không thử được. Hãy sửa luật trước."
    : failure && ruleErrorMessage(failure);
  const notice = start.isSuccess ? "Đã bắt đầu lượt thử." : cancel.isSuccess ? "Đã huỷ lượt thử." : "";

  // Nút vừa bấm bị khoá hoặc biến mất, nên đưa tiêu điểm tới lời báo.
  useEffect(() => {
    if (notice || failure) outcome.current?.focus();
  }, [notice, failure]);

  function submit(event: FormEvent) {
    event.preventDefault();
    cancel.reset(); // Lời báo của lần trước không còn đúng.
    start.mutate();
  }

  return <section aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id={titleID} className="text-base font-semibold">Thử trên dữ liệu cũ</h2>
    <p className="text-sm text-muted-foreground">
      Chạy luật trên sự kiện đã lưu để biết nó sẽ báo bao nhiêu trước khi bật. Không tạo cảnh báo.
    </p>
    {canWrite && <form className="flex flex-wrap items-end gap-3" onSubmit={submit}>
      <div className="flex flex-col gap-1">
        <label htmlFor={daysID} className="text-xs font-semibold text-muted-foreground">Số ngày dữ liệu cũ</label>
        <select id={daysID} className={selectClass} value={days} onChange={(event) => setDays(Number(event.target.value))}>
          {dayChoices.map((value) => <option key={value} value={value}>{value} ngày</option>)}
        </select>
      </div>
      {rule.versions.length > 1 && <div className="flex flex-col gap-1">
        <label htmlFor={versionID} className="text-xs font-semibold text-muted-foreground">Phiên bản thử</label>
        <select id={versionID} className={selectClass} value={version} onChange={(event) => setVersion(Number(event.target.value))}>
          {rule.versions.map((v) => <option key={v.version} value={v.version}>
            Phiên bản {v.version}{v.version === rule.version ? " (đang dùng)" : ""}
          </option>)}
        </select>
      </div>}
      <Button type="submit" variant="outline" disabled={running || start.isPending}>Bắt đầu thử</Button>
      {running && latest && <Button variant="outline" disabled={cancel.isPending} onClick={() => {
        start.reset(); // Như submit.
        cancel.mutate(latest.scan_id);
      }}>Huỷ lượt thử</Button>}
    </form>}
    <div ref={outcome} tabIndex={-1}>
      {failure ? <FormAlert>{failureText}</FormAlert> : notice && <FormNotice>{notice}</FormNotice>}
    </div>
    {scans.isError ? <FormAlert>{ruleErrorMessage(scans.error)}</FormAlert>
      : !scans.data ? <p className="text-sm">Đang tải lượt thử…</p>
        : latest ? <Result scan={latest} /> : <p className="text-sm">Chưa thử lần nào.</p>}
  </section>;
}
