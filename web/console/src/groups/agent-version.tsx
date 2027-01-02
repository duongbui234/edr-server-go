import { zodResolver } from "@hookform/resolvers/zod";
import { TriangleAlert } from "lucide-react";
import { useCallback, useId, type ReactNode } from "react";
import { useForm, useWatch, type UseFormRegisterReturn } from "react-hook-form";
import { Link } from "react-router";
import { apiErrorMessage } from "../api";
import { FormAlert, FormField } from "../components/auth-form";
import { Button } from "../components/ui/button";
import {
  agentVersionFormSchema, agentVersionFormValues, formAgentVersion, sameAgentVersion, versionOptions, type AgentVersionFormValues,
} from "./agent-version-form";
import { rootGroupID, type AgentVersionSetting, type EffectiveAgentVersion, type GroupPolicy, type UpgradeCounts } from "./contracts";
import { refName } from "./ref-name";
import { agentVersionText, effectiveVersionText, isVersionLockedAbove, upgradeProgressText, versionImpactText, versionLockText } from "./text";
import { useAgentVersions } from "./use-agent-versions";
import { useSectionEditor, type SectionProps } from "./use-section-editor";

const radioClass = "flex min-h-8 cursor-pointer items-center gap-2 text-sm";
const selectClass = "min-h-10 w-full max-w-xs rounded-[7px] border border-input bg-card px-3 text-sm text-foreground aria-invalid:border-destructive";

// Phần "Phiên bản Agent đích" của một nhóm (06.21 mục 15): đích đang có hiệu lực kèm nguồn, tiến độ của các Máy, rồi
// biểu mẫu sửa cho người có quyền. Agent Management bản cũ không trả hai trường này thì không có phần này.
//
// - upgrade: số Máy theo trạng thái nâng cấp của nhóm, gồm nhóm con; null khi cả nhánh không có Máy nào có đích.
export function AgentVersionSection({ upgrade, ...props }: SectionProps & { upgrade: UpgradeCounts | null }) {
  const { groupID, policy, canEdit } = props;
  const titleID = useId();
  const lockID = useId();
  const effective = policy.effective_agent_version;
  if (!policy.agent_version || !effective) return null;
  const lock = versionLockText(policy, groupID);
  return <section aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border bg-card p-4">
    <h3 id={titleID} className="font-bold">Phiên bản Agent đích</h3>
    <div className="space-y-1 text-sm">
      <p className="text-base font-semibold wrap-anywhere">{effectiveVersionText(effective, groupID)}</p>
      {lock && <p id={lockID} className="wrap-anywhere">{lock}</p>}
      {effective.version !== null && !effective.available && <Warning>
        Gói {effective.version} không còn trong kho nên Máy chưa nhận được. Nhập lại gói hoặc chọn bản khác.</Warning>}
      {effective.halted && <Warning>Server đang ngừng {effective.version}.</Warning>}
      {upgrade && <p>{upgradeProgressText(upgrade)}</p>}
    </div>
    {canEdit && <AgentVersionForm {...props} lockID={isVersionLockedAbove(policy, groupID) ? lockID : undefined}
      higher={upgrade?.higher ?? 0} />}
  </section>;
}

// Một câu người vận hành cần xử lý. Chữ đã đủ nghĩa nên icon ẩn với trình đọc màn hình.
function Warning({ children }: { children: ReactNode }) {
  return <p className="flex items-start gap-2 rounded-lg border border-amber-600/40 bg-amber-500/10 px-3 py-2.5">
    <TriangleAlert aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-amber-600" /><span className="wrap-anywhere">{children}</span>
  </p>;
}

