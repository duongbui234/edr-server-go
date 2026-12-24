import { zodResolver } from "@hookform/resolvers/zod";
import { Plus, ShieldCheck, X } from "lucide-react";
import { useEffect, useState } from "react";
import type { ComponentProps } from "react";
import { useForm } from "react-hook-form";
import { Link } from "react-router";
import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import type { ApiOptions } from "../api";
import { AuditHistoryLink } from "../audit/history-link";
import { useAuth } from "../auth/auth-provider";
import { passwordPolicyMessage, roleLabels, roleSchema, userAdminMessage } from "../auth/contracts";
import type { Role } from "../auth/contracts";
import { FormAlert, FormField, FormNotice, PasswordInput } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { Input } from "../components/ui/input";

// Mật khẩu tạm: kiểm độ dài theo OpenAPI ở trình duyệt; chính sách đầy đủ
// (loại ký tự, lịch sử) do IAM kiểm và trả về qua 422.
const temporaryPassword = z.string()
  .refine((value) => [...value].length >= 12, "Mật khẩu cần ít nhất 12 ký tự.")
  .refine((value) => [...value].length <= 256, "Mật khẩu tối đa 256 ký tự.");

const createUserSchema = z.object({
  username: z.string()
    .refine((value) => value.trim().length > 0 && !value.includes("\0"), "Nhập tên tài khoản hợp lệ.")
    .refine((value) => [...value].length <= 128, "Tên tài khoản tối đa 128 ký tự."),
  role: roleSchema,
  temporary_password: temporaryPassword,
});

type CreateUserInput = z.infer<typeof createUserSchema>;

const resetPasswordSchema = z.object({ temporary_password: temporaryPassword });
type ResetPasswordInput = z.infer<typeof resetPasswordSchema>;

// Lược đồ User của OpenAPI 06.23. Danh sách gồm cả tài khoản đã xoá mềm để
// người quản trị tra được tên trong lịch sử.
const userSchema = z.object({
  user_id: z.uuid(),
  username: z.string(),
  role: roleSchema,
  password_change_required: z.boolean(),
  created_at: z.iso.datetime(),
  manually_locked: z.boolean(),
  locked_until: z.iso.datetime().nullable(),
  deleted_at: z.iso.datetime().nullable(),
});

const userListSchema = z.object({
  items: z.array(userSchema),
  next_cursor: z.string().min(1).nullable(),
});

type UserList = z.infer<typeof userListSchema>;
type User = z.infer<typeof userSchema>;
type PageState =
  | { status: "loading" }
  | { status: "ready"; data: UserList }
  | { status: "error"; error: unknown };

const dateFormat = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

// Khoá tạm còn hiệu lực khi mốc locked_until nằm trong tương lai.
function temporarilyLocked(user: User) {
  return user.locked_until !== null && Date.parse(user.locked_until) > Date.now();
}

// Dùng mốc khoá và cờ từ IAM để hiển thị tình trạng truy cập của tài khoản.
function userStatus(user: User) {
  if (user.deleted_at) return "Đã xoá";
  if (user.manually_locked) return "Đã khoá";
  if (temporarilyLocked(user)) return "Khoá tạm";
  if (user.password_change_required) return "Cần đổi mật khẩu";
  return "Hoạt động";
}

