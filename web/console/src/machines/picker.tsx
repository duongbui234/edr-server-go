import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useDeferredValue, useState } from "react";
import { z } from "zod";
import { apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { machineDetailSchema, machineListSchema } from "./contracts";

// Tên Máy của một machine_id, để ô chọn và dòng "Đang lọc" hiện tên thay cho UUID. Rỗng khi địa chỉ không
// lọc theo Máy, chưa đọc được hoặc người xem không được xem Máy đó.
export function useMachineName(machineID: string): string {
  const { request } = useAuth();
  const machine = useQuery({
    queryKey: ["filter-machine", machineID],
    enabled: z.uuid().safeParse(machineID).success, // Giá trị trên địa chỉ do người dùng sửa được.
    queryFn: async ({ signal }) => machineDetailSchema.parse(await request<unknown>(`/machines/${machineID}`, { signal })),
  });
  return machine.data?.hostname ?? "";
}

// Hai ô "Tìm Máy" và "Máy" của một form lọc, đặt trong lưới các ô của form. Lời báo tìm kiếm chiếm cả hàng, xếp sau các
// ô khác của lưới.
//
// - idPrefix: tiền tố id của các ô, để hai form trên một trang không trùng.
// - field:    machine_id đang chọn và nơi báo thay đổi, lấy từ useController; chuỗi rỗng là mọi Máy.
export function MachinePicker({ idPrefix, field }: {
  idPrefix: string;
  field: { value: string; onChange: (event: unknown) => void; onBlur: () => void; name: string; ref: (node: HTMLElement | null) => void };
}) {
  const { request } = useAuth();
  const [search, setSearch] = useState("");
  const q = useDeferredValue(search.trim());
  // Tìm Máy theo chuỗi người dùng gõ. Chỉ gọi khi đã có chữ: chuỗi rỗng sẽ liệt kê mọi Máy.
  const machines = useInfiniteQuery({
    queryKey: ["filter-machines", q],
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
  const machineName = useMachineName(field.value);

  return <>
    <FormField id={`${idPrefix}-find-machine`} label="Tìm Máy">
      <Input id={`${idPrefix}-find-machine`} type="search" placeholder="Tên hoặc ID Máy" value={search}
        onChange={(event) => setSearch(event.target.value)} />
    </FormField>
    <FormField id={`${idPrefix}-machine`} label="Máy">
      <select id={`${idPrefix}-machine`} className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground" {...field}>
        <option value="">Tất cả Máy</option>
        {field.value && !options.some((option) => option.machine_id === field.value) &&
          <option value={field.value}>{machineName || field.value}</option>}
        {options.map((option) => <option key={option.machine_id} value={option.machine_id}>{option.hostname} · {option.machine_id}</option>)}
      </select>
    </FormField>
    <div className="order-last col-span-full space-y-3 empty:hidden">
      {q && machines.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tìm Máy…</p>}
      {q && machines.isSuccess && options.length === 0 && <p role="status" className="text-sm text-muted-foreground">Không tìm thấy Máy phù hợp.</p>}
      {machines.isError && <FormAlert>{apiErrorMessage(machines.error)} <Button variant="outline" onClick={() => void machines.refetch()}>Thử lại tìm Máy</Button></FormAlert>}
      {machines.hasNextPage && !machines.isError && <Button variant="outline" disabled={machines.isFetchingNextPage} onClick={() => void machines.fetchNextPage()}>
        {machines.isFetchingNextPage ? "Đang tải…" : "Tải thêm Máy"}
      </Button>}
    </div>
  </>;
}