// Biểu mẫu sửa phiên bản đích của riêng nhóm.
//
// - lockID: id của câu nói nhóm nào đang khoá, khi nhóm phía trên khoá mục này; vắng thì sửa được.
// - higher: số Máy của nhóm và nhóm con đang chạy bản cao hơn đích, để mời hạ (06.21 mục 15).
function AgentVersionForm({ lockID, higher, ...props }: SectionProps & { lockID?: string; higher: number }) {
  const { groupID, name, policy } = props;
  const selectID = useId();
  const lockHelpID = useId();
  const { register, handleSubmit, control, reset, formState: { errors } } = useForm<AgentVersionFormValues, unknown, AgentVersionSetting>({
    resolver: zodResolver(agentVersionFormSchema), defaultValues: agentVersionFormValues(policy),
  });
  const values = useWatch({ control }) as AgentVersionFormValues;
  const locked = lockID !== undefined;
  const choosing = values.choice === "version";
  // Trang Nhóm đã đọc một lần cho dải báo khoá; đang chọn phiên bản thì đọc lại để thấy kho mới nhất.
  const versions = useAgentVersions(choosing && !locked);
  const { refetch } = versions;
  const editor = useSectionEditor({
    ...props, section: "agent_version", label: "Phiên bản Agent đích", current: formAgentVersion(values), same: sameAgentVersion, locked,
    load: useCallback((next: GroupPolicy) => reset(agentVersionFormValues(next)), [reset]),
    onRefused: useCallback(() => void refetch(), [refetch]), // Gói có thể vừa bị xoá hay ngừng: đọc lại danh sách.
  });
  const isRoot = groupID === rootGroupID;
  // Các dòng của ô chọn; rỗng là kho chưa có gói Agent nào dùng được, vắng là chưa đọc được danh sách.
  const options = versions.data && versionOptions(versions.data.versions, editor.base.agent_version?.version ?? null);

  return <div ref={editor.area} tabIndex={-1} className="space-y-3 outline-none">
    {editor.messages}
    <form noValidate aria-label="Sửa phiên bản Agent đích" className="space-y-4 border-t border-border pt-3" onChange={editor.edited}
      onSubmit={handleSubmit(editor.confirm)}>
      <fieldset disabled={locked} aria-describedby={lockID} className="space-y-4 disabled:opacity-60">
        <legend className="sr-only">Phiên bản đích của riêng nhóm này</legend>
        <div>
          {/* Chữ khác với ô của lịch quét, để nghe tên ô là biết đang ở mục nào. */}
          <label className={radioClass}><input type="radio" value="inherit" {...register("choice")} />{isRoot ? "Chưa đặt đích" : "Theo đích của nhóm cha"}</label>
          <label className={radioClass}><input type="radio" value="keep" {...register("choice")} />Giữ nguyên bản đang chạy</label>
          <label className={radioClass}><input type="radio" value="version" {...register("choice")} />Đặt phiên bản</label>
        </div>
        {choosing && !locked && <div className="space-y-2 border-l-2 border-border pl-4">
          {versions.isPending && <p role="status" className="text-sm">Đang tải danh sách phiên bản…</p>}
          {versions.isError && <div className="space-y-2">
            <FormAlert>Chưa đọc được danh sách phiên bản. {apiErrorMessage(versions.error)}</FormAlert>
            <Button variant="outline" onClick={() => void refetch()}>Thử lại danh sách phiên bản</Button>
          </div>}
          {/* Chỉ dựng ô khi đã có danh sách, để phiên bản điền sẵn được chọn đúng. */}
          {options && options.length > 0 && <VersionSelect id={selectID} options={options}
            error={errors.version?.message} field={register("version")} />}
          {options?.length === 0 && <p className="text-sm">Kho chưa có gói Agent nào dùng được. Nhập gói ở trang Gói cập nhật.</p>}
          {/* Bấm Lưu lúc chưa có ô để chọn: không có ô nào nhận focus, nên câu lỗi phải tự báo cho trình đọc màn hình. */}
          {!options?.length && errors.version && <p role="alert" className="text-sm text-destructive">{errors.version.message}</p>}
        </div>}
        <div>
          <label className={radioClass}><input type="checkbox" aria-describedby={lockHelpID} {...register("locked")} />Khoá phiên bản đích cho các nhóm bên dưới</label>
          <p id={lockHelpID} className="pl-5.5 text-xs text-muted-foreground">
            Mọi nhóm bên dưới dùng đúng đích đang có hiệu lực ở đây. Đích riêng và khoá riêng của chúng bị xoá.
          </p>
        </div>
      </fieldset>
      <Button type="submit" disabled={locked || !editor.changed}>Lưu<span className="sr-only"> phiên bản Agent đích</span></Button>
    </form>
    {higher > 0 && policy.effective_agent_version?.version && <HigherMachines groupID={groupID} effective={policy.effective_agent_version}
      own={editor.base.agent_version?.mode === "version" && !locked} locked={locked} changed={editor.changed} onDowngrade={editor.confirmDowngrade} />}
    {editor.dialog(`Lưu phiên bản Agent đích của ${name}?`, "phiên bản Agent đích",
      (setting) => <>
        <p>Phần của nhóm này sẽ là: {setting && agentVersionText(setting, groupID)}.</p>
        {versions.data?.lock && <p>Việc nâng cấp Agent đang khoá sau khi khôi phục database. Có hiệu lực sau khi mở khoá.</p>}
      </>,
      (impact, setting, downgrading) => versionImpactText(impact, setting?.version ?? null, downgrading),
      (setting) => setting?.mode === "version" && setting.version
        ? { version: setting.version, title: `Hạ các Máy của ${name} về ${setting.version}?` } : null)}
  </div>;
}

