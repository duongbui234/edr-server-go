import { z } from "zod";
import { ApiError, apiErrorMessage } from "../../api";
import { modeLabels, type Rule } from "../contracts";

// Khuôn của các tuyến /api/v1/rule-packages (06.16 mục 24.3). API Gateway dựng thân ở internal/apigateway/rule_packages.go;
// đổi bên nào phải đổi bên kia.
const utc = z.iso.datetime();
const count = z.number().int().nonnegative();
const mode = z.enum(["draft", "trial", "alert", "paused"]); // Chế độ luật, nhãn ở modeLabels.
const number = new Intl.NumberFormat("vi-VN");

// Một chỗ sai của tệp rules.json trong gói. GET /packages dùng chung khuôn này.
export const ruleProblemSchema = z.object({
  rule_key: z.string(), // Mã luật; rỗng khi lỗi thuộc về cả tệp, hoặc luật chưa có mã.
  code: z.string(), // Mã ổn định; ruleProblemText đổi thành câu.
  detail: z.string(), // Tên trường, "luật thứ 17" hoặc vị trí trong câu truy vấn.
});
export type RuleProblem = z.infer<typeof ruleProblemSchema>;

export const rulePackageSchema = z.object({
  package_id: z.string(), // Mã lần nhập; nhập lại thì đổi.
  name: z.string(), // Tên gói, giữ nguyên qua mọi phiên bản.
  title: z.string(), // Tên cho người đọc; rỗng thì dùng name.
  version: z.string(), // Ba số.
  released_at: utc.nullable(), // Giờ phát hành ghi trong gói.
  imported_by_name: z.string(), // Người nhập; rỗng khi gói được nhận lại từ kho.
  received_at: utc.nullable(), // Lúc Detection engine nhận nội dung.
  state: z.enum(["pending", "rejected", "applied"]), // Chờ áp dụng, bị từ chối, đang dùng.
  rule_count: count, // Số luật trong tệp.
  blocked: z.enum(["none", "key_removed", "not_newer", "unknown"]), // Vì sao chưa áp dụng được; unknown là lý do Gateway chưa biết.
  problems: z.array(ruleProblemSchema), // Các chỗ sai khi bị từ chối, server đã cắt bớt.
  problem_count: count, // Tổng số luật sai, kể cả phần bị cắt.
  applied_at: utc.nullable(), // Lúc áp dụng; null khi không phải bản đang dùng.
  applied_by_name: z.string(), // Người áp dụng.
  running_count: count, // Số luật của gói đang chạy.
});
export type RulePackage = z.infer<typeof rulePackageSchema>;
export const rulePackageListSchema = z.object({ packages: z.array(rulePackageSchema) });

// Thân trả của lượt áp dụng.
export const applyReplySchema = z.object({ package: rulePackageSchema });

// Thân trả của lượt gỡ.
export const removeReplySchema = z.object({ paused: count }); // Số luật vừa bị Tạm dừng.

// Câu nói trước hệ quả của việc gỡ (06.16 mục 23 và 25). Gói đang dùng thì mọi luật của nó đang chạy bị Tạm dừng; gói
// đang chờ hay bị từ chối thì chưa tạo luật nào.
export function removeConfirmText({ state, running_count }: Pick<RulePackage, "state" | "running_count">): string {
  if (state !== "applied") return "Không luật nào thay đổi.";
  const running = running_count ? `${number.format(running_count)} luật đang chạy của gói sẽ Tạm dừng.` : "Không luật nào của gói đang chạy.";
  return `${running} Muốn dùng lại phải nhập lại tệp.`;
}

// Câu báo sau khi gỡ xong; paused là số luật server vừa Tạm dừng.
export function removedText(name: string, paused: number): string {
  return `Đã gỡ ${name}. ${paused ? `${number.format(paused)} luật đã Tạm dừng.` : "Không luật nào bị Tạm dừng."}`;
}

