// Generates packages/api-client/src/schema.d.ts from the OpenAPI contract
// (services/api/openapi/openapi.yaml) with openapi-typescript.
//   node scripts/api-client.mjs generate   writes the file
//   node scripts/api-client.mjs check [file]     regenerates to a temporary file and
//                                          fails when the committed file differs
// The generated file is excluded from Prettier, ESLint and knip.
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const spec = "services/api/openapi/openapi.yaml";
// An optional second argument names another file to check (the tests use a copy).
const target = process.argv[3] ?? "packages/api-client/src/schema.d.ts";

function generate(out) {
  execFileSync("pnpm", ["exec", "openapi-typescript", spec, "-o", out], { stdio: "inherit" });
}

const mode = process.argv[2];
if (mode === "generate") {
  generate(target);
} else if (mode === "check") {
  const dir = mkdtempSync(join(tmpdir(), "api-client-"));
  try {
    const fresh = join(dir, "schema.d.ts");
    generate(fresh);
    if (readFileSync(fresh, "utf8") !== readFileSync(target, "utf8")) {
      console.error(`${target} differs from a fresh generation: run "pnpm api-client:generate".`);
      process.exitCode = 1;
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
} else {
  console.error("usage: api-client.mjs generate|check");
  process.exitCode = 2;
}
