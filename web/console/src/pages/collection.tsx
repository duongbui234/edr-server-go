import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { Fragment, useId, useState } from "react";
import { z } from "zod";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { receiveGapLabels } from "../machines/contracts";

// Số nguyên không âm 64 bit. API Gateway gửi uint64 dạng chuỗi thập phân theo Protobuf JSON,
// vì số JavaScript làm tròn từ 2^53; giữ chuỗi và chỉ đổi sang BigInt khi hiển thị.
const counts = z.string().regex(/^\d+$/);
// Một chặng của GET /collection/status (06.23 mục 3, LLD 9.1 mục 5.2). Trường nào vắng là chặng
// đó không có số đo ấy; trang chỉ hiện các trường có mặt.
const stageSchema = z.object({
  // Trạng thái theo ngưỡng cố định của LLD 9.1 mục 5.2; no_data khi Prometheus dừng hoặc số đo quá cũ.
  status: z.enum(["no_data", "degraded", "slow", "normal"]),
  // Số đơn vị đang chờ: bản ghi tại Agent, lô trên events.raw, sự kiện trên events.norm.
  pending: counts.optional(),
  // Byte payload các bản ghi chờ gửi tại Agent; chỉ chặng Agent (ticket 16).
  pending_payload_bytes: counts.optional(),
  // Tuổi của đơn vị chờ lâu nhất, mili giây; là căn cứ chính của ngưỡng Chậm và Suy giảm.
  oldest_age_ms: counts.optional(),
  // Thời gian đích ghi lỗi liên tục, mili giây; chỉ chặng Ghi kho khi ClickHouse từ chối ghi.
  destination_error_ms: counts.optional(),
  // Tốc độ nhận lô vào events.raw; chỉ chặng Chuẩn hoá.
  received_per_second: z.number().nonnegative().optional(),
  // Tốc độ ra sự kiện đã chuẩn hoá; chỉ chặng Chuẩn hoá.
  normalized_per_second: z.number().nonnegative().optional(),
  // Giờ lấy mẫu của số đo; giúp người đọc biết số đang hiện cũ tới đâu.
  sampled_at: z.iso.datetime().optional(),
  // Số lần giao tới đích hỏng theo mã lỗi; chỉ chặng Ghi kho.
  delivery_failures: z.array(z.object({ error_code: z.string(), count: counts })).optional(),
  // Số bản ghi vào DLQ theo topic nguồn và mã lỗi; chỉ chặng DLQ.
  errors: z.array(z.object({ source_topic: z.string(), error_code: z.string(), count: counts })).optional(),
  // Bản cài có Status quá 90 giây, đã ra khỏi tổng của chặng Agent (người dùng chốt 20/12/2026).
  // Hiện cả khi chặng là no_data, để người vận hành biết vì sao không còn bản cài nào được tính.
  stale_installations: counts.optional(),
});
// Toàn bộ phản hồi. Phiên giới hạn nhóm chỉ nhận chặng Agent, nên ba chặng còn lại có thể vắng.
const responseSchema = z.object({
  agent: stageSchema,
  normalize: stageSchema.optional(),
  storage: stageSchema.optional(),
  dlq: stageSchema.optional(),
  // Đếm khoảng thiếu theo loại. null: Agent Management không trả lời, khác với [] là không có khoảng.
  receive_gaps: z.array(z.object({ kind: z.literal([1, 2, 3]), gaps: counts, known_records: counts, unknown_gaps: counts })).nullable(),
});

// Một chặng sau khi đã kiểm bằng zod, dùng làm kiểu prop của thẻ.
type Stage = z.infer<typeof stageSchema>;

