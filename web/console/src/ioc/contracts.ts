import { z } from "zod";
import { ApiError, apiErrorMessage, fileProblemSchema } from "../api";

// Khuôn phản hồi của các tuyến /api/v1/ioc (06.17 mục 7).

// ID cố định của luật "Đối chiếu IoC" mà lệnh seed tạo (ledger.IocRuleID ở Detection engine).
export const iocRuleID = "b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84";

const utc = z.iso.datetime();
const count = z.number().int().nonnegative();

export const iocKinds = ["sha256", "sha1", "md5", "ip"] as const;
export type IocKind = (typeof iocKinds)[number];
export const kindLabels: Readonly<Record<IocKind, string>> = { sha256: "SHA-256", sha1: "SHA-1", md5: "MD5", ip: "Địa chỉ IP" };

export const iocStates = ["active", "expired", "revoked", "excluded"] as const;
export type IocState = (typeof iocStates)[number];
export const stateLabels: Readonly<Record<IocState, string>> = {
  active: "Đang hiệu lực", expired: "Hết hạn", revoked: "Đã thu hồi", excluded: "Bị loại trừ",
};

const listSchema = z.object({
  list_id: z.uuid(), // Ổn định qua mọi lần nhập.
  name: z.string(), // Tên người dùng đặt.
  revision: count, // Gửi lại khi nhập, để không đè lần nhập của người khác.
  file_name: z.string(), // Tệp của lần nhập gần nhất.
  imported_by: z.string(), // Tên đăng nhập.
  imported_at: utc,
  active: count, // Đang được đối chiếu.
  expired: count,
  revoked: count,
  excluded: count,
  retro_remaining_seconds: count, // Phần đối chiếu lùi còn lại, tính theo giờ sự kiện vào kho; 0 là không còn gì đang làm.
  retro_incomplete: z.boolean(), // Có đoạn đối chiếu lùi đang chờ người quyết ở trang luật, nên chưa thể coi là xong.
  source_id: z.string(), // Nguồn TAXII giữ danh sách; rỗng là danh sách nhập từ tệp.
});
export type IocList = z.infer<typeof listSchema>;
export const listsSchema = z.object({ items: z.array(listSchema) });

const entrySchema = z.object({
  list_id: z.uuid(),
  list_name: z.string(),
  value: z.string(), // Hex thường hoặc IP dạng chuẩn.
  kind: z.enum(iocKinds),
  severity_id: count, // 2 tới 5.
  description: z.string(),
  expires_at: utc, // Sự kiện vào kho sau giờ này không được đối chiếu.
  added_at: utc,
  state: z.enum(iocStates),
  revoked_by: z.string(), // Rỗng khi chưa thu hồi.
  revoke_reason: z.string(),
  revoked_at: utc.nullable(),
  last_match_at: utc.nullable(), // Giờ phát sinh của sự kiện khớp gần nhất người xem được thấy; null khi chưa có.
  source_id: z.string(), // Nguồn TAXII giữ danh sách của dòng này; rỗng là danh sách nhập từ tệp.
});
export type IocEntry = z.infer<typeof entrySchema>;
// Dòng của nguồn TAXII đã bị thu hồi: thu hồi ở đây chỉ nhắm đúng dòng này (06.17 mục 23), nên không còn gì để thu hồi.
// Dòng của danh sách tệp thì vẫn còn: thu hồi ở đó nhắm mọi danh sách, và danh sách khác có thể còn giá trị.
export const nothingToRevoke = (entry: IocEntry) => entry.source_id !== "" && entry.state === "revoked";
export const entriesSchema = z.object({ items: z.array(entrySchema), next_cursor: z.string().nullable() });

const exclusionSchema = z.object({
  value: z.string(), // Hex thường hoặc IP dạng chuẩn.
  kind: z.enum(iocKinds),
  reason: z.string(), // Vì sao giá trị bị bỏ qua.
  created_by: z.string(), // Tên đăng nhập.
  created_at: utc,
});
export const exclusionsSchema = z.object({ items: z.array(exclusionSchema), next_cursor: z.string().nullable() });

