import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useForm, useWatch } from "react-hook-form";
import { severityLabels } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormField, FormNotice, PasswordInput } from "../components/auth-form";
import { ModalDialog } from "../components/modal-dialog";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { skipReasonText, skipSentences } from "../ioc/contracts";
import { maxPEMBytes, type IocSourceStatus } from "./contracts";
import { certificateText, Choices, describedBy, PEMField, Radio } from "./form-parts";
import {
  iocDecidedSchema, iocDeletedSchema, iocFieldError, iocFormSchema, iocRefusal, iocSavedSchema, iocSourceErrorText,
  iocSourcesSchema, iocStateLabels, iocTestSchema, iocTestSentences, iocToggledSchema, toIocForm, toIocSaveBody,
  type IocForm, type IocSource, type IocTest,
} from "./ioc-source-contracts";
import { dateTime } from "./siem-resend";

// Mục "Nguồn IoC" của trang Tích hợp (06.22 mục 42): tình trạng mọi nguồn cho cả ba vai trò; Administrator thêm,
// sửa, kéo thử, bật, tắt, xoá, và áp hoặc bỏ bản kéo đang chờ. Server kiểm quyền lại ở mọi lượt gọi.

const sourcesPath = "/integrations/ioc-sources";
const countFormat = new Intl.NumberFormat("vi-VN");

export function IocSources({ statuses, isAdmin, onChanged }: {
  statuses: IocSourceStatus[]; // Lấy từ ioc_sources của GET /integrations.
  isAdmin: boolean; // Phiên là Administrator: có cấu hình và các nút.
  onChanged: () => Promise<unknown>; // Tải lại tình trạng sau mỗi thay đổi.
}) {
  const headingId = useId();
  return <section aria-labelledby={headingId} className="mt-5 max-w-3xl rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} className="font-semibold">Nguồn IoC</h2>
    {statuses.length === 0 && <p className="mt-2 text-sm">Chưa có nguồn IoC.</p>}
    {isAdmin ? <ManagedSources statuses={statuses} onChanged={onChanged} /> : <ul className="mt-2 grid gap-4">
      {statuses.map((status) => <SourceItem key={status.source_id} status={status} />)}
    </ul>}
  </section>;
}

// Danh sách của Administrator: thêm cấu hình đã lưu của từng nguồn và các nút.
function ManagedSources({ statuses, onChanged }: { statuses: IocSourceStatus[]; onChanged: () => Promise<unknown> }) {
  const { request } = useAuth();
  const sources = useQuery({
    queryKey: ["ioc-sources"],
    queryFn: async ({ signal }) => iocSourcesSchema.parse(await request<unknown>(sourcesPath, { signal })),
  });
  const [adding, setAdding] = useState(false); // Form thêm nguồn đang mở.
  // Câu báo đã lưu. Mỗi lần lưu là một object mới, nên câu trùng lần trước vẫn nhận lại focus.
  const [notice, setNotice] = useState<{ text: string } | null>(null);
  const noticeRef = useRef<HTMLDivElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const formId = useId();

  // Lưu xong thì form biến mất, nên đưa focus về câu báo.
  useEffect(() => {
    if (notice) noticeRef.current?.focus();
  }, [notice]);

  // Tải lại cả tình trạng lẫn cấu hình: hai tuyến khác nhau.
  async function reload() {
    await Promise.all([onChanged(), sources.refetch()]);
  }

  async function saved(message: string) {
    await reload();
    setNotice({ text: message });
  }

  return <>
    {sources.isError && <div className="mt-2 grid justify-items-start gap-2">
      <FormAlert>{apiErrorMessage(sources.error)}</FormAlert>
      <Button variant="outline" onClick={() => void sources.refetch()}>Tải lại cấu hình nguồn</Button>
    </div>}
    {notice && <div ref={noticeRef} tabIndex={-1} className="mt-2"><FormNotice>{notice.text}</FormNotice></div>}
    <ul className="mt-2 grid gap-4">
      {statuses.map((status) => <ManagedSource key={status.source_id} status={status}
        source={sources.data?.sources.find((source) => source.source_id === status.source_id)}
        onChanged={reload} onSaved={saved} />)}
    </ul>
    <div className="mt-3 grid justify-items-start gap-3">
      <Button ref={addRef} variant="outline" aria-expanded={adding} aria-controls={formId}
        onClick={() => { setNotice(null); setAdding(true); }}>Thêm nguồn</Button>
      <div id={formId} className="w-full">
        {adding && <SourceForm
          onCancel={() => { setAdding(false); addRef.current?.focus(); }}
          onSaved={async () => {
            setAdding(false);
            await saved("Đã thêm nguồn. Hãy kéo thử rồi bật.");
          }} />}
      </div>
    </div>
  </>;
}

