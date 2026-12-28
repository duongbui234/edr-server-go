import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useId, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import {
  gapText, resendCreatedSchema, resendFieldError, resendFormSchema, resendRefusal, resendText, toResendBody,
  type ResendForm, type SiemStatus,
} from "./contracts";

// Phần khoảng chưa gửi và gửi lại của thẻ SIEM (06.22 mục 11). Cả ba vai trò đọc; nút và form chỉ dựng cho
// Administrator, và server kiểm quyền lại ở mọi lượt gọi.

// Giờ trên thẻ: ngày và giờ tới giây, theo múi giờ của trình duyệt.
export const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });

// Đổi một mốc của server thành chữ, cho gapText và resendText.
const format = (value: string) => dateTime.format(new Date(value));

const createdNotice = "Đã tạo lần gửi lại."; // Câu báo sau khi server nhận yêu cầu; việc gửi còn chạy tiếp.

// Câu ngắn đọc cho trình đọc màn hình lúc lần gửi lại kết thúc; đang chạy thì không đọc gì.
const endedAnnouncements = {
  running: "", done: "Gửi lại đã xong.", cancelled: "Gửi lại đã huỷ.", failed: "Gửi lại không xong.",
} as const;

// Câu cho một lời gọi bị từ chối: lý do riêng của gửi lại, không thì câu chung của API.
function refusalText(error: unknown): string {
  return (error instanceof ApiError ? resendRefusal(error.code) : undefined) ?? apiErrorMessage(error);
}

