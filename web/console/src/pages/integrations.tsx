import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { connectionErrorMessages, integrationsSchema, siemStateLabels, type SiemStatus } from "../integrations/contracts";
import { dateTime, SiemResend } from "../integrations/siem-resend";
import { SiemSettings } from "../integrations/siem-settings";

// Trang Tích hợp (06.22 mục 11): một thẻ cho mỗi kết nối ra ngoài, nay chỉ có SIEM. Cả ba vai trò mở được;
// phần cấu hình chỉ hiện cho Administrator.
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
    // Tình trạng đổi mà không ai bấm gì, nên tự tải lại. Đang không nối được (gồm vài giây ngay sau khi bật)
    // hoặc đang gửi lại thì hỏi dày hơn, để thẻ không báo lỗi hay tiến độ cũ lâu. Tải lỗi thì dừng, chờ nút
    // "Thử lại".
    refetchInterval: (query) => query.state.status === "error" ? false
      : query.state.data?.siem.state === "reconnecting" || query.state.data?.siem.resend?.state === "running" ? 5_000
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
    <h1 id="page-heading" tabIndex={-1} className="page-title mb-5">Tích hợp</h1>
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
    {/* Theo data chứ không theo isSuccess: lượt tải lại thẻ bị lỗi không được xoá form đang gõ. */}
    {overview.data && session?.role === "administrator" && <div className="mt-5">
      <SiemSettings onSaved={() => void overview.refetch()} />
    </div>}
  </>;
}

// Một mốc giờ từ server, kèm giá trị máy đọc được.
function Time({ value }: { value: string }) {
  return <time dateTime={value}>{dateTime.format(new Date(value))}</time>;
}

// Thẻ của kết nối SIEM. Số bản tin chờ và tuổi bản chờ (06.22 mục 11) chưa hiện: server chưa đếm (phiếu 09).
function SiemCard({ siem, canResend, onChanged }: {
  // Tình trạng đã kiểm bằng zod, lấy từ siem của phản hồi.
  siem: SiemStatus;
  canResend: boolean; // Phiên là Administrator: có nút và form gửi lại.
  onChanged: () => Promise<unknown>; // Tải lại thẻ sau khi tạo hay huỷ một lần gửi lại.
}) {
  // Tên vùng là tiêu đề thẻ, để trình đọc màn hình và test tìm đúng thẻ khi Đợt 2, 3 thêm thẻ.
  const headingId = useId();
  // Lý do không nối được, đọc thành câu. Chỉ hiện khi đang lỗi: lỗi cũ không còn nghĩa khi đã nối lại.
  const problem = siem.state === "reconnecting" && siem.last_error_code
    ? connectionErrorMessages[siem.last_error_code] ?? `Lỗi kết nối (mã ${siem.last_error_code})`
    : "";
  return <section aria-labelledby={headingId} className="max-w-xl rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">SIEM</h2>
    {/* role="status": trang tự tải lại, nên trình đọc màn hình được báo khi tình trạng đổi. */}
    <p role="status" className="mt-2 text-sm">{siemStateLabels[siem.state]}</p>
    {(problem || siem.last_sent_at || siem.updated_at) && (
      <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm text-muted-foreground">
        {problem && <>
          <dt>Lý do</dt><dd>{problem}</dd>
          {siem.last_error_at && <><dt>Lỗi gần nhất</dt><dd><Time value={siem.last_error_at} /></dd></>}
        </>}
        {siem.last_sent_at && <><dt>Gửi lần cuối</dt><dd><Time value={siem.last_sent_at} /></dd></>}
        {/* Luôn ghi giờ của số liệu: so với đồng hồ trình duyệt để đoán "đã cũ" thì lệch giờ sẽ đoán sai. */}
        {siem.updated_at && <><dt>Cập nhật lúc</dt><dd><Time value={siem.updated_at} /></dd></>}
      </dl>
    )}
    <SiemResend siem={siem} canResend={canResend} onChanged={onChanged} />
  </section>;
}
