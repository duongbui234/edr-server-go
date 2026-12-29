import { z } from "zod";

// Khuôn của GET /api/v1/packages (06.20 mục 9.5). API Gateway dựng thân ở internal/apigateway/packages.go; đổi bên
// nào phải đổi bên kia.

// Ba loại gói, theo thứ tự trên trang. Giá trị cũng là tên thư mục con chứa khoá công khai trên máy chủ.
export const packageKinds = ["agent", "content", "rules"] as const;
export type PackageKind = (typeof packageKinds)[number];

// Tiêu đề phần của từng loại. Kiểu Record buộc thêm chữ khi thêm loại.
export const packageKindLabels: Record<PackageKind, string> = {
  agent: "Gói Agent", // Phần mềm EDR Agent.
  content: "Bộ nhận diện", // Dữ liệu nhận ra mã độc.
  rules: "Gói luật", // Luật phát hiện, chỉ dùng ở server.
};

// Khoá công khai server đang tin cho một loại gói.
const trustedKeysSchema = z.object({
  kind: z.enum(packageKinds), // Loại gói.
  key_ids: z.array(z.string()), // Mã khoá; rỗng là chưa nhập được gói loại này.
  rejected_files: z.array(z.string()), // Tệp bị bỏ qua, ví dụ agent/K2.pem; chỉ "agent" là cả thư mục không đọc được.
});
export type TrustedKeys = z.infer<typeof trustedKeysSchema>;

// Một gói trong kho. Tình trạng hay loại lạ làm cả phản hồi thành lỗi, thay vì hiện một dòng sai.
const storedPackageSchema = z.object({
  id: z.string(), // UUID của lần nhập.
  kind: z.enum(packageKinds), // Loại gói.
  name: z.string(), // Tên gói luật; rỗng ở hai loại kia.
  title: z.string(), // Tên gói luật cho người đọc.
  version: z.string(), // Ba số.
  released_at: z.iso.datetime().nullable(), // Giờ phát hành ghi trong gói.
  total_bytes: z.number().nonnegative(), // Tổng cỡ các tệp.
  imported_by_name: z.string(), // Người nhập.
  imported_at: z.iso.datetime().nullable(), // Giờ vào kho.
  state: z.enum(["available", "missing", "locked", "removing"]), // Tình trạng, 06.20 mục 7.1.
});
export type StoredPackage = z.infer<typeof storedPackageSchema>;

// Cả kho gói.
export const packageStoreSchema = z.object({
  server_version: z.string(), // Phiên bản EDR Server.
  free_bytes: z.number().nonnegative(), // Chỗ trống của kho.
  min_free_bytes: z.number().nonnegative(), // Phải còn trống ít nhất chừng này sau khi nhập.
  trusted_keys: z.array(trustedKeysSchema), // Một phần tử cho mỗi loại.
  packages: z.array(storedPackageSchema), // Gói chưa xoá, đã xếp phiên bản mới trước.
});
export type PackageStore = z.infer<typeof packageStoreSchema>;

// Câu tình trạng của một dòng (06.20 mục 12 và 13). Bên nhận mà gói đang xoá phải chờ khác nhau theo loại.
export function packageStateText({ kind, state }: Pick<StoredPackage, "kind" | "state">): string {
  switch (state) {
    case "available": return "Dùng được";
    case "missing": return "Thiếu tệp, hãy nhập lại";
    case "locked": return "Khoá đã gỡ"; // Không khoá nào server tin đã ký gói này.
    case "removing": return kind === "rules" ? "Đang xoá, chờ Detection engine" : "Đang xoá, chờ Agent Management";
  }
}

// Cảnh báo đầu trang khi server không tin khoá nào; rỗng khi còn ít nhất một khoá. Kho trống thì không có gói nào
// để khoá lại, nên câu chỉ nói chưa nhập được.
export function noKeysText({ trusted_keys, packages }: PackageStore): string {
  if (trusted_keys.some(({ key_ids }) => key_ids.length > 0)) return "";
  return `Server không đọc được khoá công khai nào nên ${packages.length > 0 ? "đã khoá mọi gói" : "chưa nhập được gói nào"}. `
    + "Kiểm tra thư mục khoá trên máy chủ rồi khởi động lại Update Service.";
}

// Các câu về khoá ở đầu phần của một loại; rỗng khi mọi khoá đều dùng được.
//   kind: loại của phần đang vẽ.
//   keys: khoá của loại đó; undefined khi server không nhắc tới loại này, coi như chưa có khoá.
export function keyNotices(kind: PackageKind, keys: TrustedKeys | undefined): string[] {
  const notices = (keys?.rejected_files ?? []).map((file) => {
    const name = file.split("/").slice(1).join("/"); // Bỏ tên loại ở đầu: phần này đã nói loại nào.
    return name ? `Không dùng được tệp khoá ${name}. Xem log của Update Service.`
      : `Không đọc được thư mục khoá ${file}. Xem log của Update Service.`;
  });
  if (!keys?.key_ids.length) {
    notices.unshift(`Chưa có khoá công khai cho loại này. Đặt tệp khoá vào thư mục con ${kind} của thư mục khoá trên máy chủ `
      + "rồi khởi động lại Update Service.");
  }
  return notices;
}

const units = ["byte", "KB", "MB", "GB", "TB"]; // Bậc 1.024, như số khai trong cấu hình.
const sizeFormat = new Intl.NumberFormat("vi-VN", { maximumFractionDigits: 1 });

// Đổi số byte sang chữ, ví dụ 5368709120 thành "5 GB".
export function sizeText(bytes: number): string {
  let value = bytes, unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${sizeFormat.format(value)} ${units[unit]}`;
}
