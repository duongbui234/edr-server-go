import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import { showsOldData } from "../../alerts/contracts";
import { useAuth } from "../../auth/auth-provider";
import { FormAlert, FormNotice } from "../../components/auth-form";
import { DetailTable } from "../../components/detail-table";
import { Button, buttonVariants } from "../../components/ui/button";
import { machineTime } from "../../machines/contracts";
import { RuleTabs } from "../tabs";
import { blockText, groupPackages, rulePackageErrorMessage, rulePackageListSchema, rulePackagesKey, type PackageGroup, type RulePackage } from "./contracts";
import { RuleProblems } from "./problems";
import { RemoveRulePackageDialog } from "./remove";

const number = new Intl.NumberFormat("vi-VN");

// Thẻ Gói luật (06.16 mục 25): theo từng tên gói, bản đang dùng rồi tới các bản đang chờ hoặc bị từ chối. Mọi vai trò xem
// như nhau; chỉ Administrator thấy nút Gỡ.
export function RulePackageList() {
  const { request, session } = useAuth();
  const [target, setTarget] = useState<RulePackage>(); // Gói đang hỏi có gỡ không.
  const [notice, setNotice] = useState(""); // Kết quả của lượt gỡ gần nhất.
  const noticeBox = useRef<HTMLDivElement>(null);
  // Nút Gỡ vừa bấm biến mất cùng gói, nên đưa tiêu điểm tới lời báo.
  useEffect(() => {
    if (notice) noticeBox.current?.focus();
  }, [notice]);
  // Chỉ để ẩn nút: nơi chặn thật là server, kể cả với Administrator bị giới hạn nhóm.
  const onRemove = session?.role === "administrator" ? (item: RulePackage) => {
    setNotice("");
    setTarget(item);
  } : undefined;
  const list = useQuery({
    queryKey: rulePackagesKey,
    queryFn: async ({ signal }) => rulePackageListSchema.parse(await request<unknown>("/rule-packages", { signal })),
    // Gói vừa nhập tới Detection engine sau vài giây, có khi vài phút, nên trang tự đọc lại khi tab đang hiện.
    refetchInterval: 30_000,
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
  });
  // Lần đọc lại bị lỗi mạng thì vẫn giữ danh sách cũ, kèm câu báo.
  const groups = showsOldData(list.error) && list.data ? groupPackages(list.data.packages) : undefined;
  return <section aria-labelledby="page-heading" className="space-y-4">
    <h1 id="page-heading" tabIndex={-1} className="page-title">Gói luật</h1>
    <RuleTabs />
    {notice && <div ref={noticeBox} tabIndex={-1} className="max-w-3xl"><FormNotice>{notice}</FormNotice></div>}
    {list.isError && <div className="space-y-2">
      <FormAlert>{rulePackageErrorMessage(list.error)}{groups ? " Danh sách bên dưới là lần đọc trước." : ""}</FormAlert>
      {!groups && <Button variant="outline" onClick={() => void list.refetch()}>Thử lại</Button>}
    </div>}
    {!groups ? !list.isError && <p role="status">Đang tải gói luật…</p>
      : groups.length === 0 ? <p className="text-sm">
        Chưa có gói luật nào. Administrator nhập gói ở trang <Link className="text-primary underline" to="/packages">Gói cập nhật</Link>.
      </p> : groups.map((group) => <GroupSection key={group.name} group={group} onRemove={onRemove} />)}
    {target && <RemoveRulePackageDialog item={target} reload={list.refetch} onClose={() => setTarget(undefined)} onDone={(message) => {
      setTarget(undefined);
      setNotice(message);
      void list.refetch();
    }} />}
  </section>;
}

// Một tên gói: bản đang dùng, bảng các bản chưa dùng, rồi chi tiết từng bản bị từ chối. onRemove vắng với người không
// được gỡ.
function GroupSection({ group: { name, title, applied, others }, onRemove }: {
  group: PackageGroup;
  onRemove?: (item: RulePackage) => void;
}) {
  const headingID = useId(); // Tên của vùng, để trình đọc màn hình và test tìm đúng gói.
  return <section aria-labelledby={headingID} className="grid gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingID} className="font-semibold wrap-anywhere">{title}</h2>
    {title !== name && <p className="font-mono text-xs text-muted-foreground">{name}</p>}
    {applied ? <Applied item={applied} /> : <p className="text-sm">Chưa áp dụng phiên bản nào.</p>}
    {applied && onRemove && <div><RemoveButton title={title} item={applied} onRemove={onRemove} /></div>}
    {others.length > 0 && <DetailTable label={`Phiên bản chưa dùng của ${title}`}
      columns={["Phiên bản", "Phát hành", "Người nhập", "Số luật", "Tình trạng", "Xem trước", ...onRemove ? ["Gỡ"] : []]} rows={others.map((item) => ({
        key: item.package_id,
        cells: [
          item.version, <Moment value={item.released_at} />, item.imported_by_name || "—",
          // Lỗi của cả tệp thì server không đếm luật nào.
          item.rule_count ? number.format(item.rule_count) : "—",
          <WaitingState item={item} />,
          item.state === "pending" ? <Link className={buttonVariants({ variant: "outline" })} to={`/rules/packages/${item.package_id}`}
            aria-label={`Xem trước ${title} ${item.version}`}>Xem trước</Link> : "—",
          ...onRemove ? [<RemoveButton title={title} item={item} onRemove={onRemove} />] : [],
        ],
      }))} />}
    {others.filter(({ state }) => state === "rejected").map((item) => <section key={item.package_id} aria-label={`${title} ${item.version} bị từ chối`} className="grid gap-2">
      <h3 className="text-sm font-semibold">Phiên bản {item.version}</h3>
      <RuleProblems label={`Lỗi của ${title} ${item.version}`} problems={item.problems} count={item.problem_count} />
    </section>)}
  </section>;
}

// Nút mở hộp gỡ một bản. Tên truy cập nêu gói và phiên bản, vì một thẻ có nhiều nút cùng chữ.
function RemoveButton({ title, item, onRemove }: { title: string; item: RulePackage; onRemove: (item: RulePackage) => void }) {
  return <Button variant="outline" aria-label={`Gỡ ${title} ${item.version}`} onClick={() => onRemove(item)}>Gỡ</Button>;
}

// Bản đang dùng: phiên bản nào, ai áp dụng lúc nào, bao nhiêu luật đang chạy.
function Applied({ item }: { item: RulePackage }) {
  return <div className="grid gap-1 text-sm">
    <p>
      Đang dùng phiên bản <strong>{item.version}</strong>, áp dụng lúc <Moment value={item.applied_at} />
      {item.applied_by_name && ` bởi ${item.applied_by_name}`}. {number.format(item.running_count)}/{number.format(item.rule_count)} luật đang chạy.
    </p>
    {item.blocked === "key_removed" && <p className="font-semibold">
      Khoá ký đã bị gỡ. Luật vẫn chạy. Gỡ gói nếu không còn tin bên phát hành.
    </p>}
  </div>;
}

// Tình trạng của một bản chưa dùng, kèm lý do khi chưa áp dụng được.
function WaitingState({ item }: { item: RulePackage }) {
  if (item.state === "rejected") return "Bị từ chối";
  const blocked = blockText(item.blocked);
  return <>Chờ xem trước{blocked && <span className="block text-xs text-muted-foreground">{blocked}</span>}</>;
}

// Một mốc giờ từ server, kèm giá trị máy đọc được; "—" khi server không có mốc đó.
export function Moment({ value }: { value: string | null }) {
  return value ? <time dateTime={value}>{machineTime(value)}</time> : "—";
}
