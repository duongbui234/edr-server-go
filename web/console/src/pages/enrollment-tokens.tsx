import { QueryClient, QueryClientProvider, useInfiniteQuery, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, RefreshCw } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";

const groupSchema = z.object({ group_id: z.uuid(), name: z.string() });
const tokenSchema = z.object({
  token_id: z.uuid(),
  group_id: z.uuid(),
  expires_at: z.iso.datetime(),
  used_count: z.int().nonnegative(),
  max_uses: z.int().positive(),
  status: z.enum(["active", "expired", "exhausted", "revoked"]),
});
const cursorSchema = z.string().min(1).nullable();
const groupsSchema = z.object({ items: z.array(groupSchema), next_cursor: cursorSchema });
const tokensSchema = z.object({ items: z.array(tokenSchema), next_cursor: cursorSchema });
const issuedSchema = z.object({ enrollment_token: z.string().regex(/^edrenr_[A-Za-z0-9_-]{43}$/) });
const groupKey = ["agent-groups"];
const tokenKey = ["enrollment-tokens"];
const dateFormat = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });
const statusLabels = { active: "Còn hiệu lực", expired: "Hết hạn", exhausted: "Hết lượt", revoked: "Đã thu hồi" };

type DialogAction = { kind: "group" } | { kind: "issue" } | { kind: "revoke"; tokenID: string } | { kind: "secret"; secret: string };
const dialogTitles = { group: "Tạo nhóm Máy", issue: "Cấp token đăng ký", revoke: "Thu hồi token đăng ký", secret: "Đã cấp token đăng ký" };

