import { useMutation } from "@tanstack/react-query";
import { useId, useLayoutEffect, useRef } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { machineHostname } from "../machines/contracts";
import { cancelRefusal, commandErrorMessage, commandSchema, type Command } from "./contracts";

// Hỏi lại trước khi huỷ một lệnh Chờ gửi (LLD 9.3 mục 9).
//
// - command:   lệnh lúc bấm nút.
// - onDone:    đã huỷ; nhận hồ sơ mới từ server.
// - onRefused: server nói không huỷ được nữa; nhận câu báo cho trang. Hỏi lại cũng vậy nên hộp đóng luôn.
// - onClose:   người dùng thôi.
export function CancelDialog({ command, onDone, onRefused, onClose }: {
  command: Command;
  onDone: (command: Command) => void;
  onRefused: (message: string) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  // Layout effect để close() chạy khi hộp còn trên trang: nhờ vậy trình duyệt trả tiêu điểm về nút đã mở hộp.
  useLayoutEffect(() => {
    const node = dialog.current;
    node?.showModal();
    return () => node?.close();
  }, []);
  const send = useMutation({
    mutationFn: async () => commandSchema.parse(await request<unknown>(`/commands/${command.command_id}/cancel`, { method: "POST" })),
    onSuccess: onDone,
    onError: (error) => {
      const refusal = error instanceof ApiError ? cancelRefusal(error.code) : null;
      if (refusal) onRefused(refusal);
    },
  });
  return <dialog ref={dialog} aria-labelledby={titleID}
    className="m-auto max-h-[90dvh] w-[min(92vw,30rem)] space-y-4 overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45"
    onCancel={(event) => {
      event.preventDefault(); // Trang tự gỡ hộp, để trạng thái của React khớp với màn hình.
      if (!send.isPending) onClose();
    }}
    onClose={(event) => {
      // Trình duyệt chỉ cho chặn Escape vài lần rồi tự đóng hộp. Đang gửi thì mở lại, để còn chỗ báo kết quả.
      if (event.currentTarget.open) return;
      if (send.isPending) event.currentTarget.showModal();
      else onClose();
    }}>
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">Huỷ lệnh quét {machineHostname(command.hostname ?? "")}?</h2>
    <p className="text-sm">Agent chưa nhận lệnh này. Máy sẽ không quét theo lệnh này nữa.</p>
    {send.isError && <FormAlert>{commandErrorMessage(send.error)}</FormAlert>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={send.isPending} onClick={onClose}>Không huỷ</Button>
      <Button disabled={send.isPending} onClick={() => send.mutate()}>{send.isPending ? "Đang huỷ…" : "Huỷ lệnh"}</Button>
    </div>
  </dialog>;
}
