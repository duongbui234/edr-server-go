import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { outcomeLabels, serviceLabels } from "./contracts";
import { auditFilterForm, auditFilterParams, auditFilterSchema, type AuditFilterForm } from "./filter-params";

// Lớp Tailwind của ô chọn, cùng cỡ và viền với Input để hàng lọc thẳng hàng.
const selectClass = "min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm text-foreground";

// Form lọc nhật ký kiểm toán (06.23 mục 8.7).
//
// - params:  bộ lọc đang áp dụng, lấy từ địa chỉ trang. Địa chỉ đổi từ ngoài form (liên kết, nút quay lại) thì
//            form đổi theo.
// - onApply: nhận địa chỉ mới của trang.
export function AuditFilters({ params, onApply }: { params: URLSearchParams; onApply: (next: URLSearchParams) => void }) {
  const { register, handleSubmit, reset, formState: { errors } } = useForm<AuditFilterForm>({
    resolver: zodResolver(auditFilterSchema),
    values: auditFilterForm(params),
  });
  const service = params.get("service"); // Địa chỉ có thể mang một nơi ghi mà Console chưa biết tên.

  // Đặt lại cả những ô đã gõ mà chưa áp dụng, kể cả khi địa chỉ vốn đã không lọc gì.
  function clear() {
    reset(auditFilterForm(new URLSearchParams()));
    onApply(new URLSearchParams());
  }

  // Ô chữ kèm lời nhắn lỗi. FormField đặt id lời nhắn là "<id>-error".
  const field = (id: string, label: string, name: "actor" | "action" | "objectType" | "objectID", placeholder: string) => {
    const message = errors[name]?.message;
    return <FormField id={id} label={label} error={message}>
      <Input id={id} spellCheck={false} autoCapitalize="none" placeholder={placeholder} aria-invalid={Boolean(message)}
        aria-describedby={message ? `${id}-error` : undefined} {...register(name)} />
    </FormField>;
  };

  return <form aria-label="Bộ lọc kiểm toán" noValidate onSubmit={handleSubmit((form) => onApply(auditFilterParams(form)))}
    className="space-y-3 rounded-lg border border-border bg-card p-4">
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      {field("audit-filter-actor", "Người thực hiện", "actor", "Tên đăng nhập hoặc ID")}
      {field("audit-filter-action", "Hành động", "action", "Ví dụ users.create")}
      {field("audit-filter-object-type", "Loại đối tượng", "objectType", "Ví dụ user, rule")}
      {field("audit-filter-object-id", "ID đối tượng", "objectID", "")}
      <FormField id="audit-filter-service" label="Nơi ghi">
        <select id="audit-filter-service" className={selectClass} {...register("service")}>
          <option value="">Mọi nơi ghi</option>
          {service && !(service in serviceLabels) && <option value={service}>{service}</option>}
          {Object.entries(serviceLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </FormField>
      <FormField id="audit-filter-outcome" label="Kết quả">
        <select id="audit-filter-outcome" className={selectClass} {...register("outcome")}>
          <option value="">Mọi kết quả</option>
          {Object.entries(outcomeLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </FormField>
      <FormField id="audit-filter-from" label="Từ giờ">
        <Input id="audit-filter-from" type="datetime-local" step="0.001" {...register("from")} />
      </FormField>
      <FormField id="audit-filter-to" label="Đến giờ" error={errors.to?.message}>
        <Input id="audit-filter-to" type="datetime-local" step="0.001" aria-invalid={Boolean(errors.to)}
          aria-describedby={errors.to ? "audit-filter-to-error" : undefined} {...register("to")} />
      </FormField>
    </div>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-xs text-muted-foreground">Giờ theo trình duyệt. Không chọn “Từ giờ” thì lấy 24 giờ gần nhất.</p>
      <div className="flex flex-wrap gap-2">
        <Button variant="outline" onClick={clear}>Đặt lại</Button>
        <Button type="submit">Áp dụng</Button>
      </div>
    </div>
  </form>;
}
