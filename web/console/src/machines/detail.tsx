import { useQuery } from "@tanstack/react-query";
import { RefreshCw, X } from "lucide-react";
import { useLayoutEffect, useRef, type MouseEventHandler, type ReactNode } from "react";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import { EmergencyRevocation } from "./emergency-revocation";
import {
  connectionLabels, identityLabels, lifecycleLabels, machineDetailSchema, machineTime, uninstallSecretLabels,
  type Machine, type MachineDetail,
} from "./contracts";

// Hiện các cặp nhãn và giá trị của API trong từng mục chi tiết.
function DetailFields({ fields }: { fields: [string, ReactNode][] }) {
  return <dl className="grid grid-cols-2 gap-x-4 gap-y-2.5 text-sm">
    {fields.map(([label, value]) => <div key={label} className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-0.5 wrap-anywhere">{value}</dd>
    </div>)}
  </dl>;
}

// Các trường chứng chỉ có cùng cách hiển thị cho Agent hiện hành và bản cài cũ.
function CertificateFields({ certificate }: { certificate: MachineDetail["certificate"] }) {
  if (!certificate) return <p className="text-sm text-muted-foreground">Chưa có chứng chỉ.</p>;
  return <DetailFields fields={[
    ["Số sê-ri chứng chỉ", <code>{certificate.serial_hex}</code>],
    ["Có hiệu lực từ", machineTime(certificate.not_before)],
    ["Hạn chứng chỉ", machineTime(certificate.not_after)],
    ["Thu hồi", certificate.revoked_at ? machineTime(certificate.revoked_at) : "Chưa thu hồi"],
  ]} />;
}

// Dùng chi tiết đã kiểm từ API và tên nhóm do trang danh sách trả về.
function DetailContent({ detail, groups }: { detail: MachineDetail; groups: ReadonlyMap<string, string> }) {
  return <div className="divide-y divide-border [&>section]:space-y-2.5 [&>section]:px-4 [&>section]:py-4 [&_h3]:text-sm [&_h3]:font-semibold">
    <section>
      <h3>Tổng quan</h3>
      <DetailFields fields={[
        ["Tên Máy", detail.hostname],
        ["Nhóm", groups.get(detail.group_id) ?? detail.group_id],
        ["Hệ điều hành", detail.os_version || "Chưa có"],
        ["Phiên bản Agent", detail.agent_version || "Chưa có"],
      ]} />
    </section>
    <section>
      <h3>Kết nối</h3>
      <DetailFields fields={[
        ["Tình trạng kết nối", detail.connection ? connectionLabels[detail.connection] : "Chưa có"],
        ["Vòng đời Agent", detail.lifecycle ? lifecycleLabels[detail.lifecycle] : "Chưa có"],
        ["Lần thấy cuối", machineTime(detail.last_seen_at)],
        ["Mở phiên", machineTime(detail.session_opened_at)],
      ]} />
    </section>
    <section>
      <h3>Danh tính</h3>
      {detail.identity_status !== "verified" && <p className="text-sm font-semibold text-primary">{identityLabels[detail.identity_status]}</p>}
      <DetailFields fields={[
        ["ID Máy", <code>{detail.machine_id}</code>],
        ["Agent ID", detail.agent_id ? <code>{detail.agent_id}</code> : "Chưa có Agent hiện hành"],
      ]} />
      <CertificateFields certificate={detail.certificate} />
      {detail.agent_id && detail.certificate && <EmergencyRevocation
        key={`${detail.machine_id}/${detail.agent_id}/${detail.certificate.serial_hex}`}
        machineID={detail.machine_id}
        hostname={detail.hostname}
        agentID={detail.agent_id}
        serial={detail.certificate.serial_hex}
        revoked={detail.certificate.revoked_at !== null}
      />}
    </section>
    <section>
      <h3>Lịch sử bản cài</h3>
      {detail.installations.length === 0 && <p className="text-sm text-muted-foreground">Chưa có bản cài.</p>}
      {detail.installations.map((installation) => <details key={installation.agent_id} className="rounded-lg border border-border bg-muted p-3">
        <summary className="cursor-pointer wrap-anywhere text-sm">
          <code>{installation.agent_id}</code>
          <span className="mt-1 block pl-4 text-xs text-muted-foreground">
            {lifecycleLabels[installation.lifecycle]} · {machineTime(installation.enrolled_at)}
          </span>
        </summary>
        <div className="mt-3 space-y-3">
          <DetailFields fields={[
            ["ID bản cài", <code>{installation.install_id}</code>],
            ["Nhóm", groups.get(installation.group_id) ?? installation.group_id],
            ["Phiên bản Agent", installation.agent_version || "Chưa có"],
            ["Agent thay thế", installation.replaced_by ? <code>{installation.replaced_by}</code> : "Chưa có"],
          ]} />
          <CertificateFields certificate={installation.certificate} />
        </div>
      </details>)}
    </section>
    <section>
      <h3>Trạng thái mã gỡ</h3>
      <p className="text-sm">{detail.uninstall_secret_status ? uninstallSecretLabels[detail.uninstall_secret_status] : "Chưa có"}</p>
    </section>
  </div>;
}