// Nhãn tiếng Việt của bốn trạng thái, theo GLOSSARY và LLD 9.1 mục 5.2.
const stateLabels = {
  no_data: "Chưa có số liệu",
  degraded: "Suy giảm",
  slow: "Chậm",
  normal: "Bình thường",
};
// Màu nền nhãn trạng thái; chữ vẫn nói rõ trạng thái nên màu không phải nguồn tin duy nhất.
const stateColors = {
  no_data: "bg-muted text-muted-foreground",
  degraded: "bg-red-500/15",
  slow: "bg-amber-500/20",
  normal: "bg-emerald-500/15",
};
// Hiện chuỗi số nguyên với dấu phân cách hàng nghìn kiểu Việt Nam, không làm tròn số lớn.
const integer = (value: string) => BigInt(value).toLocaleString("vi-VN");
// Định dạng số thực tối đa hai chữ số thập phân cho tốc độ và giây.
const decimal = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 2 });
// Đổi mili giây (chuỗi) sang giây để đọc; tuổi chờ đủ nhỏ để Number không mất chính xác.
const seconds = (value: string) => `${decimal.format(Number(value) / 1000)} giây`;

// Trang Tình trạng thu thập. Bộ nhớ chỉ sống trong trang của phiên hiện tại;
// không hiện số cũ khi GET bị từ chối.
export function CollectionPage() {
  const [client] = useState(() => new QueryClient());
  return <QueryClientProvider client={client}><CollectionStatus /></QueryClientProvider>;
}

// Tải GET /collection/status và hiện bốn chặng cùng khoảng thiếu. Lỗi API hiện thành thông báo,
// phản hồi sai hợp đồng làm zod ném lỗi và cũng hiện thành thông báo thay vì vẽ số sai.
function CollectionStatus() {
  const { request } = useAuth();
  const status = useQuery({
    // Khoá duy nhất của trang; mỗi trang có QueryClient riêng nên không lẫn với trang khác.
    queryKey: ["collection"],
    // signal để TanStack Query huỷ GET đang chạy khi rời trang hoặc có lượt mới hơn.
    queryFn: async ({ signal }) => responseSchema.parse(await request<unknown>("/collection/status", { signal })),
    // Không tự thử lại: lỗi 403 hay 429 phải hiện ngay, lượt làm mới 30 giây sau sẽ thử lại.
    retry: false,
    // Nhịp làm mới 30 giây của spec câu chuyện 52; Prometheus thu mỗi 15 giây nên nhanh hơn không có ích.
    refetchInterval: 30_000,
    // Dừng làm mới khi tab ẩn, để tab bị bỏ quên không chiếm ngân sách đọc của Event Search.
    refetchIntervalInBackground: false,
    // Tải lại ngay khi người dùng quay lại tab, vì số có thể đã cũ trong lúc tab ẩn.
    refetchOnWindowFocus: true,
    // Không tải lại khi mạng có lại; nhịp 30 giây đã đủ và tránh dồn lượt cùng lúc.
    refetchOnReconnect: false,
  });
  const data = status.isSuccess ? status.data : undefined;

  return <>
    <h1 id="page-heading" tabIndex={-1} className="page-title mb-5">Tình trạng thu thập</h1>
    {status.isPending && <p role="status">Đang tải tình trạng thu thập…</p>}
    {status.isError && <FormAlert>{apiErrorMessage(status.error)}</FormAlert>}
    {data && <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
      <StageCard title="Agent" unit="bản ghi" stage={data.agent}>
        <h3 className="mt-4 text-sm font-semibold">Khoảng thiếu dữ liệu</h3>
        {data.receive_gaps === null ? <p className="mt-1 text-sm">Chưa đọc được khoảng thiếu.</p>
          : data.receive_gaps.length === 0 ? <p className="mt-1 text-sm">Không có khoảng thiếu.</p>
          : <ul className="mt-1 space-y-1 text-sm">{data.receive_gaps.map((gap) => <li key={gap.kind}>
            {receiveGapLabels[gap.kind]} · {integer(gap.gaps)} khoảng · {integer(gap.known_records)} bản ghi đã xác định
            {gap.unknown_gaps !== "0" && ` · ${integer(gap.unknown_gaps)} khoảng chưa biết số bản ghi`}
          </li>)}</ul>}
      </StageCard>
      {data.normalize && <StageCard title="Chuẩn hoá" unit="lô" stage={data.normalize} />}
      {data.storage && <StageCard title="Ghi kho" unit="sự kiện" stage={data.storage} />}
      {data.dlq && <StageCard title="DLQ" stage={data.dlq} />}
    </div>}
  </>;
}

