import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { ChangedNotice } from "../alerts/status";
import { ApiError } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { savedPolicySchema, type GroupPolicy, type Impact, type ListSection } from "./contracts";
import { ImpactDialog } from "./impact-dialog";
import { groupErrorMessage, savedBy, savedMoment, unchangedText } from "./text";

// Phần chung của các biểu mẫu policy trên trang Nhóm: lịch quét, loại trừ quét, chặn ứng dụng (LLD 9.3 mục 26, LLD 9.4
// mục 10) và phiên bản Agent đích (06.21 mục 15). Các mục dùng chung một số phiên bản nhưng lưu riêng: mỗi lần lưu chỉ
// gửi mục của biểu mẫu đó, server giữ nguyên các mục kia.
//
// Biểu mẫu nhớ bản mà người dùng đang sửa dựa trên đó (base) và gửi phiên bản của nó, nên có người lưu chen vào thì server
// từ chối. Khi có bản mới hơn:
//   - chưa sửa gì, hoặc bản mới đúng bằng phần đang nhập: theo bản mới;
//   - bản mới chỉ đổi mục khác: giữ phần đang nhập, lần lưu sau dựa trên bản mới;
//   - bản mới đổi đúng mục này, hoặc làm mất chữ đang gõ dở: giữ phần đang nhập và hỏi.
// Server chỉ tăng số phiên bản, nên policy có số nhỏ hơn base là bản đọc cũ.

// Việc mà nơi vẽ cần từ trang, giống nhau ở mọi biểu mẫu.
//
// - policy:    bản đọc gần nhất; trang tự đọc lại nên có thể đổi trong lúc người dùng đang sửa.
// - onReload:  đọc lại policy, trả bản vừa đọc; undefined khi đọc lỗi.
// - onSaved:   đã lưu; trang đọc lại cây và policy. Promise xong khi đã có dữ liệu mới.
// - onEditing: phần tên label đang có thay đổi chưa lưu hay không, để trang hỏi trước khi rời nhóm. Phải là hàm ổn định.
export type SectionProps = {
  groupID: string;
  name: string; // Tên nhóm, dùng trong hộp xác nhận.
  policy: GroupPolicy;
  canEdit: boolean; // Người xem sửa được policy.
  onReload: () => Promise<GroupPolicy | undefined>;
  onSaved: () => Promise<void>;
  onEditing: (label: string, editing: boolean) => void;
};

