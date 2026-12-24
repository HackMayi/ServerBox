import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import { fileURLToPath, URL } from "node:url";
export default defineConfig({
  root: fileURLToPath(new URL("./frontend", import.meta.url)),
  plugins: [vue()],
  base: "./",
  resolve: {
    alias: [
      // Monaco 0.58 embeds DOMPurify, so an npm override alone leaves vulnerable code bundled.
      {
        find: /^\.\/dompurify\/dompurify\.js$/,
        replacement: fileURLToPath(
          new URL("./node_modules/dompurify/dist/purify.es.mjs", import.meta.url),
        ),
      },
    ],
  },
  build: {
    outDir: fileURLToPath(new URL("./dist", import.meta.url)),
    emptyOutDir: true,
  },
});
