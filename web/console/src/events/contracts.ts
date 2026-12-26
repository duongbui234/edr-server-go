import { z } from "zod";
import { ApiError, apiErrorMessage } from "../api";
import { phase2EventClasses } from "./class-labels";

// Phần chiếu công khai theo 06.23. Chỉ tuyến chi tiết có JSON đã lọc.
const utc = z.iso.datetime();
// ID logic của sự kiện (06.4 mục 2): 64 ký tự hex thường. Kiểm cả ID lấy từ
// URL trước khi gọi tuyến chi tiết.
export const eventIDSchema = z.string().regex(/^[0-9a-f]{64}$/);
// Một dòng sự kiện công khai, cùng khuôn cho danh sách, chi tiết và sự kiện của cảnh báo.
export const eventItemSchema = z.object({
  event_id: eventIDSchema, // Khoá của tuyến chi tiết.
  agent_id: z.uuid(), // Bản cài gửi sự kiện.
  hostname: z.string(), // Tên máy lúc sự kiện phát sinh; có thể rỗng.
  class_uid: z.number().int().positive(), // Loại OCSF, đổi nhãn bằng eventClasses.
  status_id: z.number().int().nonnegative(), // Kết quả OCSF, đổi nhãn bằng eventStatuses.
  ocsf_version: z.string(), // Phiên bản OCSF của bản ghi.
  time: utc, // Giờ phát sinh, theo đồng hồ máy cài Agent (có thể lệch).
  received_at: utc, // Giờ Agent Gateway nhận lô, theo đồng hồ server.
  ingest_time: utc, // Giờ Event sink ghi kho lần đầu, theo đồng hồ server.
});
// Phản hồi của GET /api/v1/events: một trang và cursor trang sau (null ở trang cuối).
export const eventListSchema = z.object({ items: z.array(eventItemSchema), next_cursor: z.string().min(1).nullable() });
// Bảng đếm của câu "stats count by".
const eventCountsSchema = z.object({
  field: z.string(), // Trường sau by.
  items: z.array(z.object({ value: z.string(), count: z.number().int().positive() })), // Nhiều nhất trước.
  total_groups: z.number().int().nonnegative(), // Số nhóm đạt ngưỡng, có thể nhiều hơn số dòng của items.
  total_events: z.number().int().nonnegative(), // Số sự kiện khớp điều kiện.
  missing: z.number().int().nonnegative(), // Sự kiện khớp mà không có trường này.
  from: utc, // Khoảng đã đếm, kể cả khi server chọn mặc định.
  to: utc,
});
export type EventCounts = z.infer<typeof eventCountsSchema>;
// Phản hồi của POST /api/v1/events/search (LLD 9.9 mục 10): một trang sự kiện, hoặc bảng đếm khi câu có stats.
export const eventSearchSchema = z.union([
  z.object({ page: z.object({
    items: z.array(eventItemSchema),
    next_cursor: z.string().min(1).nullable(), // null khi đã tìm hết khoảng.
    complete: z.boolean(), // false: hết giờ trước khi tìm hết; danh sách rỗng khi đó không có nghĩa là không có.
    searched_to: utc, // Đã tìm từ cận trên về tới giờ này.
  }) }),
  z.object({ counts: eventCountsSchema }),
]);
// Phản hồi của GET /api/v1/events/{event_id}: dòng sự kiện kèm OCSF đã chiếu theo danh sách trường và các
// luật đã khớp.
export const eventDetailSchema = eventItemSchema.extend({
  ocsf: z.record(z.string(), z.json()),
  matched_rules: z.array(z.object({
    rule_id: z.uuid(),
    rule_name: z.string(), // Tên hiện tại của luật.
    rule_version: z.number().int().positive(), // Phiên bản lúc khớp.
    alert_id: z.string().regex(/^[0-9a-f]{64}$/).nullable(), // null khi luật đang Chạy thử.
    matched_at: utc,
  })).nullable(), // null: lần này không đọc được; rỗng: không luật nào khớp.
});
// Kiểu TypeScript của một dòng sự kiện đã kiểm.
export type EventItem = z.infer<typeof eventItemSchema>;

