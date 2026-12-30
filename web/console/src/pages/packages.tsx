import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useId, useState } from "react";
import { Link } from "react-router";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import {
  isActive, isRuleHandoff, keyNotices, noKeysText, packageCountTexts, packageKindLabels, packageKinds, packageStateText, packageStoreSchema,
  rulesOverdueText, sizeText, uploadPackageText, uploadResultText, type PackageKind, type PackageStore, type PackageUpload, type StoredPackage, type TrustedKeys,
} from "../packages/contracts";
import { PackageImport } from "../packages/import";
import { RuleProblems } from "../rules/packages/problems";

const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

// Trang Gói cập nhật (06.20 mục 12): phiên bản EDR Server, chỗ trống của kho, và gói đang có theo ba loại. Cả ba vai
// trò xem được; Administrator còn nhập được gói và thấy các lượt nhập gần đây. Xoá gói là phần sau.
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
  const [importing, setImporting] = useState(false); // Tab này đang gửi một gói.
  const store = useQuery({
    queryKey: ["packages"], // Khoá duy nhất của QueryClient riêng của trang.
    // signal để huỷ GET đang chạy khi rời trang; phản hồi sai khuôn làm zod ném lỗi và hiện như lỗi tải.
    queryFn: async ({ signal }) => packageStoreSchema.parse(await request<unknown>("/packages", { signal })),
    // Có lượt nhập không do tab này gửi thì tự đọc lại để thấy nó tiến và kết thúc: mỗi giây khi server đang kiểm, mỗi
    // 5 giây khi đang nhận. Gói luật đang chờ Detection engine cũng vậy, thưa dần thành 30 giây khi đã quá hạn báo. Tab này
    // đang gửi thì không: đọc lỗi một lần sẽ gỡ khối đang gửi khỏi trang.
    refetchInterval: ({ state: { data } }) => {
      if (importing || !data) return false;
      const active = data.uploads.find(isActive);
      if (active) return active.state === "verifying" ? 1_000 : 5_000;
      return data.packages.some(isRuleHandoff) && (data.rules_overdue ? 30_000 : 5_000);
    },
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
    {store.isSuccess && <PackageStoreDetail store={store.data} reload={store.refetch} onImporting={setImporting} />}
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

// Nội dung trang khi đã có kho: số liệu đầu trang, phần nhập gói, cảnh báo về khoá, rồi mỗi loại gói một phần.
function PackageStoreDetail({ store, reload, onImporting }: {
  store: PackageStore; // Đã kiểm bằng zod.
  reload: () => Promise<unknown>; // Đọc lại kho sau khi nhập.
  onImporting: (busy: boolean) => void; // Báo tab này đang gửi gói hay không.
}) {
  const { session } = useAuth();
  // Administrator chỉ được cấp vài nhóm vẫn thấy nút; server từ chối và trang nói vì sao, vì Console không biết phạm vi.
  const canImport = session?.role === "administrator";
  const noKeys = noKeysText(store);
  const recent = store.uploads.filter((upload) => !isActive(upload));
  return <div className="grid gap-5">
    <dl className="grid w-fit grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
      <dt className="text-muted-foreground">Phiên bản EDR Server</dt><dd>{store.server_version}</dd>
      <dt className="text-muted-foreground">Chỗ trống của kho</dt>
      <dd>{sizeText(store.free_bytes)} (phải còn ít nhất {sizeText(store.min_free_bytes)} sau khi nhập)</dd>
      <dt className="text-muted-foreground">Số gói</dt>
      <dd>{packageCountTexts(store, canImport).map((text) => <span key={text} className="block">{text}</span>)}</dd>
    </dl>
    {canImport && <PackageImport store={store} reload={reload} onBusy={onImporting} />}
    {noKeys && <Notice text={noKeys} />}
    {store.packages.length === 0 && <p className="text-sm">
      Chưa có gói nào. {canImport ? "Bấm Nhập gói rồi chọn tệp .edrpkg do bên phát hành ký." : "Chỉ Administrator nhập được gói do bên phát hành ký."}
    </p>}
    {packageKinds.map((kind) => <KindSection key={kind} kind={kind}
      keys={store.trusted_keys.find((keys) => keys.kind === kind)}
      overdue={kind === "rules" ? rulesOverdueText(store, new Date()) : ""}
      packages={store.packages.filter((item) => item.kind === kind)} />)}
    {recent.length > 0 && <RecentUploads uploads={recent} serverVersion={store.server_version} />}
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
function KindSection({ kind, keys, overdue, packages }: {
  kind: PackageKind; // Loại của phần này.
  keys: TrustedKeys | undefined; // Khoá đang tin cho loại này.
  overdue: string; // Câu báo bên nhận lâu quá chưa nhận danh sách; rỗng khi vẫn đều.
  packages: StoredPackage[]; // Gói của loại này, phiên bản mới trước.
}) {
  const headingId = useId(); // Tên vùng là tiêu đề, để trình đọc màn hình và test tìm đúng phần.
  const [open, setOpen] = useState<StoredPackage | null>(null); // Gói đang mở chi tiết.
  const label = packageKindLabels[kind];
  // Chỉ gói luật có tên riêng: hai loại kia mỗi loại là một dòng phiên bản duy nhất.
  const columns = [...(kind === "rules" ? ["Tên gói"] : []), "Phiên bản", "Phát hành", "Cỡ", "Người nhập", "Nhập lúc", "Tình trạng", "Chi tiết"];
  return <section aria-labelledby={headingId} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">{label}</h2>
    {keyNotices(kind, keys).map((text) => <Notice key={text} text={text} />)}
    {overdue && <Notice text={overdue} />}
    {packages.length === 0 ? <p className="text-sm text-muted-foreground">Chưa có gói loại này.</p>
      : <DetailTable label={`Danh sách ${label}`} columns={columns} rows={packages.map((item) => ({
        key: item.id,
        cells: [
          ...(kind === "rules" ? [item.title || item.name] : []),
          item.version, <Time value={item.released_at} />, sizeText(item.total_bytes), item.imported_by_name,
          <Time value={item.imported_at} />, <StateCell item={item} />,
          <Button variant="outline" aria-label={`Xem chi tiết ${uploadPackageText(item)}`} onClick={() => setOpen(item)}>Xem</Button>,
        ],
      }))} />}
    {open && <PackageDialog item={open} onClose={() => setOpen(null)} />}
  </section>;
}

// Tình trạng của một gói. Gói luật chờ xem trước thì câu đó dẫn thẳng tới bản xem trước, việc kế tiếp của người vận hành.
function StateCell({ item }: { item: StoredPackage }) {
  const text = packageStateText(item);
  if (item.state !== "available" || item.rule_review !== "pending") return text;
  // aria-label: đọc rời khỏi bảng, "Chờ xem trước" không nói là của gói nào.
  return <Link className="text-primary underline" to={`/rules/packages/${item.id}`} aria-label={`${text} ${uploadPackageText(item)}`}>{text}</Link>;
}

// Những thứ của một gói mà người vận hành chỉ cần khi đối chiếu với bên phát hành: mã nội dung và mã khoá in ra ở
// "edr-package inspect", số tệp, và phiên bản EDR Server tối thiểu. Gói luật bị từ chối thì thêm các luật sai.
function PackageDialog({ item, onClose }: { item: StoredPackage; onClose: () => void }) {
  const headingId = useId();
  return <ModalDialog labelledBy={headingId} busy={false} onClose={onClose} className="w-full max-w-xl">
    <h2 id={headingId} className="mb-3 text-base font-bold wrap-anywhere">{uploadPackageText(item)}</h2>
    <dl className="mb-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
      <dt className="text-muted-foreground">Mã nội dung</dt><dd className="font-mono wrap-anywhere">{item.manifest_sha256}</dd>
      <dt className="text-muted-foreground">Khoá đã ký</dt>
      <dd className="font-mono">{item.key_ids.map((id) => <span key={id} className="block">{id}</span>)}</dd>
      <dt className="text-muted-foreground">Số tệp</dt><dd>{item.file_count}</dd>
      <dt className="text-muted-foreground">Cần EDR Server từ</dt><dd>{item.min_server_version}</dd>
    </dl>
    {item.rule_review === "rejected" && <div className="mb-4">
      <RuleProblems label={`Lỗi của ${uploadPackageText(item)}`} problems={item.rule_problems} count={item.rule_problem_count} />
    </div>}
    <Button variant="outline" onClick={onClose}>Đóng</Button>
  </ModalDialog>;
}

// Các lượt nhập đã kết thúc gần nhất, kèm lý do bị từ chối. Server chỉ gửi cho người nhập được gói.
function RecentUploads({ uploads, serverVersion }: {
  uploads: PackageUpload[]; // Mới nhất trước.
  serverVersion: string; // Để câu "cần server mới hơn" so với bản đang chạy.
}) {
  const headingId = useId();
  return <section aria-labelledby={headingId} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">Lượt nhập gần đây</h2>
    <DetailTable label="Danh sách lượt nhập gần đây" columns={["Tệp", "Gói", "Người nhập", "Lúc", "Kết quả"]} rows={uploads.map((upload) => ({
      key: upload.id,
      cells: [
        upload.file_name, uploadPackageText(upload) || "—", upload.created_by_name, <Time value={upload.created_at} />,
        uploadResultText(upload, serverVersion),
      ],
    }))} />
  </section>;
}

// Một mốc giờ từ server, kèm giá trị máy đọc được; "—" khi server không có mốc đó.
function Time({ value }: { value: string | null }) {
  return value ? <time dateTime={value}>{dateTime.format(new Date(value))}</time> : "—";
}
