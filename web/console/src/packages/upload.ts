import { ApiError, apiErrorMessage, type ApiRequest } from "../api";
import { maxPackageFileBytes, packagePartBytes, sizeText, uploadReplySchema, type PackageUpload } from "./contracts";

// Gửi gói lên server theo phần (06.20 mục 6.1 và 12). Không có React ở đây, để thử được mà không cần trang.

// Chờ bao lâu trước mỗi lần tự gửi lại, tính bằng giây. Tổng hơn 60 giây: đủ để API Gateway nhả một phần bị đứt giữa
// chừng (30 giây) và để một dịch vụ khởi động lại.
export const retryDelays = [1, 2, 4, 8, 16, 30];

// Bao lâu hỏi lại một lần trong lúc server kiểm mã băm.
const verifyPollMs = 1_000;

// Chờ ms mili giây; bị huỷ giữa chừng thì ném lý do huỷ.
export function pause(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const stop = () => { clearTimeout(timer); reject(signal.reason); };
    const timer = setTimeout(() => { signal.removeEventListener("abort", stop); resolve(); }, ms);
    signal.addEventListener("abort", stop, { once: true });
  });
}

// Lỗi mà gửi lại đúng phần đó có thể qua: mất mạng (fetch ném TypeError), server bận, hoặc dịch vụ đang dừng.
function mayRetry(error: unknown): boolean {
  return error instanceof ApiError ? error.status === 429 || error.status === 503 : error instanceof TypeError;
}

// Gửi nốt các phần của file cho lượt upload rồi chờ server kiểm xong. Trả lượt khi đã kết thúc: gói bị từ chối cũng là
// một kết quả, không phải lỗi. Ném lỗi khi tự gửi lại đủ số lần mà vẫn không được, khi lỗi không đáng gửi lại, hoặc khi
// signal bị huỷ; lượt ở server giữ nguyên nên gọi lại hàm này là gửi tiếp được.
//
// - request:  gọi API với phiên hiện tại.
// - file:     tệp người dùng chọn, đúng tệp đã mở lượt.
// - upload:   lượt, với chỗ server đã nhận tới.
// - signal:   dừng gửi, khi người dùng bấm Huỷ hoặc rời trang.
// - onChange: báo lượt sau mỗi bước, để vẽ tiến độ.
// - wait:     hàm chờ; test thay bằng hàm không chờ thật.
export async function sendPackage({ request, file, upload, signal, onChange, wait = pause }: {
  request: ApiRequest;
  file: Blob;
  upload: PackageUpload;
  signal: AbortSignal;
  onChange: (upload: PackageUpload) => void;
  wait?: typeof pause;
}): Promise<PackageUpload> {
  const path = `/package-uploads/${upload.id}` as const;
  const read = async () => uploadReplySchema.parse(await request<unknown>(path, { signal })).upload;
  let current = upload;
  let failures = 0; // Số lần lỗi liền nhau; thành công một lần là đếm lại.
  while (current.state === "receiving" || current.state === "verifying") {
    try {
      if (current.state === "verifying") {
        await wait(verifyPollMs, signal);
        current = await read();
      } else {
        const at = current.received_bytes;
        const content = file.slice(at, at + packagePartBytes);
        current = uploadReplySchema.parse(await request<unknown>(`${path}/content?offset=${at}`, {
          method: "PUT", file: { content, type: "application/octet-stream" }, signal,
        })).upload;
      }
      failures = 0;
      onChange(current);
    } catch (error) {
      signal.throwIfAborted();
      if (error instanceof ApiError && error.code === "PACKAGE_UPLOAD_OFFSET" && error.receivedBytes !== undefined
        && error.receivedBytes !== current.received_bytes) {
        current = { ...current, received_bytes: error.receivedBytes }; // Server nhận tới chỗ khác: gửi tiếp từ đó.
      } else if (error instanceof ApiError && error.code === "PACKAGE_UPLOAD_CLOSED") {
        current = await read(); // Có người huỷ, hoặc lượt đã xong mà trang chưa biết: lý do nằm ở lượt.
        onChange(current);
      } else if (mayRetry(error) && failures < retryDelays.length) {
        await wait(retryDelays[failures++] * 1_000, signal);
      } else {
        throw error;
      }
    }
  }
  return current;
}

// Vì sao tệp này không gửi được, thấy ngay ở trình duyệt; rỗng khi được.
//   unfinished: lượt đang dở cần đúng tệp cũ; bỏ trống khi mở lượt mới.
export function fileProblem(file: File, unfinished?: PackageUpload): string {
  if (unfinished) {
    return file.name === unfinished.file_name && file.size === unfinished.size_bytes ? ""
      : `Tệp vừa chọn không phải tệp đang gửi dở. Chọn lại ${unfinished.file_name} (${sizeText(unfinished.size_bytes)}), hoặc huỷ lượt này.`;
  }
  if (file.size === 0) return "Tệp rỗng.";
  if (file.size > maxPackageFileBytes) return "Tệp vượt cỡ lớn nhất của gói cập nhật (1 GB).";
  return [...file.name].length > 255 ? "Tên tệp dài quá 255 ký tự." : "";
}

// Câu lỗi khi mở lượt, gửi hoặc huỷ không được. Lượt ở server vẫn còn, nên câu nói cách đi tiếp.
export function uploadErrorText(error: unknown): string {
  if (!(error instanceof ApiError) || error.status === 429 || error.status >= 500) {
    return "Chưa gửi được tới EDR Server. Kiểm tra mạng rồi thử lại; phần đã gửi vẫn còn.";
  }
  switch (error.code) {
    case "PACKAGE_UPLOAD_ACTIVE": return "Đang có một lượt nhập gói khác. Chờ nó xong hoặc huỷ nó trước.";
    case "PACKAGE_UPLOAD_CLOSED": return "Lượt này đã kết thúc hoặc đang được kiểm nên không huỷ được.";
    case "PACKAGE_STORE_FULL": return "Kho gói không đủ chỗ trống. Dọn đĩa trên máy chủ rồi gửi tiếp; phần đã gửi vẫn còn.";
    case "PACKAGE_TOO_LARGE": return "Tệp vượt cỡ lớn nhất của gói cập nhật (1 GB).";
    case "FORBIDDEN": return "Chỉ Administrator có phạm vi toàn bộ nhóm nhập được gói, và chỉ người bắt đầu lượt gửi tiếp được.";
    default: return apiErrorMessage(error);
  }
}
