import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type SubmitEvent } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { QueryField } from "../rules/query-field";
import { rangeLabel, savedErrorMessage, savedListSchema, savedQuerySchema, type SavedQuery } from "./saved";

// Lớp của ô chọn, cùng cỡ và viền với Input.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";
const queryKey = ["saved-queries"];
const basisLabels = { event: "Giờ phát sinh", received: "Giờ nhận" } as const;

// Chỉ Administrator và SOC Analyst lưu, sửa, xoá (LLD 9.9 mục 10). Trang ẩn nút cho
// Read-only; nơi chặn thật là server.
export function useCanSaveQueries(): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" || session?.role === "soc_analyst";
}

// Việc đang làm trong hộp thoại: lưu câu đang xem, sửa hay xoá một truy vấn đã lưu. groupFiltered là trang đang lọc theo
// nhóm Máy: câu truy vấn không diễn đạt được nhóm và nhóm con, nên phần đó không lưu được.
export type SavedAction =
  | { kind: "create"; query: string; range: number; basis: "event" | "received"; groupFiltered: boolean }
  | { kind: "edit" | "delete"; saved: SavedQuery };

// Danh sách truy vấn đã lưu, chia "Của tôi" và "Của đội". Chỉ đọc API khi người dùng mở
// khung này. onOpen chạy một truy vấn; trusted phân biệt thao tác thật với sự kiện dựng
// bằng script.
export function SavedQueries({ onOpen, onAction }: {
  onOpen: (saved: SavedQuery, trusted: boolean) => void; onAction: (action: SavedAction) => void;
}) {
  const { request, session } = useAuth();
  const canSave = useCanSaveQueries();
  const [open, setOpen] = useState(false);
  const list = useQuery({
    queryKey,
    enabled: open,
    queryFn: async ({ signal }) => savedListSchema.parse(await request<unknown>("/saved-queries", { signal })),
  });
  const groups = [
    { id: "saved-mine", title: "Của tôi", items: list.data?.items.filter((item) => item.mine) ?? [] },
    { id: "saved-team", title: "Của đội", items: list.data?.items.filter((item) => !item.mine) ?? [] },
  ];

  return <details className="rounded-lg border border-border bg-card p-4" onToggle={(event) => setOpen(event.currentTarget.open)}>
    <summary className="cursor-pointer text-sm font-semibold">Truy vấn đã lưu</summary>
    {list.isPending ? <p role="status" className="mt-2 text-sm text-muted-foreground">Đang tải truy vấn đã lưu…</p>
      : list.isError ? <div className="mt-2 space-y-2">
        <FormAlert>{savedErrorMessage(list.error)}</FormAlert>
        <Button variant="outline" onClick={() => void list.refetch()}>Thử lại</Button>
      </div>
        : <div className="mt-3 grid gap-4 lg:grid-cols-2">
          {groups.map((group) => <section key={group.id} aria-labelledby={group.id}>
            <h2 id={group.id} className="text-sm font-semibold text-muted-foreground">{group.title}</h2>
            {group.items.length === 0 ? <p className="py-2 text-sm">Chưa có truy vấn.</p>
              : <ul className="divide-y divide-border">
                {group.items.map((item) => <li key={item.query_id} className="flex items-start justify-between gap-2 py-2">
                  <div className="min-w-0">
                    <button type="button" className="cursor-pointer text-left text-sm font-semibold text-primary underline wrap-anywhere"
                      onClick={(event) => onOpen(item, event.isTrusted)}>{item.name}</button>
                    <p className="text-xs text-muted-foreground">
                      {rangeLabel(item.range_seconds)} · {basisLabels[item.time_basis]}
                      {!item.mine && ` · của ${item.owner_name}`}
                      {item.mine && item.shared && " · đang chia sẻ"}
                    </p>
                    <code className="block text-xs wrap-anywhere">{item.query}</code>
                  </div>
                  {canSave && (item.mine || session?.role === "administrator") && <div className="flex shrink-0 gap-2">
                    <Button variant="outline" aria-label={`Sửa ${item.name}`} onClick={() => onAction({ kind: "edit", saved: item })}>Sửa</Button>
                    <Button variant="outline" aria-label={`Xoá ${item.name}`} onClick={() => onAction({ kind: "delete", saved: item })}>Xoá</Button>
                  </div>}
                </li>)}
              </ul>}
          </section>)}
          {list.data.truncated && <p className="text-sm text-muted-foreground">Danh sách của đội quá dài, chỉ hiện một phần.</p>}
        </div>}
  </details>;
}

// Hộp thoại lưu, sửa và xoá. action null là đóng. onDone nhận câu báo việc đã làm.
export function SavedQueryDialog({ action, onClose, onDone }: {
  action: SavedAction | null; onClose: () => void; onDone: (message: string) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (action) dialog.current?.showModal();
    else dialog.current?.close(); // Trình duyệt trả tiêu điểm về nút đã mở hộp thoại.
  }, [action]);
  return <dialog ref={dialog} aria-labelledby="saved-dialog-heading"
    className="m-auto w-[calc(100%_-_2rem)] max-w-xl rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/50 sm:p-6"
    onCancel={(event) => { event.preventDefault(); onClose(); }}>
    {action && <SavedForm key={action.kind === "create" ? "create" : `${action.kind}-${action.saved.query_id}`}
      action={action} onClose={onClose} onDone={onDone} />}
  </dialog>;
}