// Ô nhập datetime-local dùng giờ của trình duyệt. Khi gửi, chuyển lại sang UTC.
function defaultExpiry() {
  const tomorrow = new Date(Date.now() + 24 * 60 * 60 * 1000);
  return new Date(tomorrow.valueOf() - tomorrow.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

// Cache metadata thuộc riêng trang quản trị và được bỏ khi rời trang.
export function EnrollmentTokensPage() {
  const [client] = useState(() => new QueryClient({ defaultOptions: { queries: { retry: false } } }));
  return <QueryClientProvider client={client}><EnrollmentTokens /></QueryClientProvider>;
}

// Tải nhóm và metadata token qua phiên Administrator. Bí mật chỉ nằm trong hộp thoại cấp token.
function EnrollmentTokens() {
  const { request } = useAuth();
  const client = useQueryClient();
  const dialog = useRef<HTMLDialogElement>(null);
  const [action, setAction] = useState<DialogAction | null>(null);
  const [pending, setPending] = useState(false);
  const [formError, setFormError] = useState("");
  const open = action !== null;

  useEffect(() => {
    if (open) dialog.current?.showModal();
    else dialog.current?.close();
  }, [open]);

  const groups = useQuery({
    queryKey: groupKey,
    queryFn: async ({ signal }) => {
      const all: z.infer<typeof groupSchema>[] = [];
      let cursor: string | null = null;
      // Lấy đủ nhóm để người quản trị có thể chọn cả nhóm nằm ngoài trang đầu.
      do {
        const path = cursor ? `/agent-groups?cursor=${encodeURIComponent(cursor)}` as const : "/agent-groups";
        const page = groupsSchema.parse(await request(path, { signal }));
        all.push(...page.items);
        cursor = page.next_cursor;
      } while (cursor);
      return all;
    },
  });
  const tokens = useInfiniteQuery({
    queryKey: tokenKey,
    initialPageParam: "",
    queryFn: async ({ pageParam, signal }) => {
      const path = pageParam ? `/enrollment-tokens?cursor=${encodeURIComponent(pageParam)}` as const : "/enrollment-tokens";
      return tokensSchema.parse(await request(path, { signal }));
    },
    getNextPageParam: (page) => page.next_cursor,
  });
  const tokenRows = tokens.data?.pages.flatMap((page) => page.items) ?? [];
  const groupNames = new Map(groups.data?.map((group) => [group.group_id, group.name]));

  // Chuyển hộp thoại từ nút vừa chọn. Bỏ lỗi và bí mật khi đóng.
  function show(next: DialogAction | null) {
    setFormError("");
    setAction(next);
  }

  // Gửi biểu mẫu đang mở, làm mới metadata sau thành công và giữ lỗi tại biểu mẫu để sửa.
  // event đến từ hộp thoại. Không tự gửi lại khi yêu cầu cấp token thất bại.
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!action || action.kind === "secret" || pending) return;
    const input = new FormData(event.currentTarget);
    setPending(true);
    setFormError("");
    try {
      if (action.kind === "group") {
        const name = String(input.get("name") ?? "").trim();
        if (!name || [...name].length > 200) {
          setFormError("Nhập tên nhóm từ 1 đến 200 ký tự.");
          return;
        }
        await request("/agent-groups", { method: "POST", body: { name } });
        await client.invalidateQueries({ queryKey: groupKey });
        show(null);
      } else if (action.kind === "issue") {
        const expiresAt = new Date(String(input.get("expires_at")));
        if (!(expiresAt.valueOf() > Date.now())) {
          setFormError("Hạn sử dụng phải ở trong tương lai.");
          return;
        }
        const result = issuedSchema.parse(await request("/enrollment-tokens", { method: "POST", body: {
          group_id: input.get("group_id"), expires_at: expiresAt.toISOString(), max_uses: Number(input.get("max_uses")),
        } }));
        show({ kind: "secret", secret: result.enrollment_token });
        void client.invalidateQueries({ queryKey: tokenKey });
      } else {
        await request(`/enrollment-tokens/${action.tokenID}/revoke`, { method: "POST" });
        await client.invalidateQueries({ queryKey: tokenKey });
        show(null);
      }
    } catch (error) {
      if (error instanceof ApiError && error.code === "GROUP_NAME_CONFLICT") {
        setFormError("Tên nhóm đã được sử dụng.");
      } else {
        setFormError(apiErrorMessage(error));
      }
    } finally {
      setPending(false);
    }
  }

  return <div className="grid gap-4">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Token đăng ký</h1>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" disabled={groups.isFetching || tokens.isFetching} onClick={() => {
          void groups.refetch();
          void tokens.refetch();
        }}><RefreshCw aria-hidden="true" /> Làm mới</Button>
        <Button variant="outline" onClick={() => show({ kind: "group" })}><Plus aria-hidden="true" /> Tạo nhóm</Button>
        <Button disabled={!groups.data?.length} onClick={() => show({ kind: "issue" })}><Plus aria-hidden="true" /> Cấp token</Button>
      </div>
    </div>
    <section aria-labelledby="enrollment-groups-heading" className="grid gap-2">
      <h2 id="enrollment-groups-heading" className="text-sm font-semibold">Nhóm Máy</h2>
      {groups.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tải nhóm Máy…</p>}
      {groups.isError && <FormAlert>{apiErrorMessage(groups.error)}</FormAlert>}
      {groups.data?.length === 0 && <p className="text-sm text-muted-foreground">Tạo nhóm Máy để cấp token đăng ký.</p>}
      {Boolean(groups.data?.length) && <ul className="flex flex-wrap gap-2">
        {groups.data?.map((group) => <li key={group.group_id} className="max-w-full rounded-md bg-primary/10 px-2.5 py-1 text-sm break-words text-primary">{group.name}</li>)}
      </ul>}
    </section>
    {tokens.isError && <FormAlert>{apiErrorMessage(tokens.error)}</FormAlert>}
    {tokens.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tải token…</p>}
    {tokens.data && <div role="region" aria-label="Danh sách token đăng ký" tabIndex={0} className="overflow-x-auto rounded-lg border border-border bg-card">
      <table className="w-full min-w-[740px] text-left text-sm">
        <thead className="border-b border-border bg-muted text-muted-foreground">
          <tr>{["ID token", "Nhóm", "Đã dùng / Giới hạn", "Hết hạn", "Trạng thái", "Thao tác"].map((label) => <th key={label} scope="col" className="px-4 py-3 font-semibold">{label}</th>)}</tr>
        </thead>
        <tbody className="divide-y divide-border">
          {tokenRows.length === 0 && <tr><td colSpan={6} className="px-4 py-6 text-center text-muted-foreground">Chưa có token đăng ký.</td></tr>}
          {tokenRows.map((token) => <tr key={token.token_id}>
            <td className="px-4 py-3 font-mono text-xs">{token.token_id}</td>
            <td className="max-w-56 px-4 py-3 break-words">{groupNames.get(token.group_id) ?? token.group_id}</td>
            <td className="px-4 py-3 tabular-nums">{token.used_count} / {token.max_uses}</td>
            <td className="px-4 py-3 whitespace-nowrap"><time dateTime={token.expires_at}>{dateFormat.format(new Date(token.expires_at))}</time></td>
            <td className="px-4 py-3 whitespace-nowrap">{statusLabels[token.status]}</td>
            <td className="px-4 py-3">{token.status !== "revoked" && <Button variant="outline" className="h-8 min-h-0"
              aria-label={`Thu hồi token ${token.token_id}`} onClick={() => show({ kind: "revoke", tokenID: token.token_id })}>Thu hồi</Button>}</td>
          </tr>)}
        </tbody>
      </table>
    </div>}
    {tokens.hasNextPage && <Button variant="outline" className="justify-self-start" disabled={tokens.isFetching}
      onClick={() => void tokens.fetchNextPage()}>Tải thêm token</Button>}

    <dialog ref={dialog} aria-labelledby="enrollment-dialog-heading"
      className="m-auto w-[calc(100%_-_2rem)] max-w-md rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/50 sm:p-6"
      onCancel={(event) => { event.preventDefault(); if (!pending) show(null); }}>
      {action && <form key={action.kind} onSubmit={submit} aria-busy={pending} className="grid gap-4">
        <h2 id="enrollment-dialog-heading" className="text-lg font-semibold">{dialogTitles[action.kind]}</h2>
        {formError && <FormAlert>{formError}</FormAlert>}
        {action.kind === "group" && <FormField id="enrollment-group-name" label="Tên nhóm">
          <Input id="enrollment-group-name" name="name" autoComplete="off" autoFocus required disabled={pending} />
        </FormField>}
        {action.kind === "issue" && <>
          <FormField id="enrollment-group" label="Nhóm Máy">
            <select id="enrollment-group" name="group_id" autoFocus required disabled={pending}
              className="min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm">
              {groups.data?.map((group) => <option key={group.group_id} value={group.group_id}>{group.name}</option>)}
            </select>
          </FormField>
          <FormField id="enrollment-max-uses" label="Số lượt">
            <Input id="enrollment-max-uses" name="max_uses" type="number" min={1} max={2147483647} defaultValue={1} required disabled={pending} />
          </FormField>
          <FormField id="enrollment-expiry" label="Hết hạn">
            <Input id="enrollment-expiry" name="expires_at" type="datetime-local" defaultValue={defaultExpiry()} required disabled={pending} />
          </FormField>
        </>}
        {action.kind === "revoke" && <p className="text-sm text-muted-foreground">Thu hồi chặn bản cài mới dùng token này. Chứng chỉ đã cấp tiếp tục dùng được đến khi hết hạn hoặc bị thu hồi.</p>}
        {action.kind === "secret" && <>
          <p className="text-sm text-muted-foreground">Sao chép giá trị trước khi đóng. Token chỉ hiển thị một lần.</p>
          <FormField id="enrollment-token-secret" label="Token đăng ký">
            <Input id="enrollment-token-secret" autoFocus autoComplete="off" spellCheck={false} readOnly value={action.secret}
              className="font-mono text-xs" onFocus={(event) => event.currentTarget.select()} />
          </FormField>
        </>}
        <div className="flex justify-end gap-2">
          <Button variant="outline" disabled={pending} onClick={() => show(null)}>{action.kind === "secret" ? "Đóng" : "Huỷ"}</Button>
          {action.kind !== "secret" && <Button type="submit" variant={action.kind === "revoke" ? "outline" : "default"}
            className={action.kind === "revoke" ? "border-destructive/30 text-destructive hover:border-destructive hover:bg-destructive/10" : undefined} disabled={pending}>
            {pending ? "Đang gửi…" : { group: "Tạo nhóm", issue: "Cấp token", revoke: "Thu hồi" }[action.kind]}
          </Button>}
        </div>
      </form>}
    </dialog>
  </div>;
}
