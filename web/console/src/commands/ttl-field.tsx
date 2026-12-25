import { useId } from "react";
import { FormField } from "../components/auth-form";
import { ttlChoices } from "./contracts";

// Ô chọn hạn của lệnh, dùng chung cho hộp thoại Quét và hộp khôi phục.
//
// - value, onChange: hạn đang chọn, tính bằng giây.
// - disabled:        đang gửi; khoá để nội dung không đổi giữa chừng.
// - hint:            chuyện gì xảy ra khi quá hạn.
export function TTLField({ value, disabled, hint, onChange }: { value: number; disabled: boolean; hint: string; onChange: (seconds: number) => void }) {
  const id = useId();
  return <FormField id={id} label="Hạn của lệnh">
    <select id={id} disabled={disabled} value={value} aria-describedby={`${id}-hint`}
      className="min-h-10 w-full rounded-[7px] border border-input bg-card px-3 text-sm" onChange={(event) => onChange(Number(event.target.value))}>
      {ttlChoices.map(({ seconds, label }) => <option key={seconds} value={seconds}>{label}</option>)}
    </select>
    <p id={`${id}-hint`} className="text-sm text-muted-foreground">{hint}</p>
  </FormField>;
}
