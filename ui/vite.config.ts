import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

// build.mjs sets INPUT to one panel's index.html and OUT_DIR to its output folder.
export default defineConfig({
  plugins: [viteSingleFile()],
  build: {
    outDir: process.env.OUT_DIR ?? "dist",
    emptyOutDir: false,
    rollupOptions: { input: process.env.INPUT },
  },
});
