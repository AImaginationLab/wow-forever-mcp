import { defineConfig } from "vite";

// The panel harness (npm run harness) serves dev/ on localhost only. It may
// read ui/ (the fixtures) and the built panels; paths are relative to dev/.
export default defineConfig({
  server: {
    host: "127.0.0.1",
    fs: { allow: ["..", "../../internal/ui/panels"] },
  },
});
