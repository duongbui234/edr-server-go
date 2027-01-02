import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import { useCallback, useId, useRef, useState, type ReactNode } from "react";
import { showsOldData } from "../alerts/contracts";
import { ChangedNotice } from "../alerts/status";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button } from "../components/ui/button";
import {
  listSections, policyVersionSchema, policyVersionsSchema, savedPolicySchema, type GroupPolicy, type ListSection, type ListSetting,
  type PolicyVersion, type PolicyVersionDetail,
} from "./contracts";
import { sameAgentVersion } from "./agent-version-form";
import { ImpactDialog } from "./impact-dialog";
import { EntryList, ListChangesView } from "./list-changes";
import { listLabels, sameList } from "./list-policy";
import { sameSetting } from "./schedule-form";
import {
  agentVersionText, groupErrorMessage, impactText, lockedSectionsText, originText, savedMoment, settingText, unchangedText, upgradeText,
} from "./text";
import { policyVersionsKey } from "./use-group-policy";

// Phiên bản cũ có thể đã bị xoá theo hạn lưu 365 ngày trong lúc trang còn hiện nó.
const versionErrorMessage = (error: unknown) => error instanceof ApiError && error.status === 404
  ? "Phiên bản này không còn. Lịch sử chỉ giữ 365 ngày." : null;

// Phiên bản do Agent Management bản cũ lưu không nói gì về hai danh sách (LLD 9.4 mục 4.4).
const silentText = "Phiên bản này có từ trước khi có hai danh sách, nên không nói gì về chúng.";

// Cũng vậy với phiên bản Agent đích: quay về bản đó thì giữ nguyên đích đang đặt (06.21 mục 6.3).
const silentVersionText = "Phiên bản này không nói gì về phiên bản Agent đích, nên đích đang đặt giữ nguyên.";

// Nội dung đang dùng của nhóm có trùng một phiên bản không. Danh sách hay đích mà phiên bản không nói gì thì bỏ qua: quay
// về nó giữ nguyên phần đó.
const matchesVersion = (policy: GroupPolicy, version: PolicyVersionDetail) => sameSetting(policy.scan_schedule, version.scan_schedule)
  && listSections.every((section) => version[section] === null || sameList(policy[section], version[section]))
  && (version.agent_version === null || sameAgentVersion(policy.agent_version, version.agent_version));

// Thay đổi của một danh sách ở một phiên bản.
//
// - before: danh sách ở bản gần nhất trước đó có nói tới nó; null khi không có bản nào, lúc đó không biết mục nào vừa thêm.
function VersionList({ section, before, after }: { section: ListSection; before: ListSetting | null; after: ListSetting }) {
  if (before) return <ListChangesView section={section} before={before} after={after} />;
  if (after.entries.length === 0 && !after.locked) return <p>Không có mục nào.</p>;
  return <>
    <p>Không có bản trước để so. Bản này có {after.entries.length.toLocaleString("vi-VN")} mục{after.locked ? ", khoá cho các nhóm bên dưới" : ""}.</p>
    <div role="group" aria-label={listLabels[section]} tabIndex={0} className="max-h-60 overflow-y-auto"><EntryList entries={after.entries} /></div>
  </>;
}

