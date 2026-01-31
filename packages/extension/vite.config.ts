import { defineConfig } from "vite";
import { resolve } from "node:path";
import { mkdirSync, copyFileSync } from "node:fs";

const rootDir = resolve(__dirname, "src");

function copyStatic(target: string) {
  return {
    name: "copy-static",
    closeBundle() {
      const outDir = resolve(__dirname, "dist", target);
      mkdirSync(outDir, { recursive: true });
      const manifest = resolve(__dirname, "public", `manifest.${target}.json`);
      copyFileSync(manifest, resolve(outDir, "manifest.json"));
      const iconsDir = resolve(__dirname, "public", "icons");
      mkdirSync(resolve(outDir, "icons"), { recursive: true });
      copyFileSync(resolve(iconsDir, "icon.svg"), resolve(outDir, "icons", "icon.svg"));
    }
  };
}

export default defineConfig(() => {
  const target = process.env.TARGET ?? "chrome";

  return {
    root: rootDir,
    build: {
      outDir: resolve(__dirname, "dist", target),
      emptyOutDir: false,
      rollupOptions: {
        input: {
          background: resolve(rootDir, "background", "index.ts"),
          content: resolve(rootDir, "content", "index.ts"),
          popup: resolve(rootDir, "popup", "index.html"),
          options: resolve(rootDir, "options", "index.html")
        },
        output: {
          entryFileNames: "[name].js",
          chunkFileNames: "chunks/[name]-[hash].js",
          assetFileNames: "assets/[name]-[hash][extname]"
        }
      }
    },
    plugins: [copyStatic(target)]
  };
});