// Một luật thay đổi khi áp dụng.
const ruleChangeSchema = z.object({
  kind: z.enum(["added", "changed", "dropped"]), // Thêm, đổi, bỏ so với phiên bản đang dùng.
  rule_key: z.string(), // Mã luật trong gói.
  rule_id: z.string(), // Luật mới thì là ID nó sẽ có, chưa mở được trang của nó.
  name: z.string(), // Tên trong bản mới; luật bị bỏ thì tên hiện tại.
  counting: z.boolean(), // true: luật đếm; false: luật lọc.
  mode_before: mode.optional(), // Vắng khi luật chưa có.
  mode_after: mode, // Chế độ sau khi áp dụng.
  no_slot: z.boolean(), // Hết chỗ nên không chạy được.
  mode_remembered: mode.optional(), // Chế độ trước lúc Tạm dừng; vắng khi luật không đang Tạm dừng.
  rest_skipped: z.boolean(), // Luật chạy lại, và đoạn đã nghỉ được ghi là bỏ qua.
});
export type RuleChange = z.infer<typeof ruleChangeSchema>;

export const packagePreviewSchema = z.object({
  package: rulePackageSchema, // Gói đang xem.
  preview_token: z.string(), // Gửi lại khi áp dụng, để server chỉ áp dụng đúng bản vừa xem.
  replaces_version: z.string(), // Phiên bản đang dùng sẽ bị thay; rỗng khi áp dụng lần đầu.
  changes: z.array(ruleChangeSchema), // Các luật có thay đổi, theo thứ tự trong gói.
  unchanged: count, // Số luật còn lại, không đổi gì.
  drops_versions: z.array(z.string()), // Phiên bản nhỏ hơn đang chờ hoặc bị từ chối, sẽ rời kho theo.
});
export type PackagePreview = z.infer<typeof packagePreviewSchema>;

// Các khoá bộ nhớ đệm, để áp dụng xong thì đọc lại đúng danh sách và đúng bản xem trước.
export const rulePackagesKey = ["rule-packages"];
export const packagePreviewKey = (packageID: string) => ["rule-package-preview", packageID];

// Mọi phiên bản của một tên gói.
export type PackageGroup = {
  name: string; // Tên gói.
  title: string; // Tên cho người đọc, lấy từ bản đang dùng hoặc bản đứng đầu.
  applied?: RulePackage; // Bản đang dùng; vắng khi chưa áp dụng bản nào.
  others: RulePackage[]; // Bản đang chờ hoặc bị từ chối, giữ thứ tự server.
};

// Gom danh sách theo tên gói, giữ thứ tự server.
export function groupPackages(packages: RulePackage[]): PackageGroup[] {
  return [...new Set(packages.map(({ name }) => name))].map((name) => {
    const versions = packages.filter((item) => item.name === name);
    const applied = versions.find(({ state }) => state === "applied");
    return { name, title: packageTitle(applied ?? versions[0]), applied, others: versions.filter((item) => item !== applied) };
  });
}

// Tên gói cho người đọc.
export const packageTitle = ({ title, name }: Pick<RulePackage, "title" | "name">) => title || name;

// Vì sao nút Áp dụng bị tắt; rỗng khi áp dụng được. Lý do lạ vẫn là bị chặn: không đoán rằng áp dụng được.
export function blockText(blocked: RulePackage["blocked"]): string {
  switch (blocked) {
    case "none": return "";
    case "key_removed": return "Khoá ký gói này đã bị gỡ khỏi server.";
    case "not_newer": return "Đang dùng phiên bản bằng hoặc mới hơn.";
    case "unknown": return "Server đang chặn gói này vì một lý do trang chưa biết.";
  }
}

const isRunning = (value: RuleChange["mode_before"]) => value === "trial" || value === "alert";

// Nhãn của luật mà người xem dễ bỏ sót: hết chỗ, hoặc đang chạy mà sẽ dừng. Rỗng với mọi luật khác.
export function changeWarning({ mode_before, mode_after, no_slot }: RuleChange): string {
  if (mode_after === "draft" && no_slot) return "Vào Nháp vì hết chỗ";
  if (mode_after !== "paused") return "";
  if (isRunning(mode_before)) return no_slot ? "Sẽ Tạm dừng vì hết chỗ" : "Sẽ Tạm dừng";
  return no_slot ? "Vẫn Tạm dừng vì hết chỗ" : "";
}

