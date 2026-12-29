import { useState } from "react";
import { Link } from "react-router";
import type { AlertDetail } from "../alerts/contracts";
import { FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { useCanWriteRules } from "../rules/access";
import { StopIocDialog } from "./change";
import { kindLabels, type IocKind } from "./contracts";

// Phần IoC của một cảnh báo nguồn IoC (06.17 mục 6, 8): loại, giá trị, các danh sách có nó lúc khớp, đường sang
// trang IoC và nút tắt IoC nếu là báo nhầm. Đọc từ bản chép trong cảnh báo, nên còn nguyên khi IoC đã bị xoá.
export function AlertIoc({ ioc }: { ioc: NonNullable<AlertDetail["ioc"]> }) {
  const canWrite = useCanWriteRules();
  const [asking, setAsking] = useState(false);
  const [notice, setNotice] = useState("");
  const fields = [
    ["Loại", kindLabels[ioc.kind as IocKind] ?? ioc.kind], // Loại mới của server hiện nguyên mã.
    ["Giá trị", <code>{ioc.value}</code>],
    ["Có trong danh sách (lúc khớp)", ioc.lists.join(", ") || "Không ghi"],
  ] as const;

  return <section aria-labelledby="alert-ioc" className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h2 id="alert-ioc" className="text-base font-semibold">IoC đã khớp</h2>
    {notice && <FormNotice>{notice}</FormNotice>}
    <dl className="grid gap-4 sm:grid-cols-3">
      {fields.map(([label, value]) => <div key={label} className="min-w-0">
        <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
        <dd className="mt-1 text-sm wrap-anywhere">{value}</dd>
      </div>)}
    </dl>
    <div className="flex flex-wrap items-center gap-3">
      <Link className="text-sm text-primary underline" to={`/ioc?${new URLSearchParams({ value: ioc.value })}`}>Mở IoC</Link>
      {canWrite && <Button variant="outline" onClick={() => {
        setNotice("");
        setAsking(true);
      }}>Thu hồi hoặc loại trừ</Button>}
    </div>
    {asking && <StopIocDialog value={ioc.value} onClose={() => setAsking(false)} onDone={(message) => {
      setAsking(false);
      setNotice(message);
    }} />}
  </section>;
}
