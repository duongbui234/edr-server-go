import { describe, expect, it, vi } from "vitest";
import { ApiError, type ApiOptions, type ApiRequest } from "../api";
import { packagePartBytes, type PackageUpload } from "./contracts";
import { fileProblem, retryDelays, sendPackage, uploadErrorText } from "./upload";

// Lượt mới mở cho một tệp hai phần rưỡi; phần khác biệt đưa vào change.
const size = packagePartBytes * 2.5;
const upload = (change: Partial<PackageUpload> = {}): PackageUpload => ({
  id: "0b9b8f0e-3a55-4d4e-9d0a-6f1d3f6a7c11", file_name: "agent-1.1.0.edrpkg", size_bytes: size, received_bytes: 0, state: "receiving",
  kind: "", name: "", version: "", released_at: null, file_count: 0, already_stored: false, signatures_added: false,
  error_code: "", error_detail: "", created_by: "u", created_by_name: "quan-tri", created_at: null, updated_at: null, ...change,
});

// Một câu trả lời của server giả: trả lượt, hoặc ném lỗi như lớp gọi API.
type Answer = () => PackageUpload;

// Chạy sendPackage với server giả trả lời theo answers, mỗi yêu cầu một câu; hết danh sách thì dùng câu cuối. Trả kèm các
// yêu cầu đã gửi, các lần chờ và các lần báo tiến độ. controller là nút Huỷ.
function run(answers: Answer[], controller = new AbortController()) {
  const calls: string[] = [], waits: number[] = [], seen: PackageUpload[] = [];
  const request = (async (path: string, options: ApiOptions = {}) => {
    const answer = answers[Math.min(calls.length, answers.length - 1)];
    calls.push(`${options.method ?? "GET"} ${path.split("/").slice(3).join("/")} ${options.file?.content.size ?? 0}`);
    return { upload: answer() };
  }) as ApiRequest;
  const result = sendPackage({
    request, file: new Blob([new Uint8Array(size)]), upload: upload(), signal: controller.signal, onChange: (next) => seen.push(next),
    wait: async (ms) => { controller.signal.throwIfAborted(); waits.push(ms); },
  });
  return { result, calls, waits, seen };
}

const fails = (error: unknown): Answer => () => { throw error; };
const received = (bytes: number, change: Partial<PackageUpload> = {}): Answer => () => upload({ received_bytes: bytes, ...change });
const conflict = (code: string, receivedBytes?: number) =>
  new ApiError(409, code, {}, undefined, [], [], 0, {}, [], [], undefined, receivedBytes);

