import { describe, expect, test } from "vitest";
import { forgetReturnPath, returnKey, returnLifetime, safeReturnPath, saveReturnPath, takeReturnPath } from "./return-path";

const origin = "https://console.example";

// Kho giả đủ ba phương thức mà module dùng.
function memory() {
  const values = new Map<string, string>();
  return {
    values,
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => { values.set(key, value); },
    removeItem: (key: string) => { values.delete(key); },
  };
}

const at = (pathname: string, search = "") => ({ origin, pathname, search, hash: "" });

describe("chỉ nhận đường dẫn trong Console", () => {
  test.each([
    "https://evil.example/", "//evil.example/a", "/\\evil.example", "/\t/evil.example", "/.//evil.example",
    "javascript:alert(1)", "alerts/1", "", "/", "/login", "/change-password",
  ])("bỏ %j", (path) => {
    expect(safeReturnPath(path, origin)).toBeNull();
  });
  test("giữ trang và tham số", () => {
    expect(safeReturnPath("/alerts/abc?status=new", origin)).toBe("/alerts/abc?status=new");
  });
  test("bỏ giá trị không phải chuỗi", () => {
    expect(safeReturnPath(5, origin)).toBeNull();
  });
});

test("đọc một lần rồi xoá", () => {
  const storage = memory();
  saveReturnPath(storage, at("/alerts/abc"), 1_000);
  expect(takeReturnPath(storage, origin, 2_000)).toBe("/alerts/abc");
  expect(takeReturnPath(storage, origin, 2_000)).toBeNull();
});

test("quá 10 phút thì bỏ", () => {
  const storage = memory();
  saveReturnPath(storage, at("/alerts/abc"), 0);
  expect(takeReturnPath(storage, origin, returnLifetime + 1)).toBeNull();
  saveReturnPath(storage, at("/alerts/abc"), 0);
  expect(takeReturnPath(storage, origin, returnLifetime)).toBe("/alerts/abc");
});

test("không lưu trang đăng nhập và quên khi đăng xuất", () => {
  const storage = memory();
  saveReturnPath(storage, at("/login"), 0);
  expect(storage.values.size).toBe(0);
  saveReturnPath(storage, at("/machines"), 0);
  forgetReturnPath(storage);
  expect(storage.values.size).toBe(0);
});

test("giá trị bị sửa trong kho không đưa đi nơi khác", () => {
  const storage = memory();
  for (const stored of ["không phải JSON", "null", JSON.stringify({ path: "//evil.example", at: 0 }), JSON.stringify({ path: "/alerts" })]) {
    storage.setItem(returnKey, stored);
    expect(takeReturnPath(storage, origin, 1)).toBeNull();
    expect(storage.values.size).toBe(0);
  }
});
