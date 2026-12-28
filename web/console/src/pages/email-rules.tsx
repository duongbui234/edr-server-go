import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useEffect, useState } from "react";
import { Link } from "react-router";
import { severityLabels, sourceLabels } from "../alerts/contracts";
import { ApiError, apiErrorMessage } from "../api";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { ruleHealthSchema } from "../email-history/contracts";
import { ConfirmRuleDialog, setEnabledBody, type ConfirmAction } from "../email-rules/confirm-dialog";
import {
  emailRuleListSchema, emailRuleSchema, ruleBanners, smtpStateSchema, type EmailRule,
} from "../email-rules/contracts";
import { RuleDialog } from "../email-rules/rule-dialog";

const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "medium" });
const formatTime = (value: string) => dateTime.format(new Date(value));

// Trang Quy tắc email (06.19 mục 23), chỉ cho Administrator; mở từ trang Tích hợp.
export function EmailRulesPage() {
  // Bấm và gõ là người dùng đang thao tác nên phiên được gia hạn; việc trang tự tải lại thì không.
  const { signalActivity } = useSessionActivity();
  // Bộ đệm chỉ sống khi trang đang mở, để địa chỉ người nhận không ở lại sau khi rời trang hay đổi phiên.
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  return <QueryClientProvider client={client}>
    <div onClick={signalActivity} onChange={signalActivity}><EmailRules /></div>
  </QueryClientProvider>;
}

const columns = ["Tên", "Mức tối thiểu", "Nhóm", "Nguồn", "Người nhận", "Trạng thái", "Gửi 24 giờ qua", "Thao tác"];

type RuleHealth = { failed_24h: number; rejected_recipients_24h: number };

// Ô "Gửi 24 giờ qua" của một quy tắc: số thư không gửi được và số địa chỉ bị máy chủ thư từ chối. null là quy
// tắc không có thư nào trong lịch sử.
function DeliveryState({ state }: { state: RuleHealth | null | "loading" | "unknown" }) {
  if (state === "loading") return "…";
  if (state === "unknown") return "không rõ";
  if (!state || (state.failed_24h === 0 && state.rejected_recipients_24h === 0)) return "Không có lỗi";
  return <span className="text-destructive">
    {state.failed_24h > 0 && <span className="block">{state.failed_24h} email không gửi được</span>}
    {state.rejected_recipients_24h > 0 && <span className="block">{state.rejected_recipients_24h} địa chỉ bị từ chối</span>}
  </span>;
}

// Hộp đang mở trên trang: tạo, sửa, hay xác nhận tắt hoặc xoá.
type Open =
  | { kind: "create" }
  | { kind: "edit"; rule: EmailRule }
  | { kind: "confirm"; rule: EmailRule; action: ConfirmAction };

