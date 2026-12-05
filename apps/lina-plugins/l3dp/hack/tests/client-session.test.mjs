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

test("preview resource errors remain structured Chinese errors even on a successful HTTP response", async () => {
  const { client } = createClient(async () =>
    response(null, 200, { code: 51, errorCode: "L3DP_PREVIEW_TOO_LARGE" }),
  );
  await assert.rejects(
    client.request("/preview", { responseReturn: "response" }),
    (error) => {
      assert.equal(error.errorCode, "L3DP_PREVIEW_TOO_LARGE");
      assert.match(error.message, /32MiB/);
      return true;
    },
  );
});

// Each fixture has its own module state and storage; only Vue's ref/reactive primitives are shimmed.
function createClient(
  fetch,
  { href = "https://client.example/x/l3dp/h5", shopCode } = {},
) {
  const storage = new Map([[sessionKey, JSON.stringify(originalSession)]]);
  if (shopCode) storage.set("l3dp.h5.shopCode", shopCode);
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
        assert.equal(name, "vue");
        return { reactive: (value) => value, ref: (value) => ({ value }) };
      },
      sessionStorage: {
        getItem: (key) => storage.get(key) ?? null,
        setItem: (key, value) => storage.set(key, String(value)),
        removeItem: (key) => storage.delete(key),
      },
      navigator: { userAgent: "H5 client test" },
      location,
      history,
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
  return { client: exports, storage, location, history };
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

test("invalid shop codes are removed without losing the login, account or dictionaries", async (t) => {
  for (const errorCode of ["L3DP_NOT_FOUND", "L3DP_INVALID"]) {
    await t.test(errorCode, async () => {
      let bindings = 0;
      const { client, storage, location, history } = createClient(
        async (url) => {
          if (url === "/api/v1/user/profile")
            return response({ username: "customer", nickname: "客户" });
          if (url.endsWith("customer/registration"))
            return response({ customerId: 7, shopId: 0, registeredAt: 1 });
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
      assert.equal(client.account.profile.username, "customer");
      assert.equal(client.account.registration.customerId, 7);
      assert.equal(Object.keys(client.dictionaries).length, 6);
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

test("transient shop failures retain attribution intent while dictionaries still load", async (t) => {
  for (const failure of ["network", "provider-unavailable"]) {
    await t.test(failure, async () => {
      let failing = true,
        bound = false;
      const { client, storage, location } = createClient(
        async (url) => {
          if (url === "/api/v1/user/profile")
            return response({ username: "customer" });
          if (url.endsWith("customer/registration"))
            return response({
              customerId: 7,
              shopId: bound ? 71 : 0,
              registeredAt: 1,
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
      assert.equal(Object.keys(client.dictionaries).length, 6);
      assert.equal(client.pendingShopCode.value, "valid-code");
      assert.equal(storage.get("l3dp.h5.shopCode"), "valid-code");
      assert.equal(
        new URL(location.href).searchParams.get("shopCode"),
        "valid-code",
      );
      assert.equal(client.session.value.accessToken, "original");
      failing = false;
      assert.equal(await client.ready(), "");
      assert.equal(client.account.registration.shopId, 71);
      assert.equal(client.account.shopName, "校园创客店");
      assert.equal(client.pendingShopCode.value, "");
      assert.equal(storage.has("l3dp.h5.shopCode"), false);
      assert.equal(new URL(location.href).searchParams.get("shopCode"), null);
    });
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
      const { client, storage, location } = createClient(
        async (url) => {
          assert.notEqual(
            url,
            "/x/l3dp/api/v1/customer/shop",
            "malformed code must not be submitted",
          );
          if (url === "/api/v1/user/profile")
            return response({ username: "customer" });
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
      assert.equal(Object.keys(client.dictionaries).length, 6);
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
      const { client, storage, location } = createClient(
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
