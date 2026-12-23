// Exercise the real H5 request module in isolated browser contexts with controlled HTTP timing.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const clientRequire = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const ts = clientRequire("typescript");
const previewMessages = {};
vm.runInNewContext(
  ts.transpileModule(
    readFileSync(
      new URL("../../frontend/shared/model-preview-file.ts", import.meta.url),
      "utf8",
    ),
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText,
  { exports: previewMessages },
);
const sourceURL = new URL("../../frontend/client/client.ts", import.meta.url);
const compiled = ts.transpileModule(readFileSync(sourceURL, "utf8"), {
  compilerOptions: {
    target: ts.ScriptTarget.ES2022,
    module: ts.ModuleKind.CommonJS,
  },
}).outputText;
const sessionKey = "l3dp.h5.session";
const originalSession = {
  accessToken: "original",
  refreshToken: "original-refresh",
};

test("private preview degrades to one reusable Blob if browser storage is blocked", async () => {
  const cache = {};
  let now = 1;
  vm.runInNewContext(
    ts.transpileModule(
      readFileSync(
        new URL("../../frontend/client/preview-cache.ts", import.meta.url),
        "utf8",
      ),
      {
        compilerOptions: {
          target: ts.ScriptTarget.ES2022,
          module: ts.ModuleKind.CommonJS,
        },
      },
    ).outputText,
    {
      exports: cache,
      require: () => previewMessages,
      crypto,
      setTimeout,
      clearTimeout,
      Date: { now: () => now },
      get indexedDB() {
        throw new DOMException("denied", "SecurityError");
      },
    },
  );
  const signal = new AbortController().signal;
  const read = (owner = "17:9", id = 1) =>
    cache.localPreview(owner, id, signal);
  const save = () => cache.rememberPreview("17:9", 1, new Blob(["abc"]));
  save();
  assert.equal(await read("18:9"), undefined);
  assert.equal(await read("17:10"), undefined);
  assert.equal(await read("17:9", 2), undefined);
  const first = await read();
  assert.equal(
    first.tag,
    '"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"',
  );
  structuredClone(first.data, { transfer: [first.data] });
  assert.equal(first.data.byteLength, 0);
  assert.equal((await read()).data.byteLength, 3);
  cache.forgetPreview("17:9", 1);
  assert.equal(await read(), undefined);
  save();
  cache.forgetPreview("17:9");
  assert.equal(await read(), undefined);
  save();
  now += 100 * 24 * 60 * 60 * 1000 - 1;
  assert.equal((await read()).tag, first.tag);
  now += 1;
  assert.equal(await read(), undefined);
  cache.rememberPreview("17:9", 1, {
    size: 5,
    slice: () => ({
      size: 5,
      arrayBuffer: async () => {
        throw new Error("gone");
      },
    }),
  });
  assert.equal(await read(), undefined);
});

test("binary preview reuses refresh authentication and preserves server format headers", async () => {
  const calls = [];
  const { client } = createClient(async (url, options) => {
    calls.push(url);
    if (url === "/api/v1/auth/refresh")
      return response({
        accessToken: "preview-token",
        refreshToken: "next-refresh",
      });
    if (new Headers(options.headers).get("Authorization") === "Bearer original")
      return response(null, 401);
    assert.equal(
      new Headers(options.headers).get("Authorization"),
      "Bearer preview-token",
    );
    assert.equal(options.responseReturn, undefined);
    return new Response(new Uint8Array([1, 2, 3]), {
      headers: { "Content-Type": "model/stl", "X-L3DP-Preview-Format": "stl" },
    });
  });
  const result = await client.request("/preview", {
    responseReturn: "response",
  });
  assert.equal(result.headers.get("X-L3DP-Preview-Format"), "stl");
  assert.equal((await result.arrayBuffer()).byteLength, 3);
  assert.deepEqual(calls, ["/preview", "/api/v1/auth/refresh", "/preview"]);
});

test("a conditional preview preserves its validator across login renewal and returns the empty 304", async () => {
  const tag = '"' + "a".repeat(64) + '"';
  let calls = 0;
  const { client } = createClient(async (url, options) => {
    if (url === "/api/v1/auth/refresh")
      return response({ ...originalSession, accessToken: "refreshed" });
    assert.equal(new Headers(options.headers).get("If-None-Match"), tag);
    if (!calls++) return response(null, 401);
    return new Response(null, {
      status: 304,
      headers: { ETag: tag, "X-L3DP-Preview-Format": "step" },
    });
  });
  const result = await client.request("/preview", {
    responseReturn: "response",
    headers: { "If-None-Match": tag },
  });
  assert.equal(result.status, 304);
  assert.equal(result.headers.get("ETag"), tag);
  assert.equal(calls, 2);
});

test("preview resource errors remain structured Chinese errors even on a successful HTTP response", async () => {
  const { client } = createClient(async () =>
    response(null, 200, { code: 51, errorCode: "L3DP_PREVIEW_TOO_LARGE" }),
  );
  await assert.rejects(
    client.request("/preview", { responseReturn: "response" }),
    (error) => {
      assert.equal(error.errorCode, "L3DP_PREVIEW_TOO_LARGE");
      assert.match(error.message, /100MiB/);
      return true;
    },
  );
});

// Each fixture has its own module state and storage; only Vue's ref/reactive primitives are shimmed.
function createClient(
  fetch,
  {
    href = "https://client.example/x/l3dp/h5",
    shopCode,
    storage = new Map([[sessionKey, JSON.stringify(originalSession)]]),
    userAgent = "H5 client test",
    storageBlocked = false,
    blockedTabOperations = [],
    xhr,
  } = {},
) {
  const pageStorage = new Map();
  if (shopCode) pageStorage.set("l3dp.h5.shopCode", shopCode);
  const location = { href, hash: new URL(href).hash };
  const history = {
    state: { retained: true },
    replaceState(state, _, url) {
      history.state = state;
      location.href = String(url);
      location.hash = new URL(url).hash;
    },
  };
  const exports = {};
  vm.runInNewContext(
    compiled,
    {
      exports,
      require(name) {
        if (name === "../shared/model-preview-file") return previewMessages;
        if (name === "./preview-cache") return { forgetPreview() {} };
        assert.equal(name, "vue");
        return { reactive: (value) => value, ref: (value) => ({ value }) };
      },
      sessionStorage: {
        getItem: (key) => {
          if (blockedTabOperations.includes("get"))
            throw new DOMException("read denied", "SecurityError");
          return pageStorage.get(key) ?? null;
        },
        setItem: (key, value) => {
          if (blockedTabOperations.includes("set"))
            throw new DOMException("quota", "QuotaExceededError");
          pageStorage.set(key, String(value));
        },
        removeItem: (key) => {
          if (blockedTabOperations.includes("remove"))
            throw new DOMException("delete denied", "SecurityError");
          pageStorage.delete(key);
        },
      },
      localStorage: {
        getItem: (key) => {
          if (storageBlocked) throw new Error("Storage disabled");
          return storage.get(key) ?? null;
        },
        setItem: (key, value) => {
          if (storageBlocked) throw new Error("Storage disabled");
          storage.set(key, String(value));
        },
        removeItem: (key) => {
          if (storageBlocked) throw new Error("Storage disabled");
          storage.delete(key);
        },
      },
      navigator: { userAgent },
      location,
      history,
      fetch,
      Headers,
      FormData,
      Response,
      URL,
      URLSearchParams,
      AbortController,
      DOMException,
      XMLHttpRequest: xhr,
      setTimeout,
      clearTimeout,
      crypto,
    },
    { filename: fileURLToPath(sourceURL) },
  );
  return { client: exports, storage, pageStorage, location, history };
}

function response(data, status = 200, extra = {}) {
  return new Response(
    JSON.stringify({
      code: status === 200 ? 0 : 51,
      message: "Fixture error",
      data,
      ...extra,
    }),
    { status, headers: { "Content-Type": "application/json" } },
  );
}

// Drive browser transport events directly; each test owns its pending requests and payloads.
function uploadTransport() {
  const requests = [];
  class UploadRequest {
    headers = new Headers();
    upload = {};
    open(method, url, async) {
      Object.assign(this, { method, url, async });
    }
    setRequestHeader(name, value) {
      this.headers.set(name, value);
    }
    send(body) {
      this.body = body;
      requests.push(this);
    }
    abort() {
      this.aborted = true;
      this.onabort?.();
    }
    getAllResponseHeaders() {
      return "content-type: application/json\r\nx-upload-receipt: saved\r\n";
    }
    respond(body, status = 200) {
      this.status = status;
      this.statusText = status === 200 ? "OK" : "Rejected";
      this.response = new TextEncoder().encode(
        typeof body === "string" ? body : JSON.stringify(body),
      ).buffer;
      this.onload();
    }
    progress(loaded, total, lengthComputable = true) {
      this.upload.onprogress({ loaded, total, lengthComputable });
    }
  }
  return { requests, xhr: UploadRequest };
}

function uploadBody() {
  const body = new FormData();
  body.append("file", new Blob(["model-data"]), "model.stl");
  return body;
}

test("multipart upload reports real byte progress, waits below 100 until accepted and reuses request envelopes", async () => {
  const transport = uploadTransport(),
    progress = [];
  const { client } = createClient(
    () => {
      throw new Error("progress upload must use its native browser transport");
    },
    { xhr: transport.xhr },
  );
  const body = uploadBody();
  const pending = client.api("customer/files", {
    method: "POST",
    body,
    onUploadProgress: (percent) => progress.push(percent),
  });
  const xhr = transport.requests[0];
  assert.equal(xhr.method, "POST");
  assert.equal(xhr.url, "/x/l3dp/api/v1/customer/files");
  assert.equal(xhr.body, body);
  assert.equal(xhr.headers.get("Authorization"), "Bearer original");
  assert.equal(xhr.headers.get("Accept-Language"), "zh-CN");
  assert.equal(
    xhr.headers.has("Content-Type"),
    false,
    "browser owns multipart boundary",
  );
  xhr.progress(250, 1000);
  xhr.progress(1000, 1000);
  xhr.progress(1, 0, false);
  assert.deepEqual(progress, [0, 25, 99]);
  xhr.respond({ code: 0, data: { fileId: "saved-file" } });
  assert.equal((await pending).fileId, "saved-file");
  assert.deepEqual(
    progress,
    [0, 25, 99],
    "sending bytes alone must not claim accepted completion",
  );
});

test("upload 401 shares host refresh and retries the same payload once with renewed headers", async () => {
  const transport = uploadTransport(),
    progress = [],
    calls = [];
  const { client } = createClient(
    async (url) => {
      calls.push(url);
      assert.equal(url, "/api/v1/auth/refresh");
      return response({
        accessToken: "upload-renewed",
        refreshToken: "upload-refresh",
      });
    },
    { xhr: transport.xhr },
  );
  const body = uploadBody();
  const pending = client.api("customer/files", {
    method: "POST",
    body,
    onUploadProgress: (percent) => progress.push(percent),
  });
  transport.requests[0].progress(700, 1000);
  transport.requests[0].respond("Expired host login", 401);
  for (let i = 0; i < 15; i++) await Promise.resolve();
  assert.equal(transport.requests.length, 2);
  assert.equal(transport.requests[1].body, body);
  assert.equal(
    transport.requests[1].headers.get("Authorization"),
    "Bearer upload-renewed",
  );
  transport.requests[1].progress(400, 1000);
  transport.requests[1].respond({ code: 0, data: { fileId: "renewed-file" } });
  assert.equal((await pending).fileId, "renewed-file");
  assert.deepEqual(calls, ["/api/v1/auth/refresh"]);
  assert.deepEqual(progress, [0, 70, 0, 40]);
});

test("upload failures keep the existing Chinese business and network error classifications", async (t) => {
  for (const kind of ["business", "network", "truncated"]) {
    await t.test(kind, async () => {
      const transport = uploadTransport();
      const { client } = createClient(
        () => {
          throw new Error("no fetch expected");
        },
        { xhr: transport.xhr },
      );
      const pending = client.api("customer/files", {
        method: "POST",
        body: uploadBody(),
        onUploadProgress() {},
      });
      const rejected = assert.rejects(pending, (error) => {
        assert.equal(error.status, kind === "business" ? 200 : 0);
        if (kind === "business") {
          assert.equal(error.errorCode, "L3DP_INVALID");
          assert.match(error.message, /提交内容有误/);
        } else
          assert.match(
            error.message,
            kind === "network" ? /网络连接中断/ : /响应未完整收到/,
          );
        return true;
      });
      if (kind === "business")
        transport.requests[0].respond({ code: 51, errorCode: "L3DP_INVALID" });
      else if (kind === "network") transport.requests[0].onerror();
      else transport.requests[0].respond("{incomplete-json");
      await rejected;
      assert.equal(client.session.value.accessToken, "original");
    });
  }
});

test("uploads abort promptly and detach AbortSignal listeners after every terminal event", async (t) => {
  for (const event of ["success", "failure", "abort", "already-aborted"]) {
    await t.test(event, async () => {
      const transport = uploadTransport(),
        controller = new AbortController(),
        listeners = new Set();
      const add = controller.signal.addEventListener.bind(controller.signal),
        remove = controller.signal.removeEventListener.bind(controller.signal);
      controller.signal.addEventListener = (type, listener, options) => {
        listeners.add(listener);
        add(type, listener, options);
      };
      controller.signal.removeEventListener = (type, listener) => {
        listeners.delete(listener);
        remove(type, listener);
      };
      const { client } = createClient(
        () => {
          throw new Error("no fetch expected");
        },
        { xhr: transport.xhr },
      );
      if (event === "already-aborted") controller.abort();
      const pending = client.api("customer/files", {
        method: "POST",
        body: uploadBody(),
        signal: controller.signal,
        onUploadProgress() {},
      });
      const completed =
        event === "success"
          ? pending
          : assert.rejects(pending, (error) => error.status === 0);
      if (event === "success")
        transport.requests[0].respond({ code: 0, data: { fileId: "saved" } });
      else if (event === "failure") transport.requests[0].onerror();
      else if (event === "abort") controller.abort();
      await completed;
      assert.equal(listeners.size, 0);
      if (event === "abort") assert.equal(transport.requests[0].aborted, true);
      if (event === "already-aborted")
        assert.equal(transport.requests.length, 0);
    });
  }
});

test("a late upload 401 never repeats the old user's file under another login", async () => {
  const transport = uploadTransport();
  const { client } = createClient(
    () => {
      throw new Error("no cross-account refresh expected");
    },
    { xhr: transport.xhr },
  );
  const pending = client.api("customer/files", {
    method: "POST",
    body: uploadBody(),
    onUploadProgress() {},
  });
  client.saveSession({
    accessToken: "other-account",
    refreshToken: "other-account-refresh",
  });
  const rejected = assert.rejects(pending, (error) =>
    /登录状态已变化/.test(error.message),
  );
  transport.requests[0].respond("Old session expired", 401);
  await rejected;
  assert.equal(transport.requests.length, 1);
  assert.equal(client.session.value.accessToken, "other-account");
});

test("canceling an expired upload while refresh is pending prevents retransmission", async () => {
  const transport = uploadTransport(),
    controller = new AbortController(),
    refreshing = deferred();
  const { client } = createClient(() => refreshing.promise, {
    xhr: transport.xhr,
  });
  const pending = client.api("customer/files", {
    method: "POST",
    body: uploadBody(),
    signal: controller.signal,
    onUploadProgress() {},
  });
  const rejected = assert.rejects(pending, (error) => error.status === 0);
  transport.requests[0].respond("Expired", 401);
  controller.abort();
  refreshing.resolve(
    response({ accessToken: "renewed", refreshToken: "renewed-refresh" }),
  );
  await rejected;
  assert.equal(transport.requests.length, 1);
});

test("ordinary JSON and uploads without progress keep fetch and never pass the progress callback to it", async () => {
  const calls = [];
  const { client } = createClient(async (_url, options) => {
    calls.push(options);
    assert.equal(options.onUploadProgress, undefined);
    return response({ accepted: true });
  });
  await client.request("/ordinary-json", {
    method: "POST",
    body: { value: 1 },
    onUploadProgress() {
      throw new Error("JSON has no upload progress");
    },
  });
  const multipart = uploadBody();
  await client.request("/ordinary-multipart", {
    method: "POST",
    body: multipart,
  });
  assert.equal(calls[0].body, '{"value":1}');
  assert.equal(calls[1].body, multipart);
});

function deferred() {
  let resolve, reject;
  const promise = new Promise((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}

test("a new WeChat webview restores the saved login and logout removes it for the next opening", async () => {
  const storage = new Map();
  const saved = { accessToken: "mobile-login", refreshToken: "mobile-refresh" };
  const first = createClient(
    () => {
      throw new Error("no login request expected");
    },
    { storage, userAgent: "MicroMessenger" },
  );
  assert.equal(first.client.session.value, null);
  first.client.saveSession(saved);
  assert.equal(first.pageStorage.has(sessionKey), false);
  // The previous page and its sessionStorage are gone; only origin-scoped persistent storage survives.
  const reopened = createClient(
    async (_url, options) => {
      assert.equal(
        new Headers(options.headers).get("Authorization"),
        "Bearer mobile-login",
      );
      return response({ customerId: 7 });
    },
    { storage, userAgent: "MicroMessenger" },
  );
  assert.equal(reopened.client.wechat, true);
  assert.equal(reopened.client.session.value.accessToken, saved.accessToken);
  assert.equal((await reopened.client.request("/profile")).customerId, 7);
  reopened.client.saveSession(null);
  const next = createClient(() => {}, { storage });
  assert.equal(next.client.session.value, null);
});

test("corrupt or unavailable persistent storage does not prevent an in-memory login", () => {
  for (const value of [
    "{broken",
    "[]",
    "null",
    '{"accessToken":7,"refreshToken":"x"}',
  ]) {
    const { client } = createClient(() => {}, {
      storage: new Map([[sessionKey, value]]),
    });
    assert.equal(client.session.value, null);
  }
  const { client } = createClient(() => {}, { storageBlocked: true });
  assert.equal(client.session.value, null);
  client.saveSession(originalSession);
  assert.equal(client.session.value.accessToken, originalSession.accessToken);
  client.saveSession(null);
  assert.equal(client.session.value, null);
});

test("refresh retries once with the host-issued token", async () => {
  const calls = [];
  const { client, storage } = createClient(async (url, options) => {
    calls.push(url);
    const headers = new Headers(options.headers);
    assert.equal(headers.get("Accept-Language"), "zh-CN");
    if (url === "/api/v1/auth/refresh") {
      assert.equal(headers.get("Authorization"), null);
      assert.equal(JSON.parse(options.body).refreshToken, "original-refresh");
      return response({
        accessToken: "renewed",
        refreshToken: "renewed-refresh",
      });
    }
    if (headers.get("Authorization") === "Bearer original")
      return response(null, 401);
    assert.equal(headers.get("Authorization"), "Bearer renewed");
    return response({ orderId: 7 });
  });
  assert.equal((await client.request("/orders")).orderId, 7);
  assert.deepEqual(calls, ["/orders", "/api/v1/auth/refresh", "/orders"]);
  assert.equal(JSON.parse(storage.get(sessionKey)).accessToken, "renewed");
});

test("concurrent startup requests share refresh and a late old 401 uses the already renewed session", async () => {
  const late = deferred(),
    refreshing = deferred();
  let refreshes = 0;
  const { client } = createClient(async (url, options) => {
    if (url === "/api/v1/auth/refresh") {
      refreshes++;
      return refreshing.promise;
    }
    if (new Headers(options.headers).get("Authorization") === "Bearer original")
      return url === "/late" ? late.promise : response(null, 401);
    return response({ ok: true });
  });
  const a = client.request("/a"),
    b = client.request("/b"),
    c = client.request("/late");
  await new Promise((resolve) => setImmediate(resolve));
  refreshing.resolve(
    response({ accessToken: "renewed", refreshToken: "original-refresh" }),
  );
  assert.equal((await a).ok, true);
  assert.equal((await b).ok, true);
  late.resolve(response(null, 401));
  assert.equal((await c).ok, true);
  assert.equal(refreshes, 1);
});

test("a stale page refresh or logout cannot overwrite another page's newer persistent login", async () => {
  for (const outcome of ["success", "rejected", "logout"]) {
    const storage = new Map([[sessionKey, JSON.stringify(originalSession)]]);
    const pending = deferred(),
      started = deferred();
    const oldPage = createClient(
      async (url) => {
        if (url === "/api/v1/auth/refresh") {
          started.resolve();
          return pending.promise;
        }
        if (
          outcome === "success" &&
          oldPage.client.session.value.accessToken === "old-page-renewed"
        )
          return response({ ok: true });
        return response(null, 401);
      },
      { storage },
    );
    const operation =
      outcome === "logout" ? null : oldPage.client.request("/profile");
    if (operation) await started.promise;
    const next = {
      accessToken: "different-account",
      refreshToken: "different-refresh",
    };
    createClient(() => {}, { storage }).client.saveSession(next);
    if (outcome === "logout") oldPage.client.saveSession(null);
    else if (outcome === "rejected") {
      pending.resolve(
        response(null, 200, { code: 51, errorCode: "AUTH_TOKEN_INVALID" }),
      );
      await assert.rejects(operation);
    } else {
      pending.resolve(
        response({
          accessToken: "old-page-renewed",
          refreshToken: "original-refresh",
        }),
      );
      await operation;
    }
    assert.deepEqual(JSON.parse(storage.get(sessionKey)), next);
  }
});

test("an old refresh cannot restore logout or replace a new login", async (t) => {
  for (const replacement of [
    null,
    { accessToken: "new-login", refreshToken: "new-refresh" },
  ]) {
    await t.test(replacement ? "new login" : "logout", async () => {
      const started = deferred(),
        refresh = deferred();
      const { client, storage } = createClient(async (url) => {
        if (url === "/api/v1/auth/refresh") {
          started.resolve();
          return refresh.promise;
        }
        return response(null, 401);
      });
      const pending = client.request("/orders");
      await started.promise;
      client.saveSession(replacement);
      refresh.resolve(
        response({ accessToken: "obsolete", refreshToken: "obsolete-refresh" }),
      );
      await assert.rejects(pending, /登录状态已变化/);
      assert.equal(
        client.session.value?.accessToken ?? null,
        replacement?.accessToken ?? null,
      );
      assert.equal(
        storage.get(sessionKey) ?? null,
        replacement ? JSON.stringify(replacement) : null,
      );
    });
  }
});

test("a late original 401 cannot clear the next account", async () => {
  const pendingHTTP = deferred();
  const { client } = createClient(() => pendingHTTP.promise);
  const pending = client.request("/orders");
  client.saveSession({
    accessToken: "next-account",
    refreshToken: "next-refresh",
  });
  pendingHTTP.resolve(new Response("Unauthorized", { status: 401 }));
  await assert.rejects(pending, /登录状态已变化/);
  assert.equal(client.session.value.accessToken, "next-account");
});

test("a final plain-text 401 clears the original expired session", async (t) => {
  for (const canRefresh of [false, true]) {
    await t.test(
      canRefresh ? "after one refresh" : "without a refresh token",
      async () => {
        let refreshCalls = 0;
        const { client, storage } = createClient(async (url) => {
          if (url === "/api/v1/auth/refresh") {
            refreshCalls++;
            return response({
              accessToken: "renewed",
              refreshToken: "renewed-refresh",
            });
          }
          return new Response("Unauthorized", {
            status: 401,
            headers: { "Content-Type": "text/plain" },
          });
        });
        if (!canRefresh)
          client.saveSession({ accessToken: "expired", refreshToken: "" });
        await assert.rejects(
          client.request("/api/v1/user/profile"),
          (error) => {
            assert.equal(error.status, 401);
            assert.equal(error.code, 401);
            assert.equal(error.message, "登录已过期，请重新登录。");
            return true;
          },
        );
        assert.equal(refreshCalls, canRefresh ? 1 : 0);
        assert.equal(client.session.value, null);
        assert.equal(storage.has(sessionKey), false);
      },
    );
  }
});

test("temporary refresh failures preserve the login; definitive rejection clears only the initiating account", async (t) => {
  for (const failure of [
    "network",
    "503",
    "malformed",
    "401",
    "invalid",
    "disabled",
  ]) {
    for (const changed of [false, true]) {
      await t.test(
        `${failure}: ${changed ? "new account remains" : "original account"}`,
        async () => {
          const started = deferred(),
            refresh = deferred();
          const { client } = createClient(async (url) => {
            if (url === "/api/v1/auth/refresh") {
              started.resolve();
              return refresh.promise;
            }
            return response(null, 401);
          });
          const pending = client.request("/orders");
          await started.promise;
          if (changed)
            client.saveSession({
              accessToken: "next-account",
              refreshToken: "next-refresh",
            });
          if (failure === "network")
            refresh.reject(new Error("network disconnected"));
          else if (failure === "401")
            refresh.resolve(new Response("Unauthorized", { status: 401 }));
          else if (failure === "503") refresh.resolve(response(null, 503));
          else if (failure === "malformed") refresh.resolve(response({}));
          else
            refresh.resolve(
              response(null, 200, {
                code: 51,
                errorCode:
                  failure === "invalid"
                    ? "AUTH_TOKEN_INVALID"
                    : "AUTH_USER_DISABLED",
              }),
            );
          await assert.rejects(pending);
          assert.equal(
            client.session.value?.accessToken ?? null,
            changed
              ? "next-account"
              : ["network", "503", "malformed"].includes(failure)
                ? "original"
                : null,
          );
        },
      );
    }
  }
});

test("public owner metadata hides disabled content and recovers without changing login", async () => {
  const owner = {
    id: "linapro-content-notice",
    installed: 1,
    enabled: 1,
    runtimeState: "normal",
  };
  let offline = false;
  const { client } = createClient(async (url, options) => {
    assert.equal(url, "/api/v1/plugins/dynamic");
    assert.equal(new Headers(options.headers).get("Authorization"), null);
    if (offline) throw new Error("offline");
    return response({ list: [owner] });
  });
  for (const [enabled, runtimeState, expected] of [
    [1, "normal", true],
    [0, "normal", false],
    [1, "normal", true],
    [1, "pending_upgrade", false],
  ]) {
    Object.assign(owner, { enabled, runtimeState });
    await client.loadCapabilities();
    assert.equal(client.capabilities.notices, expected);
    assert.equal(client.session.value.accessToken, "original");
  }
  offline = true;
  await client.loadCapabilities();
  assert.equal(client.capabilities.notices, false);
  assert.equal(client.capabilities.loaded, true);
  assert.equal(client.session.value.accessToken, "original");
  offline = false;
  owner.runtimeState = "normal";
  await client.loadCapabilities();
  assert.equal(client.capabilities.notices, true);
});

test("truncated or invalid successful envelopes remain ambiguous", async (t) => {
  for (const body of ['{"code":0,"data":', '{"message":"no result code"}']) {
    await t.test(body, async () => {
      const { client } = createClient(
        async () => new Response(body, { status: 200 }),
      );
      await assert.rejects(
        client.request("/checkout", {
          method: "POST",
          body: { idempotencyKey: "unchanged" },
        }),
        (error) => error.status === 0 && error.code === -1,
      );
    });
  }
});

test("Chinese business messages preserve the original failure classification", async (t) => {
  for (const [errorCode, status, expected] of [
    [
      "L3DP_REGISTRATION_REQUIRED",
      200,
      "请先确认打印业务注册，再上传模型或下单。",
    ],
    ["L3DP_DENIED", 403, "无权访问此资源。"],
    [
      "L3DP_UNAVAILABLE",
      503,
      "服务暂未配置或暂时不可用，请稍后重试或联系客服。",
    ],
  ]) {
    await t.test(errorCode, async () => {
      const { client } = createClient(async () =>
        response(null, status, { code: 51, errorCode }),
      );
      await assert.rejects(client.request("/printing"), (error) => {
        assert.equal(error.message, expected);
        assert.equal(error.status, status);
        assert.equal(error.code, 51);
        return true;
      });
      assert.equal(client.session.value.accessToken, "original");
    });
  }
});

test("invalid shop codes are removed without losing the login, account or dictionaries", async (t) => {
  for (const errorCode of ["L3DP_NOT_FOUND", "L3DP_INVALID"]) {
    await t.test(errorCode, async () => {
      let bindings = 0;
      const {
        client,
        pageStorage: storage,
        location,
        history,
      } = createClient(
        async (url) => {
          if (url === "/api/v1/user/profile")
            return response({ username: "13800138000", nickname: "客户" });
          if (url.endsWith("customer/registration"))
            return response({ customerId: 7, shopId: 0, registeredAt: 0 });
          if (url.endsWith("customer/shop")) {
            bindings++;
            return response(null, 200, { code: 51, errorCode });
          }
          assert.match(url, /^\/api\/v1\/dict\/data\/type\/l3dp_/);
          return response({ list: [{ value: "ready", label: "解析完成" }] });
        },
        {
          href: "https://client.example/x/l3dp/h5?shopCode=bad-code&from=entry#/orders?status=waiting",
        },
      );
      const state = history.state;
      assert.match(await client.ready(), /商户码无效/);
      assert.equal(client.session.value.accessToken, "original");
      assert.equal(client.account.profile.username, "13800138000");
      assert.equal(client.account.registration.customerId, 7);
      assert.equal(Object.keys(client.dictionaries).length, 7);
      assert.equal(client.dictionaries.l3dp_parse_status.ready, "解析完成");
      assert.equal(client.pendingShopCode.value, "");
      assert.equal(storage.has("l3dp.h5.shopCode"), false);
      const url = new URL(location.href);
      assert.equal(url.searchParams.has("shopCode"), false);
      assert.equal(url.searchParams.get("from"), "entry");
      assert.equal(url.hash, "#/orders?status=waiting");
      assert.equal(history.state, state);
      assert.equal(await client.ready(), "");
      assert.equal(
        bindings,
        1,
        "a handled bad code must not poison later readiness",
      );
    });
  }
});

test("blocked tab storage preserves landing scans, checkout and payment references only for the active account", async (t) => {
  for (const blockedTabOperations of [
    ["get"],
    ["set"],
    ["remove"],
    ["get", "set", "remove"],
  ]) {
    await t.test(blockedTabOperations.join("/"), async () => {
      const scans = [];
      let shopId = 0;
      const transport = async (url, options) => {
        if (url.endsWith("/user/profile"))
          return response({ id: 17, username: "13800138000" });
        if (url.endsWith("/customer/registration"))
          return response({ customerId: 9, registeredAt: 0, shopId });
        if (url.endsWith("/customer/shop")) {
          scans.push(JSON.parse(options.body).shopCode);
          shopId = 72;
          return response({ shopId, shopName: "测试门店" });
        }
        throw new Error(url);
      };
      const direct = createClient(transport, { blockedTabOperations });
      await direct.client.loadAccount();
      assert.equal(direct.client.shopBindingPending(), false);
      const { client, location, pageStorage } = createClient(transport, {
        blockedTabOperations,
        href: "https://client.example/x/l3dp/h5?shopCode=valid-1#/quote",
      });
      assert.match(client.wechatAuthorizationURL(), /shopCode=valid-1/);
      await client.loadAccount();
      assert.deepEqual(scans, ["valid-1"]);
      assert.equal(client.account.registration.shopId, 72);
      assert.equal(client.pendingShopCode.value, "");
      assert.equal(new URL(location.href).searchParams.has("shopCode"), false);
      assert.ok(!pageStorage.get("l3dp.h5.shopCode"));
      client.account.registration.registeredAt = 1;
      const checkout = { idempotencyKey: "original", items: [{}] };
      client.rememberCheckout(checkout);
      assert.equal(client.resumeCheckout(), checkout);
      client.forgetCheckout("original");
      assert.equal(client.resumeCheckout(), null);
      client.rememberCheckout(checkout);
      client.rememberPaymentNumber(1, "payment-A");
      client.rememberPaymentNumber(2, "payment-B");
      assert.equal(client.paymentNumber(1), "payment-A");
      assert.equal(client.paymentNumber(2), "payment-B");
      client.saveSession(null);
      client.saveSession({
        accessToken: "other",
        refreshToken: "other-refresh",
      });
      client.account.profile = { id: 18 };
      client.account.registration = { customerId: 10, registeredAt: 1 };
      assert.equal(client.paymentNumber(1), "");
      assert.equal(client.resumeCheckout(), null);
    });
  }
});

test("an inaccessible deletion cannot restore a settled checkout from a read-only tab", () => {
  const blockedTabOperations = [];
  const { client, pageStorage } = createClient(() => {}, {
    blockedTabOperations,
  });
  client.account.profile = { id: 17 };
  client.account.registration = { customerId: 9, registeredAt: 1 };
  const body = { idempotencyKey: "original", items: [{}] };
  client.rememberCheckout(body);
  blockedTabOperations.push("set", "remove");
  client.forgetCheckout("original");
  assert.ok(pageStorage.get("l3dp.h5.pendingCheckout"));
  assert.equal(client.resumeCheckout(), null);
});

test("transient shop failures retain attribution intent while dictionaries still load", async (t) => {
  for (const failure of ["network", "provider-unavailable"]) {
    await t.test(failure, async () => {
      let failing = true,
        bound = false;
      const {
        client,
        pageStorage: storage,
        location,
      } = createClient(
        async (url) => {
          if (url === "/api/v1/user/profile")
            return response({ username: "13800138000" });
          if (url.endsWith("customer/registration"))
            return response({
              customerId: 7,
              shopId: bound ? 71 : 0,
              registeredAt: 0,
            });
          if (url.endsWith("customer/shop")) {
            if (failing) {
              if (failure === "network") throw new Error("network interrupted");
              return response(null, 503, { errorCode: "L3DP_UNAVAILABLE" });
            }
            bound = true;
            return response({ shopId: 71, shopName: "校园创客店" });
          }
          return response({ list: [{ value: "pending", label: "待审核" }] });
        },
        {
          href: "https://client.example/x/l3dp/h5?shopCode=valid-code&from=entry#/quote",
        },
      );
      await assert.rejects(client.ready());
      assert.equal(Object.keys(client.dictionaries).length, 7);
      assert.equal(client.pendingShopCode.value, "valid-code");
      assert.equal(storage.get("l3dp.h5.shopCode"), "valid-code");
      assert.equal(
        new URL(location.href).searchParams.get("shopCode"),
        "valid-code",
      );
      assert.equal(client.session.value.accessToken, "original");
      assert.equal(client.shopBindingPending(), true);
      await assert.rejects(
        client.api("customer/orders", { method: "POST" }),
        /尚未确认门店归属/,
      );
      failing = false;
      await client.loadAccount();
      assert.equal(client.shopBindingPending(), false);
      assert.equal(client.account.registration.shopId, 71);
      assert.equal(client.account.shopName, "校园创客店");
      assert.equal(client.pendingShopCode.value, "");
      assert.equal(storage.has("l3dp.h5.shopCode"), false);
      assert.equal(new URL(location.href).searchParams.get("shopCode"), null);
    });
  }
});

test("a failed scan follows only its verified user across tabs, logout and re-login", async () => {
  let user = 17;
  let online = false;
  let bound = false;
  const calls = [];
  const transport = async (url, options) => {
    if (url === "/api/v1/user/profile")
      return response({ id: user, username: "13800138000" });
    if (url.endsWith("customer/registration"))
      return response({
        customerId: user === 17 ? 0 : 32,
        shopId: bound ? 71 : 0,
        registeredAt: user === 17 ? 0 : 1,
      });
    if (url.endsWith("customer/shop")) {
      calls.push([user, JSON.parse(options.body).shopCode]);
      if (!online) throw new Error("offline");
      bound = true;
      return response({ shopId: 71, shopName: "校园创客店" });
    }
    if (url.endsWith("customer/orders")) return response({ id: 10 });
    throw new Error(url);
  };
  const first = createClient(transport, {
    href: "https://client.example/x/l3dp/h5?shopCode=shop-A#/quote",
    storage: new Map(),
  });
  first.client.saveSession(originalSession);
  await assert.rejects(first.client.loadAccount());
  const reopened = createClient(transport, { storage: first.storage });
  await assert.rejects(reopened.client.loadAccount());
  assert.equal(reopened.client.shopBindingPending(), true);
  await assert.rejects(
    reopened.client.api("customer/orders", { method: "POST" }),
    /尚未确认门店归属/,
  );

  user = 24;
  first.client.saveSession(null);
  assert.equal(first.client.pendingShopCode.value, "");
  assert.equal(first.pageStorage.has("l3dp.h5.shopCode"), false);
  assert.equal(
    new URL(first.location.href).searchParams.has("shopCode"),
    false,
  );
  first.client.saveSession({ accessToken: "other", refreshToken: "other-rt" });
  await first.client.loadAccount();
  assert.equal(first.client.shopBindingPending(), false);
  assert.equal(
    (await first.client.api("customer/orders", { method: "POST" })).id,
    10,
  );

  user = 17;
  online = true;
  first.client.saveSession({ accessToken: "again", refreshToken: "again-rt" });
  await first.client.loadAccount();
  assert.equal(first.client.account.registration.shopId, 71);
  assert.equal(first.client.account.registration.registeredAt, 0);
  assert.equal(first.client.shopBindingPending(), false);
  assert.deepEqual(calls, [
    [17, "shop-A"],
    [17, "shop-A"],
    [17, "shop-A"],
  ]);
  assert.deepEqual([...first.storage.keys()], [sessionKey]);
});

test("a second scan waits for the first valid shop, including across a failed retry", async (t) => {
  for (const first of [
    "valid",
    "closed",
    "malformed code",
    "offline",
    "quota",
  ]) {
    await t.test(first, async () => {
      const key = "l3dp.h5.shopCode.17";
      const storage = new Map([
        [sessionKey, JSON.stringify(originalSession)],
        [key, first],
      ]);
      const attempted = [];
      let shopId = 0;
      if (first === "quota")
        storage.set = () => {
          throw new Error("Storage full");
        };
      const transport = async (url, options) => {
        if (url.endsWith("user/profile"))
          return response({ id: 17, username: "13800138000" });
        if (url.endsWith("customer/registration"))
          return response({ customerId: 9, shopId, registeredAt: 0 });
        if (url.endsWith("customer/shop")) {
          const code = JSON.parse(options.body).shopCode;
          attempted.push(code);
          if (code === "offline" && attempted.length === 1)
            throw new Error("offline");
          if (["closed", "offline", "quota"].includes(code))
            return response(null, 404, { errorCode: "L3DP_NOT_FOUND" });
          shopId = code === "valid" ? 71 : 72;
          return response({ shopId, shopName: code });
        }
        if (url.endsWith("customer/orders")) return response({ shopId });
        throw new Error(url);
      };
      let { client, location } = createClient(transport, {
        storage,
        href: "https://client.example/x/l3dp/h5?shopCode=new-shop#/quote",
      });
      if (first === "offline") {
        await assert.rejects(client.loadAccount());
        await assert.rejects(client.api("customer/orders", { method: "POST" }));
        client = createClient(transport, { storage }).client;
      }
      assert.equal(await client.loadAccount(), undefined);
      assert.deepEqual(
        attempted,
        {
          valid: ["valid"],
          closed: ["closed", "new-shop"],
          "malformed code": ["new-shop"],
          offline: ["offline", "offline", "new-shop"],
          quota: ["quota", "new-shop"],
        }[first],
      );
      assert.equal(client.shopBindingPending(), false);
      assert.equal(storage.has(key), false);
      assert.equal(new URL(location.href).searchParams.has("shopCode"), false);
      const order = await client.api("customer/orders", { method: "POST" });
      assert.equal(order.shopId, first === "valid" ? 71 : 72);
    });
  }
});

test("an unregistered account cannot bypass a pending scan in another tab", async () => {
  let online = false;
  let bound = false;
  let orders = 0;
  const transport = async (url) => {
    if (url === "/api/v1/user/profile")
      return response({ id: 17, username: "13800138000" });
    if (url.endsWith("customer/registration"))
      return response({
        customerId: 4,
        registeredAt: 0,
        shopId: bound ? 71 : 0,
      });
    if (url.endsWith("customer/shop")) {
      if (!online) throw new Error("offline");
      bound = true;
      return response({ shopId: 71, shopName: "校园创客店" });
    }
    if (url.endsWith("customer/orders")) return response({ id: ++orders });
    throw new Error(url);
  };
  const checkout = createClient(transport);
  await checkout.client.loadAccount();
  const scan = createClient(transport, {
    storage: checkout.storage,
    shopCode: "shop-A",
  });
  await assert.rejects(scan.client.loadAccount());
  const submit = () =>
    checkout.client.api("customer/orders", { method: "POST" });
  await assert.rejects(submit(), /尚未确认门店归属/);
  assert.equal(orders, 0);
  online = true;
  await scan.client.loadAccount();
  assert.equal((await submit()).id, 1);
});

test("a registered direct customer can order while another tab scans, fails and retries", async () => {
  const profile = deferred();
  let offline = false,
    bound = 0,
    orders = 0;
  const calls = [];
  const transport = async (url, options) => {
    if (url.endsWith("user/profile"))
      return offline
        ? profile.promise
        : response({ id: 17, username: "13800138000" });
    if (url.endsWith("customer/registration"))
      return response({ customerId: 4, registeredAt: 1, shopId: bound });
    if (url.endsWith("customer/shop")) {
      calls.push(JSON.parse(options.body).shopCode);
      bound = 71;
      return response({ shopId: bound, shopName: "A" });
    }
    if (url.endsWith("customer/orders"))
      return response({ id: ++orders, shopId: bound });
    throw Error(url);
  };
  const checkout = createClient(transport);
  await checkout.client.loadAccount();
  const submit = () =>
    checkout.client.api("customer/orders", { method: "POST" });
  offline = true;
  const scan = createClient(transport, {
    storage: checkout.storage,
    shopCode: "A",
  });
  const loading = scan.client.loadAccount();
  assert.equal((await submit()).shopId, 0);
  profile.resolve(response(null, 503));
  await assert.rejects(loading);
  assert.equal((await submit()).shopId, 0);
  assert.equal(orders, 2);
  offline = false;
  const reopened = createClient(transport, {
    storage: checkout.storage,
    shopCode: "B",
  });
  await reopened.client.loadAccount();
  assert.deepEqual(calls, []);
  assert.equal((await submit()).shopId, 0);
  assert.equal(checkout.storage.size, 1);
});

test("an unresolved scan never follows another login when the profile lookup fails", async () => {
  const scan = createClient(async () => response(null, 503), { shopCode: "A" });
  await assert.rejects(scan.client.loadAccount());
  const next = { accessToken: "other", refreshToken: "other-r" };
  scan.client.saveSession(null);
  scan.client.saveSession(next);
  assert.equal(scan.client.pendingShopCode.value, "");
  assert.deepEqual(JSON.parse(scan.storage.get(sessionKey)), next);
});

test("an expired login before profile verification retains the fresh scan through sign-in", async () => {
  let expired = true,
    bound = 0;
  const received = [];
  const { client } = createClient(
    async (url, options) => {
      if (expired) return response(null, 401);
      if (url.endsWith("user/profile"))
        return response({ id: 18, username: "13800138000" });
      if (url.endsWith("customer/registration"))
        return response({ customerId: 6, shopId: bound });
      if (url.endsWith("customer/shop")) {
        received.push(JSON.parse(options.body).shopCode);
        bound = 11;
        return response({ shopId: bound });
      }
      throw Error(url);
    },
    { shopCode: "fresh-shop" },
  );
  await assert.rejects(client.loadAccount());
  assert.equal(client.session.value, null);
  expired = false;
  client.saveSession({ accessToken: "active", refreshToken: "fresh" });
  await client.loadAccount();
  assert.deepEqual(received, ["fresh-shop"]);
  assert.equal(client.account.registration.shopId, 11);
});

test("a new scan during token refresh cannot block a registered direct order", async () => {
  let attempts = 0;
  const { client, storage } = createClient(async (url) => {
    if (url === "/api/v1/user/profile")
      return response({ id: 17, username: "13800138000" });
    if (url.endsWith("customer/registration"))
      return response({ customerId: 4, registeredAt: 1, shopId: 0 });
    if (url === "/api/v1/auth/refresh") {
      storage.set("l3dp.h5.shopCode.17", "shop-A");
      return response({ ...originalSession, accessToken: "renewed" });
    }
    if (url.endsWith("customer/orders"))
      return ++attempts === 1 ? response(null, 401) : response({ id: 10 });
    throw new Error(url);
  });
  await client.loadAccount();
  const order = await client.api("customer/orders", { method: "POST" });
  assert.equal(order.id, 10);
  assert.equal(attempts, 2);
});

test("a failed profile or registration read cannot silently fall back to a direct order", async () => {
  for (const failed of ["/api/v1/user/profile", "/customer/registration"]) {
    let online = false;
    let orders = 0;
    const { client } = createClient(async (url) => {
      if (!online && url.endsWith(failed)) return response(null, 503);
      if (url === "/api/v1/user/profile")
        return response({ id: 17, username: "13800138000" });
      if (url.endsWith("customer/registration"))
        return response({ customerId: 4, shopId: 0, registeredAt: 1 });
      if (url.endsWith("customer/orders")) return response({ id: ++orders });
      throw new Error(url);
    });
    await assert.rejects(client.loadAccount());
    const submit = () => client.api("customer/orders", { method: "POST" });
    await assert.rejects(submit(), /尚未确认门店归属/);
    assert.equal(orders, 0);
    online = true;
    await client.loadAccount();
    assert.equal((await submit()).id, 1);
  }
});

test("a registration outage preserves a verified scan until the server rejects the code", async () => {
  let offline = true;
  let bindings = 0;
  const transport = async (url) => {
    if (url === "/api/v1/user/profile")
      return response({ id: 91, username: "13800138000" });
    if (url.endsWith("customer/registration"))
      return offline
        ? response(null, 503)
        : response({ customerId: 4, registeredAt: 0, shopId: 0 });
    if (url.endsWith("customer/shop")) {
      bindings++;
      return response(null, 200, { code: 51, errorCode: "L3DP_NOT_FOUND" });
    }
    throw new Error(url);
  };
  const { client, storage } = createClient(transport, { shopCode: "closed" });
  await assert.rejects(client.loadAccount());
  offline = false;
  const reopened = createClient(transport, { storage });
  assert.match(await reopened.client.loadAccount(), /商户码无效/);
  assert.equal(reopened.client.shopBindingPending(), false);
  await createClient(transport, { storage }).client.loadAccount();
  assert.equal(bindings, 1);
});

test("direct orders and permanently bound accounts do not wait for another scan", async () => {
  for (const shopId of [0, 42]) {
    const { client } = createClient(
      async (url) => {
        if (url === "/api/v1/user/profile")
          return response({ id: 17, username: "13800138000" });
        if (url.endsWith("customer/shop"))
          throw new Error("an existing binding should not need another write");
        if (url.endsWith("customer/registration"))
          return response({ customerId: 7, shopId, registeredAt: 1 });
        if (url.endsWith("customer/orders")) return response({ id: 10 });
        return response({});
      },
      { shopCode: "another-shop" },
    );
    await client.loadAccount();
    assert.equal(client.shopBindingPending(), false);
    assert.equal(client.pendingShopCode.value, "");
    assert.equal(client.account.registration.shopId, shopId);
    const order = await client.api("customer/orders", { method: "POST" });
    assert.equal(order.id, 10);
  }
});

test("a zero-shop response clears pending scans only after concurrent direct registration is confirmed", async () => {
  for (const registeredAt of [0, 1]) {
    let writes = 0;
    const { client, storage, location } = createClient(
      async (url) => {
        if (url.endsWith("user/profile"))
          return response({ id: 17, username: "13800138000" });
        if (url.endsWith("customer/registration"))
          return response({
            customerId: 4,
            shopId: 0,
            registeredAt: writes ? registeredAt : 0,
          });
        if (url.endsWith("customer/shop")) {
          writes++;
          return response({ id: 4, shopId: 0, shopName: "", boundAt: 0 });
        }
        throw Error(url);
      },
      { href: "https://client.example/x/l3dp/h5?shopCode=new#/quote" },
    );
    storage.set("l3dp.h5.shopCode.17", "prior");
    if (registeredAt) {
      await client.loadAccount();
      assert.equal(client.account.registration.registeredAt, 1);
      assert.equal(client.account.registration.shopId, 0);
      assert.equal(new URL(location.href).searchParams.has("shopCode"), false);
    } else {
      await assert.rejects(client.loadAccount(), /尚未确认门店归属/);
    }
    assert.equal(writes, 1);
    assert.equal(client.shopBindingPending(), !registeredAt);
    assert.equal(storage.has("l3dp.h5.shopCode.17"), !registeredAt);
  }
});

test("malformed shop codes are discarded locally before API validation can block readiness", async (t) => {
  for (const shopCode of [
    "a".repeat(33),
    "shop with spaces",
    "门店一",
    "<invalid>",
  ]) {
    await t.test(shopCode, async () => {
      const {
        client,
        pageStorage: storage,
        location,
      } = createClient(
        async (url) => {
          assert.notEqual(
            url,
            "/x/l3dp/api/v1/customer/shop",
            "malformed code must not be submitted",
          );
          if (url === "/api/v1/user/profile")
            return response({ username: "13800138000" });
          if (url.endsWith("customer/registration"))
            return response({ customerId: 7, shopId: 0 });
          return response({ list: [{ value: "ready", label: "解析完成" }] });
        },
        {
          href: `https://client.example/x/l3dp/h5?shopCode=${encodeURIComponent(shopCode)}#/quote`,
        },
      );
      assert.match(await client.ready(), /商户码无效/);
      assert.equal(client.pendingShopCode.value, "");
      assert.equal(storage.has("l3dp.h5.shopCode"), false);
      assert.equal(new URL(location.href).searchParams.has("shopCode"), false);
      assert.equal(Object.keys(client.dictionaries).length, 7);
    });
  }
});

test("payment-channel conflicts preserve the exact owned channel and payment correlation", async () => {
  const { client } = createClient(async () =>
    response(null, 200, {
      code: 51,
      errorCode: "L3DP_PAYMENT_CHANNEL_CONFLICT",
      messageParams: { channel: "wx_native", paymentNo: "OWNED_PAYMENT" },
    }),
  );
  await assert.rejects(
    client.request("/payment", { method: "POST" }),
    (error) => {
      assert.equal(error.errorCode, "L3DP_PAYMENT_CHANNEL_CONFLICT");
      assert.equal(error.messageParams.channel, "wx_native");
      assert.equal(error.messageParams.paymentNo, "OWNED_PAYMENT");
      assert.match(error.message, /已有未结束的支付/);
      return true;
    },
  );
});

test("WeChat authorization drops malformed scans before login but keeps valid attribution codes", async (t) => {
  for (const shopCode of [
    "a".repeat(33),
    "shop with spaces",
    "门店一",
    "SHOP_71-a",
  ]) {
    await t.test(shopCode, () => {
      const {
        client,
        pageStorage: storage,
        location,
      } = createClient(
        () => {
          throw new Error(
            "authorization URL preparation must not send a request",
          );
        },
        {
          href: `https://client.example/x/l3dp/h5?shopCode=${encodeURIComponent(shopCode)}&from=merchant#/quote`,
        },
      );
      client.saveSession(null);
      const url = new URL(client.wechatAuthorizationURL(), location.href);
      const valid = shopCode === "SHOP_71-a";
      assert.equal(url.pathname, "/x/l3dp/api/v1/auth/wechat/authorize");
      assert.equal(url.searchParams.get("shopCode"), valid ? shopCode : null);
      assert.equal(client.pendingShopCode.value, valid ? shopCode : "");
      assert.equal(
        storage.get("l3dp.h5.shopCode") ?? null,
        valid ? shopCode : null,
      );
      const landing = new URL(location.href);
      assert.equal(
        landing.searchParams.get("shopCode"),
        valid ? shopCode : null,
      );
      assert.equal(landing.searchParams.get("from"), "merchant");
      assert.equal(landing.hash, "#/quote");
    });
  }
});

test("material unit prices preserve fractional fen without rounding", () => {
  const { client } = createClient(() => {
    throw new Error("unit price display must not perform HTTP requests");
  });
  for (const [fen, yuan] of [
    ["20.123456", "¥0.20123456"],
    ["0.1", "¥0.001"],
    ["100", "¥1.00"],
    ["25", "¥0.25"],
    ["1234567890.123456", "¥12345678.90123456"],
  ]) {
    assert.equal(
      client.unitPrice(fen),
      yuan,
      `exact unit price for ${fen} fen`,
    );
  }
});

// These projections validate the client boundary only. No provider or financial transaction is invoked.
const paymentSource = new URL(
  "../../frontend/client/payment.ts",
  import.meta.url,
);
const paymentExports = {};
vm.runInNewContext(
  ts.transpileModule(readFileSync(paymentSource, "utf8"), {
    compilerOptions: {
      target: ts.ScriptTarget.ES2022,
      module: ts.ModuleKind.CommonJS,
    },
  }).outputText,
  { exports: paymentExports, URL },
  { filename: fileURLToPath(paymentSource) },
);
const paymentProjection = {
  id: 1,
  paymentNo: "CLIENT_BOUNDARY_ONLY",
  orderId: 7,
  channel: "wx_native",
  status: "waiting",
  amountFen: 1234,
  paidAt: 0,
  sandbox: false,
  codeUrl: "weixin://wxpay/bizpayurl?pr=NOT_A_REAL_PAYMENT",
};

test("only unresolved payment facts lock the original payment channel", () => {
  assert.equal(paymentExports.pendingPaymentChannel(null), null);
  for (const channel of ["wx_native", "ali_wap"])
    for (const status of [
      "created",
      "waiting",
      "unknown",
      "success",
      "closed",
      "failed",
    ])
      assert.equal(
        paymentExports.pendingPaymentChannel({
          ...paymentProjection,
          channel,
          status,
        }),
        ["created", "waiting", "unknown"].includes(status) ? channel : null,
      );
});

test("payment credentials are bound to the selected order, exact fen and channel", () => {
  assert.doesNotThrow(() =>
    paymentExports.validatePayment(paymentProjection, 7, 1234, "wx_native"),
  );
  for (const changed of [
    { orderId: 8 },
    { amountFen: 1235 },
    { amountFen: 12.34 },
    { amountFen: 0 },
    { amountFen: Number.MAX_SAFE_INTEGER + 1 },
    { paymentNo: "" },
    { channel: "ali_wap" },
    { status: "unverified-success" },
    { sandbox: undefined },
  ])
    assert.throws(() =>
      paymentExports.validatePayment(
        { ...paymentProjection, ...changed },
        7,
        1234,
        "wx_native",
      ),
    );
});

test("payment URL validation rejects arbitrary redirects, HTML and application schemes", () => {
  assert.equal(
    paymentExports.paymentCredentialURL(paymentProjection),
    paymentProjection.codeUrl,
  );
  for (const codeUrl of [
    "javascript:alert(1)",
    "https://wxpay/bizpayurl?pr=fake",
    "weixin://other/bizpayurl?pr=fake",
    "weixin://wxpay/other?pr=fake",
    "weixin://wxpay/bizpayurl?pr=",
    "weixin://user@wxpay/bizpayurl?pr=fake",
    "weixin://wxpay:123/bizpayurl?pr=fake",
    "weixin://wxpay/bizpayurl?pr=fake#fragment",
  ])
    assert.throws(() =>
      paymentExports.paymentCredentialURL({ ...paymentProjection, codeUrl }),
    );
  for (const hostname of ["openapi.alipay.com", "mapi.alipay.com"])
    assert.equal(
      paymentExports.paymentCredentialURL({
        ...paymentProjection,
        channel: "ali_wap",
        payUrl: `https://${hostname}/gateway.do?out_trade_no=UI_ONLY`,
      }),
      `https://${hostname}/gateway.do?out_trade_no=UI_ONLY`,
    );
  for (const payUrl of [
    '<form action="https://openapi.alipay.com/gateway.do"></form>',
    "javascript:alert(1)",
    "http://openapi.alipay.com/gateway.do",
    "https://openapi.alipay.com.attacker.test/gateway.do",
    "https://openapi.alipay.com@attacker.test/gateway.do",
    "https://attacker@openapi.alipay.com/gateway.do",
    "https://openapi.alipay.com:8443/gateway.do",
    "https://openapi.alipay.com/other",
    "https://openapi.alipay.com/gateway.do#fragment",
  ])
    assert.throws(() =>
      paymentExports.paymentCredentialURL({
        ...paymentProjection,
        channel: "ali_wap",
        payUrl,
      }),
    );
  for (const channel of ["wx_native", "ali_wap"])
    assert.throws(
      () =>
        paymentExports.paymentCredentialURL({
          ...paymentProjection,
          channel,
          sandbox: true,
          payUrl: "https://openapi.alipay.com/gateway.do?test=1",
        }),
      /沙箱／测试支付/,
    );
});

test("H5 rejects old usernames and malformed mobiles before contacting the host", async () => {
  let calls = 0;
  const { client } = createClient(async () => {
    calls++;
    return response({});
  });
  for (const phone of [
    "",
    "nickname",
    "12345678901",
    "1380013800",
    "138001380001",
    " 13800138000",
  ]) {
    await assert.rejects(client.phoneLogin(phone, "password"), /手机号/);
    await assert.rejects(
      client.phoneLogin(phone, "password", {
        email: "owner@example.test",
        nickname: "nickname",
      }),
      /手机号/,
    );
  }
  assert.equal(calls, 0);
});

test("H5 uses the unique mobile login name and sends recovery email and nickname only on registration", async () => {
  const calls = [];
  const { client } = createClient(async (url, options) => {
    calls.push([url, JSON.parse(options.body)]);
    return response(url.endsWith("register") ? { userId: 1 } : originalSession);
  });
  const phone = "13800138000",
    password = "test-password";
  const result = await client.phoneLogin(phone, password, {
    email: "owner@example.test",
    nickname: "  old_name  ",
  });
  assert.equal(result.accessToken, originalSession.accessToken);
  assert.deepEqual(calls, [
    [
      "/api/v1/auth/register",
      {
        username: phone,
        password,
        email: "owner@example.test",
        nickname: "old_name",
      },
    ],
    ["/api/v1/auth/login", { username: phone, password, clientType: "mobile" }],
  ]);
  await client.phoneLogin(phone, password, {
    email: "owner@example.test",
    nickname: "",
  });
  assert.equal(calls[2][1].nickname, "用户8000");
  assert.equal(
    client.profileNickname({ username: phone, nickname: phone }),
    "",
  );
  assert.equal(
    client.profileNickname({ username: phone, nickname: "old_name" }),
    "old_name",
  );
});

test("registration and login never surface raw errors or continue after a failed signup", async () => {
  for (const [registration, errorCode, expected] of [
    [true, "", "注册失败，请换个手机号或联系客服。"],
    [true, "AUTH_REGISTER_EMAIL_EXISTS", "该邮箱已被使用，请更换邮箱。"],
    [true, "AUTH_REGISTER_RATE_LIMITED", "注册过于频繁，请稍后重试。"],
    [true, "AUTH_REGISTER_DISABLED", "暂未开放注册，请联系客服。"],
    [false, "AUTH_USER_DISABLED", "账号已停用，请联系客服。"],
    [false, "UNKNOWN", "登录未成功，请稍后重试或联系客服。"],
  ]) {
    const calls = [];
    const { client } = createClient(async (url) => {
      calls.push(url);
      return response(null, 200, {
        code: 50,
        errorCode,
        message: "INSERT INTO sys_user VALUES ('sensitive')",
        messageParams: { detail: "sensitive" },
      });
    });
    await assert.rejects(
      client.phoneLogin(
        "13800138000",
        "example",
        registration ? { email: "new@example.test", nickname: "" } : undefined,
      ),
      (error) => {
        assert.equal(error.message, expected);
        assert.equal(error.errorCode, errorCode);
        assert.equal(Object.keys(error.messageParams).length, 0);
        return true;
      },
    );
    assert.deepEqual(calls, [
      registration ? "/api/v1/auth/register" : "/api/v1/auth/login",
    ]);
  }
});

test("H5 duplicate phone never logs into the existing account", async () => {
  const calls = [];
  const { client } = createClient(async (url) => {
    calls.push(url);
    return response(null, 409, { errorCode: "AUTH_REGISTER_USERNAME_EXISTS" });
  });
  await assert.rejects(
    client.phoneLogin("13800138000", "test-password", {
      email: "new@example.test",
      nickname: "customer",
    }),
    /手机号已注册/,
  );
  assert.deepEqual(calls, ["/api/v1/auth/register"]);
});

test("painting references accept JPEG/PNG up to 5 MiB and reject a fourth file", () => {
  const { client } = createClient(() => {});
  const image = { name: "效果.JPEG", size: 5 * 1024 * 1024 };
  assert.equal(client.paintingImageIssue(image, 2), "");
  assert.equal(client.paintingImageIssue({ ...image, name: "a.png" }, 0), "");
  assert.match(
    client.paintingImageIssue({ ...image, size: image.size + 1 }, 0),
    /5MB/,
  );
  assert.match(client.paintingImageIssue({ ...image, size: 0 }, 0), /不能为空/);
  assert.match(
    client.paintingImageIssue({ ...image, name: "a.png.svg" }, 0),
    /JPG/,
  );
  assert.match(client.paintingImageIssue(image, 3), /3张/);
});

test("pending checkout replays only the original owner's painting reference IDs across navigation", () => {
  const { client, pageStorage } = createClient(() => {});
  client.account.profile = { id: 7 };
  client.account.registration = { customerId: 3, registeredAt: 1 };
  const body = {
    idempotencyKey: "paint-order",
    shippingProduct: "1",
    items: [{ modelId: 3 }],
    painting: true,
    paintingFileIds: ["a".repeat(32), "b".repeat(32)],
  };
  client.rememberCheckout(body);
  const next = createClient(() => {});
  next.pageStorage.set(
    "l3dp.h5.pendingCheckout",
    pageStorage.get("l3dp.h5.pendingCheckout"),
  );
  next.client.account.profile = { id: 7 };
  next.client.account.registration = { customerId: 4, registeredAt: 1 };
  assert.equal(next.client.resumeCheckout(), null);
  next.client.account.registration.customerId = 3;
  assert.deepEqual(
    JSON.parse(JSON.stringify(next.client.resumeCheckout())),
    body,
  );
});

test("WeChat login consumes only a fresh internal destination in the initiating tab", () => {
  for (const route of [
    "orders/42",
    "orders?status=pending_payment",
    "quote",
    "mine",
    "support?orderId=7",
    "//other.host",
    "https://other.host",
    "orders/42?url=other",
    "orders/../admin",
  ]) {
    const { client, pageStorage } = createClient(
      () => assert.fail("unexpected network"),
      {
        href: "https://client.example/x/l3dp/h5#/" + route,
      },
    );
    client.wechatAuthorizationURL();
    assert.equal(
      client.takeWechatDestination(),
      route.includes("other") || route.includes("admin") ? "home" : route,
    );
    assert.equal(client.takeWechatDestination(), "home");
    pageStorage.set("l3dp.h5.wechatDestination", "1:quote");
    assert.equal(client.takeWechatDestination(), "home");
  }
});

test("optional WeChat profile consent keeps the original destination and hides generated names", () => {
  const { client } = createClient(() => assert.fail("unexpected network"), {
    href: "https://client.example/x/l3dp/h5#/orders/7",
  });
  client.wechatAuthorizationURL();
  const url = new URL(
    client.wechatAuthorizationURL(true),
    "https://client.example",
  );
  assert.equal(url.searchParams.get("profile"), "true");
  assert.equal(client.takeWechatDestination(), "orders/7");
  assert.equal(
    client.profileNickname({
      username: "oidc-abcd1234abcd1234",
      nickname: "oidc-abcd1234abcd1234",
    }),
    "",
  );
});

test("restoring a non-mobile account clears its login before attributing a shop", async () => {
  const calls = [];
  const { client, storage } = createClient(
    async (url) => {
      calls.push(url);
      if (url.endsWith("user/profile"))
        return response({ id: 3, username: "oidc-123456789abcdef0" });
      return response({ customerId: 4, registeredAt: 1 });
    },
    { shopCode: "shop-A" },
  );
  await assert.rejects(client.loadAccount(), /绑定手机号/);
  assert.equal(client.session.value, null);
  assert.equal(storage.has(sessionKey), false);
  assert.equal(client.account.registration, null);
  assert.equal(client.pendingShopCode.value, "shop-A");
  assert.ok(!calls.some((url) => url.endsWith("customer/shop")));
});

test("new mobile passwords must survive the host registration trim unchanged", async () => {
  const calls = [];
  const { client } = createClient(async (url) => calls.push(url));
  for (const password of [" Example123", "Example123 ", "      "]) {
    await assert.rejects(
      client.phoneLogin("13800138000", password, {
        email: "mobile@example.test",
        nickname: "",
      }),
      /空格/,
    );
  }
  assert.deepEqual(calls, []);
});