// Gửi mật khẩu tạm một lần cho Gateway; báo vi phạm chính sách ngay tại trường nhập.
function CreateUserForm({ onCreated, onCancel, onForbidden }: {
  onCreated: () => void;
  onCancel: () => void;
  onForbidden: (error: ApiError) => void;
}) {
  const { request } = useAuth();
  const { register, handleSubmit, reset, setError, formState: { errors, isSubmitting } } = useForm<CreateUserInput>({
    resolver: zodResolver(createUserSchema),
    defaultValues: { username: "", role: "read_only", temporary_password: "" },
  });

  async function submit(input: CreateUserInput) {
    try {
      await request("/users", { method: "POST", body: input });
      reset();
      onCreated();
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 409 && error.code === "NAME_ALREADY_EXISTS") {
          setError("username", { message: "Tên tài khoản đã được sử dụng." }, { shouldFocus: true });
          return;
        }
        if (error.status === 422 && error.fields.username) {
          setError("username", { message: "Tên tài khoản không hợp lệ." }, { shouldFocus: true });
          return;
        }
        if (error.status === 422 && error.fields.temporary_password) {
          setError("temporary_password", { message: passwordPolicyMessage(error.fields.temporary_password) }, { shouldFocus: true });
          return;
        }
        if (error.status === 403 && error.code === "FORBIDDEN") {
          onForbidden(error);
          return;
        }
      }
      setError("root.server", { message: apiErrorMessage(error) });
    }
  }

  return (
    <form noValidate aria-label="Tạo người dùng" aria-busy={isSubmitting} onSubmit={handleSubmit(submit)}
      className="grid max-w-xl gap-4 rounded-lg border border-border bg-card p-4 sm:p-5">
      {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
      <FormField id="username" label="Tên tài khoản" error={errors.username?.message}>
        <Input id="username" autoComplete="off" spellCheck={false} readOnly={isSubmitting} required
          aria-invalid={Boolean(errors.username)} aria-describedby={errors.username && "username-error"} {...register("username")} />
      </FormField>
      <FormField id="role" label="Vai trò" error={errors.role?.message}>
        <RoleSelect id="role" disabled={isSubmitting} invalid={Boolean(errors.role)} {...register("role")} />
      </FormField>
      <FormField id="temporary_password" label="Mật khẩu tạm" error={errors.temporary_password?.message}>
        <PasswordInput id="temporary_password" autoComplete="new-password" readOnly={isSubmitting} required
          aria-invalid={Boolean(errors.temporary_password)}
          aria-describedby={errors.temporary_password && "temporary_password-error"} {...register("temporary_password")} />
      </FormField>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={isSubmitting} onClick={onCancel}>Hủy</Button>
        <Button type="submit" disabled={isSubmitting}>{isSubmitting ? "Đang tạo…" : "Tạo tài khoản"}</Button>
      </div>
    </form>
  );
}

// Ô chọn vai trò dùng chung cho biểu mẫu tạo và ngăn quản lý tài khoản.
// invalid đánh dấu lỗi cho trình đọc màn hình; các thuộc tính còn lại đến từ
// register của react-hook-form hoặc state của ngăn chi tiết.
function RoleSelect({ id, invalid, ...props }: ComponentProps<"select"> & { invalid?: boolean }) {
  return (
    <select id={id} required aria-invalid={invalid} aria-describedby={invalid ? `${id}-error` : undefined} {...props}
      className="min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm text-foreground disabled:opacity-60">
      {Object.entries(roleLabels).map(([role, label]) => <option key={role} value={role}>{label}</option>)}
    </select>
  );
}

// Các thao tác của ngăn chi tiết; giữ tên để biết nút nào đang chờ phản hồi.
type UserAction = "role" | "lock" | "unlock" | "revoke" | "reset" | "delete";

