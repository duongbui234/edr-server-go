import { zodResolver } from "@hookform/resolvers/zod";
import { ArrowLeft } from "lucide-react";
import { useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import type { FieldPath } from "react-hook-form";
import { Link } from "react-router";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import {
  policyFieldMessage, policyFieldNames, policyFormSchema, securityPolicySchema, toPolicyForm, toSecurityPolicy,
} from "../auth/policy";
import type { PolicyForm, SecurityPolicy } from "../auth/policy";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { Input } from "../components/ui/input";

type LoadState =
  | { status: "loading" }
  | { status: "ready"; policy: SecurityPolicy }
  | { status: "error"; error: unknown };

// Các ô số của biểu mẫu, chia theo nhóm như 06.23 mục 3: mật khẩu, khoá đăng
// nhập, phiên. hint giải thích giá trị đặc biệt (0 = tắt).
const numberFields: { group: string; fields: { name: FieldPath<PolicyForm>; label: string; hint?: string }[] }[] = [
  {
    group: "Mật khẩu",
    fields: [
      { name: "min_password_length", label: "Độ dài tối thiểu (ký tự)", hint: "Từ 12 đến 64." },
      { name: "max_password_age_days", label: "Thời hạn mật khẩu (ngày)", hint: "0 là không hết hạn." },
      { name: "password_history_count", label: "Không dùng lại số mật khẩu gần nhất", hint: "0 là không kiểm." },
    ],
  },
  {
    group: "Khoá đăng nhập",
    fields: [
      { name: "failed_login_limit", label: "Số lần sai liên tiếp trước khi khoá" },
      { name: "temporary_lock_minutes", label: "Thời gian khoá tạm (phút)" },
    ],
  },
  {
    group: "Phiên",
    fields: [
      { name: "max_concurrent_sessions", label: "Số phiên đồng thời tối đa mỗi tài khoản" },
      { name: "idle_timeout_minutes", label: "Hết hạn khi không hoạt động (phút)" },
      { name: "absolute_timeout_minutes", label: "Thời hạn tối đa của phiên (phút)" },
    ],
  },
];

const characterRules = [
  { name: "require_uppercase", label: "Có chữ hoa" },
  { name: "require_lowercase", label: "Có chữ thường" },
  { name: "require_digit", label: "Có chữ số" },
  { name: "require_special_character", label: "Có ký tự đặc biệt" },
] as const;

// Biểu mẫu sửa cấu hình. Gửi toàn bộ cấu hình kèm version đã đọc; IAM từ chối
// khi version đã cũ hoặc danh sách IP mới loại chính IP của người sửa.
// - policy: cấu hình vừa đọc, làm giá trị ban đầu và nguồn version.
// - onSaved: nhận cấu hình IAM trả về sau khi commit.
// - onReload: đọc lại cấu hình khi người khác đã sửa trước.
// - onForbidden: phiên không còn quyền Administrator.
function PolicyEditor({ policy, onSaved, onReload, onForbidden }: {
  policy: SecurityPolicy;
  onSaved: (policy: SecurityPolicy) => void;
  onReload: () => void;
  onForbidden: (error: ApiError) => void;
}) {
  const { request } = useAuth();
  const [conflict, setConflict] = useState(false);
  const { register, handleSubmit, reset, setError, formState: { errors, isSubmitting, isDirty } } = useForm<PolicyForm>({
    resolver: zodResolver(policyFormSchema),
    defaultValues: toPolicyForm(policy),
  });

  // Đồng bộ biểu mẫu với cấu hình mới nhất sau khi lưu hoặc tải lại.
  useEffect(() => {
    reset(toPolicyForm(policy));
    setConflict(false);
  }, [policy, reset]);

  async function submit(form: PolicyForm) {
    try {
      const saved = securityPolicySchema.parse(await request<unknown>("/security-policy", {
        method: "PUT", body: toSecurityPolicy(policy.version, form),
      }));
      onSaved(saved);
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 403 && error.code === "FORBIDDEN") {
          onForbidden(error);
          return;
        }
        if (error.status === 409 && error.code === "POLICY_VERSION_CONFLICT") {
          setConflict(true);
          return;
        }
        if (error.status === 409 && error.code === "CALLER_IP_EXCLUDED") {
          setError("allowed_admin_cidrs", {
            message: "Danh sách mới không còn chứa địa chỉ IP bạn đang dùng. Thêm dải IP của bạn để không tự chặn mình.",
          }, { shouldFocus: true });
          return;
        }
        if (error.status === 422) {
          let first = true;
          for (const [field, code] of Object.entries(error.fields)) {
            const name = policyFieldNames[field];
            if (!name) continue;
            setError(name, { message: policyFieldMessage(code) }, { shouldFocus: first });
            first = false;
          }
          if (!first) return;
        }
      }
      setError("root.server", { message: apiErrorMessage(error) });
    }
  }

  return (
    <form noValidate aria-label="Cấu hình bảo mật" aria-busy={isSubmitting} onSubmit={handleSubmit(submit)}
      className="grid max-w-3xl gap-5 rounded-lg border border-border bg-card p-4 sm:p-5">
      {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
      {conflict && <div className="grid justify-items-start gap-2">
        <FormAlert>Cấu hình đã được người khác thay đổi. Tải lại để xem bản mới rồi sửa tiếp.</FormAlert>
        <Button variant="outline" onClick={onReload}>Tải lại cấu hình</Button>
      </div>}
      {numberFields.map(({ group, fields }) => (
        <fieldset key={group} className="grid gap-4 sm:grid-cols-2">
          <legend className="mb-3 text-sm font-semibold">{group}</legend>
          {fields.map(({ name, label, hint }) => (
            <FormField key={name} id={name} label={label} error={errors[name]?.message}>
              <Input id={name} type="number" inputMode="numeric" step={1} readOnly={isSubmitting} required
                aria-invalid={Boolean(errors[name])}
                aria-describedby={[errors[name] && `${name}-error`, hint && `${name}-hint`].filter(Boolean).join(" ") || undefined}
                {...register(name, { valueAsNumber: true })} />
              {hint && <p id={`${name}-hint`} className="text-xs text-muted-foreground">{hint}</p>}
            </FormField>
          ))}
          {group === "Mật khẩu" && <div className="grid gap-2 sm:col-span-2">
            <span className="text-sm font-semibold">Mật khẩu phải</span>
            <div className="flex flex-wrap gap-x-5 gap-y-2">
              {characterRules.map(({ name, label }) => (
                <label key={name} className="inline-flex min-h-9 items-center gap-2 text-sm">
                  <input type="checkbox" disabled={isSubmitting} className="size-4 accent-primary" {...register(name)} />
                  {label}
                </label>
              ))}
            </div>
          </div>}
        </fieldset>
      ))}
      <fieldset className="grid gap-2">
        <legend className="mb-3 text-sm font-semibold">Truy cập quản trị</legend>
        <FormField id="allowed_admin_cidrs" label="Dải IP được phép đăng nhập Console" error={errors.allowed_admin_cidrs?.message}>
          <textarea id="allowed_admin_cidrs" rows={4} spellCheck={false} readOnly={isSubmitting} required
            aria-invalid={Boolean(errors.allowed_admin_cidrs)}
            aria-describedby={[errors.allowed_admin_cidrs && "allowed_admin_cidrs-error", "allowed_admin_cidrs-hint"].filter(Boolean).join(" ")}
            className="block w-full rounded-[7px] border border-input bg-card px-3 py-2 font-mono text-sm text-foreground aria-invalid:border-destructive"
            {...register("allowed_admin_cidrs")} />
          <p id="allowed_admin_cidrs-hint" className="text-xs text-muted-foreground">
            Mỗi dòng một dải CIDR, ví dụ 10.20.0.0/16. Phiên đang mở từ IP bị loại sẽ kết thúc ngay khi lưu.
          </p>
        </FormField>
      </fieldset>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs text-muted-foreground">Phiên bản cấu hình {policy.version}</span>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" disabled={isSubmitting || !isDirty} onClick={() => reset(toPolicyForm(policy))}>Hoàn tác</Button>
          <Button type="submit" disabled={isSubmitting || !isDirty}>{isSubmitting ? "Đang lưu…" : "Lưu cấu hình"}</Button>
        </div>
      </div>
    </form>
  );
}

