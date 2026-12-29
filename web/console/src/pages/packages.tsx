import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useId, useState } from "react";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button } from "../components/ui/button";
import {
  keyNotices, noKeysText, packageKindLabels, packageKinds, packageStateText, packageStoreSchema, sizeText,
  type PackageKind, type PackageStore, type StoredPackage, type TrustedKeys,
} from "../packages/contracts";

const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

// Trang Gói cập nhật (06.20 mục 12): phiên bản EDR Server, chỗ trống của kho, và gói đang có theo ba loại. Cả ba vai
// trò xem được. Bản này chỉ đọc: nhập và xoá gói là phần sau.
export function PackagesPage() {
  // Bấm nút là người dùng đang thao tác, nên phiên được gia hạn; riêng việc tải trang thì không.
  const { signalActivity } = useSessionActivity();
  // Bộ đệm chỉ sống khi trang có phiên, để kho của phiên trước không hiện lại. Không tự thử lại: lỗi phải hiện ngay,
  // người dùng bấm "Thử lại".
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}>
    <div onClick={signalActivity}><PackageStoreView /></div>
  </QueryClientProvider>;
}

// Tải GET /packages rồi hiện kho. Update Service dừng thì API Gateway trả 503: trang nói tạm thời không dùng được và
// cho thử lại, các trang khác không bị ảnh hưởng.
function PackageStoreView() {
  const { request } = useAuth();
  const store = useQuery({
    queryKey: ["packages"], // Khoá duy nhất của QueryClient riêng của trang.
    // signal để huỷ GET đang chạy khi rời trang; phản hồi sai khuôn làm zod ném lỗi và hiện như lỗi tải.
    queryFn: async ({ signal }) => packageStoreSchema.parse(await request<unknown>("/packages", { signal })),
  });
  // Đang thử lại sau một lần lỗi thì TanStack Query quay về pending. Vẫn giữ khối báo lỗi, để nút "Thử lại" không
  // biến mất dưới tay người dùng bàn phím.
  const failed = store.isError || (store.isPending && store.errorUpdateCount > 0);

  // Tải lại theo ý người dùng. Lấy được thì nút biến mất, nên đưa focus về tiêu đề trang thay vì mất focus.
  async function retry() {
    const result = await store.refetch();
    if (result.isSuccess) document.getElementById("page-heading")?.focus();
  }

  return <>
    <h1 id="page-heading" tabIndex={-1} className="page-title mb-5">Gói cập nhật</h1>
    {store.isPending && !failed && <p role="status">Đang tải kho gói cập nhật…</p>}
    {failed && <div className="grid max-w-xl justify-items-start gap-3">
      <FormAlert>{loadErrorText(store.error)}</FormAlert>
      {/* Không dùng disabled khi đang tải: nút bị khoá thì mất focus. */}
      <Button aria-busy={store.isFetching} onClick={() => void retry()}>
        {store.isFetching ? "Đang thử lại…" : "Thử lại"}
      </Button>
    </div>}
    {store.isSuccess && <PackageStoreDetail store={store.data} />}
  </>;
}

// Câu lỗi khi không tải được trang. 503 là riêng phần này đang dừng, nên nói rõ các trang khác vẫn dùng được; lỗi khác
// dùng câu chung. error là null khi lượt thử lại đang chạy: vẫn là lỗi của lượt trước, và phần lớn là 503.
function loadErrorText(error: Error | null): string {
  if (error === null || (error instanceof ApiError && error.status === 503)) {
    return "Trang Gói cập nhật tạm thời không dùng được. Các trang khác vẫn hoạt động.";
  }
  return apiErrorMessage(error);
}

// Nội dung trang khi đã có kho: số liệu đầu trang, cảnh báo về khoá, rồi mỗi loại gói một phần.
function PackageStoreDetail({ store }: {
  store: PackageStore; // Đã kiểm bằng zod.
}) {
  const noKeys = noKeysText(store);
  return <div className="grid gap-5">
    <dl className="grid w-fit grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
      <dt className="text-muted-foreground">Phiên bản EDR Server</dt><dd>{store.server_version}</dd>
      <dt className="text-muted-foreground">Chỗ trống của kho</dt>
      <dd>{sizeText(store.free_bytes)} (phải còn ít nhất {sizeText(store.min_free_bytes)} sau khi nhập)</dd>
    </dl>
    {noKeys && <Notice text={noKeys} />}
    {store.packages.length === 0 && <p className="text-sm">
      Chưa có gói nào. Chỉ Administrator nhập được gói do bên phát hành ký.
    </p>}
    {packageKinds.map((kind) => <KindSection key={kind} kind={kind}
      keys={store.trusted_keys.find((keys) => keys.kind === kind)}
      packages={store.packages.filter((item) => item.kind === kind)} />)}
  </div>;
}

// Một câu cảnh báo người vận hành cần xử lý. Chữ đã đủ nghĩa nên icon ẩn với trình đọc màn hình.
function Notice({ text }: { text: string }) {
  return <p className="flex max-w-3xl items-start gap-2 text-sm">
    <TriangleAlert aria-hidden="true" size={16} className="mt-0.5 shrink-0 text-destructive" />
    <span className="wrap-anywhere">{text}</span>
  </p>;
}

// Phần của một loại gói: các câu về khoá, rồi bảng gói.
function KindSection({ kind, keys, packages }: {
  kind: PackageKind; // Loại của phần này.
  keys: TrustedKeys | undefined; // Khoá đang tin cho loại này.
  packages: StoredPackage[]; // Gói của loại này, phiên bản mới trước.
}) {
  const headingId = useId(); // Tên vùng là tiêu đề, để trình đọc màn hình và test tìm đúng phần.
  const label = packageKindLabels[kind];
  // Chỉ gói luật có tên riêng: hai loại kia mỗi loại là một dòng phiên bản duy nhất.
  const columns = [...(kind === "rules" ? ["Tên gói"] : []), "Phiên bản", "Phát hành", "Cỡ", "Người nhập", "Nhập lúc", "Tình trạng"];
  return <section aria-labelledby={headingId} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">{label}</h2>
    {keyNotices(kind, keys).map((text) => <Notice key={text} text={text} />)}
    {packages.length === 0 ? <p className="text-sm text-muted-foreground">Chưa có gói loại này.</p>
      : <DetailTable label={`Danh sách ${label}`} columns={columns} rows={packages.map((item) => ({
        key: item.id,
        cells: [
          ...(kind === "rules" ? [item.title || item.name] : []),
          item.version, <Time value={item.released_at} />, sizeText(item.total_bytes), item.imported_by_name,
          <Time value={item.imported_at} />, packageStateText(item),
        ],
      }))} />}
  </section>;
}

// Một mốc giờ từ server, kèm giá trị máy đọc được; "—" khi server không có mốc đó.
function Time({ value }: { value: string | null }) {
  return value ? <time dateTime={value}>{dateTime.format(new Date(value))}</time> : "—";
}
