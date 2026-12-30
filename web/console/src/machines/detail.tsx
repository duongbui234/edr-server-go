import { useQuery } from "@tanstack/react-query";
import { RefreshCw, X } from "lucide-react";
import { Fragment, useLayoutEffect, useRef, useState, type MouseEventHandler } from "react";
import { Link } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { AuditHistoryLink } from "../audit/history-link";
import { useAuth } from "../auth/auth-provider";
import { MachineCommands } from "../commands/history";
import { ScanMachineButton } from "../commands/scan-button";
import type { ScanMachine } from "../commands/scan-dialog";
import { pollInterval } from "../commands/contracts";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { listSections, type ListSection } from "../groups/contracts";
import { effectiveList, listLabels, maxEntries } from "../groups/list-policy";
import { scheduleText } from "../groups/tree";
import { MachineFileExceptions, type ExceptionTarget, type RemovedNotice } from "../quarantine/exceptions";
import { MachineQuarantine } from "../quarantine/items";
import type { RestoreTarget } from "../quarantine/restore-dialog";
import { MachineContentSection } from "./content";
import { DetailFields } from "./detail-fields";
import { EmergencyRevocation } from "./emergency-revocation";
import { GroupPolicyError, PolicyBadge, useGroupPolicy } from "./policy";
import { MachineProtectionSection } from "./protection";
import {
  awaitsPolicy, connectionLabels, identityLabels, lastIngestSchema, lifecycleLabels, machineDetailSchema, machineHostname, machineTime,
  policyFailureText, policySectionLabels, policySourceText, receiveGapLabels, scanSourceLabels, type MachineDetail, type MachineInstallation,
} from "./contracts";
import { awaitsSecret, shownInstallation } from "./lifecycle";
import { ChangedNotice } from "../alerts/status";
import { InstallationUninstall, type LifecycleNotice, type LifecycleTarget } from "./uninstall";
import { MachineUpgradeSection } from "./upgrade";

// Lần quét gần nhất của Agent hiện hành, theo lệnh, theo lịch hay do Agent bản cũ báo.
function LastScan({ scan }: { scan: MachineDetail["last_scan"] }) {
  if (!scan) return <p className="text-sm text-muted-foreground">Chưa có báo cáo quét.</p>;
  return <>
    <DetailFields fields={[
      ["Quét xong", machineTime(scan.finished_at)],
      ["Nguồn", scanSourceLabels[scan.source]],
      ["Số tệp đã quét", scan.num_files.toLocaleString("vi-VN")],
      ["Số phát hiện", scan.num_detections.toLocaleString("vi-VN")],
    ]} />
    {scan.command_id && <Link className={buttonVariants({ variant: "outline" })} to={`/commands/${scan.command_id}`}>Mở lệnh quét này</Link>}
  </>;
}