function EmailRules() {
  const { request } = useAuth();
  const [open, setOpen] = useState<Open | null>(null);
  const [notice, setNotice] = useState("");
  const [problem, setProblem] = useState("");
  const [pendingSince, setPendingSince] = useState<number>();
  const [focusHeading, setFocusHeading] = useState(false);

  const query = useQuery({
    queryKey: ["email-rules"],
    queryFn: async ({ signal }) => emailRuleListSchema.parse(await request<unknown>("/email-rules", { signal })),
    // Số cảnh báo chờ và đường sang bên gửi đổi mà không ai bấm gì, nên tự tải lại. Lỗi thì dừng, chờ "Thử lại".
    refetchInterval: (state) => state.state.status === "error" ? false : 15_000,
    refetchIntervalInBackground: false,
  });
  // Tình trạng máy chủ email chỉ để nói thêm; đọc không được thì trang vẫn dùng bình thường.
  const smtp = useQuery({
    queryKey: ["smtp-state"],
    queryFn: async ({ signal }) => smtpStateSchema.parse(await request<unknown>("/integrations", { signal })).smtp?.state ?? null,
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
  });
  const list = query.data;
  // Tình trạng gửi 24 giờ qua của từng quy tắc, từ Integration Service (06.19 mục 23). Chỉ đọc sau khi đọc được
  // quy tắc, để người không có quyền không sinh thêm một lời bị từ chối trong kiểm toán. Đọc không được thì chỉ
  // cột này ghi "không rõ".
  const health = useQuery({
    queryKey: ["email-rule-health"],
    enabled: query.isSuccess,
    queryFn: async ({ signal }) =>
      ruleHealthSchema.parse(await request<unknown>("/email-history/rule-health", { signal })).rules,
    refetchInterval: (state) => state.state.status === "error" ? false : 30_000,
    refetchIntervalInBackground: false,
  });

  // Ghi giờ lần đầu thấy thay đổi còn chờ, để banner chỉ hiện khi nó chờ đủ lâu.
  const changesPending = list?.changes_pending ?? false;
  useEffect(() => {
    setPendingSince((since) => changesPending ? since ?? Date.now() : undefined);
  }, [changesPending]);

  // Sau khi xoá, đưa tiêu điểm về tiêu đề trang. Phải đợi hộp đã gỡ: khi hộp modal còn mở thì phần ngoài nó không
  // nhận tiêu điểm, và lúc đóng trình duyệt trả tiêu điểm về nút của dòng sắp biến mất.
  useEffect(() => {
    if (!focusHeading || open) return;
    document.getElementById("page-heading")?.focus();
    setFocusHeading(false);
  }, [focusHeading, open]);

  // Đóng hộp, báo kết quả và tải lại. message rỗng khi lỗi được báo riêng.
  function finish(message: string, warning = "") {
    setOpen(null);
    setNotice(message);
    setProblem(warning);
    void query.refetch();
  }

  // Bật lại không cần xác nhận: nó chỉ khiến cảnh báo tới sau lúc này được xét.
  async function enable(rule: EmailRule) {
    setNotice("");
    setProblem("");
    try {
      emailRuleSchema.parse(await request<unknown>(`/email-rules/${rule.rule_id}`, {
        method: "PUT", body: setEnabledBody(rule, true),
      }));
      finish(`Đã bật quy tắc ${rule.name}.`);
    } catch (error) {
      if (error instanceof ApiError && (error.code === "VERSION_CONFLICT" || error.status === 404)) {
        finish("", "Quy tắc đã được người khác thay đổi. Danh sách đã tải lại.");
      } else {
        setProblem(apiErrorMessage(error));
      }
    }
  }

  // Xoá xong thì nút đã mở hộp không còn, nên đưa tiêu điểm về tiêu đề trang thay vì để mất.
  function deleted(message: string) {
    finish(message);
    setFocusHeading(true);
  }

  const forbidden = query.error instanceof ApiError && query.error.status === 403;
  // now là giờ của lần tải thành công gần nhất, nên banner tính lại mỗi lần trang tải lại.
  const banners = list ? ruleBanners(list, smtp.data ?? undefined, pendingSince, query.dataUpdatedAt, formatTime) : [];
  const full = list !== undefined && list.rules.length >= list.max_rules;

  return <section aria-labelledby="page-heading" className="grid gap-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Quy tắc email</h1>
      {list && !forbidden && <div className="flex flex-wrap gap-2">
        <Link to="/email-history" className={buttonVariants({ variant: "outline" })}>Lịch sử email</Link>
        <Button disabled={full} onClick={() => { setNotice(""); setProblem(""); setOpen({ kind: "create" }); }}>
          <Plus aria-hidden="true" /> Thêm quy tắc
        </Button>
      </div>}
    </div>
    {full && <p className="text-sm text-muted-foreground">Đã đủ {list.max_rules} quy tắc. Hãy xoá bớt để thêm.</p>}
    {notice && <FormNotice>{notice}</FormNotice>}
    {problem && <FormAlert>{problem}</FormAlert>}
    {/* role="status": trang tự tải lại, nên trình đọc màn hình được báo khi có lời cảnh báo mới. */}
    <div role="status" aria-label="Tình trạng gửi email" className="grid gap-2 empty:hidden">
      {banners.map((banner) => <p key={banner.key}
        className="rounded-[7px] border border-destructive/25 bg-destructive/8 px-3 py-2.5 text-sm text-destructive">
        {banner.text}
      </p>)}
    </div>
    {query.isPending && <p role="status" className="text-sm text-muted-foreground">Đang tải quy tắc email…</p>}
    {query.isError && <div className="grid justify-items-start gap-2">
      <FormAlert>{forbidden ? apiErrorMessage(query.error) : "Không lấy được quy tắc email."}</FormAlert>
      {!forbidden && <Button variant="outline" aria-busy={query.isFetching} onClick={() => void query.refetch()}>
        {query.isFetching ? "Đang thử lại…" : "Thử lại"}
      </Button>}
    </div>}
    {list && !forbidden && <div role="region" aria-label="Danh sách quy tắc email" tabIndex={0}
      className="overflow-x-auto rounded-lg border border-border bg-card">
      <table className="w-full min-w-[920px] border-separate border-spacing-0 text-left text-sm">
        <caption className="sr-only">Danh sách quy tắc email</caption>
        <thead className="bg-muted text-muted-foreground">
          <tr>{columns.map((column) =>
            <th key={column} scope="col" className="border-b border-border px-4 py-3 text-xs font-semibold">{column}</th>,
          )}</tr>
        </thead>
        <tbody>
          {list.rules.length === 0 && <tr><td colSpan={columns.length} className="px-4 py-8 text-center">
            Chưa có quy tắc nào. Cảnh báo chỉ hiện trên Console.
          </td></tr>}
          {list.rules.map((rule) => <tr key={rule.rule_id}
            className="[&:not(:last-child)>*]:border-b [&>*]:border-border [&>*]:px-4 [&>*]:py-3">
            <th scope="row" className="max-w-64 break-all font-medium">{rule.name}</th>
            <td>{severityLabels[rule.min_severity] ?? `OCSF ${rule.min_severity}`}</td>
            <td>
              {rule.group_id === "" ? "Mọi nhóm" : rule.group_name || rule.group_id}
              {rule.group_deleted && <p className="text-destructive">Nhóm đã xoá, quy tắc không còn khớp cảnh báo mới</p>}
            </td>
            <td>{sourceText(rule.sources)}</td>
            {/* Số địa chỉ; danh sách đầy đủ nằm trong hộp sửa. */}
            <td>{rule.recipients.length}</td>
            <td>{rule.enabled ? "Đang bật" : "Đã tắt"}</td>
            <td><DeliveryState state={health.isError ? "unknown" : health.data
              ? health.data.find((item) => item.rule_id === rule.rule_id) ?? null : "loading"} /></td>
            <td className="py-2!">
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" aria-label={`Sửa ${rule.name}`}
                  onClick={() => { setNotice(""); setOpen({ kind: "edit", rule }); }}>Sửa</Button>
                {rule.enabled
                  ? <Button variant="outline" aria-label={`Tắt ${rule.name}`}
                    onClick={() => { setNotice(""); setOpen({ kind: "confirm", rule, action: "disable" }); }}>Tắt</Button>
                  : <Button variant="outline" aria-label={`Bật ${rule.name}`} onClick={() => void enable(rule)}>Bật</Button>}
                <Button variant="outline" aria-label={`Xoá ${rule.name}`}
                  onClick={() => { setNotice(""); setOpen({ kind: "confirm", rule, action: "delete" }); }}>Xoá</Button>
              </div>
            </td>
          </tr>)}
        </tbody>
      </table>
    </div>}
    {(open?.kind === "create" || open?.kind === "edit") && <RuleDialog
      rule={open.kind === "edit" ? open.rule : undefined}
      changesPending={changesPending}
      onSaved={(saved) => finish(`Đã lưu quy tắc ${saved.name}.`)}
      onStale={(message) => finish("", message)}
      onClose={() => setOpen(null)}
    />}
    {open?.kind === "confirm" && <ConfirmRuleDialog
      rule={open.rule}
      action={open.action}
      changesPending={changesPending}
      onDone={open.action === "delete" ? deleted : (message) => finish(message)}
      onStale={(message) => finish("", message)}
      onClose={() => setOpen(null)}
    />}
  </section>;
}

// Nguồn của một quy tắc thành chữ; đủ cả bốn thì ghi gọn.
function sourceText(sources: string[]) {
  if (sources.length === Object.keys(sourceLabels).length) return "Mọi nguồn";
  return sources.map((source) => sourceLabels[source as keyof typeof sourceLabels] ?? source).join(", ");
}