// - section:    tên mục trong hợp đồng.
// - label:      tên mục trên trang, viết hoa chữ đầu: "Lịch quét".
// - current:    phần đang nhập, kể cả khi chưa hợp lệ.
// - same:       hai bản của mục này có cùng nội dung không.
// - load:       đưa một bản đã lưu lên biểu mẫu. Phải là hàm ổn định.
// - locked:     nhóm phía trên đang khoá mục này nên biểu mẫu tắt.
// - unfinished: còn chữ đang gõ mà chưa nằm trong current; rời trang cũng mất.
// - wouldLose:  đưa bản này lên biểu mẫu thì chữ đang gõ có mất không; vắng là không bao giờ.
// - onRefused:  server vừa từ chối một lần lưu; biểu mẫu chỉ ra chỗ sai của mình. Câu báo chung đã có ở messages.
export function useSectionEditor<S extends "scan_schedule" | "agent_version" | ListSection>({
  section, label, current, same, load, locked, unfinished = false, wouldLose, onRefused, groupID, policy, onReload, onSaved, onEditing,
}: Omit<SectionProps, "name" | "canEdit"> & {
  section: S;
  label: string;
  current: GroupPolicy[S];
  same: (a: GroupPolicy[S], b: GroupPolicy[S]) => boolean;
  load: (policy: GroupPolicy) => void;
  locked: boolean;
  unfinished?: boolean;
  wouldLose?: (policy: GroupPolicy) => boolean;
  onRefused?: (error: unknown) => void;
}) {
  const { request } = useAuth();
  const [base, setBase] = useState(policy);
  // downgradeOnly là hộp chỉ để xác nhận hạ với thiết đặt đang có (06.21 mục 15, nút "Hạ các Máy này").
  const [confirming, setConfirming] = useState<{ setting: GroupPolicy[S]; version: number; downgradeOnly: boolean } | null>(null);
  const [refusal, setRefusal] = useState<unknown>(null); // Lỗi của lần lưu vừa bị từ chối.
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const changed = !same(current, base[section]);
  const newer = policy.version > base.version;
  useEffect(() => {
    onEditing(label, changed || unfinished);
    return () => onEditing(label, false); // Biểu mẫu rời trang thì không còn gì để mất.
  }, [label, changed, unfinished, onEditing]);
  // Cùng phiên bản mà vẫn khác base là phần kế thừa vừa đổi (dời nhóm, hoặc nhóm cha đổi policy). Khi đó cũng phải theo, vì
  // lịch kế thừa được điền sẵn cho lựa chọn Đặt lịch riêng.
  const losing = newer && Boolean(wouldLose?.(policy));
  const adopt = policy !== base && policy.version >= base.version && !losing && (!changed || newer && same(current, policy[section]));
  const elsewhere = newer && !adopt && same(policy[section], base[section]); // Người khác chỉ sửa mục khác.
  const conflicted = refusal instanceof ApiError && refusal.code === "POLICY_VERSION_CONFLICT";

  const follow = useCallback((next: GroupPolicy) => {
    setBase(next);
    load(next);
    setRefusal(null);
  }, [load]);

  // Không có gì để mất: chưa sửa, hoặc bản mới đúng bằng phần đang nhập. Ca sau gặp khi lần lưu trước đã xong mà câu trả
  // lời bị mất, rồi người dùng bấm lưu lại (LLD 9.3 mục 27.1).
  useEffect(() => {
    if (!adopt || confirming) return;
    if (conflicted) setNotice({ text: unchangedText(policy) });
    follow(policy);
  }, [adopt, confirming, conflicted, policy, follow]);

  useEffect(() => {
    if (!elsewhere || confirming) return;
    setBase(policy);
    if (!conflicted) return;
    setRefusal(null);
    setNotice({ text: `${savedVersion(policy)}, ở phần khác của policy. Thay đổi của bạn chưa được lưu, bấm Lưu lần nữa để gửi lại.` });
  }, [elsewhere, confirming, conflicted, policy]);

  // Nhóm phía trên vừa khoá thì mọi ô và nút Lưu tắt, nên phần tử đang có tiêu điểm mất nó. Đưa tới lời giải thích, hoặc
  // cả biểu mẫu khi chưa sửa gì. Chạy ngay sau khi vẽ, lúc trình duyệt chưa kịp bỏ tiêu điểm.
  const area = useRef<HTMLDivElement>(null);
  const problemBox = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (locked && area.current?.contains(document.activeElement)) (problemBox.current ?? area.current).focus();
  }, [locked]);

  // Server từ chối: đóng hộp xác nhận, giữ phần đang nhập và nói lý do.
  function refused(error: unknown) {
    setConfirming(null);
    setRefusal(error);
    onRefused?.(error);
    void onReload(); // Để nói được ai vừa lưu, hoặc nhóm nào vừa khoá.
  }

  // Bỏ phần đang nhập và hiện bản mới nhất.
  async function showLatest() {
    const latest = await onReload();
    if (!latest) {
      setNotice({ text: "Chưa đọc được bản mới. Phần đang nhập vẫn còn nguyên." });
      return;
    }
    follow(latest);
    setNotice({ text: latest.version > 0 ? `Đang hiện phiên bản ${latest.version}, ${savedBy(latest)}.` : "Đang hiện bản mới nhất." });
  }

  const conflict = !adopt && !elsewhere && (changed || losing) && (newer || conflicted);
  const problem = locked && changed ? `${label} vừa bị nhóm phía trên khoá. Thay đổi của bạn chưa được lưu.`
    : conflict ? `${newer ? `${savedVersion(policy)}.` : groupErrorMessage(refusal)} Thay đổi của bạn chưa được lưu.`
      : refusal && !conflicted ? groupErrorMessage(refusal) : "";

  return {
    base, changed, refusal, area,
    // Người dùng vừa sửa tiếp: lời báo cũ không còn đúng.
    edited: () => {
      setNotice(null);
      setRefusal(null);
    },
    // Mở hộp xác nhận cho setting, đã qua kiểm của biểu mẫu.
    confirm: (setting: GroupPolicy[S]) => {
      setNotice(null);
      setRefusal(null);
      setConfirming({ setting, version: base.version, downgradeOnly: false });
    },
    // Mở hộp xác nhận hạ cho thiết đặt đang lưu của nhóm, không đổi gì khác.
    confirmDowngrade: () => {
      setNotice(null);
      setRefusal(null);
      setConfirming({ setting: base[section], version: base.version, downgradeOnly: true });
    },
    // Lời báo và lỗi, đặt trên biểu mẫu.
    messages: <>
      {notice && <ChangedNotice notice={notice} />}
      {problem && <div ref={problemBox} tabIndex={-1} className="space-y-2">
        <FormAlert>{problem}</FormAlert>
        {(conflict || locked && changed) && <div className="flex flex-wrap items-center gap-2 text-sm">
          <Button variant="outline" onClick={() => void showLatest()}>Xem bản mới</Button>
          <span className="text-muted-foreground">Phần đang nhập sẽ được thay bằng bản mới.</span>
        </div>}
      </div>}
    </>,
    // Hộp xác nhận. subject là phần sẽ đổi trong câu ảnh hưởng, children nói nội dung sẽ áp dụng; summary thay câu ảnh
    // hưởng mặc định khi mục cần nói thêm. downgrade cho mục xác nhận hạ được: phiên bản sẽ hạ về (null là thiết đặt này
    // không hạ được) và câu hỏi của hộp khi chỉ xác nhận hạ.
    dialog: (title: string, subject: string, children: (setting: GroupPolicy[S]) => ReactNode,
      summary?: (impact: Impact, setting: GroupPolicy[S], downgrading: boolean) => string,
      downgrade?: (setting: GroupPolicy[S]) => { version: string; title: string } | null) => confirming && <ImpactDialog
      title={confirming.downgradeOnly ? downgrade?.(confirming.setting)?.title ?? title : title}
      submit={confirming.downgradeOnly ? "Xác nhận hạ" : "Lưu"} subject={subject} onRefused={refused} onClose={() => setConfirming(null)}
      summary={summary && ((impact, downgrading) => summary(impact, confirming.setting, downgrading))}
      downgrade={downgradeOf(downgrade?.(confirming.setting), confirming.downgradeOnly)}
      send={async (options, signal) => savedPolicySchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy`, {
        method: "PUT", body: { expected_version: confirming.version, [section]: confirming.setting, ...options }, signal,
      }))}
      onDone={async ({ version }) => {
        // Đọc lại có thể lỗi. Phần vừa lưu là bản đang dùng rồi, nên không được coi là chưa lưu khi người dùng rời trang.
        const saved = { ...base, version, [section]: confirming.setting };
        setBase(saved);
        if (!same(current, confirming.setting)) load(saved); // Lưu thứ khác với phần đang nhập: bỏ cả danh sách.
        await onSaved();
        setConfirming(null);
        setNotice({ text: `Đã lưu phiên bản ${version}.` });
      }}>
      {children(confirming.setting)}
    </ImpactDialog>,
  };
}

// Phần xác nhận hạ của hộp; undefined khi thiết đặt đang lưu không hạ về phiên bản nào.
function downgradeOf(of: { version: string } | null | undefined, required: boolean) {
  return of ? { version: of.version, required } : undefined;
}

// "lan vừa lưu phiên bản 4 lúc 14:32", không có dấu chấm cuối.
function savedVersion({ version, saved_by_name, saved_at }: GroupPolicy): string {
  return `${saved_by_name ?? "Có người"} vừa lưu phiên bản ${version}${saved_at ? ` lúc ${savedMoment(saved_at, new Date())}` : ""}`;
}