// Policy của Máy (LLD 9.3 mục 26, LLD 9.4 mục 10): lịch và số mục của hai danh sách đang có hiệu lực ở nhóm của nó, và Agent
// đã áp từng mục chưa. Nội dung đọc từ nhóm chứ không từ Agent, nên khi Đang chờ hay Lỗi thì đây là thứ Máy sẽ theo, chưa phải
// thứ đang chạy.
function MachinePolicy({ detail }: { detail: MachineDetail }) {
  const policy = useGroupPolicy(detail.agent_id ? detail.group_id : "");
  if (!detail.agent_id) return <p className="text-sm text-muted-foreground">Không còn bản cài nào nhận policy.</p>;
  const effective = policy.data?.effective;
  const active = (section: ListSection) => `${effectiveList(policy.data!, section).entries.length.toLocaleString("vi-VN")} mục${policy.data!.lists_over_limit ? "" : " có hiệu lực"}`;
  return <>
    {effective && <DetailFields fields={[
      ["Lịch quét có hiệu lực", effective.value === null || effective.value.mode === "off" ? scheduleText(effective.value)
        : `${scheduleText(effective.value)}, theo giờ của Máy`],
      ["Nguồn", policySourceText(effective.source)],
      ...listSections.map((section): [string, string] => [listLabels[section], active(section)]),
    ]} />}
    {policy.data?.lists_over_limit && <p className="text-sm">Nhóm của Máy có quá {maxEntries} mục nên Máy còn dùng danh sách cũ.</p>}
    {policy.isPending && <p role="status" className="text-sm text-muted-foreground">Đang đọc policy của nhóm…</p>}
    <GroupPolicyError policy={policy} />
    {detail.policy.map(({ section, state, slow, failure, detail: explanation, reported_at }) => <Fragment key={section}>
      <h4 className="text-xs font-semibold">{policySectionLabels[section] ?? section}</h4>
      <DetailFields fields={[["Trạng thái", <PolicyBadge state={state} slow={slow} />], ["Agent báo lúc", machineTime(reported_at)]]} />
      {state === "failed" && <p className="text-sm">Lý do: {policyFailureText(failure ?? "other")}. Agent vẫn dùng bản trước đó.</p>}
      {/* Lời của Agent là dữ liệu không tin được, chỉ hiện như chữ thường. */}
      {explanation && <div className="text-sm">
        <p className="text-xs text-muted-foreground">Agent giải thích</p>
        <p className="mt-0.5 whitespace-pre-line wrap-anywhere">{explanation}</p>
      </div>}
    </Fragment>)}
  </>;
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

// Nhãn năm luồng uplink theo enum Stream của 06.1 (1 Telemetry, 2 ALERT,
// 3 SCAN, 4 Status, 5 kết quả lệnh), cho trường stream của khoảng mất.
const streamLabels = { 1: "Telemetry", 2: "Cảnh báo tại máy", 3: "Lịch sử bảo vệ", 4: "Trạng thái Agent", 5: "Kết quả lệnh" };

// Hiện hai mốc thu thập của installation. machineID đến từ chi tiết Máy,
// dùng cùng agent_id để kho kiểm lại quyền. Khi kho lỗi, vẫn hiện mốc nhận và khoảng thiếu.
function InstallationCollection({ machineID, installation }: { machineID: string; installation: MachineInstallation }) {
  const { request } = useAuth();
  const ingest = useQuery({
    queryKey: ["machines", "last-ingest", machineID, installation.agent_id],
    queryFn: async ({ signal }) => lastIngestSchema.parse(await request<unknown>(
      `/machines/${machineID}/installations/${installation.agent_id}/last-ingest`, { signal },
    )),
  });
  return <div className="space-y-2.5">
    <DetailFields fields={[
      ["Lần nhận sự kiện cuối", machineTime(installation.last_event_received_at)],
      ["Lần ghi kho cuối", ingest.isError ? "Không đọc được" : ingest.isPending
        ? <span role="status">Đang tải…</span> : machineTime(ingest.data.last_ingest_at)],
    ]} />
    {ingest.isError && <>
      <FormAlert>Chưa thể đọc lần ghi kho cuối. {apiErrorMessage(ingest.error)}</FormAlert>
      <Button variant="outline" onClick={() => void ingest.refetch()}>Thử lại lần ghi kho</Button>
    </>}
    <h4 className="text-xs font-semibold">Khoảng thiếu dữ liệu</h4>
    {installation.receive_gaps.length === 0 ? <p className="text-sm text-muted-foreground">Chưa ghi nhận khoảng thiếu.</p>
      : <ul className="space-y-2 text-sm">{installation.receive_gaps.map((gap, index) => <li
        key={`${gap.recorded_at}/${gap.stream}/${index}`} className="rounded border border-border px-2.5 py-2"
      >
        <p className="font-semibold">{receiveGapLabels[gap.kind]}</p>
        <p>{machineTime(gap.recorded_at)} · {streamLabels[gap.stream]}</p>
        {gap.kind === 1 && <p>{gap.agent_reason === 1 ? "Hàng đợi đầy." : "Agent báo đã bỏ bản ghi."}
          {gap.record_count && <> Số bản ghi đã bỏ {gap.record_count}.</>}</p>}
        {gap.kind === 3 && <p>Mốc server lùi so với Agent.
          {gap.record_count && <> Số bản ghi cần đối soát {gap.record_count}.</>}</p>}
      </li>)}</ul>}
  </div>;
}

// Dòng lịch sử chỉ tra kho khi được mở. current cho biết mốc của bản cài
// đã hiện phía trên; href luôn dùng ID của chính dòng lịch sử. onAct mở hộp thoại của phần Huỷ đăng ký và gỡ; vắng khi phần đó
// của bản cài này đã có mục riêng trong ngăn.
function InstallationHistory({ installation, detail, groups, current, onAct }: {
  installation: MachineInstallation;
  detail: MachineDetail;
  groups: ReadonlyMap<string, string>;
  current: boolean;
  onAct?: (target: LifecycleTarget) => void;
}) {
  const machineID = detail.machine_id;
  const [open, setOpen] = useState(false);
  const params = new URLSearchParams({ machine_id: machineID, agent_id: installation.agent_id });
  return <details name={`installations-${machineID}`} className="rounded-lg border border-border bg-muted p-3"
    onToggle={(event) => setOpen(event.currentTarget.open)}>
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
      {!current && open && <>
        <DetailFields fields={[["Lần thấy cuối", machineTime(installation.last_seen_at)]]} />
        <InstallationCollection installation={installation} machineID={machineID} />
      </>}
      {onAct && <>
        <h4 className="text-xs font-semibold">Huỷ đăng ký và gỡ</h4>
        <InstallationUninstall inHistory detail={detail} installation={installation} onAct={onAct} />
      </>}
      <Link className={buttonVariants({ variant: "outline" })} to={`/events?${params}`}>Xem sự kiện</Link>
    </div>
  </details>;
}

// Dùng chi tiết đã kiểm từ API và tên nhóm từ cây nhóm. onScan, onRestore và onRemove mở hộp thoại Quét,
// hộp khôi phục và hộp gỡ ngoại lệ của trang; removed là lời báo của lần gỡ gần nhất. onLifecycle mở hộp Huỷ đăng ký, Lấy mã gỡ
// hoặc Cấp lại bí mật; settled là lời báo của lần huỷ hoặc cấp lại gần nhất.
function DetailContent({ detail, groups, onScan, onRestore, removed, onRemove, settled, onLifecycle }: {
  detail: MachineDetail;
  groups: ReadonlyMap<string, string>;
  onScan: (machine: ScanMachine) => void;
  onRestore: (target: RestoreTarget) => void;
  removed: RemovedNotice | null;
  onRemove: (target: ExceptionTarget) => void;
  settled: LifecycleNotice | null;
  onLifecycle: (target: LifecycleTarget) => void;
}) {
  const current = detail.installations.find((installation) => installation.agent_id === detail.agent_id);
  const shown = shownInstallation(detail); // Là current, hoặc bản cài mới nhất khi Máy chỉ còn lịch sử.
  return <div className="divide-y divide-border [&>section]:space-y-2.5 [&>section]:px-4 [&>section]:py-4 [&_h3]:text-sm [&_h3]:font-semibold">
    <section>
      <h3>Tổng quan</h3>
      <DetailFields fields={[
        // Tên trống hiện "Chưa biết" (spec câu chuyện 16), cùng cách với danh sách và trang Sự kiện.
        ["Tên Máy", machineHostname(detail.hostname)],
        ["Nhóm", groups.get(detail.group_id) ?? detail.group_id],
        ["Hệ điều hành", detail.os_version || "Chưa có"],
        ["Phiên bản Agent", detail.agent_version || "Chưa có"],
      ]} />
      <ScanMachineButton detail={detail} onScan={onScan} />
      <div className="flex flex-wrap gap-2">
        {/* Gồm cả cảnh báo của các bản cài cũ khi Máy đã cài lại Agent, và cả cảnh báo đã đóng. */}
        <Link className={buttonVariants({ variant: "outline" })}
          to={`/alerts?${new URLSearchParams({ machine_id: detail.machine_id, status: "all" })}`}>Cảnh báo của Máy này</Link>
        {/* Kiểm toán ghi theo bản cài, nên đây là lịch sử của bản cài hiện hành; bản cài cũ tra bằng Agent ID. */}
        {detail.agent_id && <AuditHistoryLink className={buttonVariants({ variant: "outline" })} objectType="agent"
          objectID={detail.agent_id} />}
      </div>
    </section>
    <section>
      <h3>Kết nối</h3>
      <DetailFields fields={[
        ["Tình trạng kết nối", detail.connection ? connectionLabels[detail.connection] : "Không còn"],
        ["Vòng đời Agent", detail.lifecycle ? lifecycleLabels[detail.lifecycle] : "Chưa có"],
        ["Lần thấy cuối", machineTime(detail.last_seen_at)],
        ["Mở phiên", machineTime(detail.session_opened_at)],
        ["IP kết nối", detail.connection_ip ?? "Chưa biết"],
      ]} />
      {/* IP do Gateway lấy từ đường nối, không phải IP Agent tự khai trong mạng nội bộ. */}
      <p className="text-sm text-muted-foreground">Máy đứng sau NAT thì IP kết nối là IP của NAT.</p>
    </section>
    <section>
      <h3>Lớp bảo vệ</h3>
      <MachineProtectionSection detail={detail} />
    </section>
    <section>
      <h3>Policy</h3>
      <MachinePolicy detail={detail} />
    </section>
    <section>
      <h3>Nâng cấp Agent</h3>
      <MachineUpgradeSection detail={detail} />
    </section>
    <section>
      <h3>Bộ nhận diện</h3>
      <MachineContentSection detail={detail} />
    </section>
    <section>
      <h3>Lần quét gần nhất</h3>
      <LastScan scan={detail.last_scan} />
    </section>
    {/* key: đổi bản cài thì bỏ lời báo và hộp xác nhận của bản cài cũ. */}
    <section>
      <h3>Tệp cách ly</h3>
      <MachineQuarantine key={detail.agent_id} detail={detail} onRestore={onRestore} />
    </section>
    <section>
      <h3>Ngoại lệ tệp</h3>
      <MachineFileExceptions key={detail.agent_id} agentID={detail.agent_id} hostname={detail.hostname} removed={removed} onRemove={onRemove} />
    </section>
    <section>
      <h3>Lịch sử lệnh</h3>
      <MachineCommands machineID={detail.machine_id} />
    </section>
    {current && <section>
      <h3>Thu thập sự kiện</h3>
      <InstallationCollection installation={current} machineID={detail.machine_id} />
    </section>}
    <section>
      <h3>Danh tính</h3>
      {detail.identity_status !== "verified" && <p className="text-sm font-semibold text-primary">{identityLabels[detail.identity_status]}</p>}
      <DetailFields fields={[
        ["ID Máy", <code>{detail.machine_id}</code>],
        ["Agent ID", detail.agent_id ? <code>{detail.agent_id}</code> : "Không còn Agent hiện hành"],
      ]} />
      <CertificateFields certificate={detail.certificate} />
      {detail.agent_id && detail.certificate && <EmergencyRevocation
        key={`${detail.machine_id}/${detail.agent_id}/${detail.certificate.serial_hex}`}
        machineID={detail.machine_id}
        hostname={machineHostname(detail.hostname)}
        agentID={detail.agent_id}
        serial={detail.certificate.serial_hex}
        revoked={detail.certificate.revoked_at !== null}
      />}
    </section>
    <section>
      <h3>Lịch sử bản cài</h3>
      {detail.installations.length === 0 && <p className="text-sm text-muted-foreground">Chưa có bản cài.</p>}
      {detail.installations.map((installation) => <InstallationHistory key={installation.agent_id}
        installation={installation} detail={detail} groups={groups} current={installation === current}
        onAct={installation === shown ? undefined : onLifecycle} />)}
    </section>
    <section>
      <h3>Huỷ đăng ký và gỡ</h3>
      {shown && !current && <p className="text-sm text-muted-foreground">Nói về bản cài gần nhất, đăng ký lúc {machineTime(shown.enrolled_at)}.</p>}
      {/* Bản cài đang chờ có thể vào ngay sau lần huỷ, nên ngăn đã chuyển sang nó; lời báo nói về bản cài cũ vẫn phải còn. */}
      {settled && settled.agentID !== shown?.agent_id && <ChangedNotice notice={settled} />}
      {shown ? <InstallationUninstall detail={detail} installation={shown} notice={settled} onAct={onLifecycle} />
        : <p className="text-sm text-muted-foreground">Chưa có bản cài.</p>}
    </section>
  </div>;
}

// Ngăn chi tiết của Máy machineID. Query bỏ yêu cầu cũ khi đổi Máy hoặc đóng ngăn. hostname là tên ở dòng danh sách,
// để tiêu đề có ngay; vắng khi Máy mở bằng địa chỉ mà không nằm trong danh sách, lúc đó tên lấy từ hồ sơ.
// onScan mở hộp thoại Quét của trang cho Máy này, onRestore mở hộp khôi phục cho một tệp cách ly của nó, onRemove mở hộp gỡ
// một ngoại lệ tệp. removed là lời báo của lần gỡ gần nhất. onLifecycle và settled như ở DetailContent.
export function MachinePanel({
  machineID, hostname, groups, onClose, onScan, onRestore, removed, onRemove, settled, onLifecycle, onRefresh, activityError, onReview,
}: {
  machineID: string;
  hostname?: string;
  groups: ReadonlyMap<string, string>;
  onClose: () => void;
  onScan: (machine: ScanMachine) => void;
  onRestore: (target: RestoreTarget) => void;
  removed: RemovedNotice | null;
  onRemove: (target: ExceptionTarget) => void;
  settled: LifecycleNotice | null;
  onLifecycle: (target: LifecycleTarget) => void;
  onRefresh: MouseEventHandler<HTMLButtonElement>;
  activityError: string;
  onReview?: () => void;
}) {
  const { request } = useAuth();
  const dialog = useRef<HTMLDialogElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  // Mốc của nhịp 3 giây khi chờ Agent áp policy hoặc nhận bí mật mã gỡ mới; tính lại khi xem Máy khác, Máy sang nhóm khác, có lần
  // cấp lại mới, hoặc hết chờ rồi lại chờ.
  const waiting = useRef({ key: "", since: 0 });
  const detail = useQuery({
    queryKey: ["machines", "detail", machineID],
    queryFn: async ({ signal }) => {
      const data = machineDetailSchema.parse(await request<unknown>(`/machines/${machineID}`, { signal }));
      if (data.machine_id !== machineID) throw new Error("Chi tiết trả về sai ID Máy.");
      return data;
    },
    refetchInterval: ({ state: { data, error } }) => {
      if (!showsOldData(error)) return false; // Bị từ chối thì ngừng, như các phần khác của trang Máy.
      if (!data || !awaitsPolicy(data) && !awaitsSecret(data)) {
        waiting.current.key = ""; // Lần chờ sau là của một thứ khác, nên lại được 2 phút hỏi dày.
        return 30_000;
      }
      const key = `${data.machine_id}/${data.group_id}/${shownInstallation(data)?.uninstall?.rotation?.requested_at ?? ""}`;
      if (waiting.current.key !== key) waiting.current = { key, since: Date.now() };
      return pollInterval(waiting.current.since, Date.now());
    },
  });

  useLayoutEffect(() => {
    const element = dialog.current!;
    const wide = window.matchMedia("(min-width: 1024px)");
    // Ở màn hình hẹp, showModal giữ tiêu điểm trong ngăn và khoá tương tác với bảng bên dưới.
    // Chạy lại mỗi khi bề rộng qua mốc trên. Hộp thoại mở sau nằm trên, nên ngăn vừa mở lại sẽ che hộp Quét hoặc hộp
    // Thu hồi chứng chỉ đang mở; mở lại từng hộp để nó về trên cùng, rồi trả tiêu điểm về ô người dùng đang ở.
    function open() {
      const above = [...document.querySelectorAll<HTMLDialogElement>("dialog:modal")].filter((other) => other !== element);
      const focused = document.activeElement;
      element.close();
      if (wide.matches) element.show();
      else element.showModal();
      closeButton.current?.focus({ preventScroll: true });
      for (const other of above) {
        other.close();
        other.showModal();
      }
      if (above.length > 0 && focused instanceof HTMLElement) focused.focus({ preventScroll: true });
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
  }, [machineID]);

  const missing = detail.error instanceof ApiError && detail.error.status === 404;
  const name = hostname ?? detail.data?.hostname;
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
      <h2 id="machine-detail-heading" className="wrap-anywhere text-base font-semibold">{name === undefined ? "Chi tiết Máy" : machineHostname(name)}</h2>
      <div className="flex shrink-0 items-center gap-1">
        {/* Ngăn phủ khoá nút ở đầu trang nên đặt cùng thao tác trong ngăn trên màn hình hẹp. */}
        <Button variant="ghost" className="lg:hidden" aria-label="Làm mới" onClick={onRefresh}><RefreshCw aria-hidden="true" /></Button>
        <Button ref={closeButton} variant="ghost" aria-label="Đóng chi tiết Máy" onClick={onClose}><X aria-hidden="true" /></Button>
      </div>
    </header>
    {activityError && <div className="px-4 py-2 lg:hidden"><FormAlert>{activityError}</FormAlert></div>}
    {detail.isPending && <p role="status" className="p-4 text-sm text-muted-foreground">Đang tải chi tiết Máy…</p>}
    {/* Dữ liệu còn hợp lệ vẫn giữ ngăn và mục lịch sử đang mở khi lỗi tạm thời. */}
    {detail.data && !missing && <DetailContent detail={detail.data} groups={groups} onScan={onScan} onRestore={onRestore} removed={removed} onRemove={onRemove}
      settled={settled} onLifecycle={onLifecycle} />}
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
