import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation } from "@tanstack/react-query";
import { useId, useLayoutEffect, useRef, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  exclusionPath, iocErrorMessage, reasonForm, revokedSchema, stopForm, type IocEntry, type IocList, type ReasonForm, type StopForm,
} from "./contracts";

// Hộp thoại của ba thao tác đổi danh sách IoC ngoài việc nhập tệp (06.17 mục 3.4): thu hồi hoặc loại trừ một
// giá trị, bỏ loại trừ, xoá cả danh sách. Cả ba bắt buộc ghi lý do, vì lý do vào nhật ký kiểm toán.

const dialogClass = "m-auto max-h-[90dvh] w-[min(92vw,34rem)] overflow-y-auto rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45";
const number = new Intl.NumberFormat("vi-VN");

// Khung chung: mở ngay khi được dựng, Escape và "Huỷ" đóng, đang gửi thì chờ xong.
//
// - title:   câu hỏi của hộp, cũng là tên truy cập.
// - busy:    đang gửi.
// - onClose: người dùng thôi.
function Dialog({ title, busy, onClose, children }: { title: string; busy: boolean; onClose: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleID = useId();
  // Layout effect để close() chạy khi hộp còn trên trang: nhờ vậy trình duyệt trả tiêu điểm về nút đã mở hộp.
  useLayoutEffect(() => {
    const node = dialog.current;
    node?.showModal();
    return () => node?.close();
  }, []);
  return <dialog ref={dialog} aria-labelledby={titleID} className={dialogClass}
    onCancel={(event) => {
      event.preventDefault(); // Trang tự gỡ hộp, để trạng thái của React khớp với màn hình.
      if (!busy) onClose();
    }}>
    <h3 id={titleID} className="text-base font-semibold wrap-anywhere">{title}</h3>
    {children}
  </dialog>;
}

// Hai nút cuối hộp.
function Actions({ busy, submit, onClose }: { busy: boolean; submit: string; onClose: () => void }) {
  return <div className="flex flex-wrap justify-end gap-2">
    <Button variant="outline" disabled={busy} onClick={onClose}>Huỷ</Button>
    <Button type="submit" disabled={busy}>{submit}</Button>
  </div>;
}

// Hai cách tắt một IoC, đặt cạnh nhau, mỗi cách đúng một câu nói nó khác cách kia ở đâu.
const stops = [
  { value: "revoke", label: "Thu hồi", hint: "Bản này sai: lần nhập sau vẫn có giá trị này thì nó có hiệu lực lại. Với nguồn TAXII: chỉ khi nguồn phát hành bản mới hơn." },
  { value: "exclude", label: "Loại trừ", hint: "Với chúng ta, giá trị này không bao giờ là dấu hiệu xấu, dù danh sách nào có nó." },
] as const;

// Hỏi cách tắt một giá trị báo nhầm. Cả hai cách áp cho mọi danh sách đang có giá trị.
//
// - entry:   dòng người dùng bấm, hay IoC của một cảnh báo; chỉ cần giá trị.
// - onDone:  đã làm xong; nhận câu báo cho trang.
// - onClose: thôi.
export function StopIocDialog({ entry, onDone, onClose }: { entry: Pick<IocEntry, "value">; onDone: (notice: string) => void; onClose: () => void }) {
  const { request } = useAuth();
  const groupID = useId();
  const reasonID = useId();
  const { register, handleSubmit, watch, formState: { errors } } = useForm<StopForm>({
    resolver: zodResolver(stopForm), defaultValues: { reason: "" },
  });
  const action = watch("action"); // undefined tới khi người dùng chọn: không chọn hộ.
  const send = useMutation({
    mutationFn: async ({ action, reason }: StopForm) => {
      const body = { value: entry.value, reason };
      if (action === "exclude") {
        await request<unknown>("/ioc/exclusions", { method: "POST", body });
        return `Đã loại trừ ${entry.value}.`;
      }
      const { lists } = revokedSchema.parse(await request<unknown>("/ioc/revoke", { method: "POST", body }));
      return `Đã thu hồi ${entry.value} ở ${number.format(lists)} danh sách.`;
    },
    onSuccess: onDone,
  });

  return <Dialog title={`Tắt IoC ${entry.value}?`} busy={send.isPending} onClose={onClose}>
    <p className="my-3 text-sm">Cả hai cách chỉ dừng kết quả mới; cảnh báo đã tạo giữ nguyên.</p>
    <form noValidate className="space-y-3" onSubmit={handleSubmit((values) => send.mutate(values))}>
      <fieldset aria-describedby={errors.action ? `${groupID}-error` : undefined}>
        <legend className="text-sm font-semibold">Cách tắt</legend>
        <div className="mt-1.5 grid gap-3 sm:grid-cols-2">
          {stops.map((stop) => <label key={stop.value}
            className="flex cursor-pointer items-start gap-2 rounded-[7px] border border-input p-3 text-sm has-checked:border-primary">
            <input type="radio" value={stop.value} {...register("action")} className="mt-1" />
            <span>
              <span className="block font-semibold">{stop.label}</span>
              {stop.hint}
            </span>
          </label>)}
        </div>
        {errors.action && <p id={`${groupID}-error`} className="mt-1.5 text-sm text-destructive">{errors.action.message}</p>}
      </fieldset>
      <FormField id={reasonID} label="Lý do" error={errors.reason?.message}>
        <Input id={reasonID} maxLength={500} autoComplete="off" {...register("reason")} aria-invalid={Boolean(errors.reason)}
          aria-describedby={errors.reason ? `${reasonID}-error` : undefined} />
      </FormField>
      {send.isError && <FormAlert>{iocErrorMessage(send.error)}</FormAlert>}
      <Actions busy={send.isPending} onClose={onClose}
        submit={stops.find((stop) => stop.value === action)?.label ?? "Xác nhận"} />
    </form>
  </Dialog>;
}

// Biểu mẫu một ô lý do, cho bỏ loại trừ và xoá danh sách.
function ReasonForm({ submit, busy, error, onSend, onClose }: {
  submit: string;
  busy: boolean;
  error: string | null;
  onSend: (reason: string) => void;
  onClose: () => void;
}) {
  const reasonID = useId();
  const { register, handleSubmit, formState: { errors } } = useForm<ReasonForm>({
    resolver: zodResolver(reasonForm), defaultValues: { reason: "" },
  });
  return <form noValidate className="space-y-3" onSubmit={handleSubmit(({ reason }) => onSend(reason))}>
    <FormField id={reasonID} label="Lý do" error={errors.reason?.message}>
      <Input id={reasonID} maxLength={500} autoComplete="off" {...register("reason")} aria-invalid={Boolean(errors.reason)}
        aria-describedby={errors.reason ? `${reasonID}-error` : undefined} />
    </FormField>
    {error && <FormAlert>{error}</FormAlert>}
    <Actions busy={busy} submit={submit} onClose={onClose} />
  </form>;
}

// Hỏi trước khi bỏ loại trừ value. Giá trị còn trong danh sách nào đó sẽ được đối chiếu lại, kể cả 7 ngày qua.
export function UnexcludeDialog({ value, onDone, onClose }: { value: string; onDone: (notice: string) => void; onClose: () => void }) {
  const { request } = useAuth();
  const send = useMutation({
    mutationFn: (reason: string) => request<unknown>(exclusionPath(value), { method: "DELETE", body: { reason } }),
    onSuccess: () => onDone(`Đã bỏ loại trừ ${value}.`),
  });
  return <Dialog title={`Bỏ loại trừ ${value}?`} busy={send.isPending} onClose={onClose}>
    <p className="my-3 text-sm">
      Danh sách nào còn giá trị này thì nó có hiệu lực lại, và được đối chiếu lùi 7 ngày như một IoC mới.
    </p>
    <ReasonForm submit="Bỏ loại trừ" busy={send.isPending} error={send.isError ? iocErrorMessage(send.error) : null}
      onSend={(reason) => send.mutate(reason)} onClose={onClose} />
  </Dialog>;
}

// Hỏi trước khi xoá cả danh sách list. Số bản đi cùng yêu cầu, nên người khác vừa nhập lại thì server từ chối.
export function DeleteListDialog({ list, onDone, onClose }: { list: IocList; onDone: (notice: string) => void; onClose: () => void }) {
  const { request } = useAuth();
  const send = useMutation({
    mutationFn: (reason: string) => request<unknown>(`/ioc/lists/${list.list_id}`, {
      method: "DELETE", body: { revision: list.revision, reason },
    }),
    onSuccess: () => onDone(`Đã xoá danh sách ${list.name}.`),
  });
  const total = list.active + list.expired + list.revoked + list.excluded;
  return <Dialog title={`Xoá danh sách ${list.name}?`} busy={send.isPending} onClose={onClose}>
    <p className="my-3 text-sm">
      Xoá {number.format(total)} IoC của danh sách này, gồm {number.format(list.active)} đang hiệu lực. Giá trị còn ở
      danh sách khác vẫn được đối chiếu. Cảnh báo đã tạo giữ nguyên.
    </p>
    <ReasonForm submit="Xoá danh sách" busy={send.isPending} error={send.isError ? iocErrorMessage(send.error) : null}
      onSend={(reason) => send.mutate(reason)} onClose={onClose} />
  </Dialog>;
}
