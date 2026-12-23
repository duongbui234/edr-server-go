import { useState } from "react";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";

// Hai khuôn tệp mà POST /alerts/export nhận (06.19 mục 9.2).
const formats = [{ format: "cef", label: "Xuất CEF" }, { format: "stix", label: "Xuất STIX" }] as const;

// Lời nói với người dùng khi không xuất được, kèm việc nên làm.
function problemMessage(error: unknown): string {
  if (error instanceof ApiError && error.code === "EXPORT_TOO_LARGE") return "Tệp xuất quá 8 MiB. Hãy chọn ít cảnh báo hơn.";
  if (error instanceof ApiError && error.code === "ALERT_NOT_FOUND") {
    return "Có cảnh báo không còn, hoặc nằm ngoài nhóm bạn được xem. Hãy làm mới rồi chọn lại.";
  }
  if (error instanceof ApiError && error.status < 500) return apiErrorMessage(error);
  return "Chưa xuất được. Vui lòng thử lại.";
}

// Nút tải tệp CEF hoặc STIX của các cảnh báo đang chọn. Server kiểm quyền, phạm vi và ghi kiểm toán. Trang đặt
// key theo danh sách ids, nên đổi lựa chọn là lời báo cũ mất theo.
// - ids: cảnh báo đang chọn, đúng thứ tự trên trang.
export function AlertExport({ ids }: { ids: string[] }) {
  const { download } = useAuth();
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);

  async function send(format: (typeof formats)[number]["format"]) {
    setBusy(true);
    setResult(null);
    try {
      await download("/alerts/export", { method: "POST", body: { alert_ids: ids, format } });
      setResult({ ok: true, message: `Đã tải tệp của ${ids.length} cảnh báo.` });
    } catch (error) {
      setResult({ ok: false, message: problemMessage(error) });
    }
    setBusy(false);
  }

  return <div role="group" aria-label="Xuất cảnh báo đã chọn" aria-busy={busy}
    className="flex flex-wrap items-center gap-3 rounded-lg border border-border bg-card p-4">
    {formats.map(({ format, label }) => (
      // aria-disabled thay cho disabled: nút vừa bấm không mất tiêu điểm trong lúc chờ.
      <Button key={format} variant="outline" aria-disabled={busy} onClick={() => { if (!busy) void send(format); }}>{label}</Button>
    ))}
    {busy && <p role="status" className="text-sm">Đang tạo tệp…</p>}
    {result?.ok && <p role="status" className="text-sm text-primary">{result.message}</p>}
    {result && !result.ok && <FormAlert>{result.message}</FormAlert>}
  </div>;
}
