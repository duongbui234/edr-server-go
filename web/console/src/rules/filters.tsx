import { useEffect, useRef } from "react";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";

// Ba tham số của trang Luật trên thanh địa chỉ, trùng tên với tham số của GET /api/v1/rules. Tham số lạ bị bỏ ở đây,
// vì server từ chối cả yêu cầu khi gặp một tên nó không biết.
export function listFilters(params: URLSearchParams): URLSearchParams {
  const filters = new URLSearchParams();
  for (const key of ["package", "name"]) {
    const value = params.get(key);
    if (value) filters.set(key, value);
  }
  if (params.get("dropped_drafts") === "true") filters.set("dropped_drafts", "true");
  return filters;
}

// Ô tìm theo tên và ô chọn gói của trang Luật (06.16 mục 25). Bộ lọc nằm trên URL: quay lại từ trang chi tiết hay
// tải lại đều ra đúng danh sách đang xem.
//
// - filters:      bộ lọc đang áp dụng.
// - packageNames: các gói đang có luật, do server trả. Chưa có gói nào thì ô chọn không hiện.
// - onApply:      đổi sang bộ lọc mới.
export function RuleFilters({ filters, packageNames, onApply }: {
  filters: URLSearchParams;
  packageNames: string[];
  onApply: (next: URLSearchParams) => void;
}) {
  const name = filters.get("name") ?? "";
  const packageName = filters.get("package") ?? "";
  const input = useRef<HTMLInputElement>(null);
  // Nút Quay lại của trình duyệt đổi URL mà không dựng lại ô này, nên chữ trong ô phải theo URL. Không dùng key để
  // dựng lại: người vừa bấm Enter trong ô sẽ mất tiêu điểm.
  useEffect(() => {
    if (input.current) input.current.value = name;
  }, [name]);
  // Gói đang lọc có thể không còn trong danh sách của server (vừa bị gỡ); vẫn phải hiện để người xem bỏ lọc được.
  const options = [...new Set([...packageNames, ...packageName ? [packageName] : []])];

  function change(key: "name" | "package", value: string) {
    const next = new URLSearchParams(filters);
    if (value) next.set(key, value);
    else next.delete(key);
    onApply(next);
  }

  return <form role="search" aria-label="Lọc luật" className="flex flex-wrap items-end gap-3" onSubmit={(event) => {
    event.preventDefault(); // Không để trình duyệt tải lại trang.
    change("name", String(new FormData(event.currentTarget).get("name") ?? "").trim());
  }}>
    <div className="grid gap-1.5">
      <label htmlFor="rule-filter-name" className="text-sm font-semibold">Tìm theo tên</label>
      {/* maxLength đếm đơn vị UTF-16, chặt hơn hoặc bằng trần 200 ký tự của server. */}
      <Input ref={input} id="rule-filter-name" name="name" defaultValue={name} maxLength={200} autoComplete="off" />
    </div>
    <Button type="submit" variant="outline">Tìm</Button>
    {options.length > 0 && <div className="grid gap-1.5">
      <label htmlFor="rule-filter-package" className="text-sm font-semibold">Gói luật</label>
      <select id="rule-filter-package" value={packageName} onChange={(event) => change("package", event.target.value)}
        className="min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm">
        <option value="">Mọi luật</option>
        {options.map((option) => <option key={option} value={option}>{option}</option>)}
      </select>
    </div>}
  </form>;
}
