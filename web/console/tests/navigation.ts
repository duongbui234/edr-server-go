import { expect, type Page } from "@playwright/test";

// openMachines mở trang Máy ngay sau khi đăng nhập. Đăng nhập xong Console vào
// trang Cảnh báo (đề xuất của người viết, chưa chốt, 06.19 mục 10), nên ca test
// làm việc với Máy bấm liên kết trên thanh điều hướng như người dùng.
// page là trang vừa bấm "Đăng nhập". Hàm báo lỗi khi đăng nhập không vào được
// trang Cảnh báo, hoặc bấm liên kết không mở được trang Máy.
export async function openMachines(page: Page) {
  await expect(page).toHaveURL("/alerts");
  await page.getByRole("link", { name: "Máy", exact: true }).click();
  await expect(page).toHaveURL("/machines");
}