// Ngăn chi tiết của một tài khoản (bố cục A+B: bảng + ngăn). Mỗi thao tác gọi
// đúng một tuyến quản trị của Gateway; IAM kiểm quyền, CSRF, Administrator
// cuối cùng và ghi kiểm toán trước khi trả 204.
// - user: tài khoản đang chọn, lấy từ lần tải danh sách gần nhất.
// - self: true khi đó là tài khoản của chính người đang đăng nhập.
// - onChanged: báo thao tác đã commit kèm lời nhắn; trang tải lại danh sách.
// - onReload: tải lại danh sách khi dữ liệu trên màn hình đã cũ (404).
// - onForbidden: phiên không còn quyền Administrator; trang đổi sang thông báo 403.
// - onClose: đóng ngăn.
function UserPanel({ user, self, onChanged, onReload, onForbidden, onClose }: {
  user: User;
  self: boolean;
  onChanged: (message: string) => void;
  onReload: () => void;
  onForbidden: (error: ApiError) => void;
  onClose: () => void;
}) {
  const { request } = useAuth();
  const [pending, setPending] = useState<UserAction | null>(null);
  const [error, setError] = useState("");
  const [role, setRole] = useState<Role>(user.role);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const {
    register, handleSubmit, setError: setFieldError, reset: clearResetForm, formState: { errors },
  } = useForm<ResetPasswordInput>({
    resolver: zodResolver(resetPasswordSchema),
    defaultValues: { temporary_password: "" },
  });
  const deleted = user.deleted_at !== null;
  const base = `/users/${user.user_id}` as const;

  // Đổi tài khoản khác thì bỏ lựa chọn cũ để không gửi nhầm vai trò hay lệnh xoá.
  useEffect(() => {
    setRole(user.role);
    setConfirmDelete(false);
    setError("");
    clearResetForm();
  }, [user.user_id, user.role, clearResetForm]);

  // Gửi một thao tác và chuyển lỗi nghiệp vụ thành lời nhắn trong ngăn.
  // Trả true khi IAM đã commit để bên gọi dọn biểu mẫu.
  async function act(action: UserAction, path: `/${string}`, options: ApiOptions, success: string): Promise<boolean> {
    setPending(action);
    setError("");
    try {
      await request<void>(path, options);
      onChanged(success);
      return true;
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 403 && error.code === "FORBIDDEN") {
          onForbidden(error);
          return false;
        }
        if (error.status === 422 && error.fields.temporary_password) {
          setFieldError("temporary_password", { message: passwordPolicyMessage(error.fields.temporary_password) }, { shouldFocus: true });
          return false;
        }
        const message = userAdminMessage(error.code);
        if (message) {
          setError(message);
          if (error.code === "NOT_FOUND") onReload();
          return false;
        }
      }
      setError(apiErrorMessage(error));
      return false;
    } finally {
      setPending(null);
    }
  }

  async function resetPassword(input: ResetPasswordInput) {
    if (await act("reset", `${base}/password/reset`, { method: "POST", body: input },
      `Đã đặt lại mật khẩu cho ${user.username}. Người dùng cần đổi mật khẩu khi đăng nhập.`)) {
      clearResetForm();
    }
  }

  const busy = pending !== null;
  const locked = user.manually_locked || temporarilyLocked(user);

  return (
    <aside id="user-panel" aria-labelledby="user-panel-heading" aria-busy={busy}
      className="grid content-start gap-4 rounded-lg border border-border bg-card p-4 sm:p-5">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 id="user-panel-heading" className="text-base font-semibold break-all">{user.username}</h2>
          <p className="text-sm text-muted-foreground">{roleLabels[user.role]} · {userStatus(user)}</p>
        </div>
        <Button variant="ghost" className="w-9 shrink-0 px-0" aria-label="Đóng ngăn chi tiết" onClick={onClose}><X aria-hidden="true" /></Button>
      </div>
      {self && !deleted && <FormNotice>Đây là tài khoản của bạn. Đổi vai trò, khoá, buộc đăng xuất hoặc xoá sẽ kết thúc phiên hiện tại.</FormNotice>}
      {error && <FormAlert>{error}</FormAlert>}
      {deleted ? <p className="text-sm text-muted-foreground">
        Tài khoản đã bị xoá lúc <time dateTime={user.deleted_at ?? undefined}>{dateFormat.format(new Date(user.deleted_at ?? 0))}</time>.
        Tên vẫn được giữ để tra cứu lịch sử kiểm toán.
      </p> : <>
        <div className="grid gap-2">
          <label htmlFor="panel-role" className="text-sm font-semibold">Vai trò</label>
          <div className="flex flex-wrap gap-2">
            <RoleSelect id="panel-role" value={role} disabled={busy} onChange={(event) => setRole(roleSchema.parse(event.target.value))} />
            <Button variant="outline" disabled={busy || role === user.role}
              onClick={() => void act("role", `${base}/role`, { method: "PUT", body: { role } },
                `Đã đổi vai trò của ${user.username} thành ${roleLabels[role]}. Các phiên cũ của tài khoản đã kết thúc.`)}>
              {pending === "role" ? "Đang lưu…" : "Lưu vai trò"}
            </Button>
          </div>
        </div>

        <div className="grid gap-2">
          <h3 className="text-sm font-semibold">Truy cập</h3>
          <div className="flex flex-wrap gap-2">
            {!user.manually_locked && <Button variant="outline" disabled={busy}
              onClick={() => void act("lock", `${base}/lock`, { method: "POST" }, `Đã khoá ${user.username} và kết thúc mọi phiên của tài khoản.`)}>
              {pending === "lock" ? "Đang khoá…" : "Khoá tài khoản"}
            </Button>}
            {locked && <Button variant="outline" disabled={busy}
              onClick={() => void act("unlock", `${base}/unlock`, { method: "POST" }, `Đã mở khoá ${user.username}. Người dùng cần đăng nhập lại.`)}>
              {pending === "unlock" ? "Đang mở khoá…" : "Mở khoá"}
            </Button>}
            <Button variant="outline" disabled={busy}
              onClick={() => void act("revoke", `${base}/sessions/revoke`, { method: "POST" }, `Đã buộc ${user.username} đăng xuất khỏi mọi phiên.`)}>
              {pending === "revoke" ? "Đang thu hồi…" : "Buộc đăng xuất"}
            </Button>
          </div>
        </div>

        <form noValidate aria-label="Đặt lại mật khẩu" onSubmit={handleSubmit(resetPassword)} className="grid gap-2">
          <FormField id="reset_password" label="Mật khẩu tạm mới" error={errors.temporary_password?.message}>
            <PasswordInput id="reset_password" autoComplete="new-password" readOnly={busy} required
              aria-invalid={Boolean(errors.temporary_password)}
              aria-describedby={errors.temporary_password && "reset_password-error"}
              {...register("temporary_password")} />
          </FormField>
          <div className="flex justify-end">
            <Button type="submit" variant="outline" disabled={busy}>{pending === "reset" ? "Đang đặt lại…" : "Đặt lại mật khẩu"}</Button>
          </div>
        </form>

        <div className="grid gap-2 border-t border-border pt-4">
          <h3 className="text-sm font-semibold">Xoá tài khoản</h3>
          <p className="text-sm text-muted-foreground">Tài khoản không đăng nhập được nữa. Tên vẫn hiện trong danh sách và lịch sử kiểm toán.</p>
          {confirmDelete ? <div className="flex flex-wrap justify-end gap-2">
            <Button variant="outline" disabled={busy} onClick={() => setConfirmDelete(false)}>Hủy</Button>
            <Button disabled={busy} className="bg-destructive text-white hover:bg-destructive/90"
              onClick={() => void act("delete", base, { method: "DELETE" }, `Đã xoá tài khoản ${user.username}.`)}>
              {pending === "delete" ? "Đang xoá…" : `Xác nhận xoá ${user.username}`}
            </Button>
          </div> : <div className="flex justify-end">
            <Button variant="outline" disabled={busy} onClick={() => setConfirmDelete(true)}>Xoá tài khoản…</Button>
          </div>}
        </div>
      </>}
    </aside>
  );
}