// Thẻ của một chặng: tên, nhãn trạng thái và các số đo có mặt.
function StageCard({ title, unit, stage, children }: {
  // Tên chặng, cũng là tên vùng (region) để trình đọc màn hình và test tìm thẻ.
  title: string;
  // Đơn vị của pending (bản ghi, lô, sự kiện); vắng thì chỉ hiện số.
  unit?: string;
  // Số đo của chặng đã kiểm bằng zod.
  stage: Stage;
  // Nội dung riêng của chặng, như khoảng thiếu của chặng Agent; hiện cả khi no_data.
  children?: React.ReactNode;
}) {
  // Tên vùng là tiêu đề thẻ, để trình đọc màn hình và test tìm đúng chặng.
  const headingId = useId();
  return <section aria-labelledby={headingId} className="min-w-0 rounded-lg border border-border bg-card p-4">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 id={headingId} className="font-semibold">{title}</h2>
      <span className={`rounded-md px-2 py-1 text-sm ${stateColors[stage.status]}`}>{stateLabels[stage.status]}</span>
    </div>
    {/* Nằm ngoài danh sách số đo vì vẫn có nghĩa khi chặng là no_data: mọi bản cài đã ngừng gửi Status. */}
    {stage.stale_installations !== undefined && <p className="mt-3 text-sm">
      Bản cài ngừng gửi Status quá 90 giây (không tính vào tổng): {integer(stage.stale_installations)}
    </p>}
    {stage.status !== "no_data" && <dl className="mt-3 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1 text-sm">
      {stage.pending !== undefined && <><dt>Đang chờ</dt><dd>{integer(stage.pending)} {unit}</dd></>}
      {stage.pending_payload_bytes !== undefined && <><dt>Byte payload chờ gửi</dt><dd>{integer(stage.pending_payload_bytes)} byte</dd></>}
      {stage.oldest_age_ms !== undefined && <><dt>Tuổi chờ lâu nhất</dt><dd>{seconds(stage.oldest_age_ms)}</dd></>}
      {stage.destination_error_ms !== undefined && <><dt>Đích lỗi liên tục</dt><dd>{seconds(stage.destination_error_ms)}</dd></>}
      {stage.received_per_second !== undefined && <><dt>Tốc độ nhận</dt><dd>{decimal.format(stage.received_per_second)} lô/giây</dd></>}
      {stage.normalized_per_second !== undefined && <><dt>Tốc độ chuẩn hoá</dt><dd>{decimal.format(stage.normalized_per_second)} sự kiện/giây</dd></>}
      {stage.delivery_failures?.map((failure) => <Fragment key={failure.error_code}>
        <dt>Lỗi giao tới đích · {failure.error_code}</dt><dd>{integer(failure.count)}</dd>
      </Fragment>)}
      {stage.sampled_at && <><dt>Cập nhật</dt><dd><time dateTime={stage.sampled_at}>{new Date(stage.sampled_at).toLocaleString("vi-VN")}</time></dd></>}
      {stage.errors?.map((error) => <ErrorCount key={`${error.source_topic}/${error.error_code}`} {...error} />)}
    </dl>}
    {children}
  </section>;
}

// Một dòng lỗi của chặng DLQ: topic nguồn, mã lỗi và số bản ghi. INVALID_RAW_ENVELOPE đếm theo
// envelope vì không giải mã được định danh hay số của lô nên không tách được bản ghi (06.4 mục 3);
// các mã khác đếm theo bản ghi.
function ErrorCount({ source_topic, error_code, count }: NonNullable<Stage["errors"]>[number]) {
  return <>
    <dt className="wrap-anywhere">{source_topic} · {error_code}</dt>
    <dd>{integer(count)} {error_code === "INVALID_RAW_ENVELOPE" ? "envelope" : "bản ghi"}</dd>
  </>;
}