// Chế độ trước và sau, ví dụ "Tạm dừng, trước đây Bật cảnh báo → Chạy thử".
export function modeChangeText({ mode_before, mode_after, mode_remembered }: RuleChange): string {
  if (!mode_before) return `Luật mới → ${modeLabels[mode_after]}`;
  const before = modeLabels[mode_before] + (mode_remembered ? `, trước đây ${modeLabels[mode_remembered]}` : "");
  return mode_before === mode_after ? `Giữ ${before}` : `${before} → ${modeLabels[mode_after]}`;
}

// Đoạn luật đã nghỉ được xử lý thế nào khi nó chạy lại; rỗng khi luật không chạy lại.
export function restText({ mode_before, mode_after, rest_skipped }: RuleChange): string {
  if (mode_before !== "paused" || !isRunning(mode_after)) return "";
  return rest_skipped ? "Đoạn đã nghỉ được bỏ qua" : "Đoạn đã nghỉ chờ người quyết có quét bù không";
}

// Các luật thuộc một loại thay đổi, luật cần chú ý đứng đầu. sort của JavaScript giữ thứ tự của các phần tử bằng nhau, nên
// trong mỗi nửa vẫn là thứ tự lấy chỗ của gói.
export function changesOf(changes: RuleChange[], kind: RuleChange["kind"]): RuleChange[] {
  return changes.filter((change) => change.kind === kind)
    .sort((a, b) => Number(changeWarning(b) !== "") - Number(changeWarning(a) !== ""));
}

// Câu tóm tắt của bản xem trước: "Thêm 200 luật: 50 Chạy thử, 150 Nháp vì hết chỗ. Đổi 0. Bỏ 0."
export function previewSummary(changes: RuleChange[]): string {
  const added = changes.filter(({ kind }) => kind === "added");
  const tallies = new Map<string, number>(); // Số luật thêm theo chế độ sau khi áp dụng, tách riêng luật hết chỗ.
  // Xếp theo chế độ chứ không theo thứ tự gặp, để câu luôn nói phần chạy được trước.
  for (const after of ["trial", "alert", "draft", "paused"] satisfies Rule["mode"][]) {
    for (const { mode_after, no_slot } of added) {
      if (mode_after !== after) continue;
      const label = modeLabels[after] + (no_slot ? " vì hết chỗ" : "");
      tallies.set(label, (tallies.get(label) ?? 0) + 1);
    }
  }
  const parts = [...tallies].map(([label, total]) => `${number.format(total)} ${label}`).join(", ");
  const total = (kind: RuleChange["kind"]) => number.format(changes.filter((change) => change.kind === kind).length);
  return `Thêm ${number.format(added.length)} luật${parts && `: ${parts}`}. Đổi ${total("changed")}. Bỏ ${total("dropped")}.`;
}

// Phiên bản nhỏ hơn sẽ rời kho cùng lượt áp dụng; rỗng khi không có.
export function dropsText(versions: string[]): string {
  return versions.length ? `${versions.join(", ")} đang chờ cũng sẽ rời kho.` : "";
}

