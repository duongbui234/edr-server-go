import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type MouseEvent } from "react";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { modeLabels, ruleErrorMessage, usesIocList, type Rule, type Scan } from "./contracts";
import { BackfillOffer } from "./gaps";
import { ruleScansKey, type ScanList } from "./scans";

type Target = Exclude<Rule["mode"], "draft">; // Chế độ đích; không quay về Nháp được.
type Choice = { mode: Target; label: string };
// Một lời gọi đổi chế độ. changeSeq là change_seq của bản người dùng đang xem lúc bấm, để server phát hiện đổi
// chồng; confirm xác nhận bật một luật chưa từng chạy thử; resume là luật đang tạm dừng lúc bấm, nên đổi xong
// thì hỏi có quét bù không.
type Change = { mode: Target; changeSeq: number; confirm: boolean; resume: boolean };

const trial: Choice = { mode: "trial", label: "Chạy thử" };
const alert: Choice = { mode: "alert", label: "Bật cảnh báo" };
const pause: Choice = { mode: "paused", label: "Tạm dừng" };

// Các nút đổi chế độ hợp lệ từ chế độ đang có (06.16 mục 3.2). Server kiểm lại.
function choices(rule: Rule): Choice[] {
  const { mode, resume_mode } = rule;
  // Luật "Đối chiếu IoC" chỉ Bật cảnh báo hoặc Tạm dừng, không chạy thử (06.17 mục 5.1).
  if (usesIocList(rule)) return mode === "paused" ? [{ mode: "alert", label: `Chạy lại (${modeLabels.alert})` }] : [pause];
  switch (mode) {
    case "draft": return [trial, alert];
    case "trial": return [alert, pause];
    case "alert": return [{ ...trial, label: "Chuyển sang chạy thử" }, pause];
    case "paused": return resume_mode
      ? [{ mode: resume_mode, label: `Chạy lại (${modeLabels[resume_mode]})` }]
      : [trial, alert];
  }
}

// Câu nói trước hệ quả của việc đổi chế độ.
const hints: Readonly<Record<Rule["mode"], string>> = {
  draft: "Chạy thử đếm số lần khớp trên sự kiện mới mà không tạo cảnh báo. Luật vừa bật chỉ xét sự kiện từ lúc bật; luật đếm còn tính cả sự kiện trước đó còn trong cửa sổ đếm.",
  trial: "Đang chạy thử: kết quả khớp chỉ được đếm, chưa tạo cảnh báo.",
  alert: "Tạm dừng rồi chạy lại để lại một khoảng trống, chờ người quyết có quét bù không.",
  paused: "Chạy lại để lại một khoảng trống từ lúc tạm dừng, chờ người quyết có quét bù không.",
};