// Việc làm được với các Máy đang chạy bản cao hơn đích (06.21 mục 15). Đích do chính nhóm đặt thì mở hộp xác nhận hạ; đích
// kế thừa thì chỉ sang nhóm đã đặt, vì xác nhận gắn với dòng đích của nhóm đó.
//
// - own:     nhóm tự đặt một số phiên bản và sửa được.
// - locked:  nhóm phía trên đang khoá, nên không đặt đích riêng ở đây được.
// - changed: biểu mẫu còn phần chưa lưu; hạ lúc này sẽ dùng thiết đặt đã lưu, không phải thứ đang nhập.
function HigherMachines({ groupID, effective, own, locked, changed, onDowngrade }: {
  groupID: string;
  effective: EffectiveAgentVersion;
  own: boolean;
  locked: boolean;
  changed: boolean;
  onDowngrade: () => void;
}) {
  const hintID = useId();
  const { source } = effective;
  if (own) {
    return <div className="space-y-1.5">
      <Button variant="outline" disabled={changed} aria-describedby={changed ? hintID : undefined} onClick={onDowngrade}>Hạ các Máy này</Button>
      {changed && <p id={hintID} className="text-xs text-muted-foreground">Lưu hoặc bỏ phần đang sửa rồi mới hạ được.</p>}
    </div>;
  }
  if (!source || source.group_id === groupID) return null;
  return <p className="text-sm wrap-anywhere">
    Muốn hạ các Máy cao hơn đích thì hạ ở{" "}
    {source.group_id && !source.outside_scope ? <Link className="font-semibold underline" to={`/groups/${source.group_id}`}>{refName(source)}</Link>
      : refName(source)}
    , nơi đặt đích này{locked ? "." : ", hoặc đặt đích riêng cho nhóm này."}
  </p>;
}

// Ô chọn phiên bản.
//
// - options: kết quả của versionOptions, có ít nhất một dòng.
// - error:   câu lỗi của ô, từ luật kiểm của biểu mẫu.
// - field:   phần register("version") của react-hook-form.
function VersionSelect({ id, options, error, field }: {
  id: string;
  options: ReturnType<typeof versionOptions>;
  error?: string;
  field: UseFormRegisterReturn;
}) {
  return <FormField id={id} label="Phiên bản" error={error}>
    <select id={id} required aria-invalid={Boolean(error)} aria-describedby={error && `${id}-error`} className={selectClass} {...field}>
      <option value="">Chọn phiên bản</option>
      {options.map(({ version, label, disabled }) => <option key={version} value={version} disabled={disabled}>{label}</option>)}
    </select>
  </FormField>;
}
