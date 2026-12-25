import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState, type SubmitEvent } from "react";
import { useNavigate } from "react-router";
import { ApiError } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { useGroupNames } from "../groups/use-group-names";
import { treeOutageMessage, useTreeOutage } from "../groups/use-tree-outage";
import { exportBody, exportErrorMessage, exportGroupText, exportJobSchema, type ExportFormat } from "./exports";

// Chỉ Administrator và SOC Analyst xuất tệp (LLD 9.9 mục 10). Trang ẩn nút cho Read-only; nơi chặn thật là
// server.
export function useCanExport(): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" || session?.role === "soc_analyst";
}

const formatChoices: { value: ExportFormat; label: string; hint: string }[] = [
  { value: "csv", label: "CSV", hint: "Mỗi sự kiện một dòng, mở bằng Excel." },
  { value: "jsonl", label: "JSON Lines", hint: "Mỗi dòng là JSON OCSF của một sự kiện." },
];

// Hộp thoại tạo việc xuất từ bộ lọc đang xem. params null là đóng.
export function ExportDialog({ params, onClose }: { params: URLSearchParams | null; onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (params) dialog.current?.showModal();
    else dialog.current?.close(); // Trình duyệt trả tiêu điểm về nút đã mở hộp thoại.
  }, [params]);
  return <dialog ref={dialog} aria-labelledby="export-dialog-heading"
    className="m-auto w-[calc(100%_-_2rem)] max-w-xl rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/50 sm:p-6"
    onCancel={(event) => { event.preventDefault(); onClose(); }}>
    {params && <ExportForm params={params} onClose={onClose} />}
  </dialog>;
}

function ExportForm({ params, onClose }: { params: URLSearchParams; onClose: () => void }) {
  const { request } = useAuth();
  const { signalActivity } = useSessionActivity();
  const navigate = useNavigate();
  const [format, setFormat] = useState<ExportFormat>("csv");
  const query = exportBody(params, format).query;
  const mutation = useMutation({
    mutationFn: async (chosen: ExportFormat) =>
      exportJobSchema.parse(await request<unknown>("/events/exports", { method: "POST", body: exportBody(params, chosen) })),
    onSuccess: () => void navigate("/events/exports"),
  });
  const groupID = params.get("group_id");
  const names = useGroupNames();
  const treeDown = useTreeOutage(mutation.error, groupID);
  const problems = mutation.error instanceof ApiError ? mutation.error.problems : [];

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    signalActivity(event);
    if (!mutation.isPending) mutation.mutate(format);
  }

  return <form className="grid gap-4" aria-busy={mutation.isPending} onSubmit={submit}>
    <h2 id="export-dialog-heading" className="text-lg font-semibold">Xuất kết quả ra tệp</h2>
    {mutation.isError && <FormAlert>{treeDown ? treeOutageMessage : exportErrorMessage(mutation.error)}</FormAlert>}
    {problems.length > 0 && <ul className="text-sm text-destructive">{problems.map((problem, index) => <li key={index}>{problem.message}</li>)}</ul>}
    <p className="text-sm">{query ? <>Câu sẽ xuất: <code className="wrap-anywhere">{query}</code></> : "Xuất mọi sự kiện trong khoảng đang xem."}</p>
    {groupID && <p className="text-sm">{exportGroupText(groupID, names)}</p>}
    <fieldset className="grid gap-2 text-sm">
      <legend className="font-semibold">Định dạng</legend>
      {formatChoices.map((choice) => <label key={choice.value} className="flex items-start gap-2">
        <input type="radio" name="export-format" value={choice.value} checked={format === choice.value}
          onChange={() => setFormat(choice.value)} className="mt-1" />
        <span><span className="font-medium">{choice.label}</span> <span className="text-muted-foreground">{choice.hint}</span></span>
      </label>)}
    </fieldset>
    <p className="text-sm text-muted-foreground">Mặc định tối đa 100.000 sự kiện. Việc chạy nền; tệp tải ở trang Tệp xuất, mặc định giữ 24 giờ.</p>
    <div className="flex justify-end gap-2">
      <Button variant="outline" onClick={onClose}>Huỷ</Button>
      <Button type="submit" disabled={mutation.isPending}>{mutation.isPending ? "Đang gửi…" : "Tạo tệp"}</Button>
    </div>
  </form>;
}