// Màn Người dùng chỉ gọi các tuyến đã được bảo vệ bằng phiên và CSRF của IAM.
export function UsersPage() {
  const { request, session } = useAuth();
  const [page, setPage] = useState<PageState>({ status: "loading" });
  const [cursors, setCursors] = useState<string[]>([]);
  const [attempt, setAttempt] = useState(0);
  const [creating, setCreating] = useState(false);
  const [notice, setNotice] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const cursor = cursors.at(-1);

  useEffect(() => {
    const controller = new AbortController();
    const path = cursor ? `/users?cursor=${encodeURIComponent(cursor)}` as const : "/users";
    void request<unknown>(path, { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted) setPage({ status: "ready", data: userListSchema.parse(response) });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) setPage({ status: "error", error });
      });
    return () => controller.abort();
  }, [request, cursor, attempt]);

  function goToPage(next: string[]) {
    setPage({ status: "loading" });
    setCursors(next);
    setAttempt((value) => value + 1);
  }

  // Tải lại trang hiện tại mà không xoá bảng đang hiển thị, để ngăn chi tiết
  // giữ nguyên tài khoản đang chọn trong lúc chờ.
  function refresh() {
    setAttempt((value) => value + 1);
  }

  const denied = page.status === "error" && page.error instanceof ApiError && page.error.status === 403;
  const selected = page.status === "ready" ? page.data.items.find((user) => user.user_id === selectedId) : undefined;

  return (
    <section aria-labelledby="page-heading" className="grid gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 id="page-heading" tabIndex={-1} className="page-title">Người dùng</h1>
        {page.status === "ready" && <div className="flex flex-wrap gap-2">
          <Link to="/users/security" className={buttonVariants({ variant: "outline" })}>
            <ShieldCheck aria-hidden="true" /> Cấu hình bảo mật
          </Link>
          {!creating && <Button onClick={() => { setNotice(""); setCreating(true); }}>
            <Plus aria-hidden="true" /> Tạo người dùng
          </Button>}
        </div>}
      </div>
      {notice && !denied && <FormNotice>{notice}</FormNotice>}
      {creating && !denied && <CreateUserForm
        onCancel={() => setCreating(false)}
        onCreated={() => { setCreating(false); setNotice("Đã tạo tài khoản. Người dùng cần đổi mật khẩu khi đăng nhập lần đầu."); goToPage([]); }}
        onForbidden={(error) => { setCreating(false); setPage({ status: "error", error }); }}
      />}
      {page.status === "loading" && <p role="status" className="text-sm text-muted-foreground">Đang tải danh sách người dùng…</p>}
      {page.status === "error" && <div className="grid justify-items-start gap-2">
        <FormAlert>{apiErrorMessage(page.error)}</FormAlert>
        {!denied && <Button variant="outline" onClick={() => goToPage(cursors)}>Thử lại</Button>}
      </div>}
      {page.status === "ready" && <div className={selected ? "grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_380px]" : "grid gap-4"}>
        <div className="grid min-w-0 gap-4">
          <div role="region" aria-label="Danh sách người dùng" tabIndex={0} className="overflow-x-auto rounded-lg border border-border bg-card">
            <table className="w-full min-w-[640px] border-separate border-spacing-0 text-left text-sm">
              <caption className="sr-only">Danh sách người dùng</caption>
              <thead className="bg-muted text-muted-foreground">
                <tr>{["Tài khoản", "Vai trò", "Trạng thái", "Ngày tạo", "Thao tác"].map((column) =>
                  <th key={column} scope="col" className="border-b border-border px-4 py-3 text-xs font-semibold">{column}</th>,
                )}</tr>
              </thead>
              <tbody>
                {page.data.items.length === 0 && <tr><td colSpan={5} className="px-4 py-8 text-center">Chưa có tài khoản.</td></tr>}
                {page.data.items.map((user) => <tr key={user.user_id}
                  aria-selected={user.user_id === selectedId}
                  className="aria-selected:bg-primary/6 [&:not(:last-child)>*]:border-b [&>*]:border-border [&>*]:px-4 [&>*]:py-3">
                  <th scope="row" className="max-w-64 break-all font-medium">{user.username}</th>
                  <td>{roleLabels[user.role]}</td>
                  <td>{userStatus(user)}</td>
                  <td><time dateTime={user.created_at}>{dateFormat.format(new Date(user.created_at))}</time></td>
                  <td className="py-2!">
                    <div className="flex flex-wrap items-center gap-3">
                      <Button variant="outline" aria-label={`Quản lý ${user.username}`}
                        aria-expanded={user.user_id === selectedId} aria-controls="user-panel"
                        onClick={() => { setNotice(""); setSelectedId(user.user_id === selectedId ? null : user.user_id); }}>
                        {user.user_id === selectedId ? "Đang chọn" : "Quản lý"}
                      </Button>
                      {/* Cả tài khoản đã xoá: kiểm toán vẫn giữ việc đã làm trên nó. */}
                      <AuditHistoryLink className="text-primary underline" objectType="user" objectID={user.user_id}>
                        <span className="sr-only"> của {user.username}</span>
                      </AuditHistoryLink>
                    </div>
                  </td>
                </tr>)}
              </tbody>
            </table>
          </div>
          {(cursor || page.data.next_cursor) && <nav aria-label="Phân trang người dùng" className="flex justify-end gap-2">
            <Button variant="outline" disabled={!cursor} onClick={() => goToPage(cursors.slice(0, -1))}>Trang trước</Button>
            <Button variant="outline" disabled={!page.data.next_cursor}
              onClick={() => { if (page.data.next_cursor) goToPage([...cursors, page.data.next_cursor]); }}>Trang sau</Button>
          </nav>}
        </div>
        {selected && <UserPanel
          user={selected}
          self={selected.user_id === session?.user_id}
          onChanged={(message) => { setNotice(message); refresh(); }}
          onReload={refresh}
          onForbidden={(error) => { setSelectedId(null); setPage({ status: "error", error }); }}
          onClose={() => setSelectedId(null)}
        />}
      </div>}
    </section>
  );
}
