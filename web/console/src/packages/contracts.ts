import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { shortMoment } from "../machines/contracts";
import { ruleProblemSchema } from "../rules/packages/contracts";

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

// Agent Management đang dùng gói vào việc gì. Kiểu Record buộc thêm chữ khi thêm việc.
const packageUses = ["target", "released", "trial", "previous", "unknown"] as const;
const packageUseLabels: Record<(typeof packageUses)[number], string> = {
  target: "Phiên bản đích", // Ít nhất một nhóm Máy chọn phiên bản Agent này.
  released: "Đang phát hành", // Bộ nhận diện mà các Máy cần có.
  trial: "Đang thử", // Mới đưa tới nhóm thử, hoặc đang bị giữ lại.
  previous: "Bản trước", // Để quay lại khi bản đang phát hành có lỗi.
  unknown: "Đang dùng", // Agent Management mới hơn API Gateway: biết có dùng, chưa biết vào việc gì.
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
  min_server_version: z.string(), // Phiên bản EDR Server tối thiểu.
  released_at: z.iso.datetime().nullable(), // Giờ phát hành ghi trong gói.
  file_count: z.number().int().nonnegative(), // Số tệp.
  total_bytes: z.number().nonnegative(), // Tổng cỡ các tệp.
  manifest_sha256: z.string(), // Mã nội dung, để đối chiếu với bên phát hành.
  key_ids: z.array(z.string()), // Mã khoá của các chữ ký số đã kiểm đúng.
  imported_by_name: z.string(), // Người nhập.
  imported_at: z.iso.datetime().nullable(), // Giờ vào kho.
  state: z.enum(["available", "missing", "locked", "removing"]), // Tình trạng, 06.20 mục 7.1.
  // Gói luật đang ở đâu bên Detection engine (06.20 mục 8.3); rỗng ở hai loại kia.
  rule_review: z.enum(["", "waiting", "pending", "rejected", "applied"]),
  rule_problems: z.array(ruleProblemSchema), // Các chỗ sai của gói luật, server đã cắt bớt.
  rule_problem_count: z.number().int().nonnegative(), // Tổng số luật sai, kể cả phần bị cắt.
  uses: z.array(z.enum(packageUses)), // Đang dùng vào việc gì, theo lượt báo gần nhất cho Agent Management; rỗng là không ai dùng.
  remove_error: z.string(), // Mã lý do lần xoá gần nhất bị từ chối; rỗng khi không có.
});
export type StoredPackage = z.infer<typeof storedPackageSchema>;

// Một lượt nhập gói. Loại, phiên bản, giờ phát hành và số tệp có ngay sau phần đầu tiên, khi server đã kiểm chữ ký số.
export const packageUploadSchema = z.object({
  id: z.string(), // UUID của lượt.
  file_name: z.string(), // Tên tệp đã chọn; gửi tiếp phải chọn lại đúng tệp này.
  size_bytes: z.number().int().positive(), // Cỡ cả tệp.
  received_bytes: z.number().int().nonnegative(), // Server đã nhận tới đây.
  state: z.enum(["receiving", "verifying", "done", "failed", "cancelled", "expired"]), // Tình trạng.
  kind: z.enum([...packageKinds, ""]), // Rỗng khi chưa đọc được gói.
  name: z.string(), // Tên gói luật; rỗng ở hai loại kia.
  version: z.string(), // Rỗng khi chưa đọc được gói.
  released_at: z.iso.datetime().nullable(), // Giờ phát hành ghi trong gói.
  file_count: z.number().int().nonnegative(), // Số tệp trong gói.
  already_stored: z.boolean(), // Kho đã có sẵn đúng gói này.
  signatures_added: z.boolean(), // Gói có sẵn vừa được thêm chữ ký số.
  error_code: z.string(), // Mã từ chối gói khi failed.
  error_detail: z.string(), // Phần thay đổi của câu lỗi: tên tệp, phiên bản cần có…
  created_by: z.string(), // Tài khoản mở lượt; chỉ người này gửi tiếp được.
  created_by_name: z.string(), // Tên đăng nhập của người đó.
  created_at: z.iso.datetime().nullable(), // Giờ mở lượt.
  updated_at: z.iso.datetime().nullable(), // Lần đổi gần nhất.
});
export type PackageUpload = z.infer<typeof packageUploadSchema>;

// Thân trả của mọi tuyến /package-uploads.
export const uploadReplySchema = z.object({ upload: packageUploadSchema });

// Lượt chưa kết thúc; cả hệ thống mỗi lúc nhiều nhất một lượt như vậy.
export const isActive = ({ state }: PackageUpload) => state === "receiving" || state === "verifying";

