import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { Link } from "react-router";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { connectionErrorMessages, integrationsSchema, siemHeadline, type SiemStatus, type SmtpStatus } from "../integrations/contracts";
import { IocSources } from "../integrations/ioc-sources";
import { dateTime, SiemResend } from "../integrations/siem-resend";
import { SiemSettings } from "../integrations/siem-settings";
import { smtpErrorText, smtpHeadline } from "../integrations/smtp-contracts";
import { SmtpSettings } from "../integrations/smtp-settings";

// Trang Tích hợp (06.22 mục 11, 26 và 42): một thẻ cho mỗi kết nối ra ngoài, SIEM và email, rồi mục Nguồn IoC.
// Cả ba vai trò mở được; phần cấu hình chỉ hiện cho Administrator.
export function IntegrationsPage() {
  // Bấm nút là người dùng đang thao tác, nên phiên được gia hạn; riêng việc tải trang thì không.
  const { signalActivity } = useSessionActivity();
  // Bộ đệm chỉ sống khi trang có phiên, để tình trạng của phiên trước không hiện lại. Không tự thử lại:
  // lỗi phải hiện ngay, người dùng bấm "Thử lại".
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}>
    {/* Bấm bằng chuột hay phím đều phát sự kiện click; gõ PEM hay chọn tệp phát change. Sự kiện nổi lên đây
        nên một chỗ này đủ cho cả trang. */}
    <div onClick={signalActivity} onChange={signalActivity}><IntegrationsStatus /></div>
  </QueryClientProvider>;
}

// Tải GET /integrations rồi hiện thẻ. Integration Service dừng thì API Gateway trả 503: trang nói không lấy
// được tình trạng và cho thử lại, các trang khác không bị ảnh hưởng.
function IntegrationsStatus() {
  const { request, session } = useAuth();
  const overview = useQuery({
    queryKey: ["integrations"], // Khoá duy nhất của QueryClient riêng của trang.
    // signal để huỷ GET đang chạy khi rời trang; phản hồi sai khuôn làm zod ném lỗi và hiện như lỗi tải.
    queryFn: async ({ signal }) => integrationsSchema.parse(await request<unknown>("/integrations", { signal })),
    // Tình trạng đổi mà không ai bấm gì, nên tự tải lại. Đang không nối được (gồm vài giây ngay sau khi bật),
    // đang không gửi được email hoặc đang gửi lại thì hỏi dày hơn, để thẻ không báo lỗi hay tiến độ cũ lâu. Tải lỗi thì dừng, chờ nút
    // "Thử lại".
    refetchInterval: (query) => query.state.status === "error" ? false
      : query.state.data?.siem.state === "reconnecting" || query.state.data?.siem.resend?.state === "running"
        || query.state.data?.smtp?.state === "reconnecting" ? 5_000
      : 30_000,
    refetchIntervalInBackground: false, // Tab ẩn thì không hỏi.
  });
  // Đang thử lại sau một lần lỗi thì TanStack Query quay về pending. Vẫn giữ khối báo lỗi, để nút "Thử lại"
  // không biến mất dưới tay người dùng bàn phím.
  const failed = overview.isError || (overview.isPending && overview.errorUpdateCount > 0);

  // Tải lại theo ý người dùng. Lấy được thì nút biến mất, nên đưa focus về tiêu đề trang thay vì mất focus.
  async function retry() {
    const result = await overview.refetch();
    if (result.isSuccess) document.getElementById("page-heading")?.focus();
  }

  return <>
    <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Tích hợp</h1>
      {/* Lối vào hai trang về email: thanh điều hướng đã đầy. Chỉ Administrator, vì hai trang mang địa chỉ người nhận. */}
      {session?.role === "administrator" && <div className="flex flex-wrap gap-2">
        <Link to="/email-rules" className={buttonVariants({ variant: "outline" })}>Quy tắc email</Link>
        <Link to="/email-history" className={buttonVariants({ variant: "outline" })}>Lịch sử email</Link>
      </div>}
    </div>
    {overview.isPending && !failed && <p role="status">Đang tải tình trạng tích hợp…</p>}
    {failed && <div className="grid max-w-xl justify-items-start gap-3">
      <FormAlert>Không lấy được tình trạng tích hợp.</FormAlert>
      {/* Không dùng disabled khi đang tải: nút bị khoá thì mất focus. */}
      <Button aria-busy={overview.isFetching} onClick={() => void retry()}>
        {overview.isFetching ? "Đang thử lại…" : "Thử lại"}
      </Button>
    </div>}
    {overview.isSuccess && <SiemCard siem={overview.data.siem} canResend={session?.role === "administrator"}
      onChanged={() => overview.refetch()} />}
    {/* null: Integration Service bản cũ hơn, chưa có gửi email, nên không có thẻ. */}
    {overview.isSuccess && overview.data.smtp && <EmailCard smtp={overview.data.smtp} />}
    {/* Theo data như phần cấu hình dưới: mục này có form của Administrator. */}
    {overview.data && <IocSources statuses={overview.data.ioc_sources} isAdmin={session?.role === "administrator"}
      onChanged={() => overview.refetch()} />}
    {/* Theo data chứ không theo isSuccess: lượt tải lại thẻ bị lỗi không được xoá form đang gõ. */}
    {overview.data && session?.role === "administrator" && <div className="mt-5 grid gap-5">
      <SiemSettings onSaved={() => void overview.refetch()} />
      {overview.data.smtp && <SmtpSettings onSaved={() => void overview.refetch()} />}
    </div>}
  </>;
}

