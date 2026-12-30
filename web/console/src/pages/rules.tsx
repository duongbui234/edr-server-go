import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { useState } from "react";
import { Link, useLocation, useParams } from "react-router";
import { showsOldData } from "../alerts/contracts";
import { Severity } from "../alerts/labels";
import { useSessionActivity } from "../auth/activity";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { Button, buttonVariants } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "../rules/access";
import {
  duration, groupedBy, modeLabels, problemsFirst, ruleErrorMessage, ruleListSchema, ruleState, schedule, sourceLabels, usesIocList,
  type Rule,
} from "../rules/contracts";
import { RuleDetail } from "../rules/detail";
import { RuleEditor } from "../rules/editor";
import { RuleStateBadge, stateRowClasses } from "../rules/state";
import { RuleTabs } from "../rules/tabs";

const columns = ["Tình trạng", "Luật", "Chế độ", "Truy vấn", "Cách gộp", "Mức độ", "Lần chạy cuối", "Khớp hôm nay"];
const number = new Intl.NumberFormat("vi-VN");

// Lần chạy xong gần nhất. Luật không quét kho thì không có mốc này.
function lastRun({ health }: Rule): string {
  if (!health) return "—";
  return health.last_ok_at ? machineTime(health.last_ok_at) : "Chưa chạy lần nào";
}

// Mọi luật hệ thống đang canh (06.16 mục 10). Luật đang lỗi và chậm lịch đứng đầu, có nhãn và nền riêng,
// để không lẫn với luật chạy tốt. Mọi vai trò xem như nhau; chỉ người được viết luật thấy nút tạo.
function RuleList() {
  const { request } = useAuth();
  const canWrite = useCanWriteRules();
  const list = useQuery({
    queryKey: ["rules"],
    queryFn: async ({ signal }) => ruleListSchema.parse(await request<unknown>("/rules", { signal })),
    // Tình trạng chạy đổi liên tục, nên trang tự đọc lại khi tab đang hiện.
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  const rules = showsOldData(list.error) && list.data ? problemsFirst(list.data.items) : undefined;
  const failing = rules?.filter((rule) => ruleState(rule) === "error").length ?? 0;
  const behind = rules?.filter((rule) => ruleState(rule) === "behind").length ?? 0;
  const problems = [failing > 0 && `${number.format(failing)} luật đang lỗi`, behind > 0 && `${number.format(behind)} luật chậm lịch`]
    .filter(Boolean).join(", ");
  const updated = list.dataUpdatedAt ? new Date(list.dataUpdatedAt).toISOString() : null;

  return <section aria-labelledby="page-heading" className="space-y-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Luật</h1>
      <div className="flex flex-wrap items-center gap-3">
        <p className="text-sm text-muted-foreground">
          Danh sách cập nhật lúc {updated ? <time dateTime={updated}>{machineTime(updated)}</time> : "—"}
        </p>
        <Button variant="outline" onClick={() => void list.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>
        {canWrite && <Link className={buttonVariants()} to="/rules/new">Tạo luật</Link>}
      </div>
    </div>
    <RuleTabs />
    {list.isError && <div className="space-y-2">
      <FormAlert>{ruleErrorMessage(list.error)}{rules ? " Danh sách bên dưới là lần đọc trước." : ""}</FormAlert>
      {!rules && <Button variant="outline" onClick={() => void list.refetch()}>Thử lại</Button>}
    </div>}
    {!rules ? !list.isError && <p role="status">Đang tải luật…</p>
      : rules.length === 0 ? <p role="status">Chưa có luật nào.</p> : <>
        <p role="status" className="text-sm font-semibold">
          {problems ? `${problems}.` : "Không có luật đang lỗi hay chậm lịch."}
        </p>
        <div role="region" aria-label="Danh sách luật" tabIndex={0} className="overflow-auto rounded-lg border border-border bg-card">
          <table className="w-full min-w-[68rem] text-left text-sm">
            <caption className="sr-only">Danh sách luật, luật đang lỗi và chậm lịch đứng đầu</caption>
            <thead className="bg-muted text-muted-foreground">
              <tr>{columns.map((column) => <th key={column} scope="col" className="px-3 py-3 text-xs font-semibold">{column}</th>)}</tr>
            </thead>
            <tbody>
              {rules.map((rule) => <tr key={rule.rule_id} className={`border-t border-border align-top ${stateRowClasses[ruleState(rule)]}`}>
                <td className="max-w-56 px-3 py-2.5 wrap-anywhere"><RuleStateBadge rule={rule} /></td>
                <td className="px-3 py-2.5 wrap-anywhere">
                  <Link className="font-semibold text-primary underline" to={`/rules/${rule.rule_id}`}>{rule.name}</Link>
                  <span className="block text-xs text-muted-foreground">{sourceLabels[rule.source]} · Phiên bản {rule.version}</span>
                </td>
                <td className="px-3 py-2.5">{modeLabels[rule.mode]}</td>
                <td className="max-w-80 px-3 py-2.5 wrap-anywhere">
                  {rule.query && <code className="text-xs">{rule.query}</code>}
                  {usesIocList(rule) && <span className="block text-xs">
                    So sự kiện với <Link className="text-primary underline" to="/ioc">Danh sách IoC</Link>
                  </span>}
                  <span className="block text-xs text-muted-foreground">{schedule(rule)}</span>
                </td>
                <td className="px-3 py-2.5 wrap-anywhere">
                  {groupedBy(rule)}
                  <span className="block text-xs text-muted-foreground">mỗi cảnh báo gộp trong {duration(rule.group_seconds)}</span>
                </td>
                <td className="px-3 py-2.5">
                  {rule.severity_id ? <Severity id={rule.severity_id} /> : "Lấy từ sự kiện"}
                  <span className="block text-xs text-muted-foreground">Điểm {rule.risk_score}</span>
                </td>
                <td className="px-3 py-2.5">{lastRun(rule)}</td>
                <td className="px-3 py-2.5">{number.format(rule.matches_today)}</td>
              </tr>)}
            </tbody>
          </table>
        </div>
      </>}
  </section>;
}

// Bộ đệm chỉ sống khi trang có phiên. Không tự thử lại: lỗi phải hiện ngay. editing: đường dẫn tạo, sửa hay
// nhân bản.
export function RulesPage({ editing = false }: { editing?: boolean }) {
  const { ruleID } = useParams();
  const { search } = useLocation();
  const { signalActivity } = useSessionActivity();
  const [client] = useState(() => new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false } },
  }));
  // Bấm bằng chuột hay phím đều phát sự kiện click, nên một chỗ này đủ cho mọi thao tác của trang.
  return <QueryClientProvider client={client}><div onClick={signalActivity}>
    {editing ? <RuleEditor key={`${ruleID ?? "new"}${search}`} ruleID={ruleID} />
      : ruleID ? <RuleDetail key={ruleID} ruleID={ruleID} /> : <RuleList />}
  </div></QueryClientProvider>;
}
