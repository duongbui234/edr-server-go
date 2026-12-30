import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useForm, useWatch, type UseFormRegisterReturn } from "react-hook-form";
import { Link, useNavigate, useSearchParams } from "react-router";
import { z } from "zod";
import { ApiError, apiErrorMessage, queryProblemSchema, type QueryProblem } from "../api";
import { severityLabels } from "../alerts/contracts";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { useCanWriteRules } from "./access";
import { cloningRunningText, ruleDetailSchema, ruleErrorMessage, ruleIDSchema, ruleSchema, type RuleContent } from "./contracts";
import { ruleFormSchema, ruleFormValues, serverFieldErrors, unitLabels, units, type RuleFormValues } from "./form";
import { QueryField } from "./query-field";

const checkSchema = z.object({ problems: z.array(queryProblemSchema) });
const notEditable = "Luật đi kèm server không sửa được. Hãy nhân bản để sửa bản sao.";
const control = "min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm disabled:opacity-60";

// Giá trị đã đứng yên đủ lâu, để không gọi server ở mỗi phím gõ.
function useSettled(value: string, delay: number): string {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}

// aria-describedby của một ô: lời giải thích (hasHelp: ô có đoạn <id>-help) và lỗi, nếu có.
function describedBy(id: string, hasHelp: boolean, error?: string): string | undefined {
  return [hasHelp && `${id}-help`, error && `${id}-error`].filter(Boolean).join(" ") || undefined;
}

// Một khoảng thời gian: số và đơn vị, mỗi thứ là một ô của biểu mẫu.
function DurationField({ id, label, help, error, amount, unit, disabled }: {
  id: string;
  label: string;
  help: string;
  error?: string;
  amount: UseFormRegisterReturn;
  unit: UseFormRegisterReturn;
  disabled?: boolean;
}) {
  return <FormField id={id} label={label} error={error}>
    <div className="flex gap-2">
      <Input id={id} inputMode="numeric" autoComplete="off" disabled={disabled} aria-invalid={Boolean(error)}
        aria-describedby={describedBy(id, true, error)} {...amount} />
      <select aria-label={`Đơn vị của ${label.toLowerCase()}`} className={control} {...unit}>
        {units.map((value) => <option key={value} value={value}>{unitLabels[value]}</option>)}
      </select>
    </div>
    <p id={`${id}-help`} className="text-xs text-muted-foreground">{help}</p>
  </FormField>;
}

// Vì sao lần lưu vừa rồi không thành. conflict: người khác vừa sửa luật.
type Failure = { message: string; conflict?: boolean };

