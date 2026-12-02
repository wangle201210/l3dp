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

// Each fixture has its own module state and storage; only Vue's ref/reactive primitives are shimmed.
function createClient(fetch) {
  const storage = new Map([[sessionKey, JSON.stringify(originalSession)]]);
  const exports = {};
  vm.runInNewContext(
    compiled,
    {
      exports,
      require(name) {
        assert.equal(name, "vue");
        return { reactive: (value) => value, ref: (value) => ({ value }) };
      },
      sessionStorage: {
        getItem: (key) => storage.get(key) ?? null,
        setItem: (key, value) => storage.set(key, String(value)),
        removeItem: (key) => storage.delete(key),
      },
      navigator: { userAgent: "H5 client test" },
      location: { href: "https://client.example/x/l3dp/h5", hash: "" },
      fetch,
      Headers,
      FormData,
      Response,
      URL,
      URLSearchParams,
      AbortController,
      setTimeout,
      clearTimeout,
      crypto,
    },
    { filename: fileURLToPath(sourceURL) },
  );
  return { client: exports, storage };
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

function deferred() {
  let resolve, reject;
  const promise = new Promise((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}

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

test("failed refresh clears only the account that started it", async (t) => {
  for (const changed of [false, true]) {
    await t.test(
      changed ? "new account remains" : "expired account exits",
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
        refresh.reject(new Error("network disconnected"));
        await assert.rejects(pending);
        assert.equal(
          client.session.value?.accessToken ?? null,
          changed ? "next-account" : null,
        );
      },
    );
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