// ID của câu "bản kéo chờ" của một nguồn, để nút Áp và Bỏ đọc nó làm mô tả.
const heldID = (status: IocSourceStatus) => `held-${status.source_id}`;

// Tên, trạng thái, số đếm và bản kéo chờ của một nguồn: phần cả ba vai trò thấy. children là các nút của
// Administrator.
function SourceItem({ status, children }: { status: IocSourceStatus; children?: ReactNode }) {
  const headingId = useId();
  return <li aria-labelledby={headingId} className="border-t border-border pt-3">
    <h3 id={headingId} className="text-sm font-semibold">{status.name}</h3>
    <p role="status" className="mt-1 text-sm">{iocStateLabels[status.state]}</p>
    <dl className="mt-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm text-muted-foreground">
      {status.last_ok_at && <><dt>Kéo được lần cuối</dt><dd><Time value={status.last_ok_at} /></dd></>}
      {status.failing_since && <><dt>Hỏng từ</dt><dd><Time value={status.failing_since} /></dd></>}
      {status.last_error_code && <><dt>Lỗi gần nhất</dt><dd>
        {status.last_error_at && <Time value={status.last_error_at} />}
        <span className="block">{iocSourceErrorText(status.last_error_code)}</span>
      </dd></>}
      <dt>Giá trị nhận</dt><dd>{countFormat.format(status.accepted)}</dd>
      <dt>Trong danh sách</dt><dd>{countFormat.format(status.in_list)}</dd>
      <dt>Bỏ vì trần</dt><dd>{countFormat.format(status.dropped)}</dd>
    </dl>
    {skipSentences(status.skipped).map((sentence) => <p key={sentence} className="text-sm text-muted-foreground">{sentence}</p>)}
    {status.held && <p id={heldID(status)} className="mt-2 text-sm font-medium">
      {/* since là lúc bắt đầu chờ; các lượt kéo sau cập nhật số mà không đổi giờ này, nên không ghi là giờ của bản kéo. */}
      Chờ xác nhận{status.held.since && <> từ lúc <Time value={status.held.since} /></>}: bản kéo sẽ làm mất{" "}
      {countFormat.format(status.held.would_remove)} trong {countFormat.format(status.held.current)} IoC. Danh sách cũ vẫn
      được dùng.
    </p>}
    {children}
  </li>;
}

function Time({ value }: { value: string }) {
  return <time dateTime={value}>{dateTime.format(new Date(value))}</time>;
}

// Kết quả của lần bấm gần nhất: kéo thử được, hay một câu lỗi.
type Outcome = { test: IocTest } | { error: string };