// Khoảng giờ chọn được khi sửa; giá trị đang lưu không trùng mục nào thì thêm vào.
const rangeOptions = [3_600, 86_400, 7 * 86_400, 30 * 86_400];

function SavedForm({ action, onClose, onDone }: {
  action: SavedAction; onClose: () => void; onDone: (message: string) => void;
}) {
  const { request } = useAuth();
  const client = useQueryClient();
  const current = action.kind === "create" ? null : action.saved;
  const [name, setName] = useState(current?.name ?? "");
  const [query, setQuery] = useState(action.kind === "create" ? action.query : action.saved.query);
  const [range, setRange] = useState(action.kind === "create" ? action.range : action.saved.range_seconds);
  const [basis, setBasis] = useState(action.kind === "create" ? action.basis : action.saved.time_basis);
  const [shared, setShared] = useState(current?.shared ?? false);

  const mutation = useMutation({
    mutationFn: async (sent: { name: string; query: string }) => {
      if (action.kind === "delete") {
        await request<void>(`/saved-queries/${action.saved.query_id}?version=${action.saved.version}`, { method: "DELETE" });
        return;
      }
      const body = { name: sent.name, query: sent.query, range_seconds: range, time_basis: basis, shared };
      savedQuerySchema.parse(await request<unknown>(current ? `/saved-queries/${current.query_id}` : "/saved-queries", {
        method: current ? "PUT" : "POST",
        body: current ? { version: current.version, ...body } : body,
      }));
    },
    onSuccess: (_, sent) => {
      void client.invalidateQueries({ queryKey });
      onDone(action.kind === "delete" ? `Đã xoá truy vấn “${action.saved.name}”.` : `Đã lưu truy vấn “${sent.name}”.`);
      onClose();
    },
    // Bản trên màn hình đã cũ: tải lại để lần mở sau thấy bản mới.
    onError: (error) => {
      if (error instanceof ApiError && (error.status === 404 || error.status === 409)) void client.invalidateQueries({ queryKey });
    },
  });
  // Chỗ sai chỉ đúng với câu đã gửi, nên câu đổi thì bỏ gạch.
  const problems = mutation.error instanceof ApiError && mutation.variables?.query === query ? mutation.error.problems : [];

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!mutation.isPending) mutation.mutate({ name: name.trim(), query });
  }

  return <form className="grid gap-4" aria-busy={mutation.isPending} onSubmit={submit}>
    <h2 id="saved-dialog-heading" className="text-lg font-semibold">
      {{ create: "Lưu truy vấn", edit: "Sửa truy vấn đã lưu", delete: "Xoá truy vấn đã lưu" }[action.kind]}
    </h2>
    {mutation.isError && <FormAlert>{savedErrorMessage(mutation.error)}</FormAlert>}
    {action.kind === "delete"
      ? <p className="text-sm">Xoá “{action.saved.name}”{action.saved.shared && " mà cả đội đang thấy"}? Không lấy lại được.</p>
      : <>
        <FormField id="saved-name" label="Tên">
          <Input id="saved-name" value={name} onChange={(event) => setName(event.target.value)} maxLength={100} required autoFocus autoComplete="off" />
        </FormField>
        {action.kind === "create"
          ? <div className="text-sm">
            <p>Câu sẽ lưu: <code className="wrap-anywhere">{query}</code></p>
            <p className="text-muted-foreground">Khoảng giờ: {rangeLabel(range)} tính lùi từ lúc chạy · {basisLabels[basis]}.</p>
            {action.groupFiltered && <p>Bộ lọc nhóm không được lưu cùng truy vấn.</p>}
            {problems.length > 0 && <ul className="text-destructive">{problems.map((problem, index) => <li key={index}>{problem.message}</li>)}</ul>}
          </div>
          : <>
            <QueryField id="saved-query" query={query} problems={problems} value={query} onChange={(event) => setQuery(event.target.value)}
              help={<>Cùng cú pháp với ô tìm của trang Sự kiện.</>} />
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField id="saved-range" label="Khoảng giờ">
                <select id="saved-range" className={selectClass} value={range} onChange={(event) => setRange(Number(event.target.value))}>
                  {(rangeOptions.includes(range) ? rangeOptions : [range, ...rangeOptions]).map((seconds) =>
                    <option key={seconds} value={seconds}>{rangeLabel(seconds)}</option>)}
                </select>
              </FormField>
              <FormField id="saved-basis" label="Mốc thời gian">
                <select id="saved-basis" className={selectClass} value={basis} onChange={(event) => setBasis(event.target.value === "received" ? "received" : "event")}>
                  <option value="event">{basisLabels.event}</option>
                  <option value="received">{basisLabels.received}</option>
                </select>
              </FormField>
            </div>
          </>}
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={shared} onChange={(event) => setShared(event.target.checked)} />
          Chia sẻ cho cả đội
        </label>
      </>}
    <div className="flex justify-end gap-2">
      <Button variant="outline" onClick={onClose}>Huỷ</Button>
      <Button type="submit" variant={action.kind === "delete" ? "outline" : "default"} disabled={mutation.isPending}
        className={action.kind === "delete" ? "border-destructive/30 text-destructive hover:border-destructive hover:bg-destructive/10" : undefined}>
        {mutation.isPending ? "Đang gửi…" : action.kind === "delete" ? "Xoá" : "Lưu"}
      </Button>
    </div>
  </form>;
}
