import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

export default defineConfig({
  plugins: [viteSingleFile()],
  build: {
    // No modulepreload polyfill: a panel is one file, and the polyfill holds a fetch.
    modulePreload: { polyfill: false },
    emptyOutDir: false,
  },
});