// Tên loại cho cột Loại và bộ lọc. Ticket 17/18 chỉ bổ sung mã mới,
// không ghi đè Xác thực của KT-05.
export const eventClasses: Readonly<Record<number, string>> = { 3002: "Xác thực", ...phase2EventClasses };
// Nhãn của status_id theo OCSF (0 chưa biết, 1 thành công, 2 thất bại, 99 khác).
export const eventStatuses: Readonly<Record<number, string>> = { 0: "Chưa biết", 1: "Thành công", 2: "Thất bại", 99: "Khác" };

// Kết quả của một dòng sự kiện. Sự kiện tiến trình chỉ thất bại khi chặn ứng dụng không cho chạy (event-normalize.vrl), nên
// nói thẳng điều đó thay cho "Thất bại".
export function eventStatusText({ class_uid, status_id }: Pick<EventItem, "class_uid" | "status_id">): string {
  return class_uid === 1007 && status_id === 2 ? "Đã bị chặn, không chạy" : eventStatuses[status_id] ?? String(status_id);
}

// Mục chặn ứng dụng đã khớp trong JSON của một lần chạy bị chặn (LLD 9.4 mục 8.2); null với sự kiện khác.
const appBlockSchema = z.object({
  kind: z.enum(["file", "sha256"]),
  value: z.string(), // Đường dẫn hoặc mã trong policy.
  attempts: z.number(), // Số lần thử mà sự kiện này kể: Agent gộp các lần thử trong một phút.
});
export function appBlock(ocsf: Record<string, unknown>): z.infer<typeof appBlockSchema> | null {
  return z.object({ edr: z.object({ app_block: appBlockSchema }) }).safeParse(ocsf).data?.edr.app_block ?? null;
}

// Dùng tên tại lúc nhận từ dòng sự kiện. Tên trống có nhãn riêng.
export function eventHostname(hostname: string): string {
  return hostname.trim() || "Chưa biết";
}

// Ngưỡng chậm từ lúc nhận tới lúc ghi kho của lab (LLD 9.1 mục 5.2: chặng
// chờ từ 60 giây là Chậm).
const slowIngestThresholdMs = 60_000;
// Dung sai lệch đồng hồ giữa Agent Gateway (ghi received_at) và Event sink
// (ghi ingest_time); bằng mặc định EDR_EVENT_SEARCH_MAX_CLOCK_SKEW.
const clockSkewMs = 5_000;

// Chỉ báo chậm cho dòng đã ghi. Trừ dung sai giữa hai máy trước khi so
// ngưỡng của lab; khoảng âm không đủ để kết luận bị chậm.
// receivedAt và ingestTime là hai chuỗi UTC của cùng một dòng sự kiện.
export function slowIngest(receivedAt: string, ingestTime: string): boolean {
  return Date.parse(ingestTime) - Date.parse(receivedAt) >= slowIngestThresholdMs + clockSkewMs;
}

// Khoảng tra cứu dài nhất (06.23 mục 3, MaxRange của eventsearchcontract).
const maxRangeDays = 30;

// Đổi giờ nhập địa phương thành UTC. Trả bộ lọc của API; ném lỗi khi giờ
// nhập không hợp lệ, đảo cận hoặc khoảng có hai cận vượt 30 ngày.
// Tham số lấy từ ô lọc trên trang Sự kiện:
// - query: câu truy vấn nguyên văn; toàn khoảng trắng là mọi sự kiện.
// - agentID: UUID bản cài, rỗng là mọi bản cài.
// - groupID: UUID nhóm lúc nhận, gồm cả nhóm con; rỗng là mọi nhóm.
// - classUID: class_uid dạng chuỗi, rỗng là mọi loại.
// - basis: "event" (giờ phát sinh, mặc định của API) hoặc "received" (giờ nhận).
// - from, to: giá trị ô datetime-local ("YYYY-MM-DDTHH:mm", giờ địa phương), rỗng là bỏ cận.
export function eventFilterParams({ query, agentID, groupID, classUID, basis, from, to }: {
  query: string; agentID: string; groupID: string; classUID: string; basis: string; from: string; to: string;
}): URLSearchParams {
  const params = new URLSearchParams();
  if (query.trim()) params.set("q", query); // Câu nằm trên URL để gửi link được.
  if (agentID) params.set("agent_id", agentID);
  if (groupID) params.set("group_id", groupID);
  if (classUID) params.set("class_uid", classUID);
  if (basis === "received") params.set("time_basis", basis);
  const start = from ? Date.parse(from) : undefined;
  const end = to ? Date.parse(to) : undefined;
  if (Number.isNaN(start) || Number.isNaN(end)) throw new Error("Giờ tra cứu không hợp lệ.");
  if (start !== undefined && end !== undefined) {
    if (end <= start) throw new Error("Giờ kết thúc phải sau giờ bắt đầu.");
    if (end - start > maxRangeDays * 24 * 60 * 60 * 1_000) throw new Error(`Khoảng tra cứu tối đa ${maxRangeDays} ngày.`);
  }
  if (start !== undefined) params.set("from", new Date(start).toISOString());
  if (end !== undefined) params.set("to", new Date(end).toISOString());
  return params;
}

