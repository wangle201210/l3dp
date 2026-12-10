// Exercise the actual dev-server boundary that previously rejected the shared preview Worker with HTTP 403.
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

test("H5 dev serves the shared preview Worker without exposing the project root", async (t) => {
  const root = fileURLToPath(new URL("../../../../../", import.meta.url));
  const client = createRequire(
    new URL("../../frontend/client/package.json", import.meta.url),
  );
  const { createServer } = await import(
    pathToFileURL(client.resolve("vite")).href
  );
  const parent = join(
    root,
    "temp",
    new Date().toISOString().slice(0, 10).replaceAll("-", ""),
  );
  mkdirSync(parent, { recursive: true });
  const cache = mkdtempSync(join(parent, `${Date.now()}-preview-dev-`));
  const server = await createServer({
    configFile: fileURLToPath(
      new URL("../../frontend/client/vite.config.ts", import.meta.url),
    ),
    cacheDir: cache,
    logLevel: "silent",
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { host: "127.0.0.1", port: 0, strictPort: false },
  });
  t.after(async () => {
    await server.close();
    rmSync(cache, { recursive: true, force: true });
  });
  await server.listen();
  const origin = `http://127.0.0.1:${server.httpServer.address().port}`;
  const worker = fileURLToPath(
    new URL("../../frontend/shared/model-preview-worker.ts", import.meta.url),
  );
  const response = await fetch(
    `${origin}/@fs${pathToFileURL(worker).pathname}?worker_file&type=module`,
  );
  assert.equal(response.status, 200);
  assert.match(await response.text(), /decodePreview/);
  const outside = await fetch(
    `${origin}/@fs${pathToFileURL(join(root, "AGENTS.md")).pathname}`,
  );
  assert.equal(outside.status, 403);
});
