import { useMutation, useQuery } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useEffect, useId, useRef } from "react";
import { Link } from "react-router";
import { ApiError } from "../../api";
import { useAuth } from "../../auth/auth-provider";
import { FormAlert, FormNotice } from "../../components/auth-form";
import { DetailTable } from "../../components/detail-table";
import { Button } from "../../components/ui/button";
import { RuleTabs } from "../tabs";
import {
  applyReplySchema, blockText, changesOf, changeWarning, dropsText, isOutcomeUnknown, modeChangeText, packagePreviewKey, packagePreviewSchema,
  packageTitle, previewSummary, restText, rulePackageErrorMessage, rulePackageListSchema, type PackagePreview, type RuleChange, type RulePackage,
} from "./contracts";
import { Moment } from "./list";

// Kết quả của lượt áp dụng gần nhất, theo điều trang biết chắc.
type Outcome =
  | { kind: "applied"; item: RulePackage } // Gói đang được dùng.
  | { kind: "refused"; text: string } // Server trả lời chắc chắn là chưa áp dụng.
  | { kind: "waiting" } // Vừa kiểm tra lại: gói vẫn chờ.
  | { kind: "unknown" }; // Mất câu trả lời và cũng chưa thấy gói thành đang dùng.

const number = new Intl.NumberFormat("vi-VN");
const sections = [["added", "Thêm"], ["changed", "Đổi"], ["dropped", "Bỏ"]] as const; // Thứ tự ba danh sách trên trang.

