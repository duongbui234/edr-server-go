import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { useForm } from "react-hook-form";
import { Link } from "react-router";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  quarantineEventsPath, releaseProblemText, releaseReasonSchema, returnBlockedText, rolloutSchema, type ContentRollout,
} from "./content-contracts";

// Ba nút của một bản đã ra Máy: Tạm dừng, Chạy tiếp và Quay lại bản trước (06.20 mục 27.2 và 33). Đường gọi ở
// internal/apigateway/content_rollout.go, quyền ở internal/identityaccess/routes.go.

// Gửi một nút rồi đưa tình hình mới vào trang. action là đoạn cuối của đường; body đúng những trường server nhận.
function useOperate() {
  const { request } = useAuth();
  const client = useQueryClient();
  return async (releaseID: string, action: "pause" | "resume" | "return", body: object) => {
    const after = rolloutSchema.parse(await request<unknown>(`/content-releases/${releaseID}/${action}`, { method: "POST", body }));
    client.setQueryData(["content-rollout"], after); // Bảng đổi ngay, không chờ lượt đọc lại.
    void client.invalidateQueries({ queryKey: ["content-releases"] });
    void client.invalidateQueries({ queryKey: ["packages"] });
  };
}

// Hàng nút dưới khối tình hình, chỉ cho Administrator. Tạm dừng và Chạy tiếp gửi thẳng, không hỏi lại; Quay lại mở hộp.
export function OperateButtons({ rollout, reload, onDone, onReturn }: {
  rollout: ContentRollout; // Tình hình đang hiện.
  reload: () => Promise<unknown>; // Đọc lại sau một lần bị từ chối.
  onDone: (message: string) => void;
  onReturn: () => void;
}) {
  const operate = useOperate();
  const blockedId = useId();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const { trial, released } = rollout;
  const blocked = released ? returnBlockedText(rollout) : null;

  async function send(releaseID: string, action: "pause" | "resume", body: object, message: string) {
    if (busy) return;
    setBusy(true);
    setProblem("");
    try {
      await operate(releaseID, action, body);
      onDone(message);
    } catch (error) {
      await reload();
      setProblem(releaseProblemText(error));
    }
    setBusy(false);
  }

  if (!trial && !released) return null;
  return <div className="grid gap-2">
    <div className="flex flex-wrap gap-2">
      {[released, trial].map((release) => release && <span key={release.release_id} className="contents">
        {/* Tạm dừng luôn bấm được, kể cả từ trang đã cũ: server không xét revision ở nút này. */}
        {!release.paused_at && <Button variant="outline" aria-busy={busy}
          onClick={() => void send(release.release_id, "pause", {}, `Đã tạm dừng ${release.version}.`)}>Tạm dừng {release.version}</Button>}
        {/* Bản đang bị giữ thì Cho đi tiếp ở dải cảnh báo mới là nút gỡ. */}
        {release.paused_at && !release.held_at && <Button variant="outline" aria-busy={busy}
          onClick={() => void send(release.release_id, "resume", { revision: rollout.revision }, `Đã cho ${release.version} chạy tiếp.`)}>
          Chạy tiếp {release.version}</Button>}
      </span>)}
      {released && <Button variant="outline" disabled={blocked !== null} aria-describedby={blocked ? blockedId : undefined} onClick={onReturn}>
        Quay lại bản trước
      </Button>}
    </div>
    {blocked && <p id={blockedId} className="text-muted-foreground">{blocked}</p>}
    {problem && <FormAlert>{problem}</FormAlert>}
  </div>;
}

// Hộp Quay lại: lý do bắt buộc, và nói rõ tệp bị cách ly nhầm không tự trở về (06.20 mục 33).
export function ReturnDialog({ rollout, reload, onDone, onClose, onQuarantined }: {
  rollout: ContentRollout; // Tình hình lúc mở hộp; hộp chỉ mở khi có bản đang phát hành và bản trước.
  reload: () => Promise<ContentRollout | undefined>;
  onDone: (message: string) => void;
  onClose: () => void;
  onQuarantined: () => void; // Mở danh sách Máy có tệp bị cách ly trong lúc thử.
}) {
  const operate = useOperate();
  const headingId = useId(), noteId = useId(), reasonId = useId();
  const [seen, setSeen] = useState(rollout); // Lượt đọc định kỳ không đổi số dưới tay người bấm.
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const { register, handleSubmit, formState: { errors } } = useForm({ resolver: zodResolver(releaseReasonSchema), defaultValues: { reason: "" } });
  const released = seen.released!, previous = seen.previous!;

  async function send(reason: string) {
    setBusy(true);
    setProblem("");
    try {
      await operate(released.release_id, "return", { revision: seen.revision, reason });
      onDone(`Đã quay lại ${previous.version}.`);
    } catch (error) {
      const latest = await reload();
      // Chỉ nhận tình hình mới khi vẫn là bản đó và còn bản trước; nếu không, giữ chữ đang hiện và để server từ chối.
      if (latest?.released?.release_id === released.release_id && latest.previous) setSeen(latest);
      setProblem(releaseProblemText(error));
      setBusy(false);
    }
  }

  return <ModalDialog labelledBy={headingId} describedBy={noteId} busy={busy} onClose={onClose} className="w-full max-w-md space-y-3 text-sm">
    <h2 id={headingId} className="text-base font-semibold wrap-anywhere">Quay lại bản trước?</h2>
    <p id={noteId}>
      Mọi Máy về {previous.version}. Tệp đã bị cách ly nhầm <strong>không</strong> tự trở về: mở từng Máy để khôi phục.
    </p>
    <ul className="grid gap-1">
      <li><Button variant="outline" disabled={busy} onClick={onQuarantined}>Máy có tệp bị cách ly trong lúc thử</Button></li>
      <li><Link className="text-primary underline" to={quarantineEventsPath(released)}>Sự kiện khắc phục tệp từ lúc bản này ra mọi Máy</Link></li>
    </ul>
    <form noValidate className="space-y-3" aria-busy={busy} onSubmit={handleSubmit(({ reason }) => send(reason))}>
      <FormField id={reasonId} label="Lý do" error={errors.reason?.message}>
        <Input id={reasonId} autoComplete="off" readOnly={busy} aria-required="true" {...register("reason")}
          aria-invalid={Boolean(errors.reason)} aria-describedby={errors.reason ? `${reasonId}-error` : `${reasonId}-hint`} />
        <p id={`${reasonId}-hint`} className="text-muted-foreground">Lý do vào nhật ký kiểm toán và lịch sử phát hành.</p>
      </FormField>
      {problem && <FormAlert>{problem}</FormAlert>}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={busy} onClick={onClose}>Thôi</Button>
        <Button type="submit" disabled={busy}>{busy ? "Đang gửi…" : "Quay lại"}</Button>
      </div>
    </form>
  </ModalDialog>;
}
