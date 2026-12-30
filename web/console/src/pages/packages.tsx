import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useEffect, useId, useState } from "react";
import { Link } from "react-router";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import {
  catalogOverdueText, isActive, isRuleHandoff, keyNote, keyNotices, noKeysText, packageCountTexts, packageKindLabels, packageKinds, packageStateText,
  packageStoreSchema, packageUsesText, removeErrorText, rulesOverdueText, sizeText, uploadPackageText, uploadResultText,
  type PackageKind, type PackageStore, type PackageUpload, type StoredPackage, type TrustedKeys,
} from "../packages/contracts";
import { useContentRollout } from "../packages/content-rollout";
import { PackageImport } from "../packages/import";
import { RemovePackageDialog } from "../packages/remove";
import { RuleProblems } from "../rules/packages/problems";
import { agentUpgradesSchema, type VersionUpgrade } from "../upgrades/contracts";
import { UpgradeLockBanner } from "../upgrades/lock";
import { HaltedBadge, upgradeCountCells, VersionDialog, VersionUpgradePanel, VersionUpgradeTable } from "../upgrades/versions";

const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

// Trang Gói cập nhật (06.20 mục 12): phiên bản EDR Server, chỗ trống của kho, và gói đang có theo ba loại. Cả ba vai
// trò xem được; Administrator còn nhập và xoá được gói, và thấy các lượt nhập gần đây.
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
    // Có lượt nhập không do tab này gửi, hay có gói đang chờ xoá, thì tự đọc lại để thấy nó tiến và kết thúc: mỗi giây
    // khi server đang kiểm, còn lại mỗi 5 giây. Gói luật đang chờ Detection engine cũng vậy, thưa dần thành 30 giây khi đã
    // quá hạn báo. Tab này đang gửi thì không: đọc lỗi một lần sẽ gỡ khối đang gửi khỏi trang.
    refetchInterval: ({ state: { data } }) => {
      if (importing || !data) return false;
      const active = data.uploads.find(isActive);
      if (active?.state === "verifying") return 1_000;
      if (active || data.packages.some(({ state }) => state === "removing")) return 5_000;
      return data.packages.some(isRuleHandoff) && (data.rules_overdue ? 30_000 : 5_000);
    },
  });
  // Đang thử lại sau một lần lỗi thì TanStack Query quay về pending. Vẫn giữ khối báo lỗi, để nút "Thử lại" không
  // biến mất dưới tay người dùng bàn phím.
  const failed = store.isError || (store.isPending && store.errorUpdateCount > 0);
  // Tình hình nâng cấp Agent và khoá sau khôi phục (06.21 mục 15). Đọc riêng khỏi kho gói: dữ liệu nằm ở Agent Management nên
  // vẫn hiện khi Update Service dừng.
  const upgrades = useQuery({
    queryKey: ["agent-upgrades"],
    queryFn: async ({ signal }) => agentUpgradesSchema.parse(await request<unknown>("/agent-versions", { signal })),
  });
  const upgradesFailed = upgrades.isError || (upgrades.isPending && upgrades.errorUpdateCount > 0);

  // Tải lại theo ý người dùng. Lấy được thì nút biến mất, nên đưa focus về tiêu đề trang thay vì mất focus.
  async function retry() {
    const result = await store.refetch();
    if (result.isSuccess) document.getElementById("page-heading")?.focus();
  }

  return <>
    <h1 id="page-heading" tabIndex={-1} className="page-title mb-5">Gói cập nhật</h1>
    <div className="mb-4 grid gap-2 empty:hidden">
      <UpgradeLockBanner lock={upgrades.data?.lock} reload={upgrades.refetch} />
    </div>
    {upgradesFailed && <div className="mb-4 grid max-w-xl justify-items-start gap-3">
      <FormAlert>Chưa đọc được tình hình nâng cấp Agent.</FormAlert>
      <Button variant="outline" aria-busy={upgrades.isFetching} onClick={() => void upgrades.refetch()}>Thử lại tình hình nâng cấp</Button>
    </div>}
    {store.isPending && !failed && <p role="status">Đang tải kho gói cập nhật…</p>}
    {failed && <div className="grid max-w-xl justify-items-start gap-3">
      <FormAlert>{loadErrorText(store.error)}</FormAlert>
      {/* Không dùng disabled khi đang tải: nút bị khoá thì mất focus. */}
      <Button aria-busy={store.isFetching} onClick={() => void retry()}>
        {store.isFetching ? "Đang thử lại…" : "Thử lại"}
      </Button>
    </div>}
    {failed && upgrades.data && <div className="mt-5"><VersionUpgradeTable versions={upgrades.data.versions} reload={upgrades.refetch} /></div>}
    {store.isSuccess && <PackageStoreDetail store={store.data} reload={() => Promise.all([store.refetch(), upgrades.refetch()])}
      onImporting={setImporting} upgrades={upgrades.data?.versions ?? []} reloadUpgrades={upgrades.refetch} />}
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
function PackageStoreDetail({ store, reload, onImporting, upgrades, reloadUpgrades }: {
  store: PackageStore; // Đã kiểm bằng zod.
  reload: () => Promise<unknown>; // Đọc lại kho sau khi nhập hay xoá.
  onImporting: (busy: boolean) => void; // Báo tab này đang gửi gói hay không.
  upgrades: VersionUpgrade[]; // Tình hình nâng cấp theo phiên bản Agent; rỗng khi chưa đọc được.
  reloadUpgrades: () => Promise<unknown>; // Đọc lại sau khi cho chạy tiếp hay thử lại.
}) {
  const { session } = useAuth();
  // Administrator chỉ được cấp vài nhóm vẫn thấy nút; server từ chối và trang nói vì sao, vì Console không biết phạm vi.
  const canWrite = session?.role === "administrator";
  const warnings = [noKeysText(store), catalogOverdueText(store, (value) => dateTime.format(new Date(value)))].filter(Boolean);
  const recent = store.uploads.filter((upload) => !isActive(upload));
  return <div className="grid gap-5">
    <dl className="grid w-fit grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm">
      <dt className="text-muted-foreground">Phiên bản EDR Server</dt><dd>{store.server_version}</dd>
      <dt className="text-muted-foreground">Chỗ trống của kho</dt>
      <dd>{sizeText(store.free_bytes)} (phải còn ít nhất {sizeText(store.min_free_bytes)} sau khi nhập)</dd>
      <dt className="text-muted-foreground">Số gói</dt>
      <dd>{packageCountTexts(store, canWrite).map((text) => <span key={text} className="block">{text}</span>)}</dd>
    </dl>
    {canWrite && <PackageImport store={store} reload={reload} onBusy={onImporting} />}
    {warnings.map((text) => <Notice key={text} text={text} />)}
    {store.packages.length === 0 && <p className="text-sm">
      Chưa có gói nào. {canWrite ? "Bấm Nhập gói rồi chọn tệp .edrpkg do bên phát hành ký." : "Chỉ Administrator nhập được gói do bên phát hành ký."}
    </p>}
    {packageKinds.map((kind) => <KindSection key={kind} kind={kind}
      keys={store.trusted_keys.find((keys) => keys.kind === kind)}
      overdue={kind === "rules" ? rulesOverdueText(store, new Date()) : ""}
      packages={store.packages.filter((item) => item.kind === kind)} canWrite={canWrite} reload={reload}
      upgrades={kind === "agent" ? upgrades : []} reloadUpgrades={reloadUpgrades} />)}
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

// Phần của một loại gói: các câu về khoá và về bên nhận, kết quả lần xoá vừa rồi, rồi bảng gói.
function KindSection({ kind, keys, overdue, packages, canWrite, reload, upgrades, reloadUpgrades }: {
  upgrades: VersionUpgrade[]; // Tình hình nâng cấp theo phiên bản; chỉ có ở phần Gói Agent.
  reloadUpgrades: () => Promise<unknown>; // Đọc lại tình hình nâng cấp.
  kind: PackageKind; // Loại của phần này.
  keys: TrustedKeys | undefined; // Khoá đang tin cho loại này.
  overdue: string; // Câu báo bên nhận lâu quá chưa nhận danh sách; rỗng khi vẫn đều.
  packages: StoredPackage[]; // Gói của loại này, phiên bản mới trước.
  canWrite: boolean; // Người xem là Administrator.
  reload: () => Promise<unknown>; // Đọc lại kho sau khi xoá.
}) {
  const headingId = useId(); // Tên vùng là tiêu đề, để trình đọc màn hình và test tìm đúng phần.
  const [open, setOpen] = useState<StoredPackage | null>(null); // Gói đang mở chi tiết.
  const [removing, setRemoving] = useState<StoredPackage | null>(null); // Gói đang hỏi có xoá không.
  const [notice, setNotice] = useState(""); // Kết quả của lần xoá vừa rồi ở tab này.
  // Xoá xong thì nút đã mở hộp biến mất cùng dòng của nó, nên đưa tiêu điểm về tiêu đề trang thay vì để mất.
  useEffect(() => {
    if (notice) document.getElementById("page-heading")?.focus({ preventScroll: true });
  }, [notice]);
  const label = packageKindLabels[kind];
  const rules = kind === "rules";
  // Bộ nhận diện còn được phát hành tới Máy từ chính bảng này (06.20 mục 33).
  const content = useContentRollout(kind === "content", canWrite, setNotice);
  // Chỉ gói luật có tên riêng: hai loại kia mỗi loại là một dòng phiên bản duy nhất. Ngược lại, chỉ hai loại kia được
  // Agent Management dùng. Gói Agent còn có số Máy đã lên và đang lỗi (06.21 mục 15).
  const agent = kind === "agent";
  const columns = [...(rules ? ["Tên gói"] : []), "Phiên bản", "Phát hành", "Cỡ", "Người nhập", "Nhập lúc", "Tình trạng",
    ...(kind === "content" ? content.columns : rules ? [] : ["Đang dùng"]), ...(agent ? ["Đã lên", "Lỗi"] : []), "Thao tác"];
  const upgradeOf = (version: string) => upgrades.find((row) => row.version === version);
  // Phiên bản đang ngừng mà gói không còn trong kho vẫn có một dòng, để còn chỗ cho chạy tiếp và xem Máy lỗi.
  const orphans = upgrades.filter((row) => row.halt && !packages.some((item) => item.version === row.version));
  const [viewing, setViewing] = useState<string | null>(null); // Phiên bản không còn gói đang mở.
  const viewed = upgrades.find((row) => row.version === viewing);
  return <section aria-labelledby={headingId} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">{label}</h2>
    {keyNotices(kind, keys).map((text) => <Notice key={text} text={text} />)}
    {overdue && <Notice text={overdue} />}
    {notice && <FormNotice>{notice}</FormNotice>}
    {content.status}
    {packages.length === 0 && orphans.length === 0 ? <p className="text-sm text-muted-foreground">Chưa có gói loại này.</p>
      : <DetailTable label={`Danh sách ${label}`} columns={columns} rows={[...packages.map((item) => ({
        key: item.id,
        cells: [
          ...(rules ? [item.title || item.name] : []),
          item.version, <Time value={item.released_at} />, sizeText(item.total_bytes), item.imported_by_name,
          <Time value={item.imported_at} />,
          <><StateText item={item} />{upgradeOf(item.version)?.halt && <span className="mt-1 block"><HaltedBadge /></span>}</>,
          ...(kind === "content" ? content.cells(item) : rules ? [] : [packageUsesText(item)]),
          ...(agent ? upgradeCountCells(upgradeOf(item.version)) : []),
          <div className="flex flex-wrap gap-2">
            {kind === "content" && content.actions(item)}
            <Button variant="outline" aria-label={`Xem chi tiết ${uploadPackageText(item)}`} onClick={() => setOpen(item)}>Xem</Button>
            {canRemove(canWrite, item) && item.state !== "removing" && <Button variant="outline" aria-label={`Xoá ${uploadPackageText(item)}`}
              onClick={() => { setNotice(""); setRemoving(item); }}>Xoá</Button>}
          </div>,
        ],
      })), ...orphans.map((row) => ({
        key: row.version,
        cells: [
          row.version, "—", "—", "—", "—", <>không còn trong kho<span className="mt-1 block"><HaltedBadge /></span></>, "—",
          ...upgradeCountCells(row),
          <Button variant="outline" aria-label={`Xem nâng cấp ${row.version}`} onClick={() => setViewing(row.version)}>Xem</Button>,
        ],
      }))]} />}
    {viewed && <VersionDialog row={viewed} reload={reloadUpgrades} onClose={() => setViewing(null)} />}
    {open && <PackageDialog item={open} trusted={keys?.key_ids ?? []} onClose={() => setOpen(null)}
      upgrade={agent ? upgradeOf(open.version) : undefined} reloadUpgrades={reloadUpgrades} />}
    {content.dialogs}
    {removing && <RemovePackageDialog item={removing} reload={reload} onClose={() => setRemoving(null)}
      onDone={(message) => { setRemoving(null); setNotice(message); void reload(); }} />}
  </section>;
}

// Gói xoá được từ trang này: người xem là Administrator, và gói luật thì Detection engine chưa giữ nó. Gói luật bên đó
// đang giữ thì gỡ ở trang Luật, server cũng từ chối (06.20 mục 7.2). Gói bị khoá hay thiếu tệp trước khi giao vẫn là
// "waiting", nên có nút: không thì nó chiếm chỗ mãi.
function canRemove(canWrite: boolean, { kind, rule_review }: StoredPackage): boolean {
  return canWrite && (kind !== "rules" || rule_review === "waiting");
}

// Ô tình trạng: câu tình trạng, và vì sao lần xoá gần nhất không được nếu có. Gói luật chờ xem trước thì câu đó dẫn
// thẳng tới bản xem trước, việc kế tiếp của người vận hành.
function StateText({ item }: { item: StoredPackage }) {
  const text = packageStateText(item);
  const refused = removeErrorText(item);
  return <>
    {/* aria-label: đọc rời khỏi bảng, "Chờ xem trước" không nói là của gói nào. */}
    {item.state === "available" && item.rule_review === "pending"
      ? <Link className="text-primary underline" to={`/rules/packages/${item.id}`} aria-label={`${text} ${uploadPackageText(item)}`}>{text}</Link> : text}
    {refused && <span className="block text-muted-foreground">{refused}</span>}
  </>;
}

// Những thứ của một gói mà người vận hành chỉ cần khi đối chiếu với bên phát hành: mã nội dung và mã khoá in ra ở
// "edr-package inspect", số tệp, và phiên bản EDR Server tối thiểu. Gói luật bị từ chối thì thêm các luật sai.
function PackageDialog({ item, trusted, onClose, upgrade, reloadUpgrades }: {
  item: StoredPackage; // Gói đang xem.
  trusted: string[]; // Mã khoá server đang tin cho loại này, để nói vì sao gói bị khoá.
  onClose: () => void; // Đóng hộp thoại.
  upgrade: VersionUpgrade | undefined; // Tình hình nâng cấp của gói Agent; vắng ở loại khác và khi chưa đọc được.
  reloadUpgrades: () => Promise<unknown>; // Đọc lại sau khi cho chạy tiếp hay thử lại.
}) {
  const headingId = useId();
  return <ModalDialog labelledBy={headingId} busy={false} onClose={onClose} className={upgrade ? "w-full max-w-4xl" : "w-full max-w-xl"}>
    <h2 id={headingId} className="mb-3 text-base font-bold wrap-anywhere">{uploadPackageText(item)}</h2>
    <dl className="mb-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-sm">
      <dt className="text-muted-foreground">Mã nội dung</dt><dd className="font-mono wrap-anywhere">{item.manifest_sha256}</dd>
      <dt className="text-muted-foreground">Khoá đã ký</dt>
      <dd>{item.key_ids.map((id) => {
        const note = keyNote(item, id, trusted);
        return <span key={id} className="block"><span className="font-mono">{id}</span>{note && <span className="block">{note}</span>}</span>;
      })}</dd>
      <dt className="text-muted-foreground">Số tệp</dt><dd>{item.file_count}</dd>
      <dt className="text-muted-foreground">Cần EDR Server từ</dt><dd>{item.min_server_version}</dd>
    </dl>
    {item.rule_review === "rejected" && <div className="mb-4">
      <RuleProblems label={`Lỗi của ${uploadPackageText(item)}`} problems={item.rule_problems} count={item.rule_problem_count} />
    </div>}
    {upgrade && <div className="mb-4 border-t border-border pt-3"><VersionUpgradePanel row={upgrade} reload={reloadUpgrades} /></div>}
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