// Một nguồn với các nút Áp bản kéo, Bỏ, Sửa, Kéo thử, Bật hoặc Tắt, và Xoá.
function ManagedSource({ status, source, onChanged, onSaved }: {
  status: IocSourceStatus;
  source: IocSource | undefined; // Vắng khi cấu hình chưa tải xong: chưa có nút.
  onChanged: () => Promise<unknown>;
  onSaved: (message: string) => Promise<unknown>;
}) {
  const { request } = useAuth();
  const [editing, setEditing] = useState(false);
  const [testing, setTesting] = useState(false); // Kéo thử có thể tới vài chục giây.
  const [toggling, setToggling] = useState(false);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  // Đang áp (true) hay đang bỏ (false) bản kéo chờ; null khi rảnh.
  const [deciding, setDeciding] = useState<boolean | null>(null);
  // Lời từ chối của lần áp hay bỏ. Để riêng vì phải còn thấy khi bản chờ đã biến mất hay cấu hình chưa tải xong.
  const [refused, setRefused] = useState<string | null>(null);
  // Bản chờ đang được hỏi lại trước khi áp; null khi hộp đóng. Chụp lúc bấm, nên số gửi đi đúng là số đọc trong hộp dù
  // trang vừa tự tải lại.
  const [confirming, setConfirming] = useState<IocSourceStatus["held"]>(null);
  const confirmId = useId();
  // Hộp hỏi lại trước khi xoá; null khi đóng. Chụp số IoC và bản cấu hình lúc bấm: con số không đổi dưới mắt người đang
  // đọc, và người khác lưu trong lúc hộp mở thì lượt xoá bị từ chối.
  const [removing, setRemoving] = useState<{ inList: number; version: number } | null>(null);
  const [deleting, setDeleting] = useState(false); // Lượt xoá đang chạy.
  const removeId = useId();
  const editRef = useRef<HTMLButtonElement>(null);
  const formId = useId();
  const hintId = useId();

  // Đổi lỗi của một lượt gọi thành câu.
  const failure = (error: unknown): { error: string } => ({
    error: (error instanceof ApiError ? iocRefusal(error.code) : undefined) ?? apiErrorMessage(error),
  });

  // Nút không bị khoá trong lúc gọi để giữ focus, nên chặn lượt bấm lặp ở đây.
  async function test() {
    if (testing || toggling || !source) return;
    setTesting(true);
    setOutcome(null);
    setRefused(null);
    try {
      const out = iocTestSchema.parse(await request<unknown>(`${sourcesPath}/${source.source_id}/test`, { method: "POST" }));
      setOutcome(out.error_code ? { error: iocSourceErrorText(out.error_code) } : { test: out });
    } catch (error) {
      setOutcome(failure(error));
    } finally {
      await onChanged(); // Trạng thái "đã kéo thử" đổi theo kết quả.
      setTesting(false);
    }
  }

  async function toggle(enable: boolean) {
    if (testing || toggling || !source) return;
    setToggling(true);
    setOutcome(null);
    setRefused(null);
    try {
      iocToggledSchema.parse(await request<unknown>(`${sourcesPath}/${source.source_id}/${enable ? "enable" : "disable"}`,
        { method: "POST", body: { version: source.version } }));
    } catch (error) {
      setOutcome(failure(error));
    } finally {
      await onChanged();
      setToggling(false);
    }
  }

  // Áp hay bỏ bản kéo đang chờ. Gửi đúng ID và số người bấm đã thấy (held): server từ chối nếu một trong hai đã đổi.
  async function decide(held: IocSourceStatus["held"], accept: boolean) {
    if (deciding !== null || !held) return;
    setDeciding(accept);
    setRefused(null);
    let removed: number;
    try {
      removed = iocDecidedSchema.parse(await request<unknown>(`${sourcesPath}/${status.source_id}/pull`, {
        method: "POST", body: { pull_id: held.pull_id, would_remove: held.would_remove, accept },
      })).removed_values;
    } catch (error) {
      await onChanged(); // Số mới phải hiện ra trước khi người dùng bấm lại.
      setRefused(failure(error).error);
      setDeciding(null);
      setConfirming(null);
      return;
    }
    setConfirming(null);
    // Khối chờ sắp biến mất, nên câu báo của cả mục nhận focus.
    await onSaved(accept
      ? `Đã áp bản kéo của nguồn ${status.name}: gỡ ${countFormat.format(removed)} IoC.`
      : `Đã bỏ bản kéo của nguồn ${status.name}. Danh sách giữ nguyên.`);
    setDeciding(null);
  }

  // Xoá nguồn cùng danh sách IoC của nó. version là bản cấu hình lúc mở hộp: server từ chối nếu đã có bản mới.
  async function remove(version: number) {
    if (deleting) return;
    setDeleting(true);
    setOutcome(null);
    setRefused(null);
    let out;
    try {
      out = iocDeletedSchema.parse(await request<unknown>(`${sourcesPath}/${status.source_id}?version=${version}`,
        { method: "DELETE" }));
    } catch (error) {
      await onChanged(); // Lần mở hộp sau phải dựng từ bản mới.
      setRefused(failure(error).error);
      setDeleting(false);
      setRemoving(null);
      return;
    }
    setRemoving(null);
    // Nguồn sắp biến khỏi trang, nên câu báo của cả mục nhận focus.
    await onSaved(out.list_removal_pending
      ? `Đã xoá nguồn ${status.name}. Danh sách IoC sẽ được gỡ khi bộ phát hiện trả lời.`
      : `Đã xoá nguồn ${status.name}: gỡ ${countFormat.format(out.removed_values)} IoC.`);
    setDeleting(false);
  }

  const enabled = status.state === "enabled";
  const untested = status.state === "declared"; // Chưa kéo thử được thì server không cho bật.
  return <SourceItem status={status}>
    {status.held && <div className="mt-2 flex flex-wrap gap-2">
      <Button aria-describedby={heldID(status)} onClick={() => { setRefused(null); setConfirming(status.held); }}>
        Áp bản kéo
      </Button>
      <Button variant="outline" aria-busy={deciding === false} aria-describedby={heldID(status)}
        onClick={() => void decide(status.held, false)}>
        {deciding === false ? "Đang bỏ…" : "Bỏ"}
      </Button>
    </div>}
    {confirming && <ModalDialog labelledBy={confirmId} describedBy={`${confirmId}-warning`} busy={deciding === true}
      onClose={() => setConfirming(null)} className="w-[min(460px,calc(100vw-2rem))]">
      <h3 id={confirmId} className="text-base font-semibold break-all">Áp bản kéo của nguồn {status.name}?</h3>
      <p id={`${confirmId}-warning`} className="mt-3 text-sm">
        Gỡ {countFormat.format(confirming.would_remove)} trong {countFormat.format(confirming.current)} IoC đang được đối
        chiếu của nguồn này. Chỉ áp khi chắc nguồn đã bỏ chúng.
      </p>
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        {/* Huỷ đứng trước để hộp mở ra với tiêu điểm ở lựa chọn an toàn. */}
        <Button variant="outline" disabled={deciding === true} onClick={() => setConfirming(null)}>Huỷ</Button>
        <Button disabled={deciding === true} className="bg-destructive text-white hover:bg-destructive/90"
          onClick={() => void decide(confirming, true)}>
          {deciding === true ? "Đang áp…" : `Gỡ ${countFormat.format(confirming.would_remove)} IoC`}
        </Button>
      </div>
    </ModalDialog>}
    {removing && <ModalDialog labelledBy={removeId} describedBy={`${removeId}-warning`} busy={deleting}
      onClose={() => setRemoving(null)} className="w-[min(460px,calc(100vw-2rem))]">
      <h3 id={removeId} className="text-base font-semibold break-all">Xoá nguồn {status.name}?</h3>
      <p id={`${removeId}-warning`} className="mt-3 text-sm">
        {countFormat.format(removing.inList)} IoC trong danh sách của nguồn này sẽ không còn được đối chiếu, trừ giá trị
        còn ở danh sách khác. Cảnh báo đã tạo vẫn còn.
      </p>
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        {/* Huỷ đứng trước để hộp mở ra với tiêu điểm ở lựa chọn an toàn. */}
        <Button variant="outline" disabled={deleting} onClick={() => setRemoving(null)}>Huỷ</Button>
        {/* Chữ đỏ trên nền thẻ: chữ trắng trên nền --destructive không đủ tương phản ở giao diện tối. */}
        <Button variant="outline" disabled={deleting}
          className="border-destructive/30 text-destructive hover:border-destructive hover:bg-destructive/10"
          onClick={() => void remove(removing.version)}>
          {deleting ? "Đang xoá…" : "Xoá nguồn"}
        </Button>
      </div>
    </ModalDialog>}
    {refused && <div className="mt-2"><FormAlert>{refused}</FormAlert></div>}
    {source && <div className="mt-2 grid justify-items-start gap-2">
      {!source.secret_readable && <FormAlert>Không mở được mật khẩu hoặc token đã lưu, hãy nhập lại.</FormAlert>}
      <div className="flex flex-wrap gap-2">
        <Button ref={editRef} variant="outline" aria-expanded={editing} aria-controls={formId}
          onClick={() => { setOutcome(null); setRefused(null); setEditing(true); }}>Sửa</Button>
        <Button variant="outline" aria-busy={testing} onClick={() => void test()}>
          {testing ? "Đang kéo thử…" : "Kéo thử"}
        </Button>
        <Button variant="outline" aria-busy={toggling} disabled={!enabled && untested}
          aria-describedby={!enabled && untested ? hintId : undefined} onClick={() => void toggle(!enabled)}>
          {enabled ? "Tắt" : "Bật"}
        </Button>
        <Button variant="outline" onClick={() => {
          setOutcome(null);
          setRefused(null);
          setRemoving({ inList: status.in_list, version: source.version });
        }}>Xoá</Button>
      </div>
      {!enabled && untested && <p id={hintId} className="text-xs text-muted-foreground">Kéo thử được thì mới bật được.</p>}
      {outcome && "error" in outcome && <FormAlert>{outcome.error}</FormAlert>}
      {outcome && "test" in outcome && <TestResult out={outcome.test} />}
      <div id={formId} className="w-full">
        {editing && <SourceForm source={source} enabled={enabled} onConflict={onChanged}
          onCancel={() => { setEditing(false); editRef.current?.focus(); }}
          onSaved={async (disabledByChange) => {
            setEditing(false);
            await onSaved(disabledByChange ? "Đã lưu nguồn. Nguồn đã tắt vì đổi URL: kéo thử rồi bật lại." : "Đã lưu nguồn.");
          }} />}
      </div>
    </div>}
  </SourceItem>;
}