// Các số dưới đây trùng với server; đổi thì đổi cả hai bên. Cỡ mỗi phần và cỡ tệp lớn nhất ở
// internal/contract/updateservicecontract, số gói tối đa ở internal/updateservice/accept.go.
export const packagePartBytes = 4 * 1024 ** 2; // Mọi phần trừ phần cuối phải dài đúng chừng này.
export const maxPackageFileBytes = 1024 ** 3 + 262_517; // 1 GiB cộng phần đầu dài nhất của gói.
const packageLimits: Record<PackageKind, number> = { agent: 10, content: 5, rules: 20 }; // Gói luật đếm theo tên gói.

// Cả kho gói.
export const packageStoreSchema = z.object({
  server_version: z.string(), // Phiên bản EDR Server.
  free_bytes: z.number().nonnegative(), // Chỗ trống của kho.
  min_free_bytes: z.number().nonnegative(), // Phải còn trống ít nhất chừng này sau khi nhập.
  trusted_keys: z.array(trustedKeysSchema), // Một phần tử cho mỗi loại.
  packages: z.array(storedPackageSchema), // Gói chưa xoá, đã xếp phiên bản mới trước.
  catalog_synced_at: z.iso.datetime().nullable(), // Lần gần nhất Agent Management nhận danh sách gói; null là chưa lần nào.
  catalog_overdue: z.boolean(), // Quá 5 phút chưa báo được. Server tính, vì đồng hồ của trình duyệt có thể lệch.
  uploads: z.array(packageUploadSchema), // Lượt đang chạy và 10 lượt gần nhất, mới trước; rỗng với người không nhập được gói.
  rules_synced_at: z.iso.datetime().nullable(), // Lần gần nhất Detection engine nhận danh sách gói luật; null là chưa lần nào.
  rules_overdue: z.boolean(), // Quá 5 phút chưa báo được.
});
export type PackageStore = z.infer<typeof packageStoreSchema>;

// Câu tình trạng của một dòng (06.20 mục 8.3, 12 và 13). Tình trạng của tệp trong kho xét trước, vì chỉ nó mới đòi người vận
// hành làm gì. Bên nhận mà gói đang xoá phải chờ khác nhau theo loại.
export function packageStateText(item: Pick<StoredPackage, "kind" | "state" | "rule_review" | "rule_problems">): string {
  switch (item.state) {
    case "available": return reviewText(item);
    case "missing": return "Thiếu tệp, hãy nhập lại";
    case "locked": return "Khoá đã gỡ"; // Không khoá nào server tin đã ký gói này.
    case "removing": return item.kind === "rules" ? "Đang xoá, chờ Detection engine" : "Đang xoá, chờ Agent Management";
  }
}

// Gói dùng được thì gói luật còn nói thêm nó đang ở đâu bên Detection engine.
function reviewText({ rule_review, rule_problems }: Pick<StoredPackage, "rule_review" | "rule_problems">): string {
  switch (rule_review) {
    case "": return "Dùng được";
    // Detection engine đã trả lời là không nhận, nên gửi lại cũng vô ích: khác với đang chờ nó chạy lại.
    case "waiting": return rule_problems.some(({ code }) => code === "RULE_PACKAGE_INVALID") ? "Detection engine không nhận gói này" : "Đang chờ Detection engine";
    case "pending": return "Chờ xem trước";
    case "rejected": return "Bị từ chối";
    case "applied": return "Đang dùng";
  }
}

// Gói luật đang trên đường tới Detection engine: trang đọc lại dày hơn để thấy lúc nó tới. Gói bị trả về thì không tính.
export function isRuleHandoff(item: StoredPackage): boolean {
  return item.state === "available" && item.rule_review === "waiting" && item.rule_problems.length === 0;
}

// Cảnh báo khi lâu quá chưa báo được cho Detection engine; rỗng khi vẫn đều.
//   now: giờ của trình duyệt, chỉ để quyết có ghi năm hay không. Quá hạn hay chưa là do server tính.
export function rulesOverdueText({ rules_overdue, rules_synced_at }: Pick<PackageStore, "rules_overdue" | "rules_synced_at">, now: Date): string {
  if (!rules_overdue) return "";
  return `Detection engine chưa nhận danh sách gói luật ${rules_synced_at ? `từ ${shortMoment(rules_synced_at, now)}` : "lần nào"}. `
    + "Gói luật mới nhập chưa xem trước được.";
}

// Gói đang dùng vào việc gì, thành chữ cho một ô; "—" khi không ai dùng.
export function packageUsesText({ uses }: Pick<StoredPackage, "uses">): string {
  return uses.map((use) => packageUseLabels[use]).join(", ") || "—";
}

