import { zodResolver } from "@hookform/resolvers/zod";
import { KeyRound } from "lucide-react";
import { useForm } from "react-hook-form";
import { Link } from "react-router";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { changePasswordSchema, passwordPolicyMessage } from "../auth/contracts";
import { AuthCard, FormAlert, FormField, PasswordInput } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";

const fields = [
  { name: "current_password", label: "Mật khẩu hiện tại", autoComplete: "current-password" },
  { name: "new_password", label: "Mật khẩu mới", autoComplete: "new-password" },
  { name: "confirm_password", label: "Nhập lại mật khẩu mới", autoComplete: "new-password" },
] as const;

type PasswordForm = Record<typeof fields[number]["name"], string>;

export function ChangePasswordPage() {
  const { session, changePassword } = useAuth();
  const required = session?.password_change_required;
  const { register, handleSubmit, setError, formState: { errors, isSubmitting } } = useForm<PasswordForm>({
    resolver: zodResolver(changePasswordSchema),
    defaultValues: { current_password: "", new_password: "", confirm_password: "" },
  });

  async function submit({ current_password, new_password }: PasswordForm) {
    try {
      await changePassword({ current_password, new_password });
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        if (error.fields.current_password) {
          setError("current_password", { message: "Mật khẩu hiện tại không đúng." }, { shouldFocus: true });
        }
        if (error.fields.new_password) {
          setError("new_password", { message: passwordPolicyMessage(error.fields.new_password) }, { shouldFocus: !error.fields.current_password });
        }
        if (error.fields.current_password || error.fields.new_password) return;
        setError("root.server", { message: "Không thể đổi mật khẩu. Kiểm tra mật khẩu hiện tại và chính sách mật khẩu." });
      } else {
        setError("root.server", { message: apiErrorMessage(error) });
      }
    }
  }

  return (
    <AuthCard
      title="Đổi mật khẩu"
      subtitle={required ? "Bạn cần đổi mật khẩu để tiếp tục sử dụng Console." : "Sau khi đổi mật khẩu, bạn cần đăng nhập lại."}
      icon={<KeyRound size={19} />}
    >
      <form noValidate onSubmit={handleSubmit(submit)} aria-busy={isSubmitting} className="mt-5 grid gap-4">
        {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
        {fields.map(({ name, label, autoComplete }) => (
          <FormField key={name} id={name} label={label} error={errors[name]?.message}>
            <PasswordInput
              id={name}
              autoComplete={autoComplete}
              readOnly={isSubmitting}
              required
              aria-invalid={Boolean(errors[name])}
              aria-describedby={errors[name] ? `${name}-error` : undefined}
              {...register(name)}
            />
          </FormField>
        ))}
        <div className="mt-1 flex flex-wrap justify-end gap-2">
          {!required && <Link to="/machines" className={buttonVariants({ variant: "outline" })}>Hủy</Link>}
          <Button type="submit" disabled={isSubmitting} className={required ? "w-full" : undefined}>
            {isSubmitting ? "Đang đổi mật khẩu…" : "Đổi và đăng nhập lại"}
          </Button>
        </div>
      </form>
    </AuthCard>
  );
}
