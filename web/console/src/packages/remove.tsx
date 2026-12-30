import { useId, useState } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { removeProblemText, sizeText, uploadPackageText, type StoredPackage } from "./contracts";

// Hộp xác nhận trước khi xoá một gói (06.20 mục 7.2 và 12). Bên nhận gói (Agent Management, hay Detection engine với
// gói luật) quyết có xoá được không, nên bấm rồi mới biết; server chờ câu trả lời vài giây rồi mới trả lời trang.
export function RemovePackageDialog({ item, reload, onDone, onClose }: {
  item: StoredPackage; // Gói người dùng bấm Xoá.
  reload: () => Promise<unknown>; // Đọc lại kho khi hộp còn mở, để dòng của gói khớp với câu lỗi trong hộp.
  onDone: (message: string) => void; // Gói đã xoá, hoặc server đã nhận việc và tự làm tiếp. Trang đóng hộp và đọc lại kho.
  onClose: () => void; // Người dùng không xoá nữa.
}) {
  const { request } = useAuth();
  const headingId = useId(), warningId = useId();
  const [busy, setBusy] = useState(false); // Đang chờ server; hộp không đóng được để còn chỗ báo kết quả.
  const [problem, setProblem] = useState(""); // Vì sao lần bấm gần nhất không xoá được.
  const name = uploadPackageText(item);

  async function confirm() {
    setBusy(true);
    setProblem("");
    try {
      // 204 không có thân: gói đã rời kho. 202 có thân: bên nhận chưa trả lời.
      const waiting = await request<{ state: string } | undefined>(`/packages/${item.id}`, { method: "DELETE" });
      const receiver = item.kind === "rules" ? "Detection engine" : "Agent Management"; // Bên mà server đang chờ.
      onDone(waiting ? `Đã nhận yêu cầu xoá ${name}. Server tự xoá nốt khi ${receiver} trả lời.` : `Đã xoá ${name}.`);
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) {
        onDone(`${name} không còn trong kho.`); // Người khác vừa xoá, hoặc lần bấm trước đã xong mà trang chưa biết.
        return;
      }
      setProblem(removeProblemText(error, item.kind));
      setBusy(false);
      await reload();
    }
  }

  return <ModalDialog labelledBy={headingId} describedBy={warningId} busy={busy} onClose={onClose} className="w-full max-w-md">
    <h2 id={headingId} className="text-base font-semibold wrap-anywhere">Xoá {name}?</h2>
    <p id={warningId} className="mt-3 text-sm">Lấy lại {sizeText(item.total_bytes)} trên đĩa máy chủ. Muốn dùng lại phải nhập lại tệp.</p>
    {problem && <div className="mt-3"><FormAlert>{problem}</FormAlert></div>}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>Không xoá</Button>
      <Button disabled={busy} className="bg-destructive text-white hover:bg-destructive/90" onClick={() => void confirm()}>
        {busy ? "Đang xoá…" : "Xoá gói"}
      </Button>
    </div>
  </ModalDialog>;
}
