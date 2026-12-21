import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

// build.mjs sets INPUT to one panel's index.html and OUT_DIR to its output folder.
export default defineConfig({
  plugins: [viteSingleFile()],
  build: {
    // No modulepreload polyfill: a panel is one file, and the polyfill holds a fetch.
    modulePreload: { polyfill: false },
    outDir: process.env.OUT_DIR ?? "dist",
    emptyOutDir: false,
    rollupOptions: { input: process.env.INPUT },
  },
});
