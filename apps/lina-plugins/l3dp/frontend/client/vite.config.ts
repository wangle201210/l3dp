// Build the standalone customer app with the same Vue/Ant toolchain installed by LinaPro.
import { fileURLToPath } from "node:url";

import vue from "@vitejs/plugin-vue";
import { defineConfig } from "vite";

export default defineConfig({
  root: fileURLToPath(new URL(".", import.meta.url)),
  base: "./",
  plugins: [vue()],
  resolve: { dedupe: ["vue"] },
  build: {
    outDir: "../public/client",
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    host: "127.0.0.1",
    port: 15668,
    strictPort: true,
    proxy: {
      "/api": "http://127.0.0.1:19120",
      "/x": "http://127.0.0.1:19120",
    },
  },
});