// Vì sao không được xoá, theo mã của server, để ghép sau dấu hai chấm. Mã lạ thì hiện chính mã đó để còn tra được.
//   kind: loại gói bị từ chối; "đang được dùng" của gói Agent chỉ có một nghĩa nên nói thẳng ra (06.21 mục 6.4).
function removeRefusal(code: string, kind: PackageKind): string {
  switch (code) {
    case "PACKAGE_IN_USE": return kind === "agent"
      ? "gói đang là phiên bản đích của ít nhất một nhóm Máy. Chọn phiên bản khác cho các nhóm đó ở trang Nhóm rồi xoá."
      : "gói đang được dùng.";
    case "CATALOG_REJECTED": return "Agent Management không nhận yêu cầu. Xem log của Update Service.";
    case "PACKAGE_REMOVE_UNSUPPORTED": return "Detection engine đang giữ gói luật này. Gỡ nó ở trang Luật.";
    default: return `server từ chối (${code}).`;
  }
}

// Câu ở dòng của gói khi lần xoá gần nhất bị từ chối; rỗng khi không có, hoặc khi đang xoá lại. Lời từ chối có thể tới
// sau khi người bấm đã rời trang, nên phải đọc được ở đây.
export function removeErrorText({ kind, state, remove_error }: Pick<StoredPackage, "kind" | "state" | "remove_error">): string {
  return remove_error && state !== "removing" ? `Lần xoá gần nhất không được: ${removeRefusal(remove_error, kind)}` : "";
}

// Câu trong hộp xác nhận khi bấm Xoá mà không xong. Mất liên lạc giữa chừng thì server có thể đã nhận yêu cầu, nên câu
// không nói là chưa xoá; bấm lại là an toàn.
export function removeProblemText(error: unknown, kind: PackageKind): string {
  if (!(error instanceof ApiError) || error.status >= 500) {
    return "Mất liên lạc với EDR Server nên chưa biết gói đã được xoá chưa. Xem lại tình trạng của gói, rồi bấm lần nữa nếu cần.";
  }
  if (error.code === "FORBIDDEN") return "Chỉ Administrator có phạm vi toàn bộ nhóm xoá được gói.";
  return error.status === 409 ? `Không xoá được: ${removeRefusal(error.code, kind)}` : apiErrorMessage(error);
}

