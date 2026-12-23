import { zodResolver } from "@hookform/resolvers/zod";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useDeferredValue, useState } from "react";
import { useController, useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { machineDetailSchema, machineListSchema } from "../machines/contracts";
import { severityLabels, sourceLabels, statusLabels, type GroupNames } from "./contracts";
import { alertFilterForm, alertFilterParams, alertFilterSchema, type AlertFilterForm } from "./filter-params";

// Lớp Tailwind của ô chọn, cùng cỡ và viền với Input để hàng lọc thẳng hàng.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Tên Máy của một machine_id, để ô chọn và dòng "Đang lọc" hiện tên thay cho UUID. Rỗng khi địa chỉ không
// lọc theo Máy, chưa đọc được hoặc người xem không được xem Máy đó.
export function useMachineName(machineID: string): string {
  const { request } = useAuth();
  const machine = useQuery({
    queryKey: ["alert-filter-machine", machineID],
    enabled: z.uuid().safeParse(machineID).success, // Giá trị trên địa chỉ do người dùng sửa được.
    queryFn: async ({ signal }) => machineDetailSchema.parse(await request<unknown>(`/machines/${machineID}`, { signal })),
  });
  return machine.data?.hostname ?? "";
}

// Một nhóm ô đánh dấu của bộ lọc nhiều giá trị. fieldset cho trình đọc màn hình biết các ô cùng thuộc legend.
function CheckGroup({ legend, labels, disabled, field }: {
  legend: string;
  labels: Readonly<Record<string, string>>; // Mã của API → nhãn, theo thứ tự hiện.
  disabled?: boolean;
  field: { value: string[]; onChange: (next: string[]) => void };
}) {
  return <fieldset disabled={disabled} className="space-y-1 disabled:opacity-60">
    <legend className="text-sm font-semibold">{legend}</legend>
    <div className="flex flex-wrap gap-x-4">
      {Object.entries(labels).map(([value, label]) => <label key={value} className="flex min-h-8 items-center gap-2 text-sm">
        <input type="checkbox" checked={field.value.includes(value)} onChange={(event) => {
          // Giữ thứ tự của labels, để cùng một lựa chọn luôn cho cùng một địa chỉ.
          field.onChange(Object.keys(labels).filter((key) => key === value ? event.target.checked : field.value.includes(key)));
        }} />
        {label}
      </label>)}
    </div>
  </fieldset>;
}

// Form lọc và tìm cảnh báo (06.19 mục 6.2).
//
// - params:  bộ lọc đang áp dụng, lấy từ địa chỉ trang, không kèm mốc trang. Địa chỉ đổi từ ngoài form (liên
//            kết, nút quay lại) thì form đổi theo mà không gắn lại, để không mất tiêu điểm bàn phím.
// - groups:  nhóm người xem được thấy.
// - onApply: nhận địa chỉ mới của trang.
export function AlertFilters({ params, groups, onApply }: {
  params: URLSearchParams;
  groups: GroupNames;
  onApply: (next: URLSearchParams) => void;
}) {
  const { request } = useAuth();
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
  const [search, setSearch] = useState("");
  const q = useDeferredValue(search.trim());

  // Tìm Máy theo chuỗi người dùng gõ. Chỉ gọi khi đã có chữ: chuỗi rỗng sẽ liệt kê mọi Máy.
  const machines = useInfiniteQuery({
    queryKey: ["alert-filter-machines", q],
    enabled: q !== "",
    initialPageParam: null as string | null,
    queryFn: async ({ signal, pageParam }) => {
      const query = new URLSearchParams({ q });
      if (pageParam) query.set("cursor", pageParam);
      return machineListSchema.parse(await request<unknown>(`/machines?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  const options = machines.isError ? [] : machines.data?.pages.flatMap((page) => page.items) ?? [];
  const machineName = useMachineName(machine.field.value);

  // Đặt lại cả những ô đã gõ mà chưa áp dụng, kể cả khi địa chỉ vốn đã không lọc gì.
  function clear() {
    reset(alertFilterForm(new URLSearchParams()));
    setSearch("");
    onApply(new URLSearchParams());
  }

  // Nối lời nhắn lỗi vào ô nhập. FormField đặt id lời nhắn là "<id>-error".
  const invalid = (id: string, message: string | undefined) =>
    ({ "aria-invalid": Boolean(message), "aria-describedby": message ? `${id}-error` : undefined });

  return <form aria-label="Bộ lọc cảnh báo" noValidate onSubmit={handleSubmit((form) => onApply(alertFilterParams(form)))}
    className="space-y-3 rounded-lg border border-border bg-card p-4">
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <FormField id="alert-filter-q" label="Tìm cảnh báo" error={errors.q?.message}>
        <Input id="alert-filter-q" type="search" placeholder="Tên luật, tên Máy, IP, mã băm, tài khoản"
          {...invalid("alert-filter-q", errors.q?.message)} {...register("q")} />
      </FormField>
      <FormField id="alert-filter-find-machine" label="Tìm Máy">
        <Input id="alert-filter-find-machine" type="search" placeholder="Tên hoặc ID Máy" value={search}
          onChange={(event) => setSearch(event.target.value)} />
      </FormField>
      <FormField id="alert-filter-machine" label="Máy">
        <select id="alert-filter-machine" className={selectClass} {...machine.field}>
          <option value="">Tất cả Máy</option>
          {machine.field.value && !options.some((option) => option.machine_id === machine.field.value) &&
            <option value={machine.field.value}>{machineName || machine.field.value}</option>}
          {options.map((option) => <option key={option.machine_id} value={option.machine_id}>{option.hostname} · {option.machine_id}</option>)}
        </select>
      </FormField>
      <FormField id="alert-filter-group" label="Nhóm">
        <select id="alert-filter-group" className={selectClass} {...group.field}>
          <option value="">Tất cả nhóm</option>
          {group.field.value && !groups.has(group.field.value) && <option value={group.field.value}>{group.field.value}</option>}
          {[...groups].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </select>
      </FormField>
    </div>
    {q && machines.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tìm Máy…</p>}
    {q && machines.isSuccess && options.length === 0 && <p role="status" className="text-sm text-muted-foreground">Không tìm thấy Máy phù hợp.</p>}
    {machines.isError && <FormAlert>{apiErrorMessage(machines.error)} <Button variant="outline" onClick={() => void machines.refetch()}>Thử lại tìm Máy</Button></FormAlert>}
    {machines.hasNextPage && !machines.isError && <Button variant="outline" disabled={machines.isFetchingNextPage} onClick={() => void machines.fetchNextPage()}>
      {machines.isFetchingNextPage ? "Đang tải…" : "Tải thêm Máy"}
    </Button>}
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
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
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
