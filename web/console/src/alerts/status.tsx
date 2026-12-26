import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { alertChangedSchema, reasonRequired, statusChangeSchema, statusLabels, type StatusChange } from "./contracts";
import { alertDetailQuery } from "./queries";

// Một cảnh báo người dùng đang định đổi. alert_id và status_seq là giá trị đang hiện trên trang và được gửi
// nguyên cho server; label là lời gọi nó khi bị từ chối, kể cả lúc nó đã rời danh sách.
export type StatusTarget = { alert_id: string; status_seq: number; label: string };

// Vì sao lần đổi vừa rồi không thành: một lời nhắn chung, hoặc danh sách cảnh báo bị server từ chối.
type Problem = { message: string } | { refused: (StatusTarget & { code: string })[] };

// Số cảnh báo bị đổi mà trang đọc chi tiết để nói ai đổi. Một lô có thể tới 100, đọc hết là quá nhiều.
const maxLookups = 10;

// Chỉ Administrator và SOC Analyst đổi được trạng thái (06.19 mục 8). Trang ẩn nút ghi cho Read-only; nơi
// chặn thật là server.
export function useCanChangeStatus(): boolean {
  const { session } = useAuth();
  return session?.role === "administrator" || session?.role === "soc_analyst";
}

// Lời báo đã đổi xong. Ô chọn và nút vừa bấm có thể biến mất, nên lời báo nhận tiêu điểm. notice là đối
// tượng mới ở mỗi lần đổi, để hai lần cùng lời vẫn được đưa tiêu điểm tới. keepFocus: thao tác đã chuyển sang trang
// khác và tiêu đề trang đó nhận tiêu điểm, nên lời báo chỉ được đọc lên.
export function ChangedNotice({ notice, keepFocus = false }: { notice: { text: string }; keepFocus?: boolean }) {
  const ref = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (!keepFocus) ref.current?.focus();
  }, [notice, keepFocus]);
  return <p ref={ref} tabIndex={-1} role="status" className="rounded-[7px] bg-primary/8 px-3 py-2.5 text-sm wrap-anywhere text-primary">
    {notice.text}
  </p>;
}

// Ai vừa đổi một cảnh báo bị xung đột, lấy từ lịch sử ở chi tiết (06.19 mục 10). sentSeq là số thứ tự đã
// gửi: chỉ nói tên khi chi tiết đọc được đã mới hơn số đó, để không gán lần đổi cũ cho người khác.
function ChangedBy({ alertID, sentSeq }: { alertID: string; sentSeq: number }) {
  const { request } = useAuth();
  const detail = useQuery(alertDetailQuery(request, alertID));
  const last = detail.data && detail.data.status_seq > sentSeq ? detail.data.history[0] : undefined;
  return last ? `${last.changed_by} vừa chuyển sang ${statusLabels[last.to]}` : "vừa được người khác đổi";
}

// Danh sách cảnh báo server từ chối, mỗi dòng nói lý do. Cả lô không đổi gì (06.19 mục 5.3).
function Refused({ refused }: { refused: (StatusTarget & { code: string })[] }) {
  const changed = refused.filter((item) => item.code === "ALERT_CHANGED");
  return <div>
    <p className="font-semibold">Không cảnh báo nào được đổi.</p>
    <ul className="mt-1 max-h-48 space-y-1 overflow-auto">
      {refused.map((item) => <li key={item.alert_id} className="wrap-anywhere">
        {item.label}: {item.code === "ALERT_CHANGED"
          ? changed.indexOf(item) < maxLookups ? <ChangedBy alertID={item.alert_id} sentSeq={item.status_seq} /> : "vừa được người khác đổi"
          : item.code === "ALERT_TRANSITION_INVALID" ? "đã đóng, hãy chuyển sang Đang xử lý trước"
            : item.code === "ALERT_VIEW_ONLY" ? "chỉ tài khoản được xem mọi nhóm Máy mới đổi được trạng thái"
              : "không còn, hoặc nằm ngoài nhóm bạn được xem"}
      </li>)}
    </ul>
  </div>;
}