// Phản hồi của thu hồi: số danh sách vừa bị đánh dấu.
export const revokedSchema = z.object({ lists: count });

// Lý do của một thao tác: bắt buộc, vào nhật ký kiểm toán. Server không nhận xuống dòng nên ô nhập một dòng.
const reason = z.string().trim().min(1, "Hãy ghi lý do.").max(500, "Lý do dài quá 500 ký tự.");
export const reasonForm = z.object({ reason });
export type ReasonForm = z.infer<typeof reasonForm>;
export const stopForm = z.object({ action: z.enum(["revoke", "exclude"], { error: "Chọn thu hồi hoặc loại trừ." }), reason });
export type StopForm = z.infer<typeof stopForm>;

// Địa chỉ để bỏ loại trừ value. Dấu ":" của IPv6 để nguyên: Gateway chỉ nhận đường dẫn đúng dạng chuẩn.
export function exclusionPath(value: string): `/${string}` {
  return `/ioc/exclusions/${encodeURIComponent(value).replaceAll("%3A", ":")}`;
}

export const importSchema = z.object({
  committed: z.boolean(), // false: mới kiểm, chưa ghi gì.
  list_id: z.string(),
  scan_id: z.string(), // Việc đối chiếu lùi; rỗng khi không có giá trị mới.
  summary: z.object({
    added: count, kept: count, removed: count, revived: count, duplicated: count, expired: count, excluded: count,
    active_total: count, ignored_columns: z.array(z.string()),
    indicators: count, // Tệp STIX: số chỉ dấu đã xét; 0 với CSV.
    other_objects: count, // Tệp STIX: số đối tượng không phải chỉ dấu.
    skipped: z.array(z.object({ code: z.string(), count })), // Tệp STIX: số bỏ qua theo từng lý do.
  }),
  // Tệp STIX: vài chỗ bỏ đầu tiên; line là thứ tự đối tượng trong objects, value là mẫu đã cắt.
  skipped_examples: z.array(fileProblemSchema),
});
export type IocImport = z.infer<typeof importSchema>;

// Tệp lớn nhất server nhận (detectionenginecontract.MaxIocFile và MaxStixFile).
export const maxIocFileBytes = 3 * 1024 * 1024;
export const maxStixFileBytes = 16 * 1024 * 1024;

// Đuôi tệp quyết định định dạng (06.17 mục 26): .json là bundle STIX 2.1, còn lại là CSV.
export const isStix = (fileName: string) => fileName.toLowerCase().endsWith(".json");

// Bỏ quá nửa danh sách đang có thì người nhập phải gõ lại tên danh sách (06.17 mục 8): nhập nhầm một tệp
// ngắn vào danh sách lớn phải khó hơn một cú bấm.
export function removesMostOf({ kept, removed }: IocImport["summary"]): boolean {
  return removed > kept;
}

// Địa chỉ của một trang IoC theo bộ lọc trên URL của trang và cursor của trang trước.
export function entriesPath(params: URLSearchParams, cursor: string | null): `/${string}` {
  const query = new URLSearchParams();
  for (const name of ["list_id", "kind", "state", "q", "value"]) {
    const value = params.get(name);
    if (value) query.set(name, value);
  }
  if (cursor) query.set("cursor", cursor);
  return query.size ? `/ioc/entries?${query}` : "/ioc/entries";
}

export function importPath(list: string, file: string, revision: number, dryRun: boolean): `/${string}` {
  const query = new URLSearchParams({ list, file, revision: String(revision), dry_run: String(dryRun) });
  if (isStix(file)) query.set("format", "stix"); // CSV không gửi format, như trước.
  return `/ioc/imports?${query}`;
}

const columnNames: Readonly<Record<string, string>> = {
  value: "value", type: "type", severity: "severity", expires_at: "expires_at", description: "description",
};
export const columnName = (column: string) => columnNames[column] ?? (column || "Cả dòng");

