import { useId } from "react";
import { ChangedNotice } from "../alerts/status";
import { useAuth } from "../auth/auth-provider";
import { Button } from "../components/ui/button";
import type { MachineDetail, MachineInstallation } from "./contracts";
import { availabilityText, canRotate, canUnenroll, installationNotes, rotateRefusal, type LifecycleAction } from "./lifecycle";

// Thao tác đang mở hộp thoại và bản cài của nó, chụp lại lúc bấm nút: trang phía sau tự làm mới, còn hộp thì giữ nguyên đích.
export type LifecycleTarget = { action: LifecycleAction; machineID: string; hostname: string; installation: MachineInstallation };
// Lời báo sau khi huỷ đăng ký hoặc cấp lại bí mật, của bản cài agentID.
export type LifecycleNotice = { agentID: string; text: string };

// Chỉ Administrator huỷ đăng ký, lấy mã gỡ và cấp lại bí mật (agents.unenroll và uninstall_codes.write, LLD 9.7 mục 9). Trang ẩn
// nút với vai trò khác; nơi chặn thật là server.
export function useCanManageLifecycle(): boolean {
  return useAuth().session?.role === "administrator";
}

// Phần Huỷ đăng ký và gỡ của một bản cài (LLD 9.7 mục 10): đã xảy ra chuyện gì, gỡ được bằng mã không, và ba nút. Cả ba vai trò
// thấy đủ chữ. Lý do do Administrator nhập, chỉ hiện như chữ thường.
//
// - installation: Agent hiện hành, hoặc một bản cài trong lịch sử.
// - inHistory:    nằm trong Lịch sử bản cài. Nút khi đó đọc kèm Agent ID, để nhiều nút Lấy mã gỡ trên trang không trùng tên.
// - notice:       lời báo của thao tác gần nhất; chỉ hiện khi nói về đúng bản cài này.
// - onAct:        mở hộp thoại. Hộp do trang giữ, vì phần này mất theo ngăn chi tiết khi danh sách Máy tải lại.
export function InstallationUninstall({ detail, installation, inHistory = false, notice, onAct }: {
  detail: MachineDetail;
  installation: MachineInstallation;
  inHistory?: boolean;
  notice?: LifecycleNotice | null;
  onAct: (target: LifecycleTarget) => void;
}) {
  const canManage = useCanManageLifecycle();
  const availabilityID = useId();
  const now = new Date();
  const notes = installationNotes(installation, detail.installations, detail.connection === "online", now);
  const newer = detail.installations.indexOf(installation) > 0; // API xếp bản cài mới nhất trước.
  const availability = availabilityText(installation, newer, now);
  const hasCode = installation.uninstall?.code_availability === "available";
  const refusal = rotateRefusal(installation, now);
  const act = (action: LifecycleAction) => onAct({ action, machineID: detail.machine_id, hostname: detail.hostname, installation });
  const suffix = inHistory && <span className="sr-only"> của bản cài {installation.agent_id}</span>;

  return <div className="space-y-2.5 text-sm wrap-anywhere">
    {notice?.agentID === installation.agent_id && <ChangedNotice notice={notice} />}
    {notes.map((note) => <p key={note}>{note}</p>)}
    {availability && <p id={availabilityID}>{availability}</p>}
    {canManage && <>
      {refusal && <p>{refusal}</p>}
      <div className="flex flex-wrap gap-2 empty:hidden">
        {/* Nút tắt không nhận tiêu điểm, nên lý do là câu ngay phía trên. Đã gỡ mà không lấy được mã thì không còn gì để mời. */}
        {(hasCode || availability) && <Button variant="outline" disabled={!hasCode} aria-describedby={hasCode ? undefined : availabilityID}
          onClick={() => act("issue")}>Lấy mã gỡ{suffix}</Button>}
        {canRotate(installation, now) && <Button variant="outline" onClick={() => act("rotate")}>Cấp lại bí mật{suffix}</Button>}
        {canUnenroll(installation) && <Button variant="outline" onClick={() => act("unenroll")}>Huỷ đăng ký{suffix}</Button>}
      </div>
    </>}
  </div>;
}
