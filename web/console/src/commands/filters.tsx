import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useController, useForm } from "react-hook-form";
import type { GroupNames } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormField } from "../components/auth-form";
import { CheckGroup } from "../components/check-group";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { MachinePicker } from "../machines/picker";
import { stateLabels } from "./contracts";
import { commandFilterForm, commandFilterParams, commandFilterSchema, type CommandFilterForm } from "./filter-params";

// Form lọc danh sách lệnh (LLD 9.3 mục 9).
//
// - params:  bộ lọc đang áp dụng, lấy từ địa chỉ trang, không kèm mốc trang. Địa chỉ đổi từ ngoài form (liên
//            kết, nút quay lại) thì form đổi theo.
// - groups:  nhóm người xem được thấy.
// - onApply: nhận địa chỉ mới của trang.
export function CommandFilters({ params, groups, onApply }: {
  params: URLSearchParams;
  groups: GroupNames;
  onApply: (next: URLSearchParams) => void;
}) {
  const { session } = useAuth();
  const { register, handleSubmit, reset, setValue, control, formState: { errors } } = useForm<CommandFilterForm>({
    resolver: zodResolver(commandFilterSchema),
    values: commandFilterForm(params),
  });
  const machine = useController({ control, name: "machineID" });
  const group = useController({ control, name: "groupID" });
  const states = useController({ control, name: "states" });
  const [resets, setResets] = useState(0); // Đổi key của ô chọn Máy để xoá chữ đang tìm.
  const submit = handleSubmit((form) => onApply(commandFilterParams(form)));

  // Đặt lại cả những ô đã gõ mà chưa áp dụng, kể cả khi địa chỉ vốn đã không lọc gì.
  function clear() {
    reset(commandFilterForm(new URLSearchParams()));
    setResets(resets + 1);
    onApply(new URLSearchParams());
  }

  // Ghi tên thật của người xem lên địa chỉ, để người khác mở địa chỉ này vẫn thấy đúng các lệnh đó.
  function mine(username: string) {
    setValue("author", username);
    void submit();
  }

  // Nối lời nhắn lỗi vào ô nhập. FormField đặt id lời nhắn là "<id>-error".
  const invalid = (id: string, message: string | undefined) =>
    ({ "aria-invalid": Boolean(message), "aria-describedby": message ? `${id}-error` : undefined });

  return <form aria-label="Bộ lọc lệnh" noValidate onSubmit={submit} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      <MachinePicker key={resets} idPrefix="command-filter" field={machine.field} />
      <FormField id="command-filter-group" label="Nhóm">
        <select id="command-filter-group" className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground" {...group.field}>
          <option value="">Tất cả nhóm</option>
          {group.field.value && !groups.has(group.field.value) && <option value={group.field.value}>{group.field.value}</option>}
          {[...groups].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
      <FormField id="command-filter-author" label="Người tạo" error={errors.author?.message}>
        <div className="flex gap-2">
          <Input id="command-filter-author" spellCheck={false} autoCapitalize="none" placeholder="Đúng tên đăng nhập"
            {...invalid("command-filter-author", errors.author?.message)} {...register("author")} />
          {session?.username && <Button variant="outline" className="shrink-0" onClick={() => mine(session.username)}>Của tôi</Button>}
        </div>
      </FormField>
      <FormField id="command-filter-from" label="Từ giờ">
        <Input id="command-filter-from" type="datetime-local" step="0.001" {...register("from")} />
      </FormField>
      <FormField id="command-filter-to" label="Đến giờ" error={errors.to?.message}>
        <Input id="command-filter-to" type="datetime-local" step="0.001"
          {...invalid("command-filter-to", errors.to?.message)} {...register("to")} />
      </FormField>
    </div>
    <CheckGroup legend="Trạng thái" labels={stateLabels} field={states.field} />
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-xs text-muted-foreground">Giờ tạo lệnh, theo trình duyệt. Không chọn giờ thì không giới hạn.</p>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" onClick={clear}>Đặt lại</Button>
        <Button type="submit">Áp dụng</Button>
      </div>
    </div>
  </form>;
}
