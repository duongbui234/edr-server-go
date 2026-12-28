import { useState } from "react";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { emailRuleSchema, type EmailRule } from "./contracts";

export type ConfirmAction = "disable" | "delete";

// Hộp xác nhận trước khi tắt hay xoá một quy tắc (06.19 mục 23). Cả hai không rút lại email đã xếp, nên hộp nói rõ
// điều đó trước khi bấm.
export function ConfirmRuleDialog({ rule, action, changesPending, onDone, onStale, onClose }: {
  rule: EmailRule; // Quy tắc bị tắt hay xoá.
  action: ConfirmAction;
  changesPending: boolean; // Thay đổi trước đó còn chưa tới bên gửi email.
  onDone: (message: string) => void; // API đã ghi.
  onStale: (message: string) => void; // Quy tắc đã đổi hay mất từ lúc mở hộp.
  onClose: () => void;
}) {
  const { request } = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function confirm() {
    setBusy(true);
    setError("");
    try {
      if (action === "delete") {
        await request<void>(`/email-rules/${rule.rule_id}?revision=${rule.revision}`, { method: "DELETE" });
        onDone(`Đã xoá quy tắc ${rule.name}.`);
      } else {
        emailRuleSchema.parse(await request<unknown>(`/email-rules/${rule.rule_id}`, {
          method: "PUT", body: setEnabledBody(rule, false),
        }));
        onDone(`Đã tắt quy tắc ${rule.name}.`);
      }
    } catch (error) {
      if (error instanceof ApiError && (error.code === "VERSION_CONFLICT" || error.status === 404)) {
        onStale("Quy tắc đã được người khác thay đổi. Danh sách đã tải lại.");
        return;
      }
      setError(apiErrorMessage(error));
      setBusy(false);
    }
  }

  const verb = action === "delete" ? "Xoá" : "Tắt";
  return <ModalDialog labelledBy="confirm-rule-heading" describedBy="confirm-rule-warning" busy={busy} onClose={onClose}
    className="w-[min(460px,calc(100vw-2rem))]">
    <h2 id="confirm-rule-heading" className="text-base font-semibold break-all">{verb} quy tắc {rule.name}?</h2>
    <div id="confirm-rule-warning" className="mt-3 grid gap-2 text-sm">
      <p>Email đã xếp trước lúc này vẫn được gửi tới người nhận hiện tại. Muốn chặn một địa chỉ thì sửa danh sách người nhận trước.</p>
      {changesPending && <p className="text-destructive">Gỡ người nhận chưa có hiệu lực cho tới khi đường sang bên gửi email thông.</p>}
    </div>
    {error && <div className="mt-3"><FormAlert>{error}</FormAlert></div>}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>Huỷ</Button>
      <Button disabled={busy} className={action === "delete" ? "bg-destructive text-white hover:bg-destructive/90" : undefined}
        onClick={() => void confirm()}>
        {busy ? "Đang lưu…" : `${verb} quy tắc`}
      </Button>
    </div>
  </ModalDialog>;
}

// Thân PUT chỉ đổi bật hay tắt: API thay toàn bộ nội dung, nên gửi lại mọi ô đang có.
export function setEnabledBody(rule: EmailRule, enabled: boolean) {
  const { name, min_severity, group_id, sources, recipients, digest_minutes, revision } = rule;
  return { name, min_severity, group_id, sources, recipients, digest_minutes, enabled, revision };
}
