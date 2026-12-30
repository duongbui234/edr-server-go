import { useEffect, useId, useRef, useState, type ReactNode, type Ref } from "react";
import { useAuth } from "../auth/auth-provider";
import { FormAlert, FormNotice } from "../components/auth-form";
import { Button } from "../components/ui/button";
import {
  isActive, sizeText, uploadPackageText, uploadPercent, uploadReplySchema, uploadResultText, type PackageStore, type PackageUpload,
} from "./contracts";
import { fileProblem, sendPackage, uploadErrorText } from "./upload";

const day = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric" });
const time = new Intl.DateTimeFormat("vi-VN", { hour: "2-digit", minute: "2-digit" });

// Lượt mà chính tab này đang gửi.
type Running = {
  file: File; // Tệp người dùng chọn, còn giữ để gửi tiếp.
  upload: PackageUpload; // Lượt theo câu trả lời gần nhất của server.
  stopped: boolean; // Đã thôi tự gửi lại; chờ người dùng bấm Gửi tiếp.
};

// Phần nhập gói của trang (06.20 mục 12), chỉ vẽ cho Administrator: nút Nhập gói, tiến độ của lượt đang gửi, và lượt
// đang dở mà tab này không giữ tệp (trang vừa tải lại, hoặc do người khác mở).
//
// - store:   kho vừa đọc; lượt đang dở nằm ở store.uploads.
// - reload:  đọc lại kho, sau khi một lượt kết thúc hoặc khi có người khác vừa mở lượt.
// - onBusy:  báo tab này đang gửi hay không, để trang thôi tự đọc lại kho trong lúc đó.
export function PackageImport({ store, reload, onBusy }: {
  store: PackageStore;
  reload: () => Promise<unknown>;
  onBusy: (busy: boolean) => void;
}) {
  const { request, session } = useAuth();
  const picker = useRef<HTMLInputElement>(null);
  const heading = useRef<HTMLHeadingElement>(null); // Tiêu đề của khối tiến độ, nơi nhận tiêu điểm khi bắt đầu gửi.
  const work = useRef<AbortController | null>(null); // Việc gửi đang chạy; huỷ nó là dừng gửi ngay.
  const [running, setRunning] = useState<Running | null>(null);
  const [cancelling, setCancelling] = useState(false);
  const [failure, setFailure] = useState(""); // Lỗi của thao tác gần nhất.
  const [finished, setFinished] = useState<PackageUpload | null>(null); // Kết quả của lượt vừa xong ở tab này.

  // Rời trang thì dừng gửi. Lượt ở server còn nguyên và hiện thành lượt dở khi quay lại.
  useEffect(() => () => work.current?.abort(), []);
  const sending = running !== null && !running.stopped;
  // Nút vừa bấm (Nhập gói, Chọn tệp, Gửi tiếp) biến mất lúc bắt đầu gửi, nên đưa tiêu điểm tới khối tiến độ. Đóng tab
  // khi đang gửi thì trình duyệt hỏi lại.
  useEffect(() => {
    if (!sending) return;
    heading.current?.focus();
    const ask = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, [sending]);

  const unfinished = running ? undefined : store.uploads.find(isActive);
  const mine = unfinished?.created_by === session?.user_id;

  // Gửi file vào lượt upload tới khi có kết quả, hoặc tới khi thôi tự gửi lại.
  async function send(file: File, upload: PackageUpload) {
    const controller = new AbortController();
    work.current = controller;
    onBusy(true);
    setFailure("");
    setRunning({ file, upload, stopped: false });
    const show = (next: PackageUpload) => setRunning({ file, upload: next, stopped: false });
    try {
      const result = await sendPackage({ request, file, upload, signal: controller.signal, onChange: show });
      await finish(result);
    } catch (error) {
      if (controller.signal.aborted) return; // Người dùng bấm Huỷ hoặc rời trang: nơi đó tự lo phần còn lại.
      setRunning((current) => current && { ...current, stopped: true });
      setFailure(uploadErrorText(error));
    }
  }

  // Thôi giữ lượt ở tab này rồi đọc lại kho. result là kết quả để hiện, null khi chưa biết. Chỗ đang có tiêu điểm biến
  // mất cùng khối tiến độ (nút Huỷ đã mất tiêu điểm từ lúc bị tắt), nên đưa tiêu điểm về tiêu đề trang, trừ khi người
  // dùng đang ở phần khác của trang.
  async function finish(result: PackageUpload | null) {
    const focused = document.activeElement;
    setRunning(null);
    setFinished(result);
    onBusy(false);
    if (!focused || focused === document.body || focused.closest("[data-package-upload]")) {
      document.getElementById("page-heading")?.focus({ preventScroll: true });
    }
    await reload();
  }

  // Người dùng vừa chọn tệp: gửi tiếp lượt dở của mình, hoặc mở lượt mới.
  async function choose(file: File) {
    setFinished(null);
    const problem = fileProblem(file, unfinished);
    setFailure(problem);
    if (problem) return;
    if (unfinished) return send(file, unfinished);
    try {
      const reply = await request<unknown>("/package-uploads", { method: "POST", body: { file_name: file.name, size_bytes: file.size } });
      await send(file, uploadReplySchema.parse(reply).upload);
    } catch (error) {
      setFailure(uploadErrorText(error));
      await reload(); // Có thể vừa có người mở lượt khác; đọc lại để hiện nó.
    }
  }

  // Huỷ lượt đang gửi hay đang dở. Server không cho huỷ khi đã bắt đầu kiểm.
  async function cancel(upload: PackageUpload) {
    setCancelling(true);
    setFailure("");
    work.current?.abort();
    try {
      await finish(uploadReplySchema.parse(await request<unknown>(`/package-uploads/${upload.id}/cancel`, { method: "POST" })).upload);
    } catch (error) {
      setFailure(uploadErrorText(error));
      await finish(null); // Đọc lại từ server: lượt có thể đang được kiểm, đã xong, hoặc vẫn dở.
    }
    setCancelling(false);
  }

  const shown = running?.upload ?? unfinished;
  const pick = () => picker.current?.click();
  return <div className="grid justify-items-start gap-3" data-package-upload="">
    {/* Ô chọn tệp thật bị ẩn; nút mở nó. Xoá giá trị sau mỗi lần để chọn lại đúng tệp đó vẫn có sự kiện. */}
    <input ref={picker} type="file" accept=".edrpkg" hidden onChange={(event) => {
      const file = event.target.files?.[0];
      event.target.value = "";
      if (file) void choose(file);
    }} />
    {!shown && <Button onClick={pick}>Nhập gói</Button>}
    {shown && <UploadPanel upload={shown} title={`${running ? "Đang nhập" : "Lượt nhập"} ${shown.file_name}`} heading={heading}>
      {running
        ? !running.stopped && shown.state === "receiving" && <p className="text-sm text-muted-foreground">
          Giữ trang này mở tới khi gửi xong. Rời trang thì lượt dừng lại và gửi tiếp được sau.
        </p>
        : <UnfinishedText upload={shown} mine={mine} />}
      <div className="flex flex-wrap gap-2">
        {running?.stopped && <Button onClick={() => void send(running.file, running.upload)}>Gửi tiếp</Button>}
        {!running && mine && shown.state === "receiving" && <Button onClick={pick}>Chọn tệp để gửi tiếp</Button>}
        {shown.state === "receiving" && <Button variant="outline" disabled={cancelling} onClick={() => void cancel(shown)}>
          {cancelling ? "Đang huỷ…" : "Huỷ"}
        </Button>}
      </div>
    </UploadPanel>}
    {/* Vùng này luôn có trên trang, để trình đọc màn hình đọc được khi chữ bên trong đổi; tiến độ từng phần trăm thì không đọc. */}
    <p role="status" className="sr-only">{sending ? (running.upload.state === "verifying" ? "Server đang kiểm gói." : "Đang gửi gói.") : ""}</p>
    {failure && <FormAlert>{failure}</FormAlert>}
    {finished && <UploadResult upload={finished} serverVersion={store.server_version} />}
  </div>;
}

// Khung của lượt chưa kết thúc: thông tin gói khi đã biết, rồi thanh tiến độ theo byte.
//
// - title:    tiêu đề khung, có tên tệp.
// - heading:  ref tới tiêu đề, để bên gọi đưa tiêu điểm vào.
// - children: phần khác nhau giữa lượt đang gửi và lượt dở.
function UploadPanel({ upload, title, heading, children }: {
  upload: PackageUpload;
  title: string;
  heading: Ref<HTMLHeadingElement>;
  children: ReactNode;
}) {
  const headingId = useId();
  const percent = uploadPercent(upload);
  const known = upload.kind !== ""; // Server đã kiểm chữ ký số và đọc được gói.
  return <section aria-labelledby={headingId} className="grid w-full max-w-3xl gap-3 rounded-lg border border-border bg-card p-4">
    <h2 id={headingId} ref={heading} tabIndex={-1} className="font-semibold wrap-anywhere">{title}</h2>
    {known && <p className="text-sm">
      {uploadPackageText(upload)}{upload.released_at && `, phát hành ${day.format(new Date(upload.released_at))}`}, {upload.file_count} tệp, {sizeText(upload.size_bytes)}
    </p>}
    <div className="flex items-center gap-3 text-sm">
      <div role="progressbar" aria-label="Tiến độ gửi gói" aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}
        className="h-2 flex-1 overflow-hidden rounded-full bg-border">
        <div className="h-full bg-primary" style={{ width: `${percent}%` }} />
      </div>
      <span className="tabular-nums">{upload.state === "verifying" ? "Đang kiểm" : `${percent}%`}</span>
    </div>
    {children}
  </section>;
}

// Câu về lượt mà tab này không giữ tệp: ai mở, từ lúc nào, và làm gì tiếp.
function UnfinishedText({ upload, mine }: { upload: PackageUpload; mine: boolean }) {
  if (upload.state === "verifying") return <p className="text-sm">Server đã nhận đủ và đang kiểm gói.</p>;
  const since = upload.created_at ? ` lúc ${time.format(new Date(upload.created_at))}` : "";
  return <p className="text-sm">
    Còn dở ở {uploadPercent(upload)}%, do {mine ? "bạn" : upload.created_by_name} bắt đầu{since}.
    {mine && " Chọn lại đúng tệp để gửi tiếp."}
  </p>;
}

// Kết quả của lượt vừa xong ở tab này. Bị từ chối là lỗi; vào kho, đã có sẵn hay đã huỷ là thông báo thường.
function UploadResult({ upload, serverVersion }: { upload: PackageUpload; serverVersion: string }) {
  const name = uploadPackageText(upload) || upload.file_name;
  const text = `${name}: ${uploadResultText(upload, serverVersion)}`;
  return upload.state === "failed" ? <FormAlert>{text}</FormAlert> : <FormNotice>{text}</FormNotice>;
}
