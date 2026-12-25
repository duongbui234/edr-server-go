import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router";
import { App } from "./app";
import { AuthProvider } from "./auth/auth-provider";
import "./styles.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    {/* useTransitions={false}: địa chỉ đổi thì trang vẽ lại ngay. Mặc định router hoãn lần vẽ này, trong lúc đó
        thanh địa chỉ đã mới còn bộ lọc trang đang đọc vẫn cũ, nên ô đổi tiếp theo đè mất lựa chọn trước và chữ
        vừa gõ bị xoá. */}
    <BrowserRouter useTransitions={false}>
      <AuthProvider>
        <App />
      </AuthProvider>
    </BrowserRouter>
  </StrictMode>,
);
