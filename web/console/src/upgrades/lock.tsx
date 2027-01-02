import { TriangleAlert } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import type { UnlockTarget, UpgradeLock } from "../groups/contracts";
import { refName } from "../groups/ref-name";
import { lockText, unlockBlockedText, unlockErrorText } from "./contracts";

const number = new Intl.NumberFormat("vi-VN");

// Dải cảnh báo "đang khoá sau khi khôi phục database" (06.21 mục 10.1, 15), dùng cho trang Gói cập nhật và trang Nhóm, cùng
// hộp mở khoá của nó.
//
// - lock:   khoá đang mở theo lần đọc GET /agent-versions gần nhất; vắng là không khoá.
// - reload: đọc lại GET /agent-versions; lock đổi theo.
export function UpgradeLockBanner({ lock, reload }: { lock: UpgradeLock | undefined; reload: () => Promise<unknown> }) {
  const [open, setOpen] = useState(false);
  const [unlocked, setUnlocked] = useState(false); // Tab này vừa mở khoá, để nói đã xong sau khi dải biến mất.
  // Mở xong thì nút đã mở hộp biến mất cùng dải, nên đưa tiêu điểm về tiêu đề trang thay vì để mất.
  useEffect(() => {
    if (unlocked) document.getElementById("page-heading")?.focus({ preventScroll: true });
  }, [unlocked]);
  return <>
    {lock && <section aria-label="Nâng cấp Agent đang khoá"
      className="flex max-w-4xl flex-wrap items-start gap-3 rounded-lg border border-amber-600/40 bg-amber-500/10 px-3 py-2.5 text-sm">
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" />
      <p className="min-w-0 flex-1 basis-64">{lockText(lock.locked_at, new Date())}</p>
      {/* targets_digest chỉ có khi server cho người này mở: Console không biết phạm vi nhóm. */}
      {lock.targets_digest ? <Button variant="outline" onClick={() => { setUnlocked(false); setOpen(true); }}>Xem lại và mở khoá</Button>
        : <p className="text-muted-foreground">Cần Administrator có phạm vi toàn bộ.</p>}
    </section>}
    {unlocked && !lock && <FormNotice>Đã mở khoá việc nâng cấp Agent.</FormNotice>}
    {open && <UnlockDialog lock={lock} reload={reload} onClose={() => setOpen(false)}
      onUnlocked={() => { setOpen(false); setUnlocked(true); void reload(); }} />}
  </>;
}

// Hộp mở khoá: cho thấy từng đích và số Máy sẽ đổi trước khi bấm (Q37). lock_id và targets_digest gửi đi là của đúng phần
// đang hiện; khác với server thì server từ chối và hộp đọc lại.
function UnlockDialog({ lock, reload, onUnlocked, onClose }: {
  lock: UpgradeLock | undefined; // Vắng sau khi đọc lại là khoá đã được mở ở nơi khác.
  reload: () => Promise<unknown>;
  onUnlocked: () => void; // Server đã mở. Trang đóng hộp và đọc lại.
  onClose: () => void; // Người dùng chưa mở.
}) {
  const { request } = useAuth();
  const headingId = useId(), introId = useId();
  const [loading, setLoading] = useState(true); // Đang đọc số mới nhất khi vừa mở hộp.
  const [busy, setBusy] = useState(false); // Đang chờ server mở.
  const [problem, setProblem] = useState(""); // Vì sao lần bấm gần nhất không được.
  // Số trên dải có thể đã cũ: đọc lại ngay khi mở hộp. Chỉ một lần cho mỗi lần mở.
  const first = useRef(reload);
  useEffect(() => {
    let active = true;
    void first.current().finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  async function unlock(current: UpgradeLock) {
    setBusy(true);
    setProblem("");
    try {
      await request("/agent-upgrades/unlock", { method: "POST", body: { lock_id: current.lock_id, targets_digest: current.targets_digest } });
      onUnlocked();
    } catch (error) {
      setProblem(unlockErrorText(error));
      await reload(); // Đích hay khoá đã khác với lúc xem: số trong hộp phải là số mới.
      setBusy(false);
    }
  }

  const targets = lock?.targets;
  const unseen = targets?.some((target) => target.unseen > 0) ?? false;
  return <ModalDialog labelledBy={headingId} describedBy={introId} busy={busy} onClose={onClose} className="w-full max-w-3xl">
    <h2 id={headingId} className="text-base font-semibold">Mở khoá nâng cấp Agent?</h2>
    {lock && <p id={introId} className="mt-3 text-sm">
      Đích, nhóm của Máy và các lần ngừng bên dưới là của bản sao. Thay đổi sau lúc sao lưu đã mất; tra lại ở trang Kiểm toán.</p>}
    {problem && <div className="mt-3"><FormAlert>{problem}</FormAlert></div>}
    {loading && <p role="status" className="mt-3 text-sm">Đang đọc số mới nhất…</p>}
    {!loading && targets && (targets.length === 0
      ? <p className="mt-3 text-sm">Chưa nhóm nào có phiên bản đích. Mở khoá không làm Máy nào đổi phiên bản.</p>
      : <div className="mt-3 grid gap-2">
        <UnlockTable targets={targets} />
        {unseen && <p className="text-sm">Đợi các Máy này nối lại rồi xem, số sẽ đúng hơn.</p>}
      </div>)}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={busy} onClick={onClose}>{lock ? "Chưa mở" : "Đóng"}</Button>
      {lock?.targets_digest && <Button disabled={busy || loading} onClick={() => void unlock(lock)}>{busy ? "Đang mở…" : "Mở khoá"}</Button>}
    </div>
  </ModalDialog>;
}

// Một dòng cho mỗi đích đang có.
function UnlockTable({ targets }: { targets: UnlockTarget[] }) {
  return <DetailTable label="Việc sẽ xảy ra khi mở khoá"
    columns={["Phiên bản đích", "Nhóm đặt", "Sẽ nâng cấp", "Sẽ hạ", "Chưa nối lại", "Đã lỗi", "Ghi chú"]}
    rows={targets.map((target) => ({
      key: target.version,
      cells: [
        target.version, target.groups.map(refName).join(", "), number.format(target.upgrade), number.format(target.downgrade),
        number.format(target.unseen), number.format(target.failed), unlockBlockedText(target) || "—",
      ],
    }))} />;
}