// Lịch trước và sau, mục thêm và bớt của một phiên bản. Nội dung phiên bản không bao giờ đổi nên chỉ đọc một lần.
//
// - onRestore: người dùng bấm quay về bản này, nhận nội dung của nó; vắng thì không có nút.
function VersionDetail({ groupID, version, onRestore }: { groupID: string; version: number; onRestore?: (content: PolicyVersionDetail) => void }) {
  const { request } = useAuth();
  const detail = useQuery({
    queryKey: ["group-policy", groupID, "version", version],
    staleTime: Infinity,
    queryFn: async ({ signal }) => policyVersionSchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy/versions/${version}`, { signal })),
  });
  if (detail.isPending) return <p role="status">Đang tải bản {version}…</p>;
  if (detail.isError) return <div className="space-y-2">
    <FormAlert>{versionErrorMessage(detail.error) ?? apiErrorMessage(detail.error)}</FormAlert>
    {showsOldData(detail.error) && <Button variant="outline" onClick={() => void detail.refetch()}>Thử lại bản {version}</Button>}
  </div>;
  const { scan_schedule, previous_scan_schedule, agent_version, previous_agent_version } = detail.data;
  const lists = listSections.flatMap((section) => {
    const after = detail.data[section];
    return after ? [{ section, before: detail.data[`previous_${section}`], after }] : [];
  });
  return <div className="space-y-3">
    <h4 className="font-semibold">Lịch quét</h4>
    <dl className="grid gap-3 sm:grid-cols-2">
      <div>
        <dt className="text-xs font-semibold text-muted-foreground">Trước</dt>
        <dd>{previous_scan_schedule ? settingText(previous_scan_schedule, groupID)
          : version === 1 ? "Chưa đặt gì" : "Bản trước đã xoá theo hạn lưu"}</dd>
      </div>
      <div>
        <dt className="text-xs font-semibold text-muted-foreground">Sau</dt>
        <dd>{settingText(scan_schedule, groupID)}</dd>
      </div>
    </dl>
    {lists.length === 0 && <p>{silentText}</p>}
    {lists.map(({ section, before, after }) => <div key={section} className="space-y-1.5">
      <h4 className="font-semibold">{listLabels[section]}</h4>
      <VersionList section={section} before={version === 1 ? { entries: [], locked: false } : before} after={after} />
    </div>)}
    {agent_version && <div className="space-y-1.5">
      <h4 className="font-semibold">Phiên bản Agent đích</h4>
      <dl className="grid gap-3 sm:grid-cols-2">
        <div>
          <dt className="text-xs font-semibold text-muted-foreground">Trước</dt>
          <dd>{previous_agent_version ? agentVersionText(previous_agent_version, groupID)
            : version === 1 ? "Chưa đặt gì" : "Không có bản trước để so"}</dd>
        </div>
        <div>
          <dt className="text-xs font-semibold text-muted-foreground">Sau</dt>
          <dd>{agentVersionText(agent_version, groupID)}</dd>
        </div>
      </dl>
    </div>}
    {onRestore && <Button variant="outline" onClick={() => onRestore(detail.data)}>Quay về bản này</Button>}
  </div>;
}

// Phần "Lịch sử" của một nhóm (LLD 9.3 mục 26, LLD 9.4 mục 10): mỗi phiên bản có người, giờ, lý do; mở ra thì thấy lịch
// trước và sau, mục thêm và mục bớt.
//
// - policy:   bản đang có hiệu lực của nhóm; số phiên bản của nó đi cùng yêu cầu quay về để server phát hiện sửa chồng.
// - canEdit:  người xem sửa được policy.
// - onReload: đọc lại policy, trả bản vừa đọc; undefined khi đọc lỗi.
// - onSaved:  đã quay về; trang đọc lại cây và policy.
export function PolicyHistory({ groupID, policy, canEdit, onReload, onSaved }: {
  groupID: string;
  policy: GroupPolicy;
  canEdit: boolean;
  onReload: () => Promise<GroupPolicy | undefined>;
  onSaved: () => Promise<void>;
}) {
  const { request } = useAuth();
  const titleID = useId();
  const section = useRef<HTMLElement>(null);
  const [open, setOpen] = useState<number | null>(null); // Phiên bản đang mở.
  const [restoring, setRestoring] = useState<{ content: PolicyVersionDetail; from: number } | null>(null);
  const [refusal, setRefusal] = useState("");
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const history = useInfiniteQuery({
    queryKey: policyVersionsKey(groupID, policy.version),
    enabled: policy.version > 0,
    initialPageParam: 0,
    queryFn: async ({ signal, pageParam }) => {
      const query = new URLSearchParams({ limit: "20" });
      if (pageParam > 0) query.set("before_version", String(pageParam));
      return policyVersionsSchema.parse(await request<unknown>(`/agent-groups/${groupID}/policy/versions?${query}`, { signal }));
    },
    getNextPageParam: (page) => page.has_more ? page.items.at(-1)?.version : undefined,
    placeholderData: keepPreviousData, // Vừa có bản mới thì giữ danh sách cũ tới khi đọc xong.
  });
  const items = history.data?.pages.flatMap((page) => page.items) ?? [];

  const refused = useCallback(async (error: unknown) => {
    setRestoring(null);
    const latest = await onReload();
    const locked = error instanceof ApiError && error.code === "POLICY_SECTION_LOCKED";
    const conflict = error instanceof ApiError && error.code === "POLICY_VERSION_CONFLICT";
    const denied = error instanceof ApiError && error.status === 409; // Server đã trả lời là không.
    if (conflict && !latest) {
      // Bản mới có thể chính là lần quay về trước đã xong mà mất câu trả lời, nên không nói "chưa quay về".
      setRefusal("Nhóm vừa có phiên bản mới nhưng chưa đọc được. Bấm Làm mới để xem bản đang dùng rồi hãy quay về.");
    } else if (conflict && latest && restoring && matchesVersion(latest, restoring.content)) {
      // Lần trước đã xong mà mất câu trả lời, hoặc người khác vừa đặt đúng nội dung đó: không còn gì để làm.
      setNotice({ text: unchangedText(latest) });
      await onSaved();
    } else if (conflict && latest?.saved_at) {
      setRefusal(`${latest.saved_by_name ?? "Có người"} vừa lưu phiên bản ${latest.version} lúc ${savedMoment(latest.saved_at, new Date())}. Chưa quay về bản nào.`);
    } else {
      const cause = locked && latest ? lockedSectionsText(latest, groupID) : null;
      setRefusal(versionErrorMessage(error) ?? `${cause ?? groupErrorMessage(error)}${denied ? " Chưa quay về bản nào." : ""}`);
    }
  }, [groupID, onReload, onSaved, restoring]);

  // Đọc trang lịch sử kế tiếp, hoặc đọc lại khi lỗi. Nút vừa bấm bị khoá trong lúc đọc rồi có thể biến mất, nên đưa tiêu
  // điểm về cả phần này.
  function readMore(read: () => Promise<unknown>) {
    section.current?.focus({ preventScroll: true });
    void read();
  }

  return <section ref={section} tabIndex={-1} aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4 text-sm">
    <h3 id={titleID} className="text-base font-bold">Lịch sử</h3>
    {notice && <ChangedNotice notice={notice} />}
    {refusal && <FormAlert>{refusal}</FormAlert>}
    {policy.version === 0 ? <p>Chưa có thay đổi nào.</p> : history.isPending ? <p role="status">Đang tải lịch sử…</p> : null}
    {history.isError && <div className="space-y-2">
      <FormAlert>Chưa đọc được lịch sử. {apiErrorMessage(history.error)}</FormAlert>
      <Button variant="outline" onClick={() => readMore(items.length > 0 && history.isFetchNextPageError ? history.fetchNextPage : history.refetch)}>Thử lại lịch sử</Button>
    </div>}
    {items.length > 0 && <ul aria-label="Các phiên bản, mới nhất trước" className="divide-y divide-border rounded-[7px] border border-border">
      {items.map((item) => <VersionRow key={item.version} item={item} current={item.version === policy.version} open={open === item.version}
        onToggle={() => setOpen(open === item.version ? null : item.version)}>
        <VersionDetail groupID={groupID} version={item.version} onRestore={canEdit && item.version !== policy.version ? (content) => {
          setRefusal("");
          setNotice(null);
          setRestoring({ content, from: policy.version });
        } : undefined} />
      </VersionRow>)}
    </ul>}
    {history.hasNextPage && !history.isError && <Button variant="outline" disabled={history.isFetching} onClick={() => readMore(history.fetchNextPage)}>
      {history.isFetchingNextPage ? "Đang tải…" : "Tải thêm"}</Button>}
    {restoring && <ImpactDialog title={`Quay về bản ${restoring.content.version}?`} submit="Quay về" onRefused={refused} onClose={() => setRestoring(null)}
      // Quay về cũng là đặt đích, nên muốn hạ thì xác nhận lại ở đây (06.21 mục 6.3): bản được chép không mang theo lần cũ.
      downgrade={restoring.content.agent_version?.version ? { version: restoring.content.agent_version.version, required: false } : undefined}
      summary={(impact, downgrading) => impact.upgrade
        ? `${impactText(impact, "policy")} ${upgradeText(impact.upgrade, restoring.content.agent_version?.version ?? null, downgrading)}`
        : impactText(impact, "policy")}
      // includes_agent_version: hộp này có cho xem đích của bản cũ, nên server được đặt lại nó (06.21 mục 6.3).
      send={async (options, signal) => savedPolicySchema.parse(await request<unknown>(
        `/agent-groups/${groupID}/policy/versions/${restoring.content.version}/restore`,
        { method: "POST", body: { expected_version: restoring.from, includes_agent_version: true, ...options }, signal }))}
      onDone={async ({ version }) => {
        await onSaved();
        setRestoring(null);
        // Server không tạo phiên bản khi nội dung không khác bản đang dùng.
        setNotice({ text: version === restoring.from ? `Bản đang dùng đã giống bản ${restoring.content.version}, không có gì để đổi.`
          : `Đã quay về bản ${restoring.content.version}, lưu thành phiên bản ${version}.` });
      }}>
      <p>Phần của nhóm này sẽ là: {settingText(restoring.content.scan_schedule, groupID)}.</p>
      {/* So với bản đang dùng chứ không với bản trước của phiên bản cũ: đây là thứ sắp đổi. */}
      {listSections.map((section) => {
        const after = restoring.content[section];
        return after && !sameList(policy[section], after) && <div key={section} className="space-y-1.5">
          <p className="font-semibold">{listLabels[section]}</p>
          <ListChangesView section={section} before={policy[section]} after={after} />
        </div>;
      })}
      {listSections.every((section) => restoring.content[section] === null) && <p>{silentText} Hai danh sách giữ nguyên.</p>}
      {restoring.content.agent_version ? <p>Phiên bản Agent đích sẽ là: {agentVersionText(restoring.content.agent_version, groupID)}.</p>
        : <p>{silentVersionText}</p>}
    </ImpactDialog>}
  </section>;
}

// Một dòng lịch sử. children là phần trước và sau, chỉ dựng khi mở nên chưa mở thì chưa đọc nội dung.
function VersionRow({ item, current, open, onToggle, children }: {
  item: PolicyVersion;
  current: boolean;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  const panelID = useId();
  return <li>
    <button type="button" aria-expanded={open} aria-controls={open ? panelID : undefined} onClick={onToggle}
      className="flex w-full cursor-pointer items-start gap-2 px-3 py-2.5 text-left hover:bg-muted">
      <ChevronRight aria-hidden="true" className={`mt-0.5 size-4 shrink-0 text-muted-foreground ${open ? "rotate-90" : ""}`} />
      <span className="min-w-0 flex-1 wrap-anywhere">
        <span className="font-semibold">Bản {item.version}</span>{current && " (đang dùng)"}: {originText(item)}
        <span className="block text-muted-foreground">{item.created_by_name}, {savedMoment(item.created_at, new Date())}</span>
      </span>
    </button>
    {open && <div id={panelID} className="border-t border-border bg-muted px-3 py-3 sm:pl-9">{children}</div>}
  </li>;
}