// Trang xem trước một gói luật đang chờ, và nút Áp dụng cho Administrator (06.16 mục 25). Mọi vai trò xem được.
export function RulePackagePreview({ packageID }: { packageID: string }) {
  const { request, session } = useAuth();
  const outcomeBox = useRef<HTMLDivElement>(null); // Chỗ báo kết quả, nhận tiêu điểm khi nút vừa bấm biến mất hay bị tắt.
  const path = `/rule-packages/${encodeURIComponent(packageID)}` as const; // packageID lấy từ thanh địa chỉ.

  // Không tự đọc lại theo nhịp: danh sách nhảy dưới mắt người đang đọc, và server từ chối bản đã cũ khi áp dụng.
  const preview = useQuery({
    queryKey: packagePreviewKey(packageID),
    queryFn: async ({ signal }) => packagePreviewSchema.parse(await request<unknown>(`${path}/preview`, { signal })),
  });

  // Đọc tình trạng thật của gói sau khi mất câu trả lời. waiting: người dùng bấm Kiểm tra lại, nên "vẫn chờ" là câu trả lời
  // dùng được; ngay sau lượt áp dụng thì chưa, vì server có thể còn đang ghi.
  async function readState(waiting: boolean): Promise<Outcome> {
    try {
      const { packages } = rulePackageListSchema.parse(await request<unknown>("/rule-packages"));
      const item = packages.find(({ package_id }) => package_id === packageID);
      if (item?.state === "applied") return { kind: "applied", item };
      if (!waiting) return { kind: "unknown" };
      await preview.refetch(); // Lấy mã xem trước mới. Gói không còn trong danh sách thì lượt đọc này báo lỗi 404.
      return { kind: "waiting" };
    } catch {
      return { kind: "unknown" }; // Vẫn chưa hỏi được server: không nói là đã hỏng.
    }
  }

  // Một lượt gửi: áp dụng với mã xem trước token, hoặc chỉ kiểm tra lại khi token là null. Hàm không ném lỗi: mọi kết cục
  // là một Outcome.
  const send = useMutation({
    // Mặc định TanStack Query giữ lượt ghi lại khi trình duyệt mất mạng rồi tự gửi lúc có mạng. Áp dụng gói mà không ai
    // đang nhìn là điều phải tránh, nên gửi ngay và để nó hỏng.
    networkMode: "always",
    mutationFn: async (token: string | null): Promise<Outcome> => {
      if (token === null) return readState(true);
      try {
        const reply = applyReplySchema.parse(await request<unknown>(`${path}/apply`, { method: "POST", body: { preview_token: token } }));
        return { kind: "applied", item: reply.package };
      } catch (error) {
        if (isOutcomeUnknown(error)) return readState(false);
        // 409 và 404: thứ đang hiện không còn đúng, nên đọc lại trước khi mở nút. Chỉ đọc lại, không bao giờ tự áp dụng.
        if (error instanceof ApiError && (error.status === 409 || error.status === 404)) await preview.refetch();
        return { kind: "refused", text: rulePackageErrorMessage(error) };
      }
    },
  });
  const outcome = send.data; // Vắng trong lúc đang gửi: TanStack Query bỏ kết quả của lượt trước.
  // Đang ở nhánh "chưa biết": nút là Kiểm tra lại, kể cả trong lúc lượt kiểm tra đang chạy.
  const unsure = outcome?.kind === "unknown" || (send.isPending && send.variables === null);
  useEffect(() => {
    if (outcome) outcomeBox.current?.focus();
  }, [outcome]);

  const applied = outcome?.kind === "applied";
  const canApply = session?.role === "administrator";
  // Đang thử lại sau lỗi thì TanStack Query quay về pending; giữ khối báo lỗi để nút Thử lại không mất dưới tay người dùng.
  const failed = preview.isError || (preview.isPending && preview.errorUpdateCount > 0);

  return <section aria-labelledby="page-heading" className="space-y-4">
    <h1 id="page-heading" tabIndex={-1} className="page-title">Xem trước gói luật</h1>
    <RuleTabs />
    {!applied && preview.isPending && !failed && <p role="status">Đang tính bản xem trước…</p>}
    {!applied && preview.isSuccess && <PreviewHead preview={preview.data} />}
    <div ref={outcomeBox} tabIndex={-1} className="max-w-3xl space-y-2">
      {!applied && failed && <PreviewError error={preview.error} busy={preview.isFetching} retry={async () => {
        const result = await preview.refetch();
        if (result.isSuccess) document.getElementById("page-heading")?.focus(); // Nút Thử lại vừa biến mất.
      }} />}
      {outcome?.kind === "applied" && <FormNotice>
        Đã áp dụng {packageTitle(outcome.item)} {outcome.item.version}. {number.format(outcome.item.running_count)}/{number.format(outcome.item.rule_count)} luật đang chạy.
      </FormNotice>}
      {/* Đọc lại mà lỗi thì khối ở trên đã nói lý do; không nhắc hai lần. */}
      {outcome?.kind === "refused" && preview.isSuccess && <FormAlert>{outcome.text}</FormAlert>}
      {outcome?.kind === "waiting" && preview.isSuccess && <FormNotice>Gói vẫn đang chờ áp dụng.</FormNotice>}
      {outcome?.kind === "unknown" && <FormAlert>
        Chưa biết đã áp dụng xong chưa. Chờ ít giây rồi bấm Kiểm tra lại.
      </FormAlert>}
    </div>
    {!applied && canApply && preview.isSuccess && (unsure
      ? <Button aria-busy={send.isPending} onClick={() => { if (!send.isPending) send.mutate(null); }}>
        {send.isPending ? "Đang kiểm tra…" : "Kiểm tra lại"}
      </Button>
      : <ApplyButton blocked={blockText(preview.data.package.blocked)} pending={send.isPending} onApply={() => send.mutate(preview.data.preview_token)} />)}
    {!applied && preview.isSuccess && sections.map(([kind, label]) =>
      <ChangeSection key={kind} label={label} changes={changesOf(preview.data.changes, kind)} />)}
  </section>;
}

// Không lấy được bản xem trước. 404 và 409 là câu trả lời chắc chắn, thử lại cũng vậy, nên không có nút: người xem quay về
// thẻ Gói luật ngay phía trên.
function PreviewError({ error, busy, retry }: {
  error: Error | null; // null khi lượt thử lại đang chạy: vẫn là lỗi của lượt trước, mà lượt trước thử lại được.
  busy: boolean; // Đang thử lại.
  retry: () => Promise<void>; // Đọc lại bản xem trước.
}) {
  const final = error instanceof ApiError && (error.status === 404 || error.status === 409);
  return <div className="grid max-w-xl justify-items-start gap-3">
    <FormAlert>{rulePackageErrorMessage(error)}</FormAlert>
    {/* Không dùng disabled khi đang tải: nút bị khoá thì mất focus. */}
    {!final && <Button variant="outline" aria-busy={busy} onClick={() => void retry()}>{busy ? "Đang thử lại…" : "Thử lại"}</Button>}
  </div>;
}

