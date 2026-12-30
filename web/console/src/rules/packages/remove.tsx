import { useId, useState } from "react";
import { ApiError } from "../../api";
import { useAuth } from "../../auth/auth-provider";
import { FormAlert } from "../../components/auth-form";
import { ModalDialog } from "../../components/modal-dialog";
import { Button } from "../../components/ui/button";
import {
  isOutcomeUnknown, packageTitle, removeConfirmText, removedText, removeReplySchema, rulePackageErrorMessage, type RulePackage,
} from "./contracts";

// Hộp xác nhận trước khi gỡ một gói luật (06.16 mục 23 và 25). item là bản chụp lúc người dùng bấm Gỡ: server chỉ gỡ
// khi gói còn đúng tình trạng đó, nên hộp không tự đổi theo lần đọc lại, và người định bỏ một gói đang chờ không lỡ
// dừng cả bộ luật mà người khác vừa áp dụng.
export function RemoveRulePackageDialog({ item, reload, onDone, onClose }: {
  item: RulePackage; // Gói người dùng bấm Gỡ.
  reload: () => Promise<unknown>; // Đọc lại danh sách khi hộp còn mở, để thẻ khớp với câu lỗi trong hộp.
  onDone: (message: string) => void; // Gói không còn nữa. Thẻ đóng hộp, báo message và đọc lại danh sách.
  onClose: () => void; // Người dùng không gỡ nữa.
}) {
  const { request } = useAuth();
  const headingID = useId(), warningID = useId();
  const [busy, setBusy] = useState(false); // Đang chờ server; hộp không đóng được để còn chỗ báo kết quả.
  const [problem, setProblem] = useState(""); // Vì sao lần bấm gần nhất không gỡ được.
  const [stale, setStale] = useState(false); // Gói đã đổi tình trạng: gửi lại bản chụp này chắc chắn bị từ chối.
  const name = `${packageTitle(item)} ${item.version}`;
  const off = busy || stale;

  async function confirm() {
    if (off) return; // Nút tắt bằng aria-disabled nên vẫn bấm được.
    setBusy(true);
    setProblem("");
    try {
      const { paused } = removeReplySchema.parse(await request<unknown>(`/rule-packages/${encodeURIComponent(item.package_id)}/remove`, {
        method: "POST", body: { expected_state: item.state },
      }));
      onDone(removedText(name, paused));
    } catch (error) {
      // Người khác vừa gỡ, hoặc lần bấm trước đã xong mà câu trả lời bị mất.
      if (error instanceof ApiError && error.code === "RULE_PACKAGE_NOT_FOUND") {
        onDone(`${name} không còn trong danh sách: gói đã được gỡ hoặc vừa được nhập lại.`);
        return;
      }
      const changed = error instanceof ApiError && error.code === "RULE_PACKAGE_CHANGED";
      setStale(changed);
      // Gửi lại là an toàn: gói đã gỡ rồi thì server trả "không thấy", và trang coi là xong.
      setProblem(changed ? "Tình trạng của gói vừa đổi. Đóng hộp này, xem tình trạng mới rồi bấm Gỡ lại."
        : isOutcomeUnknown(error) ? "Chưa biết đã gỡ xong chưa. Bấm Gỡ gói lần nữa để chắc chắn."
          : rulePackageErrorMessage(error));
      setBusy(false);
      await reload();
    }
  }

  return <ModalDialog labelledBy={headingID} describedBy={warningID} busy={busy} onClose={onClose} className="w-full max-w-md">
    <h2 id={headingID} className="text-base font-semibold wrap-anywhere">Gỡ {name}?</h2>
    <p id={warningID} className="mt-3 text-sm">{removeConfirmText(item)}</p>
    {problem && <div className="mt-3"><FormAlert>{problem}</FormAlert></div>}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>Không gỡ</Button>
      <Button aria-disabled={off} aria-busy={busy}
        className="bg-destructive text-white hover:bg-destructive/90 aria-disabled:cursor-default aria-disabled:opacity-60"
        onClick={() => void confirm()}>
        {busy ? "Đang gỡ…" : "Gỡ gói"}
      </Button>
    </div>
  </ModalDialog>;
}