// Một mốc giờ từ server, kèm giá trị máy đọc được.
function Time({ value }: { value: string }) {
  return <time dateTime={value}>{dateTime.format(new Date(value))}</time>;
}

// Số đếm viết theo kiểu Việt (1.234).
const countFormat = new Intl.NumberFormat("vi-VN");

// Thẻ của kết nối SIEM (06.22 mục 11): tình trạng, lần gửi cuối, lỗi gần nhất, số bản tin chờ và bản chờ cũ nhất.
function SiemCard({ siem, canResend, onChanged }: {
  // Tình trạng đã kiểm bằng zod, lấy từ siem của phản hồi.
  siem: SiemStatus;
  canResend: boolean; // Phiên là Administrator: có nút và form gửi lại.
  onChanged: () => Promise<unknown>; // Tải lại thẻ sau khi tạo hay huỷ một lần gửi lại.
}) {
  // Tên vùng là tiêu đề thẻ, để trình đọc màn hình và test tìm đúng thẻ khi Đợt 2, 3 thêm thẻ.
  const headingId = useId();
  // Đang hỏng: đang nối lại, hoặc đã nối lại mà đợt hỏng chưa hết.
  const broken = siem.state === "reconnecting" || siem.down_since !== null;
  // Lỗi gần nhất đọc thành câu; rỗng khi chưa lỗi lần nào. Đang hỏng thì nó là "Lý do", đã khoẻ thì chỉ là
  // chuyện đã qua, ghi cạnh giờ lỗi.
  const reason = siem.last_error_code
    ? connectionErrorMessages[siem.last_error_code] ?? `Lỗi kết nối (mã ${siem.last_error_code})`
    : "";
  // SIEM chưa khai hay đang tắt thì không bản nào chờ gửi, nên không hiện số 0 như thể đã gửi hết.
  const enabled = siem.state !== "not_configured" && siem.state !== "disabled";
  return <section aria-labelledby={headingId} className="max-w-xl rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">SIEM</h2>
    {/* role="status": trang tự tải lại, nên trình đọc màn hình được báo khi tình trạng đổi. */}
    <p role="status" className="mt-2 text-sm">{siemHeadline(siem)}</p>
    {siem.stale && <p className="mt-1 text-sm">
      Luồng gửi không còn cập nhật số liệu. Số bên dưới là của lần cập nhật cuối; cảnh báo có thể chưa tới SIEM.
    </p>}
    {(enabled || reason || siem.last_sent_at || siem.updated_at) && (
      <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm text-muted-foreground">
        {broken && reason && <><dt>Lý do</dt><dd>{reason}</dd></>}
        {siem.down_since && <><dt>Hỏng từ</dt><dd><Time value={siem.down_since} /></dd></>}
        {reason && siem.last_error_at && <><dt>Lỗi gần nhất</dt><dd>
          <Time value={siem.last_error_at} />
          {!broken && <span className="block">{reason}</span>}
        </dd></>}
        {siem.last_sent_at && <><dt>Gửi lần cuối</dt><dd><Time value={siem.last_sent_at} /></dd></>}
        {enabled && <><dt>Bản tin chờ</dt><dd>{countFormat.format(siem.pending_messages)}</dd></>}
        {siem.oldest_pending_at && <><dt>Chờ lâu nhất từ</dt><dd>
          <Time value={siem.oldest_pending_at} />
          {/* Dòng đã ghi mà SIEM chưa đóng sạch để xác nhận vẫn là phần chờ (06.22 mục 8). Không nói thì "0 bản
              tin chờ" đứng cạnh một mốc "chờ từ" đọc như mâu thuẫn. */}
          {siem.pending_messages === 0 && <span className="block">Đã gửi, SIEM chưa xác nhận</span>}
        </dd></>}
        {/* Luôn ghi giờ của số liệu: so với đồng hồ trình duyệt để đoán "đã cũ" thì lệch giờ sẽ đoán sai, nên
            việc đó do server làm và trả ở stale. */}
        {siem.updated_at && <><dt>Cập nhật lúc</dt><dd><Time value={siem.updated_at} /></dd></>}
      </dl>
    )}
    <SiemResend siem={siem} canResend={canResend} onChanged={onChanged} />
  </section>;
}