// Ngăn lấy machine_id từ dòng đang chọn. Query bỏ yêu cầu cũ khi đổi Máy hoặc đóng ngăn.
export function MachinePanel({ machine, groups, onClose, onRefresh, activityError, onReview }: {
  machine: Machine;
  groups: ReadonlyMap<string, string>;
  onClose: () => void;
  onRefresh: MouseEventHandler<HTMLButtonElement>;
  activityError: string;
  onReview?: () => void;
}) {
  const { request } = useAuth();
  const dialog = useRef<HTMLDialogElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const detail = useQuery({
    queryKey: ["machines", "detail", machine.machine_id],
    queryFn: async ({ signal }) => {
      const data = machineDetailSchema.parse(await request<unknown>(`/machines/${machine.machine_id}`, { signal }));
      if (data.machine_id !== machine.machine_id) throw new Error("Chi tiết trả về sai ID Máy.");
      return data;
    },
  });

  useLayoutEffect(() => {
    const element = dialog.current!;
    const wide = window.matchMedia("(min-width: 1024px)");
    // Ở màn hình hẹp, showModal giữ tiêu điểm trong ngăn và khoá tương tác với bảng bên dưới.
    function open() {
      element.close();
      if (wide.matches) element.show();
      else element.showModal();
      closeButton.current?.focus({ preventScroll: true });
    }
    open();
    wide.addEventListener("change", open);
    return () => {
      wide.removeEventListener("change", open);
      element.close();
    };
  }, []);

  useLayoutEffect(() => {
    dialog.current?.scrollTo(0, 0);
  }, [machine.machine_id]);

  const missing = detail.error instanceof ApiError && detail.error.status === 404;
  return <dialog
    ref={dialog}
    id="machine-detail"
    aria-labelledby="machine-detail-heading"
    className="fixed inset-y-0 right-0 left-auto m-0 h-dvh max-h-none w-[min(100%,28rem)] max-w-none overflow-y-auto overscroll-contain border border-border bg-card text-foreground shadow-xl backdrop:bg-black/45 [overflow-anchor:none] lg:static lg:h-auto lg:max-h-[min(75dvh,52rem)] lg:w-full lg:rounded-lg lg:shadow-none"
    onCancel={(event) => {
      event.preventDefault();
      onClose();
    }}
  >
    <header className="sticky top-0 z-10 flex items-center justify-between gap-2 border-b border-border bg-card px-4 py-2.5 [--focus:var(--primary)]">
      <h2 id="machine-detail-heading" className="wrap-anywhere text-base font-semibold">{machine.hostname}</h2>
      <div className="flex shrink-0 items-center gap-1">
        {/* Ngăn phủ khoá nút ở đầu trang nên đặt cùng thao tác trong ngăn trên màn hình hẹp. */}
        <Button variant="ghost" className="lg:hidden" aria-label="Làm mới" onClick={onRefresh}><RefreshCw aria-hidden="true" /></Button>
        <Button ref={closeButton} variant="ghost" aria-label="Đóng chi tiết Máy" onClick={onClose}><X aria-hidden="true" /></Button>
      </div>
    </header>
    {activityError && <div className="px-4 py-2 lg:hidden"><FormAlert>{activityError}</FormAlert></div>}
    {detail.isPending && <p role="status" className="p-4 text-sm text-muted-foreground">Đang tải chi tiết Máy…</p>}
    {/* Dữ liệu còn hợp lệ vẫn giữ ngăn và mục lịch sử đang mở khi lỗi tạm thời. */}
    {detail.data && !missing && <DetailContent detail={detail.data} groups={groups} />}
    {onReview && detail.data?.agent_id && !missing && <div className="border-t border-border p-4">
      <Button variant="outline" onClick={onReview}>Xem yêu cầu cài lại</Button>
    </div>}
    {detail.isError && (
      <div className="space-y-3 p-4">
        <FormAlert>{missing ? "Không tìm thấy Máy." : apiErrorMessage(detail.error)}</FormAlert>
        <Button variant="outline" onClick={() => void detail.refetch({ cancelRefetch: false })}>Thử lại chi tiết</Button>
      </div>
    )}
  </dialog>;
}