export function SiemResend({ siem, canResend, onChanged }: {
  siem: SiemStatus; // Tình trạng đã kiểm bằng zod: khoảng chưa gửi và lần gửi lại gần nhất nằm ở đây.
  canResend: boolean; // Phiên là Administrator.
  onChanged: () => Promise<unknown>; // Tải lại thẻ tình trạng, sau khi tạo, huỷ hay bị từ chối.
}) {
  const { request } = useAuth();
  const [notice, setNotice] = useState(""); // Câu báo đã tạo hay đã huỷ.
  const [failure, setFailure] = useState(""); // Câu báo lời gọi bị từ chối.
  const [busy, setBusy] = useState(false); // Đang chờ server: chặn bấm lặp mà không khoá nút (nút bị khoá thì mất focus).
  const noticeRef = useRef<HTMLDivElement>(null);
  const headingId = useId();
  const textId = useId(); // Tiền tố ID của câu mô tả từng khoảng.
  const { register, handleSubmit, setError, formState: { errors, isSubmitting } } = useForm<ResendForm>({
    resolver: zodResolver(resendFormSchema), // Chỉ kiểm thứ trang tự biết; hạn 7 ngày do server trả 422.
    defaultValues: { from: "", to: "" },
  });

  // Nút vừa bấm thường bị khoá hoặc biến mất sau đó, nên đưa focus về câu báo.
  useEffect(() => {
    if (notice) noticeRef.current?.focus();
  }, [notice]);

  const { gaps, resend, state } = siem;
  const running = resend?.state === "running";
  const off = state === "disabled" || state === "not_configured"; // Server từ chối gửi lại khi công tắc tắt.
  const blocked = running || off; // Mỗi lúc một lần gửi lại.

  // Gửi một lệnh tạo hay huỷ từ một nút. done là câu báo khi server nhận.
  async function post(path: `/${string}`, body: object | undefined, done: string) {
    if (busy) return;
    setBusy(true);
    setNotice("");
    setFailure("");
    try {
      await request<unknown>(path, { method: "POST", body });
      await onChanged(); // Tải lại trước khi báo, để focus không chuyển lúc nút còn đang đổi.
      setNotice(done);
    } catch (error) {
      // 422 ở đây chỉ có thể là gap_id: khoảng đã mất hay đã đổi từ lúc trang tải.
      setFailure(error instanceof ApiError && error.status === 422 ? "Khoảng này không còn gửi lại được." : refusalText(error));
      await onChanged(); // Lời từ chối thường nghĩa là tình trạng trên trang đã cũ.
    } finally {
      setBusy(false);
    }
  }

  // Gửi lại theo khoảng giờ người dùng nhập.
  async function submit(form: ResendForm) {
    setNotice("");
    setFailure("");
    try {
      resendCreatedSchema.parse(await request<unknown>("/integrations/siem/resends", { method: "POST", body: toResendBody(form) }));
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        let first = true; // Focus vào ô sai đầu tiên.
        for (const [field, code] of Object.entries(error.fields)) {
          const problem = resendFieldError(field, code);
          if (!problem) continue;
          setError(problem.name, { message: problem.message }, { shouldFocus: first });
          first = false;
        }
        if (!first) return;
      }
      setFailure(refusalText(error));
      await onChanged();
      return;
    }
    await onChanged();
    setNotice(createdNotice);
  }

  // Một ô mốc giờ của form.
  const timeField = (name: "from" | "to", label: string) => (
    <FormField id={`siem-resend-${name}`} label={label} error={errors[name]?.message}>
      <Input id={`siem-resend-${name}`} type="datetime-local" required readOnly={isSubmitting}
        aria-invalid={Boolean(errors[name])}
        aria-describedby={errors[name] ? `siem-resend-${name}-error` : undefined}
        {...register(name)} />
    </FormField>
  );

  return <div className="mt-3 grid gap-3 text-sm">
    {resend && <>
      <p>{resendText(resend, format)}</p>
      {/* Số dòng đổi mỗi 5 giây nên không đọc liên tục; chỉ báo cho trình đọc màn hình lúc nó kết thúc. */}
      <p role="status" className="sr-only">{endedAnnouncements[resend.state]}</p>
    </>}
    {canResend && running && <Button variant="outline" className="justify-self-start" aria-busy={busy}
      onClick={() => void post(`/integrations/siem/resends/${resend.id}/cancel`, undefined, "Đã huỷ lần gửi lại.")}>
      Huỷ lần gửi lại
    </Button>}

    {gaps.length > 0 && <ul aria-label="Khoảng không được gửi" className="grid gap-2">
      {gaps.map((gap) => {
        const { text, resendable } = gapText(gap, format);
        return <li key={gap.id} className="flex flex-wrap items-center justify-between gap-2">
          <span id={`${textId}-${gap.id}`}>{text}</span>
          {canResend && resendable && <Button variant="outline" disabled={blocked} aria-busy={busy}
            aria-describedby={`${textId}-${gap.id}`}
            onClick={() => void post("/integrations/siem/resends", { gap_id: gap.id }, createdNotice)}>
            Gửi lại
          </Button>}
        </li>;
      })}
    </ul>}

    {canResend && notice && <div ref={noticeRef} tabIndex={-1}><FormNotice>{notice}</FormNotice></div>}
    {canResend && failure && <FormAlert>{failure}</FormAlert>}

    {canResend && state !== "not_configured" && <form noValidate aria-labelledby={headingId} aria-busy={isSubmitting}
      onSubmit={handleSubmit(submit)} className="grid gap-3 border-t border-border pt-3">
      <h3 id={headingId} className="font-semibold">Gửi lại theo khoảng giờ</h3>
      <p className="text-xs text-muted-foreground">
        Chỉ trong 7 ngày gần nhất. Cảnh báo đã gửi trước đó được gửi lại cùng ID.
      </p>
      <div className="grid gap-3 sm:grid-cols-2">
        {timeField("from", "Từ")}
        {timeField("to", "Đến")}
      </div>
      {off && <p className="text-muted-foreground">Bật SIEM để gửi lại.</p>}
      <Button type="submit" variant="outline" className="justify-self-start" disabled={blocked || isSubmitting}>
        Gửi lại khoảng này
      </Button>
    </form>}
  </div>;
}
