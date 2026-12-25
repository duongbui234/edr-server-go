import { useMutation } from "@tanstack/react-query";
import { useId } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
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
  const titleID = useId();
  const send = useMutation({
    mutationFn: async () => commandSchema.parse(await request<unknown>(`/commands/${command.command_id}/cancel`, { method: "POST" })),
    onSuccess: onDone,
    onError: (error) => {
      const refusal = error instanceof ApiError ? cancelRefusal(error.code) : null;
      if (refusal) onRefused(refusal);
    },
  });
  return <ModalDialog labelledBy={titleID} busy={send.isPending} onClose={onClose} className="w-[min(92vw,30rem)] space-y-4">
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">{command.restore
      ? `Huỷ lệnh khôi phục ${command.restore.file_name} trên ${machineHostname(command.hostname ?? "")}?` : `Huỷ lệnh quét ${machineHostname(command.hostname ?? "")}?`}</h2>
    <p className="text-sm">Agent chưa nhận lệnh này. {command.restore ? "Tệp ở lại khu cách ly, và ngoại lệ tệp sinh ra cùng lệnh được gỡ."
      : "Máy sẽ không quét theo lệnh này nữa."}</p>
    {send.isError && <FormAlert>{commandErrorMessage(send.error)}</FormAlert>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={send.isPending} onClick={onClose}>Không huỷ</Button>
      <Button disabled={send.isPending} onClick={() => send.mutate()}>{send.isPending ? "Đang huỷ…" : "Huỷ lệnh"}</Button>
    </div>
  </ModalDialog>;
}
