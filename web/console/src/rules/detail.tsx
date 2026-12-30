import { useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router";
import { Severity } from "../alerts/labels";
import { AuditHistoryLink } from "../audit/history-link";
import { useAuth } from "../auth/auth-provider";
import { FormAlert } from "../components/auth-form";
import { DetailTable } from "../components/detail-table";
import { Button, buttonVariants } from "../components/ui/button";
import { machineTime } from "../machines/contracts";
import { useCanWriteRules } from "./access";
import {
  duration, groupedBy, modeLabels, ruleDetailSchema, ruleErrorMessage, ruleIDSchema, scansStore, schedule, sourceLabels, usesIocList,
  type RuleContent, type RuleDetail as Detail,
} from "./contracts";
import { GapSection } from "./gaps";
import { RuleModeActions } from "./mode";
import { PackageWarnings } from "./package-warnings";
import { PreviewSection } from "./preview";
import { RuleStateBadge } from "./state";

const versionColumns = ["Phiên bản", "Tạo lúc", "Người tạo", "Truy vấn", "Lịch chạy", "Cách gộp", "Mức độ",
  "Cửa sổ gộp", "Giãn cách cập nhật", "Điểm rủi ro", "MITRE ATT&CK", "Mô tả"];

// Mức độ của một phiên bản. 0 là luật chuyển thẳng cảnh báo tại máy, lấy mức độ của từng sự kiện.
function severity({ severity_id }: RuleContent): ReactNode {
  return severity_id ? <Severity id={severity_id} /> : "Lấy từ sự kiện";
}

// Giãn cách giữa hai lần cập nhật một cảnh báo; 0 là gửi ngay mỗi lần.
function cooldown({ cooldown_seconds }: RuleContent): string {
  return cooldown_seconds ? duration(cooldown_seconds) : "Không giãn cách";
}

// Vì sao luật của gói không chạy như gói định, và còn làm gì được (06.16 mục 21.2 và 25). Rỗng khi không có gì để nói.
function packageNote({ package: link }: Detail): string {
  if (!link) return "";
  if (!link.present) {
    return link.paused_by_package
      ? "Hệ thống đã Tạm dừng luật này vì nó không còn trong gói: bản mới của gói bỏ nó, hoặc gói đã bị gỡ."
      : "Luật không còn trong gói: bản mới của gói bỏ nó, hoặc gói đã bị gỡ.";
  }
  return link.paused_by_package
    ? "Gói đã Tạm dừng luật này vì hết chỗ cho luật đang chạy. Khi có chỗ thì bấm Chạy lại, hoặc lần áp dụng gói sau tự chạy lại."
    : "";
}

// Hồ sơ đã đọc được: cấu hình và tình trạng của phiên bản đang chạy, rồi mọi phiên bản. Cảnh báo ghi số
// phiên bản đã sinh ra nó, nên lịch sử cho người xem đối chiếu đúng truy vấn lúc đó.
function RuleRecord({ rule }: { rule: Detail }) {
  const canWrite = useCanWriteRules();
  const health = rule.health;
  const note = packageNote(rule);
  // Luật đến từ gói thì ghi thêm gói nào, bản nào, và mã của nó trong gói.
  const fromPackage: [string, ReactNode][] = rule.package
    ? [["Gói luật", `${rule.package.name}, phiên bản ${rule.package.version}`], ["Mã luật trong gói", <code>{rule.package.rule_key}</code>]]
    : [];
  const fields: [string, ReactNode][] = [
    ["Tình trạng", <RuleStateBadge rule={rule} />],
    ["Chế độ", modeLabels[rule.mode]],
    ["Nguồn", sourceLabels[rule.source]],
    ["Phiên bản", rule.version],
    ...fromPackage,
    ["Mức độ", severity(rule)],
    ["Điểm rủi ro", rule.risk_score],
    ["Lịch chạy", schedule(rule)],
    ["Cách gộp", groupedBy(rule)],
    ["Cửa sổ gộp", duration(rule.group_seconds)],
    ["Giãn cách cập nhật", cooldown(rule)],
    ["Lần chạy cuối", health ? health.last_ok_at ? machineTime(health.last_ok_at) : "Chưa chạy lần nào" : "—"],
    ["Đã quét tới", health?.scanned_to ? machineTime(health.scanned_to) : "—"],
    ["Khớp hôm nay", new Intl.NumberFormat("vi-VN").format(rule.matches_today)],
    ["MITRE ATT&CK", rule.attack.join(", ") || "Không có"],
    ["ID luật", <code>{rule.rule_id}</code>],
  ];
  return <>
    <section aria-labelledby="rule-title" className="space-y-4 rounded-lg border border-border bg-card p-4">
      <h2 id="rule-title" className="text-lg font-semibold wrap-anywhere">{rule.name}</h2>
      <PackageWarnings rule={rule} />
      {note && <p className="text-sm">{note}</p>}
      {rule.description && <p className="text-sm whitespace-pre-line wrap-anywhere">{rule.description}</p>}
      {rule.query && <pre role="group" aria-label="Truy vấn" tabIndex={0} className="overflow-auto rounded-lg border border-border p-3 text-sm whitespace-pre-wrap wrap-anywhere">
        <code>{rule.query}</code>
      </pre>}
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {fields.map(([label, value]) => <div key={label} className="min-w-0">
          <dt className="text-xs font-semibold text-muted-foreground">{label}</dt>
          <dd className="mt-1 text-sm wrap-anywhere">{value}</dd>
        </div>)}
      </dl>
      {usesIocList(rule) && <p className="text-sm">
        So sự kiện với <Link className="text-primary underline" to="/ioc">Danh sách IoC</Link>.
      </p>}
      {/* Luật nào có quét kho đều đổi chế độ được, kể cả luật đi kèm server. */}
      {canWrite && scansStore(rule) && <RuleModeActions rule={rule} />}
      <div className="flex flex-wrap items-center gap-3">
        {/* Luật đi kèm server chỉ nhân bản được; luật không có truy vấn thì không có gì để nhân bản. */}
        {canWrite && rule.source === "soc" && <Link className={buttonVariants()} to={`/rules/${rule.rule_id}/edit`}>Sửa luật</Link>}
        {canWrite && rule.query && <Link className={buttonVariants({ variant: "outline" })} to={`/rules/new?from=${rule.rule_id}`}>Nhân bản</Link>}
        <Link className="text-sm text-primary underline" to={`/alerts?${new URLSearchParams({ rule_id: rule.rule_id, status: "all" })}`}>
          Cảnh báo của luật này
        </Link>
        <AuditHistoryLink className="text-sm text-primary underline" objectType="rule" objectID={rule.rule_id} />
      </div>
    </section>
    {/* Chỉ luật có quét kho mới có khoảng trống; chỉ luật có câu truy vấn mới thử được. */}
    {scansStore(rule) && <GapSection key={`gaps-${rule.rule_id}`} rule={rule} />}
    {rule.query && <PreviewSection key={rule.rule_id} rule={rule} />}
    <h2 className="text-base font-semibold">Các phiên bản</h2>
    <DetailTable label="Các phiên bản" columns={rule.package ? [...versionColumns, "Phiên bản gói"] : versionColumns} rows={rule.versions.map((version) => ({
      key: String(version.version),
      cells: [
        version.version, machineTime(version.created_at),
        // Luật đi kèm server và luật mẫu do hệ thống tạo; bản người dùng sửa mang ID người đó.
        version.created_by === "system" ? "Tạo sẵn" : <code>{version.created_by}</code>,
        version.query ? <code className="text-xs">{version.query}</code> : usesIocList(version) ? "So với danh sách IoC" : "Không quét kho",
        schedule(version), groupedBy(version), severity(version),
        duration(version.group_seconds), cooldown(version), version.risk_score, version.attack.join(", ") || "Không có",
        <span className="whitespace-pre-line">{version.description}</span>,
        // Bản do SOC hay hệ thống tạo không đến từ gói nào.
        ...rule.package ? [version.package_version ?? "—"] : [],
      ],
    }))} />
  </>;
}

// Chi tiết một luật theo ID trên URL. ruleID là đoạn đường dẫn người dùng gõ hay bấm tới, nên kiểm dạng
// trước khi gọi API.
export function RuleDetail({ ruleID }: { ruleID: string }) {
  const { request } = useAuth();
  const valid = ruleIDSchema.safeParse(ruleID).success;
  const detail = useQuery({
    queryKey: ["rule", ruleID],
    enabled: valid,
    queryFn: async ({ signal }) => {
      const item = ruleDetailSchema.parse(await request<unknown>(`/rules/${ruleID}`, { signal }));
      if (item.rule_id !== ruleID) throw new Error("Chi tiết trả về sai ID luật.");
      return item;
    },
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  return <section aria-labelledby="page-heading" className="space-y-4">
    <Link className="text-sm text-primary underline" to="/rules">Về danh sách luật</Link>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h1 id="page-heading" tabIndex={-1} className="page-title">Chi tiết luật</h1>
      {valid && <Button variant="outline" onClick={() => void detail.refetch()}><RefreshCw aria-hidden="true" />Làm mới</Button>}
    </div>
    {!valid ? <FormAlert>Mã luật không hợp lệ.</FormAlert>
      : detail.isError ? <div className="space-y-2">
        <FormAlert>{ruleErrorMessage(detail.error)}</FormAlert>
        <Button variant="outline" onClick={() => void detail.refetch()}>Thử lại</Button>
      </div> : detail.data ? <RuleRecord rule={detail.data} /> : <p role="status">Đang tải luật…</p>}
  </section>;
}