// Số đếm của một lần kéo thử được, kèm vài chỉ dấu bị bỏ để tra trên server TAXII.
function TestResult({ out }: { out: IocTest }) {
  return <div role="status" className="grid gap-1 rounded-[7px] bg-primary/8 px-3 py-2.5 text-sm">
    {iocTestSentences(out).map((sentence) => <p key={sentence}>{sentence}</p>)}
    {out.examples.length > 0 && <details>
      <summary className="cursor-pointer">Ví dụ chỉ dấu bị bỏ</summary>
      <ul className="mt-1 text-xs">
        {out.examples.map((example, index) => <li key={index} className="break-all">
          {example.object_id || "(không có ID)"}: {skipReasonText(example.code)}
        </li>)}
      </ul>
    </details>}
  </div>;
}

// Form thêm (source vắng) hay sửa một nguồn.
function SourceForm({ source, enabled, onConflict, onCancel, onSaved }: {
  source?: IocSource;
  enabled?: boolean; // Nguồn đang bật: đổi URL sẽ tắt nó.
  // Server từ chối vì người khác đã lưu trước: tải lại để form mở lần sau dựng từ bản mới. Vắng ở form thêm.
  onConflict?: () => Promise<unknown>;
  onCancel: () => void;
  onSaved: (disabledByChange: boolean) => Promise<unknown>;
}) {
  const { request } = useAuth();
  // Bản lúc mở form: người khác lưu trong lúc đang gõ thì lượt lưu này phải bị từ chối, không ghi đè.
  const [opened] = useState(source);
  const headingId = useId();
  const id = useId(); // Tiền tố ID, để form thêm và các form sửa không trùng nhau.
  const {
    register, handleSubmit, setError, setValue, setFocus, control, formState: { errors, isSubmitting },
  } = useForm<IocForm>({ resolver: zodResolver(iocFormSchema), defaultValues: toIocForm(opened) });
  const authKind = useWatch({ control, name: "auth_kind" });
  const caMode = useWatch({ control, name: "ca_mode" });
  const url = useWatch({ control, name: "url" });

  useEffect(() => setFocus("name"), [setFocus]);

  async function save(form: IocForm) {
    let out;
    try {
      out = iocSavedSchema.parse(await request<unknown>(opened ? `${sourcesPath}/${opened.source_id}` : sourcesPath,
        { method: opened ? "PUT" : "POST", body: toIocSaveBody(opened, form) }));
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        let first = true; // Focus vào ô sai đầu tiên.
        for (const [field, code] of Object.entries(error.fields)) {
          const problem = iocFieldError(field, code);
          if (!problem) continue;
          setError(problem.name, { message: problem.message }, { shouldFocus: first });
          first = false;
        }
        if (!first) return;
      }
      const refusal = error instanceof ApiError ? iocRefusal(error.code) : undefined;
      const conflict = error instanceof ApiError && error.code === "INTEGRATION_VERSION_CONFLICT";
      // Tải xong rồi mới báo: câu báo bảo mở lại form, lúc đó bản mới phải có sẵn.
      if (conflict) await onConflict?.();
      setError("root.server", {
        message: conflict
          ? "Nguồn đã được người khác lưu. Đóng form rồi mở lại để sửa trên bản mới."
          : refusal ?? apiErrorMessage(error),
      });
      return;
    }
    await onSaved(out.disabled_by_change);
  }

  // Đọc tệp CA người dùng chọn vào ô chữ.
  async function readFile(input: HTMLInputElement) {
    const file = input.files?.[0];
    if (!file) return;
    input.value = ""; // Chọn lại đúng tệp đó vẫn phát sự kiện.
    if (file.size > maxPEMBytes) {
      setError("ca_pem", { message: "Tệp lớn hơn 64 KiB." });
      return;
    }
    setValue("ca_pem", await file.text(), { shouldDirty: true, shouldValidate: true });
  }

  const field = (name: string) => `${id}-${name}`;
  // Thuộc tính chung của một ô chữ hay số: ID, lỗi và trạng thái khoá lúc đang lưu.
  const attributes = (name: keyof IocForm, ...hints: (string | undefined)[]) => ({
    id: field(name),
    spellCheck: false,
    autoCapitalize: "none",
    autoComplete: "off", // Không để trình duyệt điền tài khoản đăng nhập Console vào đây.
    readOnly: isSubmitting,
    "aria-invalid": Boolean(errors[name]),
    "aria-describedby": describedBy(errors[name] && `${field(name)}-error`, ...hints),
  });
  const numberInput = (name: "interval_minutes" | "validity_days" | "max_iocs", label: string) =>
    <FormField id={field(name)} label={label} error={errors[name]?.message}>
      <Input type="number" inputMode="numeric" step={1} required {...attributes(name)} {...register(name, { valueAsNumber: true })} />
    </FormField>;
  const severitySelect = (name: "severity_sha256" | "severity_sha1" | "severity_md5" | "severity_ip", label: string) =>
    <FormField id={field(name)} label={label} error={errors[name]?.message}>
      <select id={field(name)} disabled={isSubmitting} aria-invalid={Boolean(errors[name])}
        aria-describedby={errors[name] ? `${field(name)}-error` : undefined}
        className="h-9 rounded-[7px] border border-input bg-card px-2 text-sm aria-invalid:border-destructive"
        {...register(name, { valueAsNumber: true })}>
        {Object.entries(severityLabels).map(([value, text]) => <option key={value} value={value}>{text}</option>)}
      </select>
    </FormField>;
  const secretLabel = authKind === "bearer" ? "Token" : "Mật khẩu";
  const storedCA = (opened?.ca.length ?? 0) > 0;
  const secretHint = opened?.has_secret ? field("secret-hint") : undefined;
  const moved = opened !== undefined && url.trim() !== opened.url;

  return <form noValidate aria-labelledby={headingId} aria-busy={isSubmitting} onSubmit={handleSubmit(save)}
    className="grid w-full gap-4 rounded-lg border border-border p-4">
    <h3 id={headingId} className="text-sm font-semibold">{opened ? `Sửa nguồn ${opened.name}` : "Nguồn IoC mới"}</h3>
    {errors.root?.server?.message && <FormAlert>{errors.root.server.message}</FormAlert>}
    <FormField id={field("name")} label="Tên nguồn" error={errors.name?.message}>
      <Input required {...attributes("name")} {...register("name")} />
    </FormField>
    <FormField id={field("url")} label="URL collection TAXII 2.1" error={errors.url?.message}>
      <Input type="url" required {...attributes("url", moved && enabled ? field("moved") : undefined)} {...register("url")} />
      {moved && enabled && <p id={field("moved")} role="status" className="text-xs">
        Nguồn sẽ tắt; IoC đang có vẫn dùng tới hạn. Kéo thử rồi bật lại.
      </p>}
    </FormField>

    <Choices legend="Đăng nhập" error={errors.auth_kind?.message} errorId={field("auth_kind-error")}>
      <Radio value="none" label="Không đăng nhập" disabled={isSubmitting} {...register("auth_kind")} />
      <Radio value="basic" label="Tài khoản và mật khẩu" disabled={isSubmitting} {...register("auth_kind")} />
      <Radio value="bearer" label="Token" disabled={isSubmitting} {...register("auth_kind")} />
    </Choices>
    {authKind === "basic" && <FormField id={field("username")} label="Tên đăng nhập" error={errors.username?.message}>
      <Input required {...attributes("username")} {...register("username")} />
    </FormField>}
    {authKind !== "none" && <FormField id={field("secret")} label={secretLabel} error={errors.secret?.message}>
      {/* new-password: trình duyệt không tự điền mật khẩu đăng nhập Console. */}
      <PasswordInput {...attributes("secret", secretHint)} autoComplete="new-password" {...register("secret")} />
      {secretHint && <p id={secretHint} className="text-xs text-muted-foreground">
        Đã lưu. Để trống để giữ; đổi máy chủ, cổng, CA, tài khoản hay cách đăng nhập thì phải nhập lại.
      </p>}
    </FormField>}

    <Choices legend="Chứng chỉ CA của server TAXII" error={errors.ca_mode?.message} errorId={field("ca_mode-error")}>
      {storedCA && <ul className="text-sm text-muted-foreground">
        {opened?.ca.map((certificate, index) => <li key={index}>Đã lưu: {certificateText(certificate)}</li>)}
      </ul>}
      {storedCA && <Radio value="keep" label="Giữ CA nội bộ đã lưu" {...register("ca_mode")} />}
      <Radio value="system" label="Dùng CA của hệ thống" {...register("ca_mode")} />
      <Radio value="custom" label={storedCA ? "Thay bằng CA khác" : "Dùng CA nội bộ"} {...register("ca_mode")} />
      {caMode === "custom" && <PEMField id={field("ca_pem")} label="CA dạng PEM" fileLabel="Chọn tệp CA"
        error={errors.ca_pem?.message} busy={isSubmitting} field={register("ca_pem")}
        onFile={(input) => void readFile(input)} />}
    </Choices>

    <div className="grid gap-4 sm:grid-cols-3">
      {numberInput("interval_minutes", "Chu kỳ kéo (phút)")}
      {numberInput("validity_days", "Số ngày hiệu lực")}
      {numberInput("max_iocs", "Số IoC tối đa")}
    </div>
    <div className="grid gap-4 sm:grid-cols-4">
      {severitySelect("severity_sha256", "Mức của SHA-256")}
      {severitySelect("severity_sha1", "Mức của SHA-1")}
      {severitySelect("severity_md5", "Mức của MD5")}
      {severitySelect("severity_ip", "Mức của địa chỉ IP")}
    </div>

    <div className="flex flex-wrap justify-end gap-2">
      <Button variant="outline" disabled={isSubmitting} onClick={onCancel}>Huỷ</Button>
      <Button type="submit" disabled={isSubmitting}>{isSubmitting ? "Đang lưu…" : "Lưu nguồn"}</Button>
    </div>
  </form>;
}