// Lời cho các mã lỗi của tệp (internal/detectionengine/iocfile.go và stixfile.go).
const fileProblems: Readonly<Record<string, string>> = {
  FILE_TOO_LARGE: "Tệp lớn hơn 3 MiB.",
  FILE_ENCODING: "Tệp không phải UTF-8. Hãy lưu lại dạng CSV UTF-8.",
  FILE_EMPTY: "Tệp không có dòng IoC nào. Muốn bỏ cả danh sách thì xoá danh sách.",
  FILE_TOO_MANY_ROWS: "Tệp có hơn 10.000 dòng. Hãy chia thành nhiều danh sách.",
  HEADER_DUPLICATE: "Dòng tên cột có hai cột trùng tên.",
  HEADER_NO_VALUE: "Dòng đầu phải có cột value.",
  ROW_INVALID: "Dòng không đúng khuôn CSV.",
  VALUE_REQUIRED: "Thiếu giá trị.",
  VALUE_UNKNOWN: "Không nhận ra là mã băm hay địa chỉ IP.",
  VALUE_UNSUPPORTED: "Dải IP, tên miền và URL chưa được hỗ trợ.",
  HASH_EMPTY_FILE: "Đây là mã băm của tệp rỗng.",
  IP_INTERNAL: "Địa chỉ nội bộ, loopback hay multicast: sẽ khớp gần như mọi máy.",
  IP_UNMATCHABLE: "Không sự kiện nào mang địa chỉ dạng này.",
  TYPE_INVALID: "type phải là sha256, sha1, md5 hoặc ip.",
  TYPE_MISMATCH: "type không khớp với giá trị.",
  SEVERITY_INVALID: "severity phải là low, medium, high hoặc critical.",
  EXPIRES_INVALID: "Hạn phải là ngày dạng 2027-01-31 hoặc giờ RFC 3339.",
  DESCRIPTION_TOO_LONG: "Mô tả dài quá 500 ký tự.",
  STIX_NOT_JSON: "Tệp không phải JSON UTF-8.",
  STIX_NOT_BUNDLE: "Tệp không phải bundle STIX: cần một đối tượng có type là bundle và một mảng objects.",
  STIX_VERSION: "Bundle không phải STIX 2.1.",
  STIX_TOO_DEEP: "Tệp lồng quá 32 tầng.",
  STIX_TOO_MANY_OBJECTS: "Tệp có hơn 20.000 đối tượng. Hãy chia thành nhiều tệp.",
  STIX_TOO_MANY_VALUES: "Tệp có hơn 10.000 IoC. Hãy chia thành nhiều danh sách.",
  STIX_NO_VALUES: "Không có IoC nào dùng được: chỉ nhận mã băm tệp và địa chỉ IP công cộng, không kèm điều kiện. Muốn bỏ cả danh sách thì xoá danh sách.",
};
// Lỗi của một tệp STIX bị từ chối vì không còn giá trị nào còn kèm các chỗ bị bỏ, mang mã của bảng
// skipReasons bên dưới.
export const fileProblemText = (code: string) => fileProblems[code] ?? skipReasons[code] ?? code;

