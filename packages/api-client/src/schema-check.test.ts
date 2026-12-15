import { execFileSync } from "node:child_process";
import { copyFileSync, appendFileSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

const root = resolve(import.meta.dirname, "../../..");
const committed = join(root, "packages/api-client/src/schema.d.ts");

function check(file: string): void {
  execFileSync("node", ["scripts/api-client.mjs", "check", file], { cwd: root, stdio: "pipe" });
}

describe("api-client:check", () => {
  it("fails when schema.d.ts differs from a fresh generation", () => {
    const dir = mkdtempSync(join(tmpdir(), "schema-check-"));
    try {
      const copy = join(dir, "schema.d.ts");
      copyFileSync(committed, copy);
      expect(() => check(copy)).not.toThrow();
      appendFileSync(copy, "// modified\n");
      expect(() => check(copy)).toThrow();
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, 30000);
});
