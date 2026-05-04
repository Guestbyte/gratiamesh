/**
 * Primera línea del fichero `VERSION` en la raíz del paquete (repo).
 *
 * En dev, Vite puede resolver `import.meta.url` a chunks bajo `.vite/deps/`, así que
 * rutas relativas al módulo fallan. Priorizamos `process.cwd()` (`frontend/` → `../VERSION`).
 */
import { existsSync, readFileSync } from "fs";
import { dirname, join } from "path";
import { fileURLToPath } from "url";

export function readSofiaVersionFromRepoRoot(): string {
  const fromModuleDir = dirname(fileURLToPath(import.meta.url));
  const candidates = [
    join(process.cwd(), "..", "VERSION"),
    join(process.cwd(), "VERSION"),
    join(fromModuleDir, "../../../VERSION"),
  ];

  for (const versionPath of candidates) {
    try {
      if (!existsSync(versionPath)) {
        continue;
      }
      const text = readFileSync(versionPath, "utf-8");
      const line = text.trim().split(/\r?\n/)[0]?.trim();
      if (line) {
        return line;
      }
    } catch {
      continue;
    }
  }
  return "";
}
