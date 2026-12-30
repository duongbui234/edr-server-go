import { useMutation, useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { ApiError } from "../api";
import { FormAlert } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import type { Impact } from "./contracts";
import { groupErrorMessage, impactText, lossText } from "./text";

// Hai trường mà lưu policy, quay về và dời nhóm cùng nhận: chỉ tính thử, và danh sách mất giá trị đã xác nhận.
export type ImpactOptions = { dry_run: boolean; confirmed_losses: string | null };

const impactChanged = (error: unknown) => error instanceof ApiError && error.code === "POLICY_IMPACT_CHANGED";
// Server đã trả lời là không được: gửi lại đúng yêu cầu này cũng vậy.
const isRefusal = (error: unknown) => error instanceof ApiError && error.status < 500 && !impactChanged(error);

// Hộp xác nhận dùng chung cho lưu một mục policy, khoá, quay về và dời nhóm (LLD 9.3 mục 26). Mở ra là gọi thử (dry_run) để hiện
// ảnh hưởng, bấm nút xác nhận mới gửi thật kèm dấu vân tay của danh sách đang hiện.
//
// - title:     câu hỏi của hộp.
// - submit:    chữ trên nút xác nhận.
// - subject:   phần sẽ đổi trong câu ảnh hưởng, ví dụ "lịch". Vắng là "policy": quay về và dời nhóm đổi được nhiều mục.
// - summary:   câu ảnh hưởng thay cho câu mặc định, cho mục cần nói thêm như số Máy sẽ nâng cấp.
// - children:  nội dung sẽ áp dụng, đứng trên phần ảnh hưởng.
// - send:      gửi yêu cầu với hai trường ở ImpactOptions; trả phản hồi có impact.
// - onDone:    đã lưu. Hộp chờ Promise này rồi mới thôi trạng thái đang gửi.
// - onRefused: server từ chối vì lý do khác danh sách mất giá trị; gọi đúng một lần cho mỗi lỗi. Nơi gọi đóng hộp và nói lý
//              do, có thể sau khi đọc lại dữ liệu; tới lúc đó hộp khoá nút xác nhận.
// - onClose:   người dùng thôi.
export function ImpactDialog<T extends { impact: Impact }>({ title, submit, subject = "policy", summary, children, send, onDone, onRefused, onClose }: {
  title: string;
  submit: string;
  subject?: string;
  summary?: (impact: Impact) => string;
  children?: ReactNode;
  send: (options: ImpactOptions, signal?: AbortSignal) => Promise<T>;
  onDone: (result: T) => Promise<void>;
  onRefused: (error: unknown) => void;
  onClose: () => void;
}) {
  const titleID = useId();
  const [openID] = useState(() => crypto.randomUUID()); // Mỗi lần mở là một lần tính mới.
  const problem = useRef<HTMLDivElement>(null);
  const preview = useQuery({
    queryKey: ["group-impact", openID],
    staleTime: Infinity, // Chỉ tính lại khi server nói danh sách đã đổi, để người dùng xác nhận đúng thứ đang đọc.
    queryFn: ({ signal }) => send({ dry_run: true, confirmed_losses: null }, signal),
  });
  const impact = preview.data?.impact;
  const save = useMutation({
    mutationFn: (confirmed_losses: string | null) => send({ dry_run: false, confirmed_losses }),
    onSuccess: onDone,
    // Tính lại xong mới mở khoá nút: xác nhận tiếp là xác nhận danh sách mới.
    onError: async (error) => { if (impactChanged(error)) await preview.refetch(); },
  });
  const error = preview.error ?? save.error;
  const refused = isRefusal(error);
  const busy = save.isPending || preview.isFetching || refused;

  const reported = useRef<unknown>(null); // Lỗi đã báo cho nơi gọi. onRefused có thể là hàm mới ở mỗi lần vẽ.
  useEffect(() => {
    if (!refused || reported.current === error) return;
    reported.current = error;
    onRefused(error);
  }, [refused, error, onRefused]);
  // Nút vừa bấm bị khoá trong lúc chờ nên mất tiêu điểm; đưa tiêu điểm tới lời giải thích.
  useEffect(() => {
    if (error && !busy) problem.current?.focus();
  }, [error, busy]);

  return <ModalDialog labelledBy={titleID} busy={save.isPending} onClose={onClose} className="w-[min(92vw,34rem)] space-y-4 text-sm">
    <h2 id={titleID} className="text-base font-semibold wrap-anywhere">{title}</h2>
    {children}
    <div role="status" className="font-semibold">
      {preview.isFetching ? "Đang tính ảnh hưởng…" : impact && !preview.isError ? summary?.(impact) ?? impactText(impact, subject) : ""}
    </div>
    {!busy && Boolean(error) && !refused && <div ref={problem} tabIndex={-1}>
      <FormAlert>{preview.isError ? "Chưa tính được ảnh hưởng, chưa lưu gì. Vui lòng thử lại."
        : impactChanged(error) ? "Danh sách nhóm mất giá trị riêng vừa đổi, chưa lưu gì. Xem lại rồi xác nhận."
          : groupErrorMessage(error)}</FormAlert>
    </div>}
    {impact && !preview.isError && !preview.isFetching && impact.losses.length > 0 && <div className="space-y-2">
      <p>Giá trị riêng bị xoá không tự trở lại khi mở khoá, nhưng còn trong lịch sử của từng nhóm.</p>
      <ul aria-label="Nhóm mất giá trị riêng" tabIndex={0} className="max-h-60 divide-y divide-border overflow-y-auto rounded-[7px] border border-input">
        {impact.losses.map((loss) => <li key={loss.group_id} className="px-3 py-2 wrap-anywhere">
          <span className="font-semibold">{loss.name}</span> {lossText(loss)}
        </li>)}
      </ul>
    </div>}
    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={save.isPending} onClick={onClose}>Huỷ</Button>
      {preview.isError ? <Button disabled={busy} onClick={(event) => {
        event.currentTarget.closest("dialog")?.focus(); // Nút này bị khoá trong lúc tính.
        void preview.refetch();
      }}>Thử lại</Button>
        : <Button disabled={busy || !impact} onClick={() => impact && save.mutate(impact.losses_digest)}>
          {save.isPending ? "Đang gửi…" : save.isError && !impactChanged(save.error) ? "Thử lại" : submit}
        </Button>}
    </div>
  </ModalDialog>;
}