// Cảnh báo đầu trang khi quá 5 phút chưa báo được danh sách gói cho Agent Management; rỗng khi vẫn báo đều.
//   time: đổi một mốc giờ từ server sang chữ.
export function catalogOverdueText({ catalog_overdue, catalog_synced_at }: PackageStore, time: (value: string) => string): string {
  if (!catalog_overdue) return "";
  return `Agent Management chưa nhận danh sách gói ${catalog_synced_at ? `từ ${time(catalog_synced_at)}` : "lần nào"}. Gói mới nhập chưa chọn được.`;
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

// Câu đứng cạnh một mã khoá trong chi tiết của một gói; rỗng khi không có gì cần nói. Server khoá gói theo chữ ký số nằm
// trong kho, nên gói vẫn có thể bị khoá dù dòng của nó nhớ một khoá đang tin: ai đó đã thay tệp trong kho bằng bản thiếu
// chữ ký số ấy. Không nói ra thì người vận hành thấy mã khoá đúng mà không hiểu vì sao gói bị khoá.
//   state:   tình trạng của gói.
//   keyId:   mã khoá đang vẽ.
//   trusted: các mã khoá server đang tin cho loại gói này.
export function keyNote({ state }: Pick<StoredPackage, "state">, keyId: string, trusted: string[]): string {
  return state === "locked" && trusted.includes(keyId) ? "Tệp trong kho thiếu chữ ký số này, hãy nhập lại." : "";
}

// Số gói đang có trên trần của từng loại, tính cả gói không dùng được vì chúng vẫn chiếm chỗ. Loại đã đầy thì nhắc xoá
// bớt, trừ khi người xem không nhập được gói.
export function packageCountTexts({ packages }: PackageStore, canImport: boolean): string[] {
  return packageKinds.map((kind) => {
    const same = packages.filter((item) => item.kind === kind);
    const count = kind === "rules" ? new Set(same.map(({ name }) => name)).size : same.length;
    const text = `${packageKindLabels[kind]} ${count}/${packageLimits[kind]}${kind === "rules" ? " tên" : ""}`;
    return canImport && count >= packageLimits[kind] ? `${text}, hãy xoá bớt trước khi nhập` : text;
  });
}

// So hai phiên bản ba số. Trả số âm khi a cũ hơn b, 0 khi bằng, số dương khi mới hơn.
function compareVersions(a: string, b: string): number {
  const left = a.split(".").map(Number), right = b.split(".").map(Number);
  return left.map((part, index) => part - (right[index] ?? 0)).find((difference) => difference !== 0) ?? 0;
}

// Vì sao gói bị từ chối (06.20 mục 9.5), theo mã của server. Mã lạ, tức server mới hơn trang, thì hiện chính mã đó để
// người vận hành còn tra được.
//   serverVersion: phiên bản EDR Server đang chạy. Lượt cũ có thể bị từ chối trước khi server được nâng cấp, nên chỉ
//   nhắc tới nó khi nó vẫn chưa đủ mới.
export function rejectionText({ error_code, error_detail, kind }: Pick<PackageUpload, "error_code" | "error_detail" | "kind">, serverVersion: string): string {
  switch (error_code) {
    case "PACKAGE_FORMAT": return "Tệp này không phải gói cập nhật, hoặc bị hỏng ở phần đầu.";
    case "PACKAGE_SIGNATURE": return "Không khoá nào server tin đã ký gói này.";
    case "PACKAGE_WRONG_KEY": return "Gói ký bằng khoá của loại gói khác.";
    case "PACKAGE_MANIFEST": return `Thông tin trong gói không hợp lệ${error_detail && ` (${error_detail})`}.`;
    case "PACKAGE_SIZE_MISMATCH": return "Cỡ tệp không khớp thông tin trong gói, tệp có thể bị cắt.";
    case "PACKAGE_TOO_LARGE": return "Gói vượt cỡ cho phép của loại này.";
    case "PACKAGE_SERVER_TOO_OLD":
      return `Gói cần EDR Server từ phiên bản ${error_detail}${compareVersions(serverVersion, error_detail) < 0
        ? `, server đang là ${serverVersion}. Hãy nâng cấp server trước.` : "."}`;
    case "PACKAGE_VERSION_REUSED": return "Phiên bản này đã dùng cho một nội dung khác. Bên phát hành cần đặt số phiên bản mới.";
    case "PACKAGE_NOT_NEWER": return "Gói luật phải mới hơn phiên bản đã nhập.";
    case "PACKAGE_LIMIT":
      return `Kho đã đủ số gói loại này. ${kind === "rules" ? "Gỡ bớt gói ở trang Luật rồi nhập lại." : "Xoá bớt rồi nhập lại."}`;
    case "PACKAGE_SIGNATURE_LIMIT": return "Gói đã có đủ 4 chữ ký số của các khoá đang tin, không thêm được nữa.";
    case "PACKAGE_REMOVING": return "Phiên bản này đang được xoá. Thử lại sau ít phút.";
    case "PACKAGE_HASH_MISMATCH": return `Tệp ${error_detail} trong gói không đúng mã băm.`;
    case "PACKAGE_STORE_FAILED": return "Server không ghi được vào kho gói.";
    default: return `Server từ chối gói (${error_code}).`;
  }
}

// Tên ngắn của gói trong một lượt, ví dụ "Gói Agent 1.1.0" hay "Gói luật windows-co-ban 2.0.0"; rỗng khi chưa đọc được.
export function uploadPackageText({ kind, name, version }: Pick<PackageUpload, "kind" | "name" | "version">): string {
  return kind && [packageKindLabels[kind], name, version].filter(Boolean).join(" ");
}

// Kết quả của một lượt đã kết thúc, thành một câu cho dòng báo và cho bảng lượt gần đây.
export function uploadResultText(upload: PackageUpload, serverVersion: string): string {
  switch (upload.state) {
    case "failed": return rejectionText(upload, serverVersion);
    case "cancelled": return "Đã huỷ.";
    case "expired": return "Quá lâu không có phần mới nên đã huỷ.";
    case "done":
      if (!upload.already_stored) return "Đã nhập.";
      if (upload.signatures_added) return "Gói này đã có trong kho, đã thêm chữ ký số mới.";
      // Nhận đủ byte thì người dùng đã gửi trọn gói: server kiểm lại tệp trong kho thấy tốt, hoặc đã
      // thay gói trong kho bằng bản vừa gửi (06.20 mục 6.3).
      return upload.received_bytes === upload.size_bytes ? "Gói này đã có trong kho, đã nhập lại." : "Gói này đã có trong kho.";
    default: return upload.state === "verifying" ? "Đang kiểm." : "Đang gửi.";
  }
}

// Phần trăm đã gửi, làm tròn xuống để không hiện 100% khi chưa gửi xong.
export function uploadPercent({ received_bytes, size_bytes }: Pick<PackageUpload, "received_bytes" | "size_bytes">): number {
  return Math.floor(received_bytes / size_bytes * 100);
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
