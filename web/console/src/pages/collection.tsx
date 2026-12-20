import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { Fragment, useId, useState } from "react";
import { z } from "zod";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";

const counts = z.string().regex(/^\d+$/);
const stageSchema = z.object({
  status: z.enum(["no_data", "degraded", "slow", "normal"]),
  pending: counts.optional(),
  // Byte payload các bản ghi chờ gửi tại Agent; chỉ chặng Agent (ticket 16).
  pending_payload_bytes: counts.optional(),
  oldest_age_ms: counts.optional(),
  destination_error_ms: counts.optional(),
  received_per_second: z.number().nonnegative().optional(),
  normalized_per_second: z.number().nonnegative().optional(),
  sampled_at: z.iso.datetime().optional(),
  delivery_failures: z.array(z.object({ error_code: z.string(), count: counts })).optional(),
  errors: z.array(z.object({ source_topic: z.string(), error_code: z.string(), count: counts })).optional(),
});
const responseSchema = z.object({
  agent: stageSchema,
  normalize: stageSchema.optional(),
  storage: stageSchema.optional(),
  dlq: stageSchema.optional(),
  receive_gaps: z.array(z.object({ kind: z.number(), gaps: counts, known_records: counts, unknown_gaps: counts })).nullable(),
});

type Stage = z.infer<typeof stageSchema>;

const stateLabels = {
  no_data: "Chưa có số liệu",
  degraded: "Suy giảm",
  slow: "Chậm",
  normal: "Bình thường",
};
const stateColors = {
  no_data: "bg-muted text-muted-foreground",
  degraded: "bg-red-500/15",
  slow: "bg-amber-500/20",
  normal: "bg-emerald-500/15",
};
const gapLabels: Record<number, string> = {
  1: "Agent khai báo đã bỏ dữ liệu",
  2: "Agent tạo lại hàng đợi",
  3: "Mốc nhận lùi, cần đối soát",
};
const integer = (value: string) => BigInt(value).toLocaleString("vi-VN");
const decimal = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 2 });
const seconds = (value: string) => `${decimal.format(Number(value) / 1000)} giây`;

// Bộ nhớ chỉ sống trong trang của phiên hiện tại; không hiện số cũ khi GET bị từ chối.
export function CollectionPage() {
  const [client] = useState(() => new QueryClient());
  return <QueryClientProvider client={client}><CollectionStatus /></QueryClientProvider>;
}

function CollectionStatus() {
  const { request } = useAuth();
  const status = useQuery({
    queryKey: ["collection"],
    queryFn: async ({ signal }) => responseSchema.parse(await request<unknown>("/collection/status", { signal })),
    retry: false,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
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
            {gapLabels[gap.kind]} · {integer(gap.gaps)} khoảng · {integer(gap.known_records)} bản ghi đã xác định
            {gap.unknown_gaps !== "0" && ` · ${integer(gap.unknown_gaps)} khoảng chưa biết số bản ghi`}
          </li>)}</ul>}
      </StageCard>
      {data.normalize && <StageCard title="Chuẩn hoá" unit="lô" stage={data.normalize} />}
      {data.storage && <StageCard title="Ghi kho" unit="sự kiện" stage={data.storage} />}
      {data.dlq && <StageCard title="DLQ" stage={data.dlq} />}
    </div>}
  </>;
}

function StageCard({ title, unit, stage, children }: {
  title: string;
  unit?: string;
  stage: Stage;
  children?: React.ReactNode;
}) {
  // Tên vùng là tiêu đề thẻ, để trình đọc màn hình và test tìm đúng chặng.
  const headingId = useId();
  return <section aria-labelledby={headingId} className="min-w-0 rounded-lg border border-border bg-card p-4">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h2 id={headingId} className="font-semibold">{title}</h2>
      <span className={`rounded-md px-2 py-1 text-sm ${stateColors[stage.status]}`}>{stateLabels[stage.status]}</span>
    </div>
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

function ErrorCount({ source_topic, error_code, count }: NonNullable<Stage["errors"]>[number]) {
  return <>
    <dt className="wrap-anywhere">{source_topic} · {error_code}</dt>
    <dd>{integer(count)} {error_code === "INVALID_RAW_ENVELOPE" ? "envelope" : "bản ghi"}</dd>
  </>;
}