// Nút đổi chế độ của một luật có quét kho, dành cho người được viết luật. Đổi xong, hay bị từ chối, đều đọc lại
// hồ sơ luật để nút và change_seq theo đúng bản mới.
export function RuleModeActions({ rule }: { rule: Rule }) {
  const { request } = useAuth();
  const client = useQueryClient();
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null); // Nút vừa bấm, để trả tiêu điểm khi huỷ.
  const outcome = useRef<HTMLDivElement>(null); // Chỗ báo kết quả.
  const titleID = useId();
  const textID = useId();
  const [offer, setOffer] = useState<Scan>(); // Đoạn vừa tạm dừng, đang hỏi có quét bù không.
  const [backfilling, setBackfilling] = useState(false); // Đã nhận lời quét bù ở hộp hỏi.

  const change = useMutation({
    mutationFn: ({ mode, changeSeq, confirm }: Change) => request<unknown>(`/rules/${rule.rule_id}/mode`, {
      method: "POST", body: { change_seq: changeSeq, mode, confirm_untrialled: confirm },
    }),
    // Trả Promise để nút còn khoá tới khi có bản mới: bấm tiếp với change_seq cũ sẽ bị báo đổi chồng. Đổi chế
    // độ có thể sinh khoảng trống, nên đọc lại cả danh sách việc quét.
    onSettled: () => Promise.all([
      client.invalidateQueries({ queryKey: ["rule", rule.rule_id] }),
      client.invalidateQueries({ queryKey: ruleScansKey(rule.rule_id) }),
    ]),
  });
  // Server đòi xác nhận: không phải lỗi để báo, mà là câu hỏi mở bằng hộp thoại.
  const untrialled = change.error instanceof ApiError && change.error.code === "RULE_NOT_TRIALLED";
  const failed = change.isError && !untrialled;

  useEffect(() => {
    if (untrialled) dialog.current?.showModal();
  }, [untrialled]);
  // Nút vừa bấm bị khoá hoặc đổi thành nút khác, nên đưa tiêu điểm tới lời báo kết quả.
  useEffect(() => {
    if (change.isSuccess || failed) outcome.current?.focus();
  }, [change.isSuccess, failed]);

  // Gửi một lần đổi. Luật vừa chạy lại thì hỏi quét bù đoạn tạm dừng mới nhất đang chờ.
  function send(next: Change) {
    setOffer(undefined);
    setBackfilling(false);
    change.mutate(next, {
      onSuccess: () => {
        if (!next.resume) return;
        // onSettled ở trên đã đọc lại xong trước khi hàm này chạy. Server xếp đoạn đang chờ mới nhất lên trước.
        const scans = client.getQueryData<ScanList>(ruleScansKey(rule.rule_id));
        setOffer(scans?.items.find((s) => s.kind === "gap" && s.reason === "paused" && s.state === "waiting"));
      },
    });
  }

  function choose(event: MouseEvent<HTMLButtonElement>, mode: Target) {
    opener.current = event.currentTarget;
    send({ mode, changeSeq: rule.change_seq, confirm: false, resume: rule.mode === "paused" });
  }

  // Đóng hộp xác nhận mà không bật.
  function cancel() {
    dialog.current?.close();
    change.reset();
    opener.current?.focus();
  }

  function confirm() {
    dialog.current?.close();
    // Giữ change_seq của lần bấm đầu: người dùng xác nhận đúng bản họ đã thấy.
    if (change.variables) send({ ...change.variables, confirm: true });
  }

  return <div className="space-y-2">
    <div role="group" aria-label="Đổi chế độ" className="flex flex-wrap items-center gap-2">
      {choices(rule).map(({ mode, label }) => <Button key={label} variant="outline" disabled={change.isPending}
        onClick={(event) => choose(event, mode)}>{label}</Button>)}
    </div>
    <p className="text-sm text-muted-foreground">{hints[rule.mode]}</p>
    <div ref={outcome} tabIndex={-1}>
      {change.isSuccess && <FormNotice>Đã chuyển sang {modeLabels[change.variables.mode]}.</FormNotice>}
      {failed && <FormAlert>{ruleErrorMessage(change.error)}</FormAlert>}
      {backfilling && <FormNotice>Đã bắt đầu quét bù.</FormNotice>}
    </div>
    {offer && <BackfillOffer key={offer.scan_id} ruleID={rule.rule_id} gap={offer} trial={change.variables?.mode === "trial"} onClose={(started) => {
      setOffer(undefined);
      setBackfilling(started);
      outcome.current?.focus();
    }} />}
    <dialog ref={dialog} aria-labelledby={titleID} aria-describedby={textID}
      className="m-auto w-[min(92vw,28rem)] rounded-lg border border-border bg-card p-5 text-foreground backdrop:bg-black/45"
      onCancel={(event) => {
        event.preventDefault(); // Tự đóng để còn bỏ lỗi và trả tiêu điểm.
        cancel();
      }}>
      <h3 id={titleID} className="text-base font-semibold">Bật luật chưa chạy thử?</h3>
      <p id={textID} className="my-3 text-sm">
        Luật này chưa từng chạy thử nên chưa biết nó khớp bao nhiêu. Bật ngay có thể sinh nhiều cảnh báo.
      </p>
      <div className="flex flex-wrap justify-end gap-2">
        {/* Huỷ đứng đầu để nhận tiêu điểm khi hộp mở. */}
        <Button variant="outline" onClick={cancel}>Huỷ</Button>
        <Button onClick={confirm}>Vẫn bật</Button>
      </div>
    </dialog>
  </div>;
}