// Biểu mẫu đổi trạng thái kèm lý do, dùng cho nhiều cảnh báo ở danh sách và một cảnh báo ở chi tiết.
// - targets: các cảnh báo đang chọn; rỗng thì biểu mẫu ẩn, chỉ còn lời báo lỗi nếu có.
// - options: các trạng thái được mời chọn, trạng thái đầu là mặc định.
// - heading: dòng đầu của biểu mẫu.
// - onSend: báo sắp gửi, để trang dọn lời báo cũ.
// - onChanged: server đã đổi xong; trang đọc lại dữ liệu.
// - onRefused: server từ chối cả lô; nhận ID các cảnh báo vừa bị người khác đổi để trang đọc lại và đánh dấu.
// - onClear: bỏ lựa chọn; không có ở chi tiết.
export function StatusForm({ targets, options, heading, onSend, onChanged, onRefused, onClear }: {
  targets: StatusTarget[];
  options: StatusChange["status"][];
  heading: string;
  onSend: () => void;
  onChanged: (count: number, status: StatusChange["status"]) => void;
  onRefused: (changed: string[]) => void;
  onClear?: () => void;
}) {
  const { request } = useAuth();
  const [problem, setProblem] = useState<Problem | null>(null);
  const problemBox = useRef<HTMLDivElement>(null);
  const { register, handleSubmit, control, getValues, setValue, setError, reset, formState: { errors, isSubmitting } } = useForm<StatusChange>({
    resolver: zodResolver(statusChangeSchema),
    defaultValues: { status: options[0], reason: "" },
  });
  const status = useWatch({ control, name: "status" });
  const choices = options.join();

  // Trạng thái của cảnh báo đổi thì các bước chuyển hợp lệ đổi theo: bỏ lựa chọn không còn hợp lệ.
  useEffect(() => {
    const valid = choices.split(",") as StatusChange["status"][];
    if (!valid.includes(getValues("status"))) setValue("status", valid[0]);
  }, [choices, getValues, setValue]);

  // Nút gửi bị tắt trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (problem) problemBox.current?.focus();
  }, [problem]);

  async function send(change: StatusChange) {
    const sent = targets; // Giữ để nói về đúng cảnh báo dù trang được đọc lại trong lúc chờ.
    setProblem(null);
    onSend();
    try {
      alertChangedSchema.parse(await request<unknown>("/alerts/status", {
        method: "POST",
        body: { alerts: sent.map(({ alert_id, status_seq }) => ({ alert_id, status_seq })), ...change },
      }));
    } catch (error) {
      if (error instanceof ApiError && error.code === "ALERTS_NOT_UPDATED") {
        const refused = sent.filter((item) => item.alert_id in error.fields).map((item) => ({ ...item, code: error.fields[item.alert_id] }));
        setProblem({ refused });
        onRefused(refused.filter((item) => item.code === "ALERT_CHANGED").map((item) => item.alert_id));
      } else if (error instanceof ApiError && error.code === "ALERT_REASON_REQUIRED") {
        setError("reason", { message: reasonRequired }, { shouldFocus: true });
      } else {
        // Lỗi máy chủ hay mất mạng thì không biết đã đổi hay chưa, nên không nói "không đổi gì".
        setProblem({ message: error instanceof ApiError && error.status < 500 ? apiErrorMessage(error)
          : "Chưa đổi được trạng thái. Làm mới để xem trạng thái hiện tại rồi thử lại." });
      }
      return;
    }
    reset({ status: change.status, reason: "" });
    onChanged(sent.length, change.status);
  }

  if (targets.length === 0 && !problem) return null;
  return <div className="space-y-3 rounded-lg border border-border bg-card p-4">
    {problem && <div ref={problemBox} tabIndex={-1} className="space-y-2">
      <FormAlert>{"message" in problem ? problem.message : <Refused refused={problem.refused} />}</FormAlert>
      {targets.length === 0 && <Button variant="outline" onClick={() => setProblem(null)}>Đóng</Button>}
    </div>}
    {targets.length > 0 && <form noValidate aria-label="Đổi trạng thái" aria-busy={isSubmitting} onSubmit={handleSubmit(send)}
      className="flex flex-wrap items-end gap-3">
      <p className="w-full text-sm font-semibold">{heading}</p>
      <FormField id="alert-status" label="Chuyển sang">
        <select id="alert-status" {...register("status")}
          className="min-h-10 rounded-[7px] border border-input bg-card px-3 text-sm">
          {options.map((option) => <option key={option} value={option}>{statusLabels[option]}</option>)}
        </select>
      </FormField>
      <div className="min-w-60 flex-1">
        <FormField id="alert-reason" label={status === "false_positive" ? "Lý do (bắt buộc)" : "Lý do (không bắt buộc)"} error={errors.reason?.message}>
          <Input id="alert-reason" autoComplete="off" maxLength={500} required={status === "false_positive"}
            aria-invalid={Boolean(errors.reason)} aria-describedby={errors.reason && "alert-reason-error"} {...register("reason")} />
        </FormField>
      </div>
      <Button type="submit" disabled={isSubmitting}>{isSubmitting ? "Đang đổi…" : "Đổi trạng thái"}</Button>
      {onClear && <Button variant="outline" disabled={isSubmitting} onClick={() => { reset(); setProblem(null); onClear(); }}>Bỏ chọn</Button>}
    </form>}
  </div>;
}