// Màn Cấu hình bảo mật, mở từ màn Người dùng (đường dẫn /users/security nên
// mục Người dùng trên thanh điều hướng vẫn sáng). Chỉ Administrator vào được.
export function SecurityPolicyPage() {
  const { request } = useAuth();
  const [state, setState] = useState<LoadState>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [notice, setNotice] = useState("");

  useEffect(() => {
    const controller = new AbortController();
    void request<unknown>("/security-policy", { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted) setState({ status: "ready", policy: securityPolicySchema.parse(response) });
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) setState({ status: "error", error });
      });
    return () => controller.abort();
  }, [request, attempt]);

  function reload() {
    setNotice("");
    setState({ status: "loading" });
    setAttempt((value) => value + 1);
  }

  const denied = state.status === "error" && state.error instanceof ApiError && state.error.status === 403;

  return (
    <section aria-labelledby="page-heading" className="grid gap-4">
      <div className="grid gap-2">
        <Link to="/users" className={`${buttonVariants({ variant: "ghost" })} justify-self-start px-1.5 text-muted-foreground`}>
          <ArrowLeft aria-hidden="true" /> Người dùng
        </Link>
        <h1 id="page-heading" tabIndex={-1} className="page-title">Cấu hình bảo mật</h1>
        <p className="max-w-3xl text-sm text-muted-foreground">
          Áp dụng cho mọi tài khoản Console. Thời hạn phiên mới chỉ rút ngắn phiên đang mở, không kéo dài.
        </p>
      </div>
      {notice && <FormNotice>{notice}</FormNotice>}
      {state.status === "loading" && <p role="status" className="text-sm text-muted-foreground">Đang tải cấu hình…</p>}
      {state.status === "error" && <div className="grid justify-items-start gap-2">
        <FormAlert>{apiErrorMessage(state.error)}</FormAlert>
        {!denied && <Button variant="outline" onClick={reload}>Thử lại</Button>}
      </div>}
      {state.status === "ready" && <PolicyEditor
        policy={state.policy}
        onSaved={(policy) => { setState({ status: "ready", policy }); setNotice(`Đã lưu cấu hình (phiên bản ${policy.version}).`); }}
        onReload={reload}
        onForbidden={(error) => setState({ status: "error", error })}
      />}
    </section>
  );
}
