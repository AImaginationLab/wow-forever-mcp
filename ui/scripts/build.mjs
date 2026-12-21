// Builds each panel in src/panels/<name>/ into ../internal/ui/panels/<name>.html.
import { readdirSync, existsSync, mkdirSync, mkdtempSync, copyFileSync, statSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { fileURLToPath } from "node:url";
import { build } from "vite";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const panelsDir = join(root, "src", "panels");
const outDir = resolve(root, "..", "internal", "ui", "panels");
const maxBytes = 512 * 1024;

const names = existsSync(panelsDir)
  ? readdirSync(panelsDir, { withFileTypes: true })
      .filter((e) => e.isDirectory() && existsSync(join(panelsDir, e.name, "index.html")))
      .map((e) => e.name)
      .sort()
  : [];

if (names.length === 0) {
  console.log("no panels to build");
  process.exit(0);
}

mkdirSync(outDir, { recursive: true });
for (const name of names) {
  const input = join(panelsDir, name, "index.html");
  const tmp = mkdtempSync(join(tmpdir(), "panel-"));
  try {
    await build({
      root,
      configFile: join(root, "vite.config.ts"),
      logLevel: "warn",
      build: { outDir: tmp, emptyOutDir: false, rollupOptions: { input } },
    });
    // Vite keeps the input's folder layout under outDir.
    const built = join(tmp, "src", "panels", name, "index.html");
    const target = join(outDir, name + ".html");
    copyFileSync(built, target);
    const size = statSync(target).size;
    if (size > maxBytes) {
      throw new Error(name + ".html is " + size + " bytes, over the " + maxBytes + " byte limit");
    }
    console.log("built " + name + ".html (" + size + " bytes)");
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
}
