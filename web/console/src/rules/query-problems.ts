// Chỗ sai của truy vấn để gạch chân. Server tính vị trí bằng byte UTF-8 của chuỗi đã gửi, còn chuỗi
// JavaScript đánh chỉ số theo đơn vị UTF-16. Chữ có dấu ("đ" 2 byte, 1 đơn vị) và ký tự như 🔒
// (4 byte, 2 đơn vị) làm hai cách đếm lệch nhau, nên phải đổi trước khi cắt chuỗi.

import type { QueryProblem } from "../api";

export type QuerySegment = { text: string; wrong: boolean };

// Số byte UTF-8 của một ký tự. Nửa cặp thay thế đứng lẻ tới server thành U+FFFD, dài 3 byte, đúng nhánh
// thứ ba.
function utf8Length(character: string): number {
  const code = character.codePointAt(0) ?? 0;
  return code < 0x80 ? 1 : code < 0x800 ? 2 : code < 0x10000 ? 3 : 4;
}

// Đổi đoạn tính bằng byte sang chỉ số UTF-16 [đầu, cuối) của query. Vị trí ngoài câu thì dừng ở cuối câu.
function textRange(query: string, { offset, length }: QueryProblem): [number, number] {
  let byte = 0;
  let index = 0;
  let start = -1;
  for (const character of query) { // for…of đi theo ký tự, không cắt đôi cặp thay thế.
    if (start < 0 && byte >= offset) start = index;
    if (start >= 0 && byte >= offset + length) break;
    byte += utf8Length(character);
    index += character.length;
  }
  if (start < 0) return [query.length, query.length];
  // Đoạn dài 0 nằm giữa câu thì lấy ký tự tại đó, để có thứ mà gạch.
  if (index === start && start < query.length) index += String.fromCodePoint(query.codePointAt(start) ?? 0).length;
  return [start, index];
}

// Cắt query thành các đoạn thường và đoạn sai, ghép lại đúng bằng query. Thiếu thứ gì đó ở cuối câu thì
// đoạn cuối là một đoạn sai rỗng, để chỗ hiển thị vẫn đánh dấu được.
export function querySegments(query: string, problems: readonly QueryProblem[]): QuerySegment[] {
  const ranges = problems.map((problem) => textRange(query, problem)).sort(([a], [b]) => a - b);
  const segments: QuerySegment[] = [];
  let done = 0;
  for (let i = 0; i < ranges.length; i++) {
    let [start, end] = ranges[i];
    while (i + 1 < ranges.length && ranges[i + 1][0] < end) end = Math.max(end, ranges[++i][1]); // Gộp đoạn chồng nhau.
    if (start > done) segments.push({ text: query.slice(done, start), wrong: false });
    segments.push({ text: query.slice(start, end), wrong: true });
    done = end;
  }
  if (done < query.length || segments.length === 0) segments.push({ text: query.slice(done), wrong: false });
  return segments;
}