// Biểu mẫu soạn một luật. initial là giá trị ban đầu; target có khi đang sửa luật đã có, giữ change_seq
// lúc mở để server phát hiện sửa chồng; onReload đọc lại luật, bỏ những gì đang gõ.
function RuleForm({ initial, target, onReload }: {
  initial: RuleFormValues;
  target?: { rule_id: string; change_seq: number };
  onReload: () => void;
}) {
  const { request } = useAuth();
  const navigate = useNavigate();
  const [failure, setFailure] = useState<Failure | null>(null);
  // Chỗ sai server báo lúc lưu, kèm đúng câu đã gửi.
  const [rejected, setRejected] = useState<{ query: string; problems: readonly QueryProblem[] } | null>(null);
  const failureBox = useRef<HTMLDivElement>(null);
  const { register, handleSubmit, control: form, setError, formState: { errors, isSubmitting } } =
    useForm<RuleFormValues, unknown, RuleContent>({ resolver: zodResolver(ruleFormSchema), defaultValues: initial });
  const [query, windowAmount, alertPerEvent] = useWatch({ control: form, name: ["query", "window", "alert_per_event"] });
  const counting = /[1-9]/.test(windowAmount); // Có cửa sổ đếm thì là luật đếm (06.16 mục 3.3).

  // Kiểm truy vấn khi người dùng ngừng gõ. Vị trí chỗ sai chỉ đúng với câu đã gửi, nên câu đổi thì bỏ.
  const settled = useSettled(query, 500);
  const check = useQuery({
    queryKey: ["rule-check", settled],
    enabled: settled.trim() !== "",
    staleTime: Infinity,
    queryFn: async ({ signal }) => checkSchema.parse(await request<unknown>("/rules/check", {
      method: "POST", body: { query: settled }, signal,
    })).problems,
  });
  const problems = rejected?.query === query ? rejected.problems : settled === query ? check.data ?? [] : [];

  // Nút lưu bị tắt trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (failure) failureBox.current?.focus();
  }, [failure]);

  async function save(content: RuleContent) {
    setFailure(null);
    setRejected(null);
    try {
      const saved = ruleSchema.parse(await request<unknown>(target ? `/rules/${target.rule_id}/versions` : "/rules", {
        method: "POST", body: target ? { change_seq: target.change_seq, ...content } : content,
      }));
      navigate(`/rules/${saved.rule_id}`);
    } catch (error) {
      if (error instanceof ApiError && error.code === "RULE_CHANGED") {
        setFailure({ conflict: true, message: "Người khác vừa sửa luật này. Thay đổi của bạn chưa được lưu." });
      } else if (error instanceof ApiError && (error.code === "QUERY_INVALID" || error.code === "CONTENT_INVALID")) {
        for (const { field, message } of serverFieldErrors(error.fields)) setError(field, { message });
        setRejected({ query: content.query, problems: error.problems });
        setFailure({ message: "Chưa lưu được luật. Sửa các chỗ được đánh dấu rồi lưu lại." });
      } else if (error instanceof ApiError && error.code === "RULE_NOT_EDITABLE") {
        setFailure({ message: notEditable });
      } else if (error instanceof ApiError && error.status < 500) {
        setFailure({ message: ruleErrorMessage(error) });
      } else {
        // Lỗi máy chủ hay mất mạng thì không biết đã lưu hay chưa, nên nhắc xem lại trước khi bấm nữa.
        setFailure({ message: "Chưa lưu được luật. Xem lại danh sách luật trước khi thử lại, để không lưu hai lần." });
      }
    }
  }

  return <form noValidate aria-label="Nội dung luật" aria-busy={isSubmitting} onSubmit={handleSubmit(save)}
    className="space-y-4 rounded-lg border border-border bg-card p-4">
    <FormField id="rule-name" label="Tên luật" error={errors.name?.message}>
      <Input id="rule-name" autoComplete="off" required aria-invalid={Boolean(errors.name)}
        aria-describedby={describedBy("rule-name", false, errors.name?.message)} {...register("name")} />
    </FormField>
    <FormField id="rule-description" label="Mô tả" error={errors.description?.message}>
      <textarea id="rule-description" rows={3} maxLength={2000} aria-invalid={Boolean(errors.description)}
        aria-describedby={describedBy("rule-description", false, errors.description?.message)}
        className={`${control} w-full py-2`} {...register("description")} />
    </FormField>
    <QueryField query={query} problems={problems} error={errors.query?.message} {...register("query")} />
    {check.isError && settled === query && <p role="status" className="text-sm text-muted-foreground">
      Chưa kiểm được truy vấn. Lưu luật vẫn kiểm lại.
    </p>}

    <div className="grid items-start gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <DurationField id="rule-every" label="Chạy mỗi" help="1 giây là tức thời; theo lịch thì từ 5 giây tới 24 giờ."
        error={errors.every?.message} amount={register("every")} unit={register("every_unit")} />
      <DurationField id="rule-window" label="Cửa sổ đếm" help="Chỉ luật đếm, tối đa 24 giờ. Luật lọc để trống."
        error={errors.window?.message} amount={register("window")} unit={register("window_unit")} />
      <DurationField id="rule-group" label="Cửa sổ gộp" help="Kết quả cùng thực thể trong khoảng này gộp vào một cảnh báo, 1 giờ tới 7 ngày."
        error={errors.group?.message} amount={register("group")} unit={register("group_unit")} />
      <DurationField id="rule-cooldown" label="Giãn cách cập nhật" help="Thời gian chờ giữa hai lần cập nhật một cảnh báo, 0 tới 24 giờ."
        error={errors.cooldown?.message} amount={register("cooldown")} unit={register("cooldown_unit")} />
      <FormField id="rule-severity" label="Mức độ" error={errors.severity_id?.message}>
        <select id="rule-severity" aria-invalid={Boolean(errors.severity_id)}
          aria-describedby={describedBy("rule-severity", false, errors.severity_id?.message)} className={control}
          {...register("severity_id")}>
          <option value="0">Lấy từ sự kiện</option>
          {Object.entries(severityLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </FormField>
      <FormField id="rule-risk" label="Điểm rủi ro" error={errors.risk_score?.message}>
        <Input id="rule-risk" inputMode="numeric" autoComplete="off" aria-invalid={Boolean(errors.risk_score)}
          aria-describedby={describedBy("rule-risk", true, errors.risk_score?.message)} {...register("risk_score")} />
        <p id="rule-risk-help" className="text-xs text-muted-foreground">Từ 0 tới 100.</p>
      </FormField>
      <FormField id="rule-attack" label="Mã MITRE ATT&CK" error={errors.attack?.message}>
        <Input id="rule-attack" autoComplete="off" aria-invalid={Boolean(errors.attack)}
          aria-describedby={describedBy("rule-attack", true, errors.attack?.message)} {...register("attack")} />
        <p id="rule-attack-help" className="text-xs text-muted-foreground">Ví dụ T1105, T1059.001.</p>
      </FormField>
      <FormField id="rule-entity" label="Gộp theo trường" error={errors.entity_fields?.message}>
        <Input id="rule-entity" autoComplete="off" spellCheck={false} disabled={counting || alertPerEvent}
          aria-invalid={Boolean(errors.entity_fields)}
          aria-describedby={describedBy("rule-entity", true, errors.entity_fields?.message)} {...register("entity_fields")} />
        <p id="rule-entity-help" className="text-xs text-muted-foreground">
          {counting ? "Luật đếm luôn gộp theo trường đứng sau by." : "Ví dụ user.name, src_endpoint.ip. Để trống thì gộp theo Máy."}
        </p>
      </FormField>
    </div>
    <div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" disabled={counting} aria-invalid={Boolean(errors.alert_per_event)}
          aria-describedby={errors.alert_per_event && "rule-per-event-error"} {...register("alert_per_event")} />
        Mỗi sự kiện một cảnh báo
      </label>
      {errors.alert_per_event && <p id="rule-per-event-error" className="text-sm text-destructive">{errors.alert_per_event.message}</p>}
    </div>

    {failure && <div ref={failureBox} tabIndex={-1} className="space-y-2">
      <FormAlert>{failure.message}</FormAlert>
      {failure.conflict && <Button variant="outline" onClick={onReload}>Tải bản mới nhất (bỏ thay đổi của tôi)</Button>}
    </div>}
    <p className="text-sm text-muted-foreground">
      {target ? "Lưu tạo một phiên bản mới, dùng từ lần quét kế tiếp. Cảnh báo cũ vẫn ghi phiên bản đã khớp."
        : "Luật mới ở chế độ Nháp, chưa chạy."}
    </p>
    <Button type="submit" disabled={isSubmitting}>
      {isSubmitting ? "Đang lưu…" : target ? "Lưu phiên bản mới" : "Lưu luật"}
    </Button>
  </form>;
}

// Trang soạn luật. ruleID có khi sửa một luật SOC; ?from=<ID> là nhân bản một luật đã có; không có cả hai
// là tạo mới, ?query=<câu> điền sẵn truy vấn (nút Tạo luật của trang Sự kiện).
export function RuleEditor({ ruleID }: { ruleID?: string }) {
  const { request } = useAuth();
  const canWrite = useCanWriteRules();
  const [params] = useSearchParams();
  const from = ruleID ? null : params.get("from");
  const source = ruleID ?? from;
  const valid = source === null || ruleIDSchema.safeParse(source).success;
  const loaded = useQuery({
    queryKey: ["rule-edit", source],
    enabled: canWrite && valid && source !== null,
    // Không tự đọc lại: dữ liệu mới đè lên chữ đang gõ, và change_seq phải là của bản người dùng đang thấy.
    staleTime: Infinity,
    queryFn: async ({ signal }) => ruleDetailSchema.parse(await request<unknown>(`/rules/${source}`, { signal })),
  });
  const rule = loaded.data;

  async function reload() {
    await loaded.refetch();
    document.getElementById("page-heading")?.focus(); // Nút vừa bấm biến mất cùng biểu mẫu cũ.
  }

  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to={source && valid ? `/rules/${source}` : "/rules"}>
      {source && valid ? "Về chi tiết luật" : "Về danh sách luật"}
    </Link>
    <h1 id="page-heading" tabIndex={-1} className="page-title">{ruleID ? "Sửa luật" : from ? "Nhân bản luật" : "Tạo luật"}</h1>
    {!canWrite ? <FormAlert>{apiErrorMessage(new ApiError(403, "FORBIDDEN"))}</FormAlert>
      : !valid ? <FormAlert>Mã luật không hợp lệ.</FormAlert>
        : source === null ? <RuleForm initial={{ ...ruleFormValues(), query: params.get("query") ?? "" }} onReload={() => undefined} />
          : loaded.isError ? <div className="space-y-2">
            <FormAlert>{ruleErrorMessage(loaded.error)}</FormAlert>
            <Button variant="outline" onClick={() => void loaded.refetch()}>Thử lại</Button>
          </div>
            : !rule ? <p role="status">Đang tải luật…</p>
              : !ruleID ? <>
                {/* Bản sao không thay luật gốc: bật nó lên khi luật gốc còn chạy là hai cảnh báo cho cùng một việc. */}
                {(rule.mode === "trial" || rule.mode === "alert") && <p className="text-sm font-semibold">{cloningRunningText}</p>}
                <RuleForm initial={ruleFormValues({ ...rule, name: `${rule.name} (bản sao)` })} onReload={() => undefined} />
              </>
                : rule.source !== "soc" ? <FormAlert>{notEditable}</FormAlert>
                  : <RuleForm key={rule.change_seq} initial={ruleFormValues(rule)}
                    target={{ rule_id: ruleID, change_seq: rule.change_seq }} onReload={() => void reload()} />}
  </section>;
}