// Câu cho mã của bộ đọc rules.json và bộ kiểm nội dung luật (06.16 mục 18; internal/detectionengine/rulesfile.go và
// content.go). Phần detail của server đứng sau câu.
const problemTexts: Readonly<Record<string, string>> = {
  RULES_FILE_INVALID: "Tệp luật trong gói bị hỏng hoặc sai khuôn",
  RULES_FORMAT_UNSUPPORTED: "Gói viết theo khuôn mà bản EDR Server này không đọc được",
  RULES_EMPTY: "Gói không có luật nào",
  RULES_TOO_MANY: "Gói có quá nhiều luật",
  KEY_INVALID: "Thiếu mã luật hoặc mã sai khuôn",
  KEY_DUPLICATE: "Mã luật đã có ở một luật đứng trước",
  FIELD_UNKNOWN: "Có trường mà bản EDR Server này không biết",
  FIELD_DUPLICATE: "Một trường viết hai lần",
  FIELD_TYPE: "Giá trị sai kiểu",
  REQUIRED: "Thiếu giá trị bắt buộc",
  TOO_LONG: "Quá dài",
  INVALID: "Có ký tự hoặc định dạng không dùng được",
  OUT_OF_RANGE: "Số nằm ngoài khoảng cho phép",
  NOT_ALLOWED: "Trường không dùng cho loại luật này",
  TOO_FREQUENT: "Luật đếm phải chạy cách nhau từ 5 giây",
  TOO_MANY: "Quá nhiều phần tử",
  DUPLICATE: "Một phần tử ghi hai lần",
  UNKNOWN_FIELD: "Có trường không dùng được trong câu truy vấn",
  MUST_BE_COUNT_FIELD: "Luật đếm chỉ gộp theo trường đứng sau by",
};

// Một chỗ sai thành một câu. Lỗi của câu truy vấn mang mã của bộ phân tích truy vấn, có mã trùng tên với mã của tệp
// (FIELD_UNKNOWN), nên nhận ra bằng vị trí ở detail trước rồi mới tra bảng. Mã lạ, tức server mới hơn trang, thì hiện
// chính mã đó.
export function ruleProblemText({ code, detail }: Pick<RuleProblem, "code" | "detail">): string {
  if (/^(luật thứ \d+, )?query, ký tự \d+: /.test(detail)) return `Câu truy vấn sai: ${detail.replace("query, ", "")}`;
  const text = Object.hasOwn(problemTexts, code) ? problemTexts[code] : `Lỗi ${code}`;
  return detail ? `${text}: ${detail}` : text;
}

const maxListedProblems = 100; // Trần số dòng của server: contract.MaxPackageProblems.

// Câu nhắc danh sách luật sai đã bị cắt; rỗng khi nó đủ. Một luật có thể chiếm nhiều dòng, nên đủ 100 dòng cũng coi là bị
// cắt dù số luật sai nhỏ hơn.
export function truncatedText(problems: RuleProblem[], problemCount: number): string {
  return problems.length >= maxListedProblems || problems.length < problemCount ? "Danh sách chỉ hiện các lỗi đầu tiên." : "";
}

// Lời cho các mã từ chối riêng của gói luật (06.16 mục 25).
const refusals: Readonly<Record<string, string>> = {
  RULE_PACKAGE_NOT_FOUND: "Không tìm thấy gói này. Gói có thể đã bị gỡ hoặc vừa được nhập lại.",
  RULE_PACKAGE_CHANGED: "Gói này không còn chờ áp dụng. Xem tình trạng ở thẻ Gói luật.",
  RULE_PACKAGE_PREVIEW_STALE: "Luật đã đổi từ lúc bạn xem. Hãy xem lại rồi áp dụng.",
  RULE_PACKAGE_KEY_REMOVED: "Khoá ký gói này đã bị gỡ khỏi server.",
  RULE_PACKAGE_NOT_NEWER: "Đang dùng phiên bản bằng hoặc mới hơn.",
  RULE_PACKAGE_INVALID: "Bản server này không nhận một luật trong gói. Gỡ gói rồi nhập lại để xem luật nào.",
  RULE_PACKAGE_PREVIEW_BUSY: "Bạn đang có một lượt xem trước khác. Chờ nó xong rồi thử lại.",
};

// Lời báo lỗi của phần gói luật; mã khác dùng câu chung của Console.
export function rulePackageErrorMessage(error: unknown): string {
  if (error instanceof ApiError && Object.hasOwn(refusals, error.code)) return refusals[error.code];
  return apiErrorMessage(error);
}

// true khi không biết server đã áp dụng xong chưa: mất kết nối, quá hạn, hoặc phản hồi không đọc được. Mọi lỗi 4xx là
// server đã trả lời chắc chắn "không".
export function isOutcomeUnknown(error: unknown): boolean {
  return !(error instanceof ApiError) || error.status >= 500;
}
