import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useRef, type FormEvent } from "react";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";

// Target được chụp từ phần Danh tính đang mở sau khi API đã đối chiếu ID Máy.
type Target = {
  machineID: string;
  hostname: string;
  agentID: string;
  serial: string;
  revoked: boolean;
};

// EmergencyRevocation hiển thị xác nhận cho một chứng chỉ cụ thể. DetailContent
// dùng key của Máy, Agent và chứng chỉ để đóng hộp khi đích đã đổi.
export function EmergencyRevocation({ machineID, hostname, agentID, serial, revoked }: Target) {
  const { request, session } = useAuth();
  const client = useQueryClient();
  const dialog = useRef<HTMLDialogElement>(null);
  const headingID = useId();
  const reasonID = useId();
  const mutation = useMutation({
    mutationFn: (reason: string) => request<void>(`/machines/${machineID}/agents/${agentID}/certificates/${serial}/revoke`, {
      method: "POST",
      body: { reason },
    }),
    onSuccess: () => {
      dialog.current?.close();
      void client.invalidateQueries({ queryKey: ["machines", "detail", machineID] });
      void client.invalidateQueries({ queryKey: ["machines", "list"] });
    },
  });
  if (session?.role !== "administrator") return null;
  if (mutation.isSuccess) return <FormNotice>Đã thu hồi chứng chỉ.</FormNotice>;
  if (revoked) return null;

  // Lý do từ danh sách 06.23. Trình duyệt kiểm required, server kiểm lại mã.
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const reason = new FormData(event.currentTarget).get("reason");
    if (!mutation.isPending && typeof reason === "string" && reason) mutation.mutate(reason);
  }

  return <>
    <Button variant="outline" onClick={() => {
      mutation.reset();
      dialog.current?.showModal();
    }}>Thu hồi chứng chỉ…</Button>
    <dialog ref={dialog} aria-labelledby={headingID}
      className="m-auto max-h-[90dvh] w-[min(92vw,28rem)] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45"
      onKeyDown={(event) => {
        // Ngăn Máy cũng bắt Escape; chỉ giao thao tác này cho hộp xác nhận.
        if (event.key === "Escape") event.stopPropagation();
      }}
      onCancel={(event) => {
        event.stopPropagation();
        if (mutation.isPending) event.preventDefault();
      }}
      onClose={(event) => {
        event.stopPropagation();
        // Hộp còn mở nghĩa là ngăn Máy vừa đóng rồi mở lại nó để đưa lên trên; lý do đang chọn phải còn nguyên.
        if (!event.currentTarget.open) event.currentTarget.querySelector("form")?.reset();
      }}
    >
      <h3 id={headingID} className="text-base font-semibold">Thu hồi chứng chỉ khẩn cấp</h3>
      <dl className="my-4 grid gap-2 text-sm">
        <div><dt className="font-semibold">Máy</dt><dd className="wrap-anywhere">{hostname}</dd></div>
        <div><dt className="font-semibold">Agent ID</dt><dd className="wrap-anywhere"><code>{agentID}</code></dd></div>
        <div><dt className="font-semibold">Số sê-ri chứng chỉ</dt><dd className="wrap-anywhere"><code>{serial}</code></dd></div>
      </dl>
      <form className="space-y-4" onSubmit={submit}>
        <FormField id={reasonID} label="Lý do thu hồi">
          <select id={reasonID} name="reason" required disabled={mutation.isPending}
            className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm">
            <option value="">Chọn lý do</option>
            <option value="suspected_key_exposure">Nghi lộ khóa riêng</option>
            <option value="confirmed_key_exposure">Xác nhận lộ khóa riêng</option>
            <option value="other_security_incident">Sự cố bảo mật khác</option>
          </select>
        </FormField>
        {mutation.isError && <FormAlert>{apiErrorMessage(mutation.error)}</FormAlert>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" disabled={mutation.isPending} onClick={() => dialog.current?.close()}>Hủy</Button>
          <Button type="submit" className="bg-destructive text-white hover:bg-destructive/90"
            disabled={mutation.isPending}>Xác nhận thu hồi</Button>
        </div>
      </form>
    </dialog>
  </>;
}