// Thẻ gửi email (06.22 mục 26): tình trạng, lỗi gần nhất, số thư chờ và số thư không gửi được. Không có địa chỉ
// hay cấu hình nào, vì cả ba vai trò đọc được.
function EmailCard({ smtp }: {
  smtp: SmtpStatus; // Tình trạng đã kiểm bằng zod, lấy từ smtp của phản hồi.
}) {
  const headingId = useId(); // Tên vùng là tiêu đề thẻ.
  const broken = smtp.state === "reconnecting"; // Đang không gửi được.
  const configured = smtp.state !== "not_configured"; // Chưa khai thì không có số liệu nào để liệt kê.
  // Lỗi gần nhất đọc thành câu; rỗng khi chưa lỗi lần nào. Đang hỏng thì nó là "Lý do".
  const reason = smtp.last_error_code ? smtpErrorText(smtp.last_error_code) : "";
  return <section aria-labelledby={headingId} className="mt-5 max-w-xl rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">Email</h2>
    {/* role="status": trang tự tải lại, nên trình đọc màn hình được báo khi tình trạng đổi. */}
    <p role="status" className="mt-2 text-sm">{smtpHeadline(smtp)}</p>
    {smtp.stale && <p className="mt-1 text-sm">Số bên dưới là của lần cập nhật cuối; email có thể chưa được gửi.</p>}
    {!configured && smtp.waiting_emails > 0 && <p className="mt-1 text-sm">
      {countFormat.format(smtp.waiting_emails)} thư đang chờ, sẽ bỏ sau 24 giờ.
    </p>}
    {configured && <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm text-muted-foreground">
      {broken && reason && <><dt>Lý do</dt><dd>{reason}</dd></>}
      {smtp.failing_since && <><dt>Hỏng từ</dt><dd><Time value={smtp.failing_since} /></dd></>}
      {reason && smtp.last_error_at && <><dt>Lỗi gần nhất</dt><dd>
        <Time value={smtp.last_error_at} />
        {!broken && <span className="block">{reason}</span>}
      </dd></>}
      {smtp.last_success_at && <><dt>Gửi lần cuối</dt><dd><Time value={smtp.last_success_at} /></dd></>}
      <dt>Thư đang chờ</dt><dd>{countFormat.format(smtp.waiting_emails)}</dd>
      {smtp.oldest_waiting_at && <><dt>Chờ lâu nhất từ</dt><dd><Time value={smtp.oldest_waiting_at} /></dd></>}
      <dt>Không gửi được trong 24 giờ</dt><dd>{countFormat.format(smtp.failed_24h)}</dd>
      {smtp.updated_at && <><dt>Cập nhật lúc</dt><dd><Time value={smtp.updated_at} /></dd></>}
    </dl>}
  </section>;
}
