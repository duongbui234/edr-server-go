import { readFileSync } from "node:fs";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig(({ command }) => {
  const target = process.env.EDR_CONSOLE_API_ORIGIN;
  const cert = process.env.EDR_CONSOLE_TLS_CERT;
  const key = process.env.EDR_CONSOLE_TLS_KEY;
  const dev = command === "serve";
  if (dev && Boolean(cert) !== Boolean(key)) {
    throw new Error("Cần đặt cả EDR_CONSOLE_TLS_CERT và EDR_CONSOLE_TLS_KEY.");
  }

  return {
    plugins: [react(), tailwindcss()],
    server: {
      https: dev && cert && key ? { cert: readFileSync(cert), key: readFileSync(key) } : undefined,
      // Chuyển tiếp /api tới Gateway lab và giữ Origin gốc để Gateway kiểm tra.
      proxy: dev && target ? { "/api": { target, changeOrigin: true } } : undefined,
    },
  };
});