// Gói nào, thay cho bản nào, và câu tóm tắt thay đổi.
function PreviewHead({ preview: { package: item, replaces_version, changes, unchanged, drops_versions } }: { preview: PackagePreview }) {
  const drops = dropsText(drops_versions);
  const blocked = blockText(item.blocked);
  return <div className="grid gap-2 text-sm">
    <h2 className="text-base font-semibold wrap-anywhere">{packageTitle(item)} {item.version}</h2>
    <p className="text-muted-foreground">
      {replaces_version ? `Thay cho phiên bản ${replaces_version} đang dùng.` : "Chưa có phiên bản nào của gói này đang dùng."}
      {" "}Phát hành: <Moment value={item.released_at} />.
    </p>
    <p className="font-semibold">{previewSummary(changes)}</p>
    {unchanged > 0 && <p>{number.format(unchanged)} luật giữ nguyên.</p>}
    {drops && <p>{drops}</p>}
    {blocked && <Warning id={blockReasonID} text={blocked} />}
  </div>;
}

const blockReasonID = "rule-package-blocked"; // Nối nút Áp dụng với lý do nó bị tắt; mỗi trang chỉ có một gói.

// Một câu người xem không được bỏ qua. Chữ đã đủ nghĩa nên icon ẩn với trình đọc màn hình.
function Warning({ id, text }: { id?: string; text: string }) {
  return <p id={id} className="flex items-start gap-1.5 font-semibold">
    <TriangleAlert aria-hidden="true" size={16} className="mt-0.5 shrink-0 text-destructive" />{text}
  </p>;
}

// Nút Áp dụng. Tắt bằng aria-disabled thay vì disabled, để nó giữ tiêu điểm khi đang gửi và người dùng bàn phím vẫn tới
// được nút mà nghe lý do bị chặn.
function ApplyButton({ blocked, pending, onApply }: {
  blocked: string; // Lý do bị chặn; rỗng là áp dụng được.
  pending: boolean; // Đang gửi.
  onApply: () => void; // Gửi lượt áp dụng.
}) {
  const off = pending || blocked !== "";
  return <div className="flex flex-wrap items-center gap-3">
    <Button aria-disabled={off} aria-busy={pending} aria-describedby={blocked ? blockReasonID : undefined}
      className="aria-disabled:cursor-default aria-disabled:opacity-60" onClick={() => { if (!off) onApply(); }}>Áp dụng</Button>
    {/* Vùng báo có sẵn từ đầu, để trình đọc màn hình đọc câu vừa được điền vào. */}
    <p role="status" className="text-sm">{pending && "Đang áp dụng, có thể mất tới một phút."}</p>
  </div>;
}

// Một trong ba danh sách Thêm, Đổi, Bỏ. Danh sách rỗng thì không vẽ: câu tóm tắt đã ghi số 0.
function ChangeSection({ label, changes }: { label: string; changes: RuleChange[] }) {
  const headingID = useId();
  if (changes.length === 0) return null;
  return <section aria-labelledby={headingID} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingID} className="font-semibold">{label} ({number.format(changes.length)})</h2>
    <DetailTable label={`Danh sách luật: ${label}`} columns={["Luật", "Loại", "Chế độ", "Lưu ý"]} rows={changes.map((change) => ({
      key: change.rule_id,
      cells: [
        <>
          {/* Luật chưa có thì chưa mở được trang của nó. */}
          {change.mode_before ? <Link className="font-semibold text-primary underline" to={`/rules/${change.rule_id}`}>{change.name}</Link>
            : <span className="font-semibold">{change.name}</span>}
          <code className="block text-xs text-muted-foreground">{change.rule_key}</code>
        </>,
        change.counting ? "Luật đếm" : "Luật lọc", modeChangeText(change), <ChangeNotes change={change} />,
      ],
    }))} />
  </section>;
}

// Nhãn cảnh báo và câu về đoạn đã nghỉ của một luật.
function ChangeNotes({ change }: { change: RuleChange }) {
  const warning = changeWarning(change), rest = restText(change);
  if (!warning && !rest) return "—";
  return <>{warning && <Warning text={warning} />}{rest}</>;
}