// Lý do bỏ qua của tệp STIX (06.17 mục 18.2), viết để đứng sau một con số. Mã bắt đầu từ chỉ dấu hay
// giá trị quyết định câu đếm nó.
const skipReasons: Readonly<Record<string, string>> = {
  BAD_OBJECT: "sai khuôn",
  REVOKED: "đã bị thu hồi",
  NOT_STIX_21: "không phải STIX 2.1",
  PATTERN_TYPE: "không dùng mẫu STIX",
  PATTERN_TOO_LONG: "có mẫu quá dài",
  PATTERN_SYNTAX: "có mẫu sai cú pháp",
  PATTERN_CONDITION: "có thêm điều kiện",
  VALUE_TYPE_UNSUPPORTED: "thuộc loại chưa hỗ trợ",
  VALUE_INVALID: "sai dạng",
  IP_INTERNAL: "là IP nội bộ",
  IP_UNMATCHABLE: "là IP không đối chiếu được",
  HASH_EMPTY_FILE: "là mã băm của tệp rỗng",
  EXPIRED: "đã hết hạn", // Chỉ nguồn TAXII: tệp STIX vẫn nhập giá trị hết hạn (06.17 mục 18.4).
};
export const skipReasonText = (code: string) => skipReasons[code] ?? code;
// Các lý do bỏ riêng một giá trị; mã còn lại bỏ cả chỉ dấu.
const valueSkips = new Set([
  "VALUE_TYPE_UNSUPPORTED", "VALUE_INVALID", "IP_INTERNAL", "IP_UNMATCHABLE", "HASH_EMPTY_FILE", "EXPIRED",
]);

// Câu đếm thứ bị bỏ của tệp STIX, ví dụ "Bỏ 14 chỉ dấu: 9 có thêm điều kiện, 5 đã bị thu hồi."
export function skipSentences(skipped: IocImport["summary"]["skipped"]): string[] {
  return [["chỉ dấu", false] as const, ["giá trị", true] as const].flatMap(([unit, ofValues]) => {
    const rows = skipped.filter((row) => valueSkips.has(row.code) === ofValues);
    if (rows.length === 0) return [];
    const total = rows.reduce((sum, row) => sum + row.count, 0);
    const parts = rows.map((row) => `${number.format(row.count)} ${skipReasonText(row.code)}`);
    return [`Bỏ ${number.format(total)} ${unit}: ${parts.join(", ")}.`];
  });
}

const number = new Intl.NumberFormat("vi-VN");

export function iocErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    switch (error.code) {
      case "IOC_LIST_CHANGED":
        return "Danh sách này vừa được nhập ở nơi khác, hoặc tên này đã có. Xem lại bản mới rồi làm lại.";
      case "IOC_LIMIT": {
        const { active, adding } = error.fields;
        const numbers = active && adding ? ` Đang có ${number.format(Number(active))}, tệp này thêm ${number.format(Number(adding))}.` : "";
        return `Nhập tệp này thì quá 50.000 IoC đang hiệu lực.${numbers} Hãy bỏ bớt IoC ở danh sách khác trước.`;
      }
      case "IOC_NOT_FOUND":
        return "Giá trị này không còn ở trạng thái đó, có thể người khác vừa đổi. Đóng hộp và xem lại.";
      case "IOC_LIST_NOT_FOUND":
        return "Danh sách này không còn.";
      case "IOC_LIST_FROM_SOURCE":
        return "Danh sách này do một nguồn TAXII giữ nên không nhập đè hay xoá ở đây. Đổi hay xoá nguồn ở trang Tích hợp.";
      case "IOC_ALREADY_EXCLUDED":
        return "Giá trị này đã được loại trừ.";
      case "IOC_EXCLUSION_LIMIT":
        return "Danh sách loại trừ đã đủ 10.000 giá trị. Hãy bỏ bớt trước khi thêm.";
      case "IOC_NOT_READY":
        return "Chưa đổi được danh sách: luật Đối chiếu IoC chưa được tạo. Người quản trị cần chạy lệnh seed của Detection engine.";
      case "IOC_FILE_TOO_LARGE":
        return "Tệp quá lớn: CSV tối đa 3 MiB, STIX tối đa 16 MiB.";
      case "IOC_IMPORT_BUSY":
        return "Đang đọc một tệp STIX khác. Thử lại sau ít phút.";
      case "IOC_FILE_INVALID":
        return error.fileProblems.some((problem) => problem.code.startsWith("STIX_"))
          ? "Tệp STIX không dùng được nên không nhập gì."
          : "Tệp có dòng sai nên không nhập dòng nào.";
    }
  }
  return apiErrorMessage(error);
}