// Thân của POST /api/v1/events/search dựng từ URL của trang. Trường trống không gửi, để server chốt mặc định.
// Giá trị URL người dùng tự sửa đi nguyên, để server từ chối thay vì trang lặng lẽ bỏ qua.
export function searchBody(params: URLSearchParams, cursor: string | null): Record<string, unknown> {
  const body: Record<string, unknown> = { query: params.get("q") ?? "" };
  // Nhóm đang mở của bảng đếm. Không có group_value là nhóm "không có trường này"; rỗng là giá trị rỗng.
  const field = params.get("group_field");
  if (field) {
    const value = params.get("group_value");
    body.group = value === null ? { field } : { field, value };
  }
  // group_id là nhóm Máy đang lọc, khác với group ở trên là một dòng của bảng đếm.
  for (const key of ["agent_id", "group_id", "time_basis", "from", "to"]) {
    const value = params.get(key);
    if (value) body[key] = value;
  }
  const classUID = params.get("class_uid");
  if (classUID) body.class_uid = /^[1-9][0-9]*$/.test(classUID) ? Number(classUID) : classUID;
  if (cursor) body.cursor = cursor;
  return body;
}

// Chèn ' để bảng tính không chạy chữ trong ô như công thức, cùng quy tắc với tệp CSV của trang Kiểm toán:
// đầu ô bắt đầu bằng =, +, -, @, tab hoặc xuống dòng; và giữa ô, ngay sau ";", tab hay xuống dòng, vì Excel ở
// máy dùng ";" làm dấu tách cắt dòng tại đó. Giá trị đếm lấy từ máy trạm nên kẻ tấn công điều khiển được.
function csvCell(value: string): string {
  let cell = value.replace(/([;\t\r\n])(?=[" ]*[=+\-@])/g, "$1'");
  if (/^[=+\-@\t\r\n]/.test(cell)) cell = `'${cell}`;
  return /[",;\t\r\n]/.test(cell) ? `"${cell.replaceAll('"', '""')}"` : cell;
}

// Bảng đếm dạng CSV để chép ra ngoài, đúng các dòng của bảng.
export function countsCSV({ field, items }: Pick<EventCounts, "field" | "items">): string {
  const rows = [[field, "Số sự kiện"], ...items.map((item) => [item.value, String(item.count)])];
  return rows.map((row) => row.map(csvCell).join(",")).join("\r\n") + "\r\n";
}

// Vị trí của dấu | đầu tiên nằm ngoài chuỗi "…", hoặc độ dài câu khi không có. Hai dấu nháy liền nhau trong
// chuỗi đổi trạng thái hai lần, nên không cần xử lý riêng.
function stageStart(query: string): number {
  let quoted = false;
  for (let i = 0; i < query.length; i++) {
    if (query[i] === '"') quoted = !quoted;
    else if (query[i] === "|" && !quoted) return i;
  }
  return query.length;
}

// Câu điền vào form luật khi bấm Tạo luật, và câu được lưu khi bấm Lưu: điều kiện người dùng trong ngoặc rồi
// AND với bản cài và loại đang lọc (LLD 9.9 mục 4 và 7). Không có ngoặc thì "A OR B" cộng bộ lọc thành "A OR (B AND X)". Phần stats giữ ở cuối.
// Khoảng giờ không thuộc luật. Trả chuỗi rỗng khi không có gì để điền.
export function ruleQueryFromSearch(params: URLSearchParams): string {
  const query = (params.get("q") ?? "").trim();
  const filters: string[] = [];
  const agentID = params.get("agent_id") ?? "";
  if (z.uuid().safeParse(agentID).success) filters.push(`edr.agent_id=${agentID}`);
  const classUID = params.get("class_uid") ?? "";
  if (/^[1-9][0-9]*$/.test(classUID)) filters.push(`class_uid=${classUID}`);
  if (filters.length === 0) return query;
  const bar = stageStart(query);
  const condition = query.slice(0, bar).trim();
  return [condition && `(${condition})`, ...filters, query.slice(bar)].filter(Boolean).join(" ");
}

// Đường dẫn trang chi tiết một sự kiện, mang theo giờ phát sinh để server chỉ tìm ở đúng giờ đó thay vì cả
// kho. filters là bộ lọc của trang danh sách cần giữ lại để quay về.
export function eventDetailPath(eventID: string, time: string, filters = new URLSearchParams()) {
  const search = new URLSearchParams(filters);
  search.set("time", time);
  return { pathname: `/events/${eventID}`, search: `?${search}` };
}

// Đường dẫn cây tiến trình của một sự kiện, cùng tham số với trang chi tiết.
export function processTreePath(eventID: string, time: string, filters = new URLSearchParams()) {
  const detail = eventDetailPath(eventID, time, filters);
  return { ...detail, pathname: `${detail.pathname}/tree` };
}

// Khoảng thêm vào hai đầu khi mở các sự kiện quanh một cảnh báo (06.19 mục 6.4).
const aroundAlertMs = 15 * 60_000;

// Bộ lọc của trang Sự kiện cho một bản cài quanh một cảnh báo: từ 15 phút trước firstSeen tới 15 phút sau
// lastSeen. Cảnh báo dài hơn giới hạn tra cứu thì giữ phần gần lastSeen.
export function eventsAround(agentID: string, firstSeen: string, lastSeen: string): URLSearchParams {
  const to = Date.parse(lastSeen) + aroundAlertMs;
  const from = Math.max(Date.parse(firstSeen) - aroundAlertMs, to - maxRangeDays * 24 * 60 * 60 * 1_000);
  return new URLSearchParams({ agent_id: agentID, from: new Date(from).toISOString(), to: new Date(to).toISOString() });
}

// Trả giờ địa phương cho ô datetime-local từ cận UTC đã lưu trong URL.
export function filterLocalTime(value: string | null): string {
  if (!value || !utc.safeParse(value).success) return "";
  const time = new Date(value);
  return new Date(time.getTime() - time.getTimezoneOffset() * 60_000).toISOString().slice(0, -1);
}

// Lời nhắn cho từng mã lỗi API của tuyến sự kiện. Các con số khớp giới hạn
// của eventsearchcontract (MaxRange, MaxPage, MaxUserQueries,
// MaxGlobalQueries, QueryTimeout); đổi giới hạn phía backend thì sửa cả ở đây.
const eventErrors: Readonly<Record<string, string>> = {
  EVENT_TIME_RANGE_LIMIT: `Khoảng tra cứu tối đa ${maxRangeDays} ngày. Hãy thu hẹp khoảng giờ.`,
  EVENT_QUERY_INVALID: "Câu truy vấn chưa dùng được. Sửa chỗ được đánh dấu rồi tìm lại.",
  EVENT_TOO_MANY_GROUPS: "Trường này có hơn 20000 giá trị khác nhau. Hãy chọn trường ít giá trị hơn hoặc lọc thêm.",
  EVENT_PAGE_LIMIT: "Mỗi trang tối đa 200 sự kiện.",
  EVENT_USER_QUERY_LIMIT: "Tài khoản đã có hai lượt tra cứu đồng thời. Hãy thử lại sau.",
  EVENT_GLOBAL_QUERY_LIMIT: "Hệ thống đã có tám lượt tra cứu đồng thời. Hãy thử lại sau.",
  EVENT_QUERY_TIMEOUT: "Lượt tra cứu vượt quá 30 giây. Hãy thu hẹp khoảng giờ hoặc chọn thêm loại sự kiện.",
  EVENT_NO_PROCESS: "Sự kiện này không gắn tiến trình nào nên không có cây tiến trình.",
  INVALID_REQUEST: "Bộ lọc tra cứu hoặc mã sự kiện không hợp lệ.",
  NOT_FOUND: "Không tìm thấy sự kiện.",
};

// Ánh xạ mã API sang lời nhắn, giữ quy tắc lỗi phiên và quyền dùng chung.
export function eventErrorMessage(error: unknown): string {
  return error instanceof ApiError ? eventErrors[error.code] ?? apiErrorMessage(error) : apiErrorMessage(error);
}
