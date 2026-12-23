import { describe, expect, test } from "vitest";
import { querySegments } from "./query-problems";

// Số byte theo UTF-8, tính bằng bộ mã hoá của nền tảng để không chép lại cách mã đang kiểm tính.
const bytes = (text: string) => new TextEncoder().encode(text).length;
const wrong = (query: string, offset: number, length: number) =>
  querySegments(query, [{ reason: "X", offset, length, message: "" }]).filter((segment) => segment.wrong).map((segment) => segment.text);

describe("querySegments", () => {
  // Vị trí và độ dài là đúng số mà gói internal/pipe của server trả cho các câu này.
  test.each([
    ["trường lạ sau chữ có dấu", 'process.cmd_line="*tải về*" đâu=1', 32, 5, "đâu"],
    ["từ nối viết thường", 'process.cmd_line="*tải*" and class_uid=1007', 27, 3, "and"],
    ["chữ có dấu tách rời", 'user.name="Nguye\u0302\u0303n" x=1', 23, 1, "x"],
  ])("gạch đúng đoạn sai: %s", (_name, query, offset, length, expected) => {
    expect(wrong(query, offset, length)).toEqual([expected]);
  });

  test("ký tự ngoài mặt phẳng cơ bản tính bốn byte và hai đơn vị UTF-16", () => {
    const before = 'process.cmd_line="*🔒*" ';
    expect(wrong(`${before}proces.name=a`, bytes(before), 11)).toEqual(["proces.name"]);
    expect(wrong(`${before}"🔒" x`, bytes(before), bytes('"🔒"'))).toEqual(['"🔒"']);
  });

  test("ghép các đoạn lại đúng bằng câu gốc", () => {
    const query = 'user.name="Người dùng" proces.name=a';
    const segments = querySegments(query, [{ reason: "X", offset: bytes('user.name="Người dùng" '), length: 11, message: "" }]);
    expect(segments).toEqual([
      { text: 'user.name="Người dùng" ', wrong: false },
      { text: "proces.name", wrong: true },
      { text: "=a", wrong: false },
    ]);
  });

  test("thiếu thứ gì đó ở cuối câu thì có một đoạn sai rỗng ở cuối", () => {
    const query = "class_uid=1007 process.name=";
    expect(querySegments(query, [{ reason: "VALUE_MISSING", offset: 28, length: 0, message: "" }])).toEqual([
      { text: query, wrong: false },
      { text: "", wrong: true },
    ]);
  });

  test("đoạn dài 0 ở giữa câu gạch ký tự tại đó", () => {
    expect(wrong("đâu=1", bytes("đ"), 0)).toEqual(["â"]);
  });

  test("nhiều chỗ sai xếp theo vị trí, chỗ chồng nhau gộp làm một", () => {
    const segments = querySegments("aa bb cc", [
      { reason: "X", offset: 6, length: 2, message: "" },
      { reason: "X", offset: 0, length: 4, message: "" },
      { reason: "X", offset: 3, length: 2, message: "" },
    ]);
    expect(segments).toEqual([
      { text: "aa bb", wrong: true },
      { text: " ", wrong: false },
      { text: "cc", wrong: true },
    ]);
  });

  test("vị trí ngoài câu không làm hỏng", () => {
    expect(wrong("ab", 10, 5)).toEqual([""]);
    expect(wrong("ab", 1, 50)).toEqual(["b"]);
  });

  test("không có chỗ sai thì cả câu là một đoạn thường", () => {
    expect(querySegments("class_uid=1", [])).toEqual([{ text: "class_uid=1", wrong: false }]);
  });
});
