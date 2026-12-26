import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useController, useForm, useWatch } from "react-hook-form";
import { FormField } from "../components/auth-form";
import { CheckGroup } from "../components/check-group";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { GroupSelect } from "../groups/group-select";
import { MachinePicker } from "../machines/picker";
import { severityLabels, sourceLabels, statusLabels } from "./contracts";
import { alertFilterForm, alertFilterParams, alertFilterSchema, type AlertFilterForm } from "./filter-params";

// Lớp Tailwind của ô chọn, cùng cỡ và viền với Input để hàng lọc thẳng hàng.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Form lọc và tìm cảnh báo (06.19 mục 6.2).
//
// - params:  bộ lọc đang áp dụng, lấy từ địa chỉ trang, không kèm mốc trang. Địa chỉ đổi từ ngoài form (liên
//            kết, nút quay lại) thì form đổi theo mà không gắn lại, để không mất tiêu điểm bàn phím.
// - onApply: nhận địa chỉ mới của trang.
export function AlertFilters({ params, onApply }: {
  params: URLSearchParams;
  onApply: (next: URLSearchParams) => void;
}) {
  const { register, handleSubmit, reset, control, formState: { errors } } = useForm<AlertFilterForm>({
    resolver: zodResolver(alertFilterSchema),
    values: alertFilterForm(params),
  });
  const statuses = useController({ control, name: "statuses" });
  const severities = useController({ control, name: "severities" });
  const sources = useController({ control, name: "sources" });
  const machine = useController({ control, name: "machineID" });
  const group = useController({ control, name: "groupID" });
  const stillActive = useWatch({ control, name: "stillActive" });
  const [resets, setResets] = useState(0); // Đổi key của ô chọn Máy để xoá chữ đang tìm.

  // Đặt lại cả những ô đã gõ mà chưa áp dụng, kể cả khi địa chỉ vốn đã không lọc gì.
  function clear() {
    reset(alertFilterForm(new URLSearchParams()));
    setResets(resets + 1);
    onApply(new URLSearchParams());
  }

  // Nối lời nhắn lỗi vào ô nhập. FormField đặt id lời nhắn là "<id>-error".
  const invalid = (id: string, message: string | undefined) =>
    ({ "aria-invalid": Boolean(message), "aria-describedby": message ? `${id}-error` : undefined });

  return <form aria-label="Bộ lọc cảnh báo" noValidate onSubmit={handleSubmit((form) => onApply(alertFilterParams(form)))}
    className="space-y-3 rounded-lg border border-border bg-card p-4">
    <div className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <FormField id="alert-filter-q" label="Tìm cảnh báo" error={errors.q?.message}>
        <Input id="alert-filter-q" type="search" placeholder="Tên luật, tên Máy, IP, mã băm, tài khoản"
          {...invalid("alert-filter-q", errors.q?.message)} {...register("q")} />
      </FormField>
      <MachinePicker key={resets} idPrefix="alert-filter" field={machine.field} />
      <GroupSelect id="alert-filter-group" filterBy="received" {...group.field} />
    </div>
    <div className="grid gap-3 lg:grid-cols-3">
      <div>
        <CheckGroup legend="Trạng thái" labels={statusLabels} disabled={stillActive} field={statuses.field} />
        <label className="flex min-h-8 items-center gap-2 text-sm">
          <input type="checkbox" {...register("stillActive")} />
          Đã xử lý còn tiếp diễn
        </label>
      </div>
      <CheckGroup legend="Mức độ" labels={severityLabels} field={severities.field} />
      <CheckGroup legend="Nơi phát hiện" labels={sourceLabels} field={sources.field} />
    </div>
    <div className="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <FormField id="alert-filter-rule" label="ID luật" error={errors.ruleID?.message}>
        <Input id="alert-filter-rule" spellCheck={false} autoCapitalize="none"
          {...invalid("alert-filter-rule", errors.ruleID?.message)} {...register("ruleID")} />
      </FormField>
      <FormField id="alert-filter-basis" label="Mốc thời gian">
        <select id="alert-filter-basis" className={selectClass} {...register("basis")}>
          <option value="received">Giờ nhận</option>
          <option value="event">Giờ phát sinh</option>
        </select>
      </FormField>
      <FormField id="alert-filter-from" label="Từ giờ">
        <Input id="alert-filter-from" type="datetime-local" step="0.001" {...register("from")} />
      </FormField>
      <FormField id="alert-filter-to" label="Đến giờ" error={errors.to?.message}>
        <Input id="alert-filter-to" type="datetime-local" step="0.001"
          {...invalid("alert-filter-to", errors.to?.message)} {...register("to")} />
      </FormField>
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-xs text-muted-foreground">Giờ theo trình duyệt. Không chọn giờ thì không giới hạn.</p>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" onClick={clear}>Đặt lại</Button>
        <Button type="submit">Áp dụng</Button>
      </div>
    </div>
  </form>;
}
