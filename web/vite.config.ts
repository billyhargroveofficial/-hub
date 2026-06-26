import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const hubProxyTarget = process.env.VITE_HUB_PROXY_TARGET || "http://127.0.0.1:47880";

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/api": {
        target: hubProxyTarget,
        changeOrigin: true,
        secure: false,
      },
      "/downloads": {
        target: hubProxyTarget,
        changeOrigin: true,
        secure: false,
      },
      "/healthz": {
        target: hubProxyTarget,
        changeOrigin: true,
        secure: false,
      },
    },
  },
});
