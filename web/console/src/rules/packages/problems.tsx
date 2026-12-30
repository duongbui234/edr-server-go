import { DetailTable } from "../../components/detail-table";
import { ruleProblemText, truncatedText, type RuleProblem } from "./contracts";

const number = new Intl.NumberFormat("vi-VN");

// Vì sao một gói luật bị từ chối (06.16 mục 18): số luật sai, từng chỗ sai và việc cần làm. Dùng ở thẻ Gói luật và ở chi
// tiết gói của trang Gói cập nhật.
export function RuleProblems({ label, problems, count }: {
  label: string; // Tên của bảng cho trình đọc màn hình, có tên gói và phiên bản.
  problems: RuleProblem[]; // Các chỗ sai, server đã cắt bớt.
  count: number; // Tổng số luật sai.
}) {
  // Lỗi của cả tệp (06.16 mục 18: các mã RULES_*) chỉ có một dòng và không thuộc luật nào, nên không đếm thành "1 luật sai".
  const wholeFile = problems.length === 1 && problems[0].code.startsWith("RULES_");
  const truncated = truncatedText(problems, count);
  return <div className="grid gap-2 text-sm">
    <p className="font-semibold">Bị từ chối{wholeFile ? "" : `: ${number.format(count)} luật sai`}.</p>
    {/* Một luật có thể sai nhiều chỗ, kể cả hai chỗ cùng mã, nên khoá của dòng là vị trí; danh sách không đổi thứ tự. */}
    <DetailTable label={label} columns={["Mã luật", "Lỗi"]} rows={problems.map((problem, index) => ({
      key: String(index),
      cells: [problem.rule_key ? <code className="text-xs">{problem.rule_key}</code> : "—", ruleProblemText(problem)],
    }))} />
    {truncated && <p className="text-muted-foreground">{truncated}</p>}
    <p className="text-muted-foreground">Nếu server vừa nâng cấp, hãy gỡ rồi nhập lại để kiểm lại.</p>
  </div>;
}
