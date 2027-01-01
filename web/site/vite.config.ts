import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { schedulerIcon } from "../shared/brand/vite.mjs";
import { demoApi } from "../shared/demo/server.mjs";

export default defineConfig(({ mode }) => ({
  resolve: { dedupe: ["react"] },
  plugins: [react(), schedulerIcon, mode === "demo" && demoApi()],
  build: {
    outDir: "../../internal/siteui/dist",
    assetsInlineLimit: (file) => /\.woff2$/.test(file) ? false : undefined,
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    fs: { allow: [".", "../shared"] },
    port: 15174,
    proxy: mode === "demo" ? undefined : {
      "/api": "http://localhost:18081",
    },
  },
}));