describe("gửi gói theo phần", () => {
  it("gửi từng phần đúng chỗ, hỏi lại trong lúc server kiểm, rồi trả kết quả", async () => {
    const { result, calls, waits, seen } = run([
      received(packagePartBytes), received(packagePartBytes * 2), received(size, { state: "verifying" }),
      received(size, { state: "verifying" }), received(size, { state: "done" }),
    ]);
    expect((await result).state).toBe("done");
    expect(calls).toEqual([
      `PUT content?offset=0 ${packagePartBytes}`, `PUT content?offset=${packagePartBytes} ${packagePartBytes}`,
      `PUT content?offset=${packagePartBytes * 2} ${packagePartBytes / 2}`, "GET  0", "GET  0",
    ]);
    expect(waits).toEqual([1_000, 1_000]); // Chỉ chờ trước mỗi lần hỏi.
    expect(seen.map(({ received_bytes }) => received_bytes)).toEqual([packagePartBytes, packagePartBytes * 2, size, size, size]);
  });

  it("gói bị từ chối ngay phần đầu là kết quả, không gửi nốt", async () => {
    const { result, calls } = run([received(0, { state: "failed", error_code: "PACKAGE_SIGNATURE" })]);
    expect((await result).error_code).toBe("PACKAGE_SIGNATURE");
    expect(calls).toHaveLength(1);
  });

  it("mất mạng, 429 và 503 thì chờ rồi gửi lại đúng phần đó; đếm lại từ đầu sau mỗi lần được", async () => {
    const { result, calls, waits } = run([
      fails(new TypeError("Failed to fetch")), fails(new ApiError(429, "RATE_LIMITED")), received(packagePartBytes),
      fails(new ApiError(503, "TEMPORARILY_UNAVAILABLE")), received(size, { state: "done" }),
    ]);
    await result;
    expect(waits).toEqual([1_000, 2_000, 1_000]);
    expect(calls.map((call) => call.split(" ")[1])).toEqual([
      "content?offset=0", "content?offset=0", "content?offset=0", `content?offset=${packagePartBytes}`, `content?offset=${packagePartBytes}`,
    ]);
  });

  it("thử đủ số lần mà vẫn mất mạng thì ném lỗi để trang hiện nút Gửi tiếp", async () => {
    const offline = new TypeError("Failed to fetch");
    const { result, calls, waits } = run([fails(offline)]);
    await expect(result).rejects.toBe(offline);
    expect(waits).toEqual(retryDelays.map((seconds) => seconds * 1_000));
    expect(calls).toHaveLength(retryDelays.length + 1);
  });

  it("server nhận tới chỗ khác thì gửi tiếp từ chỗ đó", async () => {
    const { result, calls, waits } = run([
      fails(conflict("PACKAGE_UPLOAD_OFFSET", packagePartBytes * 2)), received(size, { state: "done" }),
    ]);
    await result;
    expect(calls[1]).toBe(`PUT content?offset=${packagePartBytes * 2} ${packagePartBytes / 2}`);
    expect(waits).toEqual([]);
  });

  // Server nói lệch chỗ mà lại đưa đúng chỗ vừa gửi thì gửi lại mãi cũng vậy: phải dừng, không quay vòng.
  it("server báo lệch chỗ nhưng nêu đúng chỗ vừa gửi thì dừng", async () => {
    const { result, calls } = run([fails(conflict("PACKAGE_UPLOAD_OFFSET", 0))]);
    await expect(result).rejects.toMatchObject({ code: "PACKAGE_UPLOAD_OFFSET" });
    expect(calls).toHaveLength(1);
  });

  it("người khác huỷ lượt thì đọc lại lượt để biết vì sao", async () => {
    const { result, calls } = run([fails(conflict("PACKAGE_UPLOAD_CLOSED")), received(0, { state: "cancelled" })]);
    expect((await result).state).toBe("cancelled");
    expect(calls[1]).toBe("GET  0");
  });

  it.each([[403, "FORBIDDEN"], [409, "PACKAGE_STORE_FULL"], [401, "SESSION_REQUIRED"]])("lỗi %i %s thì dừng ngay, không tự gửi lại", async (status, code) => {
    const { result, waits } = run([fails(new ApiError(status, code))]);
    await expect(result).rejects.toMatchObject({ code });
    expect(waits).toEqual([]);
  });

  it("bấm Huỷ giữa lúc gửi thì thôi ngay, không chờ gửi lại", async () => {
    const controller = new AbortController();
    const { result, calls, waits } = run([() => { controller.abort(); throw new TypeError("aborted"); }], controller);
    await expect(result).rejects.toMatchObject({ name: "AbortError" });
    expect(calls).toHaveLength(1);
    expect(waits).toEqual([]);
  });

  it("bấm Huỷ trong lúc đang chờ gửi lại thì hàm chờ thật cũng dừng ngay", async () => {
    vi.useFakeTimers();
    try {
      const controller = new AbortController();
      const result = sendPackage({
        request: (async () => { throw new TypeError("Failed to fetch"); }) as ApiRequest,
        file: new Blob([new Uint8Array(size)]), upload: upload(), signal: controller.signal, onChange: () => undefined,
      });
      const stopped = expect(result).rejects.toMatchObject({ name: "AbortError" });
      await vi.advanceTimersByTimeAsync(500);
      controller.abort();
      await stopped;
      expect(vi.getTimerCount()).toBe(0);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("kiểm tệp trước khi gửi", () => {
  // Tệp giả chỉ có tên và cỡ: tạo tệp 1 GB thật chỉ để đo cỡ là phí.
  const file = (name: string, bytes: number) => ({ name, size: bytes }) as File;

  it("tệp rỗng, quá cỡ hay tên quá dài bị chặn ở trình duyệt", () => {
    expect(fileProblem(file("a.edrpkg", 0))).toBe("Tệp rỗng.");
    expect(fileProblem(file("a.edrpkg", 1024 ** 3 + 262_517))).toBe("");
    expect(fileProblem(file("a.edrpkg", 1024 ** 3 + 262_518))).toContain("1 GB");
    expect(fileProblem(file("đ".repeat(256), 1))).toContain("255");
    expect(fileProblem(file("đ".repeat(255), 1))).toBe("");
  });

  it("gửi tiếp chỉ nhận đúng tệp cũ", () => {
    expect(fileProblem(file("agent-1.1.0.edrpkg", size), upload())).toBe("");
    expect(fileProblem(file("agent-1.1.0.edrpkg", size - 1), upload())).toContain("Chọn lại agent-1.1.0.edrpkg (10 MB)");
    expect(fileProblem(file("agent-1.2.0.edrpkg", size), upload())).toContain("huỷ lượt này");
  });
});

it("câu lỗi nói cách đi tiếp, và không hiện câu kỹ thuật của trình duyệt", () => {
  expect(uploadErrorText(new TypeError("Failed to fetch"))).toBe("Chưa gửi được tới EDR Server. Kiểm tra mạng rồi thử lại; phần đã gửi vẫn còn.");
  expect(uploadErrorText(conflict("PACKAGE_UPLOAD_ACTIVE"))).toContain("Đang có một lượt nhập gói khác");
  expect(uploadErrorText(new ApiError(403, "FORBIDDEN"))).toContain("phạm vi toàn bộ nhóm");
  expect(uploadErrorText(conflict("PACKAGE_STORE_FULL"))).toContain("Kho gói không đủ chỗ trống");
});
