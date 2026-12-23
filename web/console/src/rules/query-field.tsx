import type { ComponentProps } from "react";
import type { QueryProblem } from "../api";
import { querySegments } from "./query-problems";

// Ô nhập và lớp gạch chân phải giống hệt nhau về chữ, lề, viền và cách xuống dòng, nếu không nét gạch
// lệch khỏi chữ.
const box = "col-start-1 row-start-1 min-h-24 w-full min-w-0 rounded-[7px] border px-3 py-2 font-mono text-sm leading-6 whitespace-pre-wrap wrap-break-word";

// Lời chỉ chỗ sai: trích đoạn sai, hoặc nói cuối câu khi thiếu thứ gì đó ở đó.
function where(query: string, problem: QueryProblem): string {
  const wrong = querySegments(query, [problem]).find((segment) => segment.wrong)?.text;
  return wrong ? `«${wrong}»` : "Cuối câu";
}

// Ô soạn truy vấn, gạch chân ngay dưới đoạn sai. Trình duyệt không gạch được một phần chữ của textarea,
// nên một lớp chữ trong suốt cùng khuôn nằm chồng lên trên và chỉ vẽ nét gạch. Lớp đó cũng quyết chiều
// cao, nên ô tự dài theo câu và không bao giờ cuộn lệch. Trình đọc màn hình bỏ qua nó và đọc danh sách
// chỗ sai bên dưới. problems tính trên đúng query đang hiện; error là lỗi của phép kiểm tại chỗ.
export function QueryField({ query, problems, error, ...input }: {
  query: string;
  problems: readonly QueryProblem[];
  error?: string;
} & ComponentProps<"textarea">) {
  const invalid = problems.length > 0 || Boolean(error);
  return <div className="grid gap-1.5">
    <label htmlFor="rule-query" className="text-sm font-semibold">Truy vấn</label>
    <p id="rule-query-help" className="text-xs text-muted-foreground">
      Ví dụ <code>class_uid=1007 process.name="certutil.exe"</code>. Luật đếm thêm{" "}
      <code>| stats count by user.name | where count &gt; 10</code> và đặt cửa sổ đếm.
    </p>
    <div className="grid rounded-[7px] bg-card">
      <textarea id="rule-query" rows={3} maxLength={8192} spellCheck={false} autoCapitalize="none" autoComplete="off"
        aria-invalid={invalid} aria-describedby={`rule-query-problems rule-query-help${error ? " rule-query-error" : ""}`}
        className={`${box} resize-none overflow-hidden border-input bg-transparent aria-invalid:border-destructive`} {...input} />
      <div aria-hidden="true" className={`${box} pointer-events-none border-transparent text-transparent`}>
        {querySegments(query, problems).map((segment, index) => segment.wrong
          // Đoạn rỗng ở cuối câu được thay bằng một dấu cách không ngắt để có chỗ gạch.
          ? <mark key={index} className="bg-transparent text-transparent underline decoration-destructive decoration-wavy decoration-2 underline-offset-4">
            {segment.text || "\u00a0"}
          </mark>
          : <span key={index}>{segment.text}</span>)}
        {"\u200b" /* Để dòng trống cuối câu vẫn có chiều cao. */}
      </div>
    </div>
    <ul id="rule-query-problems" aria-live="polite" className="text-sm text-destructive wrap-anywhere">
      {problems.map((problem, index) => <li key={index}>{where(query, problem)}: {problem.message}</li>)}
    </ul>
    {error && <p id="rule-query-error" className="text-sm text-destructive">{error}</p>}
  </div>;
}
