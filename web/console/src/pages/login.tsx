import { zodResolver } from "@hookform/resolvers/zod";
import { LogIn } from "lucide-react";
import { useForm } from "react-hook-form";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { loginSchema, type LoginInput } from "../auth/contracts";
import { AuthCard, FormAlert, FormField, FormNotice, PasswordInput } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";

export function LoginPage() {
  const { login, notice } = useAuth();
  const { register, handleSubmit, setError, resetField, formState: { errors, isSubmitting } } = useForm<LoginInput>({
    resolver: zodResolver(loginSchema),
    defaultValues: { username: "", password: "" },
  });

  async function submit(input: LoginInput) {
    try {
      await login(input);
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        resetField("password");
        setError("root.server", { message: "Đăng nhập không thành công. Kiểm tra thông tin rồi thử lại." });
      } else {
        setError("root.server", { message: apiErrorMessage(error) });
      }
    }
  }

  return (
    <AuthCard title="Đăng nhập" subtitle="Đăng nhập vào Web Console EDR Server." icon={<LogIn size={19} />}>
      <form noValidate onSubmit={handleSubmit(submit)} aria-busy={isSubmitting} className="mt-5 grid gap-4">
        {notice && <FormNotice>{notice}</FormNotice>}
        {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
        <FormField id="username" label="Tên đăng nhập" error={errors.username?.message}>
          <Input
            id="username"
            autoComplete="username"
            spellCheck={false}
            autoCapitalize="none"
            required
            readOnly={isSubmitting}
            aria-invalid={Boolean(errors.username)}
            aria-describedby={errors.username ? "username-error" : undefined}
            {...register("username")}
          />
        </FormField>
        <FormField id="password" label="Mật khẩu" error={errors.password?.message}>
          <PasswordInput
            id="password"
            autoComplete="current-password"
            required
            readOnly={isSubmitting}
            aria-invalid={Boolean(errors.password)}
            aria-describedby={errors.password ? "password-error" : undefined}
            {...register("password")}
          />
        </FormField>
        <Button type="submit" disabled={isSubmitting} className="mt-1 w-full">
          {isSubmitting ? "Đang đăng nhập…" : "Đăng nhập"}
        </Button>
      </form>
    </AuthCard>
  );
}
