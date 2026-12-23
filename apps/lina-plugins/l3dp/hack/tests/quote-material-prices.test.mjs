// Execute the actual quote setup and line-indexing helper with controlled response order; no local volume/weight calculation substitutes server prices.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";
const requireClient = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const ts = requireClient("typescript");
const settle = async () => {
  for (let i = 0; i < 12; i++) await Promise.resolve();
};
function deferred() {
  let resolve;
  const promise = new Promise((yes) => {
    resolve = yes;
  });
  return { promise, resolve };
}
function compile(source, mocks, globals = {}) {
  const context = {
    exports: {},
    require: (name) => mocks[name] || {},
    AbortController,
    URLSearchParams,
    ...globals,
  };
  vm.runInNewContext(
    ts.transpileModule(source, {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
        esModuleInterop: true,
      },
    }).outputText,
    context,
  );
  return { ...context.exports, ...context.bindings };
}
const helper = compile(
  readFileSync(
    new URL(
      "../../frontend/client/views/quote-material-prices.ts",
      import.meta.url,
    ),
    "utf8",
  ),
  {},
);
const { planMaterialBatch } = compile(
  readFileSync(
    new URL(
      "../../frontend/client/views/quote-batch-materials.ts",
      import.meta.url,
    ),
    "utf8",
  ),
  {},
);
const shipping = compile(
  readFileSync(
    new URL("../../frontend/shared/shipping-address.ts", import.meta.url),
    "utf8",
  ),
  {},
  { TextEncoder },
);
const recipient = {
  digest: "d".repeat(64),
  receiverName: "王女士",
  receiverPhone: "13800000000",
  province: "广东省",
  city: "深圳市",
  address: "科技路1号",
};
const row = (modelId, materialId, quantity, goodsAmountFen) => ({
  modelId,
  materialId,
  quantity,
  goodsAmountFen,
  unitAmountFen: goodsAmountFen / quantity,
  materialSnapshot: { version: 1 },
  pricingSnapshot: {
    policyVersion: 1,
    postProcesses: [{ code: "polish", name: "打磨" }],
  },
});
function quotation(items) {
  return {
    quoteDigest: "ab".repeat(32),
    pricingSnapshot: {
      policyVersion: 1,
      shippingProduct: "2",
      shippingWeightG: 1100,
      packagingWeightG: 200,
    },
    items,
    totalAmountFen: 999999999,
    goodsAmountFen: 999999000,
    shippingAmountFen: 800,
    rushAmountFen: 1500,
  };
}

// Reload the real H5 session module against a per-test tab store to cover navigation and hard refresh.
function login(tab = new Map(), accountId = 17, customerId = 9) {
  const client = compile(
    readFileSync(
      new URL("../../frontend/client/client.ts", import.meta.url),
      "utf8",
    ),
    { vue: requireClient("vue"), "./preview-cache": { forgetPreview() {} } },
    {
      location: { href: "https://client.example/x/l3dp/h5" },
      navigator: { userAgent: "H5" },
      URL,
      localStorage: {
        getItem: () =>
          JSON.stringify({ accessToken: "access", refreshToken: "refresh" }),
      },
      sessionStorage: {
        getItem: (key) => tab.get(key) || null,
        setItem: (key, value) => tab.set(key, value),
        removeItem: (key) => tab.delete(key),
      },
    },
  );
  client.account.profile = { id: accountId };
  client.account.registration = { customerId, registeredAt: 1 };
  return client;
}
function fixture(respond, reactive = false, client = login()) {
  const calls = [],
    timers = new Map(),
    watches = [],
    unmounted = [],
    deactivated = [];
  let timerID = 0,
    mount;
  const raw = readFileSync(
    new URL("../../frontend/client/views/Quote.vue", import.meta.url),
    "utf8",
  ).match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  const names = [
    "step",
    "selected",
    "models",
    "materials",
    "policy",
    "loadMaterialPage",
    "materialPage",
    "knownMaterials",
    "reloadModels",
    "showModels",
    "checkoutKey",
    "selections",
    "batchOpen",
    "applyBatch",
    "materialSummary",
    "showIndividual",
    "posts",
    "expedited",
    "shippingProduct",
    "previewPending",
    "orderPreview",
    "postAmounts",
    "materialDropdown",
    "refreshSelectedPrices",
    "scheduleMaterialPrices",
    "livePrices",
    "optionPrices",
    "printSubtotal",
    "priceError",
    "stopMaterialPrices",
    "materialOptions",
    "next",
    "quotation",
    "printItems",
    "addMaterial",
    "removeMaterial",
    "backToStep",
    "loading",
    "submitting",
    "uncertain",
    "restoredSubmission",
    "addressId",
    "addressOpen",
    "remark",
    "place",
    "bytes",
    "error",
  ];
  const result = compile(
    raw + `\nglobalThis.bindings={${names.join(",")}}`,
    {
      vue: {
        ref: (value) => ({ value }),
        computed: (fn) => ({
          get value() {
            return fn();
          },
        }),
        reactive: (value) => value,
        watch: (source, cb) => watches.push({ source, cb }),
        ...(reactive ? requireClient("vue") : {}),
        onMounted(cb) {
          mount = cb;
        },
        onUnmounted: (cb) => unmounted.push(cb),
        onDeactivated: (cb) => deactivated.push(cb),
      },
      "./quote-material-prices": helper,
      "../../shared/shipping-address": shipping,
      "ant-design-vue": { message: { success() {}, error() {}, warning() {} } },
      "../client": {
        ...client,
        key: () => "checkout-key",
        label: (_type, code) => code,
        money: (fen) => `¥${(fen / 100).toFixed(2)}`,
        errorText: (cause) => cause.message,
        go() {},
        query: (values) => {
          const p = new URLSearchParams();
          for (const [key, value] of Object.entries(values))
            if (Array.isArray(value))
              for (const item of value) p.append(`${key}[]`, String(item));
            else p.set(key, String(value));
          return p.toString();
        },
        api: (url, options) => {
          const params = new URL(url, "https://client.example/").searchParams;
          const inputs = params.getAll("modelIds[]").map((modelId, i) => ({
            modelId: Number(modelId),
            materialId: Number(params.getAll("materialIds[]")[i]),
            quantity: Number(params.getAll("quantities[]")[i]),
          }));
          const call = {
            url,
            params,
            inputs,
            signal: options?.signal,
            body: options?.body,
          };
          calls.push(call);
          return respond(call, calls.length);
        },
      },
    },
    {
      setTimeout: (cb, ms) => {
        const id = ++timerID;
        timers.set(id, { cb, ms });
        return id;
      },
      clearTimeout: (id) => timers.delete(id),
    },
  );
  return {
    ...result,
    get selections() {
      return result.selections.value;
    },
    calls,
    timers,
    watches,
    unmounted,
    mount,
    deactivated,
    setup() {
      result.loading.value = false;
      result.policy.value = { version: 1, postProcesses: [] };
      result.step.value = 1;
      result.models.value = [
        { id: 1, status: "ready", sizeBytes: 1000 },
        { id: 2, status: "ready", sizeBytes: 2000 },
      ];
      result.selected.value = [1, 2];
      result.materials.value = [
        { id: 11, version: 1, name: "PLA", color: "白", processCode: "fdm" },
        { id: 12, version: 1, name: "树脂", color: "灰", processCode: "sla" },
        { id: 13, version: 1, name: "金属", color: "银", processCode: "slm" },
      ];
      result.selections.value[1] = [{ id: 101, materialId: 11, quantity: 2 }];
      result.selections.value[2] = [{ id: 102, materialId: 12, quantity: 3 }];
    },
    async debounce() {
      const pending = [...timers.entries()].filter(
        ([, entry]) => entry.ms === 250,
      );
      assert.equal(pending.length, 1);
      timers.delete(pending[0][0]);
      pending[0][1].cb();
      await settle();
    },
  };
}

test("alternative quote indexing follows model/material/quantity identities and ignores inflated aggregate totals", () => {
  const lines = [
    { modelId: 1, materialId: 11, quantity: 2 },
    { modelId: 1, materialId: 12, quantity: 2 },
  ];
  const prices = helper.indexMaterialPrices(
    quotation([row(1, 12, 2, 450), row(1, 11, 2, 300)]),
    lines,
  );
  assert.equal(prices["1:11"].goodsAmountFen, 300);
  assert.equal(prices["1:12"].goodsAmountFen, 450);
  for (const bad of [
    quotation([row(2, 11, 2, 300), row(1, 12, 2, 450)]),
    quotation([row(1, 11, 3, 300), row(1, 12, 2, 450)]),
    quotation([row(1, 11, 2, 300)]),
    quotation([row(1, 11, 2, 300), row(1, 11, 2, 400)]),
  ])
    assert.throws(() => helper.indexMaterialPrices(bad, lines));
  assert.match(helper.materialProcessTitle("slm", ""), /^SLM/);
  assert.equal(
    helper.materialProcessTitle("sls", "SLS尼龙烧结"),
    "SLS尼龙烧结",
  );
});

test("selected models use one bounded batch and only an opened model fetches its material alternatives", async () => {
  const f = fixture((call) =>
    Promise.resolve(
      quotation(
        call.inputs
          .map((input) =>
            row(
              input.modelId,
              input.materialId,
              input.quantity,
              input.modelId * 100 + input.materialId * input.quantity,
            ),
          )
          .reverse(),
      ),
    ),
  );
  await f.refreshSelectedPrices();
  assert.equal(f.calls.length, 0, "upload step must not quote");
  f.setup();
  await f.refreshSelectedPrices();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].inputs.length, 2);
  assert.equal(f.printSubtotal.value, 100 + 22 + 200 + 36);
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1].inputs.length, 3);
  assert.ok(f.calls[1].inputs.every((input) => input.modelId === 1));
  assert.equal(f.calls[1].params.getAll("modelIds[]").length, 3);
  assert.equal(f.optionPrices.value["1:12"].goodsAmountFen, 124);
  assert.match(
    f.materialOptions(1, f.selections[1][0])[1].options[0].label,
    /树脂.*¥1\.24/,
  );
  assert.equal(
    f.printSubtotal.value,
    358,
    "alternative sum must never replace the selected print subtotal",
  );
});

test("parameter edits clear old prices immediately, debounce a single batch and reject a late aborted response", async () => {
  const first = deferred(),
    second = deferred();
  const f = fixture((_call, count) =>
    count === 1 ? first.promise : second.promise,
  );
  f.setup();
  const old = f.refreshSelectedPrices();
  await settle();
  f.livePrices.value = { "1:11": row(1, 11, 2, 100) };
  f.selections[1][0].quantity = 4;
  f.posts.value = ["polish"];
  f.scheduleMaterialPrices();
  assert.equal(Object.keys(f.livePrices.value).length, 0);
  assert.equal(f.calls[0].signal.aborted, true);
  f.scheduleMaterialPrices();
  await f.debounce();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1].inputs[0].quantity, 4);
  assert.deepEqual(f.calls[1].params.getAll("postProcessCodes[]"), ["polish"]);
  first.resolve(quotation([row(1, 11, 2, 10), row(2, 12, 3, 20)]));
  await old;
  assert.equal(Object.keys(f.livePrices.value).length, 0);
  second.resolve(quotation([row(1, 11, 4, 400), row(2, 12, 3, 600)]));
  await settle();
  assert.equal(f.printSubtotal.value, 1000);
});

test("option switching and leaving the material step cancel pending model-specific prices", async () => {
  const first = deferred(),
    second = deferred();
  const f = fixture((_call, count) =>
    count === 1 ? first.promise : second.promise,
  );
  f.setup();
  f.materialDropdown(1, 101, true);
  f.materialDropdown(2, 102, true);
  assert.equal(f.calls[0].signal.aborted, true);
  first.resolve(
    quotation([row(1, 11, 2, 10), row(1, 12, 2, 20), row(1, 13, 2, 30)]),
  );
  await settle();
  assert.equal(Object.keys(f.optionPrices.value).length, 0);
  f.step.value = 0;
  f.watches[1].cb();
  assert.equal(f.calls[1].signal.aborted, true);
  second.resolve(
    quotation([row(2, 11, 3, 40), row(2, 12, 3, 50), row(2, 13, 3, 60)]),
  );
  await settle();
  assert.equal(Object.keys(f.optionPrices.value).length, 0);
  assert.equal(f.timers.size, 0);
});

test("100 alternatives remain one request, 101 are refused before API I/O and unreadied models do not quote", async () => {
  const f = fixture((call) =>
    Promise.resolve(
      quotation(
        call.inputs.map((input) =>
          row(input.modelId, input.materialId, input.quantity, 100),
        ),
      ),
    ),
  );
  f.setup();
  f.materials.value = Array.from({ length: 100 }, (_, i) => ({
    id: i + 1,
    version: 1,
    name: `material${i}`,
    processCode: "fdm",
  }));
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].inputs.length, 100);
  f.materials.value.push({ id: 101, name: "too many", processCode: "fdm" });
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.calls.length, 1);
  assert.match(f.priceError.value, /100/);
  f.models.value[0].status = "pending";
  await f.refreshSelectedPrices();
  assert.equal(f.calls.length, 1);
  f.unmounted.forEach((cb) => cb());
  assert.equal(f.timers.size, 0);
});

test("identity change cancels displayed prices and parameter changes cannot commit an old final quotation", async () => {
  const first = deferred();
  const f = fixture((call) =>
    call.url === "customer/addresses"
      ? Promise.resolve({ items: [] })
      : first.promise,
  );
  f.setup();
  const pricing = f.refreshSelectedPrices();
  await settle();
  f.watches[2].cb();
  assert.equal(f.calls[0].signal.aborted, true);
  first.resolve(quotation([row(1, 11, 2, 100), row(2, 12, 3, 200)]));
  await pricing;
  assert.equal(Object.keys(f.livePrices.value).length, 0);
  const pending = deferred();
  const final = fixture((call) =>
    call.url === "customer/addresses"
      ? Promise.resolve({ items: [] })
      : pending.promise,
  );
  final.setup();
  const confirming = final.next();
  await settle();
  final.selections[1][0].quantity = 5;
  final.scheduleMaterialPrices();
  assert.equal(final.calls[0].signal.aborted, true);
  pending.resolve(quotation([row(1, 11, 2, 100), row(2, 12, 3, 200)]));
  await confirming;
  assert.equal(final.step.value, 1);
  assert.equal(final.quotation.value, null);
});

test("50 models change together, append once and use one batch for 100 independently priced items", async () => {
  const f = fixture(async (call) =>
    quotation(
      call.inputs.map((input) =>
        row(
          input.modelId,
          input.materialId,
          input.quantity,
          100 * input.quantity,
        ),
      ),
    ),
  );
  f.setup();
  f.posts.value = ["polish"];
  f.expedited.value = true;
  const ids = Array.from({ length: 50 }, (_, i) => i + 1);
  f.selected.value = ids;
  f.models.value = ids.map((id) => ({ id, sizeBytes: 200, status: "ready" }));
  for (const id of ids)
    f.selections[id] = [{ id: id + 100, materialId: 11, quantity: id }];
  f.step.value = 0;
  await f.next();
  assert.equal(f.showIndividual.value, false);
  const replace = planMaterialBatch(f.selections, ids, {
    mode: "replace",
    modelIds: ids,
    materialIds: [12],
  });
  assert.equal(replace.changes.size, 50);
  assert.equal(
    f.selections[50][0].materialId,
    11,
    "a draft does not edit the order",
  );
  f.batchOpen.value = true;
  f.applyBatch(replace.changes);
  assert.equal(f.batchOpen.value, false);
  assert.equal(f.selections[50][0].quantity, 50);
  assert.equal(f.materialSummary.value.get(12).models, 50);
  const append = planMaterialBatch(f.selections, ids, {
    mode: "append",
    modelIds: ids,
    materialIds: [12, 13],
  });
  assert.equal(append.skipped, 50);
  assert.equal(append.count, 100);
  assert.equal(append.issue, "");
  f.batchOpen.value = true;
  f.applyBatch(append.changes);
  assert.equal(new Set(f.printItems.value.map((item) => item.id)).size, 100);
  assert.equal(f.bytes.value, 10000);
  await f.refreshSelectedPrices();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].inputs.length, 100);
  assert.deepEqual(f.calls[0].params.getAll("postProcessCodes[]"), ["polish"]);
  assert.equal(f.calls[0].params.get("expedited"), "true");
  assert.equal(f.printSubtotal.value, (1275 + 50) * 100);
  assert.equal(f.materialSummary.value.get(12).amountFen, 1275 * 100);
  assert.equal(f.materialSummary.value.get(13).amountFen, 50 * 100);
  const overflow = planMaterialBatch(f.selections, ids, {
    mode: "append",
    modelIds: [1],
    materialIds: [11],
  });
  assert.match(overflow.issue, /101.*100/);
  assert.equal(f.printItems.value.length, 100);
});

test("partial replacement preserves piece counts and untouched models, and invalid merges cannot apply", () => {
  const f = fixture(() => {
    throw new Error("unexpected quote");
  });
  f.setup();
  f.addMaterial(1);
  const other = f.selections[2];
  const batch = { mode: "replace", modelIds: [1], materialIds: [13] };
  const merge = planMaterialBatch(f.selections, [1, 2], batch);
  assert.equal(merge.merged, 1);
  assert.equal(merge.count, 2);
  assert.equal(merge.changes.get(1)[0].quantity, 3);
  f.selections[1][0].quantity = 10000;
  assert.match(planMaterialBatch(f.selections, [1, 2], batch).issue, /10000/);
  f.selections[1][0].quantity = 2;
  f.batchOpen.value = true;
  f.uncertain.value = true;
  f.applyBatch(merge.changes);
  assert.equal(f.selections[1].length, 2);
  f.uncertain.value = false;
  f.applyBatch(merge.changes);
  assert.equal(f.selections[1].length, 1);
  assert.equal(f.selections[1][0].materialId, 13);
  assert.equal(f.selections[1][0].quantity, 3);
  assert.equal(f.selections[2], other);
  assert.equal(planMaterialBatch(f.selections, [1, 2], batch).changes.size, 0);
});

test("one model has independent material quantities and prices while counting its file only once", async () => {
  const f = fixture((call) =>
    Promise.resolve(
      quotation(
        call.inputs
          .map((input) =>
            row(
              input.modelId,
              input.materialId,
              input.quantity,
              input.materialId * input.quantity * 100,
            ),
          )
          .reverse(),
      ),
    ),
  );
  f.setup();
  f.selected.value = [1];
  f.models.value[0].sizeBytes = 104857600;
  f.addMaterial(1);
  const second = f.selections[1][1];
  second.quantity = 3;
  assert.equal(second.materialId, 12);
  assert.equal(f.bytes.value, 104857600);
  await f.refreshSelectedPrices();
  assert.equal(f.calls.length, 1);
  assert.deepEqual(
    f.calls[0].inputs.map((item) => [
      item.modelId,
      item.materialId,
      item.quantity,
    ]),
    [
      [1, 11, 2],
      [1, 12, 3],
    ],
  );
  assert.equal(f.printSubtotal.value, 5800);
  assert.equal(
    f
      .materialOptions(1, f.selections[1][0])
      .flatMap((group) => group.options)
      .some((option) => option.value === 12),
    false,
  );
  f.addMaterial(1);
  f.addMaterial(1);
  assert.equal(
    f.selections[1].length,
    3,
    "each available material can be added once",
  );
  f.removeMaterial(1, second.id);
  assert.equal(f.selections[1].length, 2);
  assert.equal(f.selections[1][0].quantity, 2);
  f.removeMaterial(1, f.selections[1][1].id);
  f.removeMaterial(1, 101);
  assert.equal(
    f.selections[1].length,
    1,
    "the selected model always retains one print item",
  );
});

test("material alternatives belong to the opened print item and its quantity, including late closing events", async () => {
  const f = fixture((call) =>
    Promise.resolve(
      quotation(
        call.inputs.map((input) =>
          row(
            input.modelId,
            input.materialId,
            input.quantity,
            input.materialId * input.quantity * 100,
          ),
        ),
      ),
    ),
  );
  f.setup();
  f.addMaterial(1);
  const first = f.selections[1][0],
    second = f.selections[1][1];
  second.quantity = 7;
  f.materialDropdown(1, first.id, true);
  await settle();
  assert.match(
    f
      .materialOptions(1, first)
      .flatMap((group) => group.options)
      .find((option) => option.value === 13).label,
    /26\.00/,
  );
  assert.match(
    f
      .materialOptions(1, second)
      .flatMap((group) => group.options)
      .find((option) => option.value === 13).label,
    /待报价/,
  );
  f.materialDropdown(1, second.id, true);
  f.materialDropdown(1, first.id, false);
  await settle();
  assert.equal(f.calls[1].signal.aborted, false);
  assert.match(
    f
      .materialOptions(1, second)
      .flatMap((group) => group.options)
      .find((option) => option.value === 13).label,
    /91\.00/,
  );
});

test("multiple materials create one order; step return preserves all choices, address and remark", async () => {
  const f = fixture((call) =>
    Promise.resolve(
      call.url === "customer/addresses"
        ? {
            items: [
              { ...recipient, id: 8, isDefault: true },
              { ...recipient, id: 9 },
            ],
          }
        : call.url === "customer/orders"
          ? { id: 300 }
          : quotation(
              call.inputs.map((input) =>
                row(
                  input.modelId,
                  input.materialId,
                  input.quantity,
                  input.quantity * 100,
                ),
              ),
            ),
    ),
  );
  f.setup();
  f.selected.value = [1];
  f.addMaterial(1);
  f.selections[1][1].quantity = 3;
  f.posts.value = ["polish"];
  f.expedited.value = true;
  f.addressId.value = 9;
  f.remark.value = "两种材料分别包装";
  await f.next();
  assert.equal(f.step.value, 2);
  assert.equal(f.quotation.value.items.length, 2);
  f.backToStep(0);
  assert.equal(f.step.value, 0);
  f.backToStep(2);
  assert.equal(f.step.value, 0, "steps cannot skip validation");
  await f.next();
  assert.equal(f.step.value, 1);
  f.selections[1][0].quantity = 4;
  await f.next();
  assert.equal(f.step.value, 2);
  assert.equal(
    f.addressId.value,
    9,
    "returning must not reset a non-default address",
  );
  assert.equal(f.remark.value, "两种材料分别包装");
  assert.equal(f.posts.value[0], "polish");
  assert.equal(f.expedited.value, true);
  await f.place();
  const orders = f.calls.filter((call) => call.url === "customer/orders");
  assert.equal(orders.length, 1);
  assert.deepEqual(
    orders[0].body.items.map((item) => [
      item.modelId,
      item.materialId,
      item.quantity,
    ]),
    [
      [1, 11, 4],
      [1, 12, 3],
    ],
  );
  assert.equal(orders[0].body.addressId, 9);
  assert.equal(orders[0].body.addressDigest, recipient.digest);
  assert.equal(orders[0].body.quoteDigest, f.quotation.value.quoteDigest);
  assert.equal(orders[0].body.items[0].postProcessCodes[0], "polish");
  assert.equal(orders[0].body.shippingAmountFen, 800);
  assert.equal(orders[0].body.rushAmountFen, 1500);
  assert.equal(orders[0].body.remark, "两种材料分别包装");
});

test("back navigation and print edits are blocked while submitting or awaiting confirmation, and retry retains one payload", async () => {
  let attempts = 0;
  const f = fixture((call) => {
    if (call.url === "customer/orders") {
      if (++attempts === 1)
        return Promise.reject(new Error("network interrupted"));
      return Promise.resolve({ id: 300 });
    }
    return Promise.resolve(
      call.url === "customer/addresses"
        ? { items: [{ ...recipient, id: 8 }] }
        : quotation(
            call.inputs.map((input) =>
              row(input.modelId, input.materialId, input.quantity, 100),
            ),
          ),
    );
  });
  f.setup();
  await f.next();
  f.submitting.value = true;
  f.backToStep(0);
  assert.equal(f.step.value, 2);
  f.submitting.value = false;
  await f.place();
  assert.equal(f.uncertain.value, true);
  f.backToStep(0);
  f.addMaterial(1);
  assert.equal(f.step.value, 2);
  assert.equal(f.selections[1].length, 1);
  await f.place();
  const orders = f.calls.filter((call) => call.url === "customer/orders");
  assert.equal(orders.length, 2);
  assert.equal(orders[0].body, orders[1].body);
});

test("stale recipients are blocked before checkout and equal-price conflicts permit a new quote", async () => {
  const address = { ...recipient, id: 8, address: "街".repeat(67) };
  const f = fixture(async (call) => {
    if (call.url === "pricing") return { version: 1, postProcesses: [] };
    if (call.url.startsWith("materials?"))
      return { items: f.materials.value, total: 3 };
    if (call.url === "customer/addresses") return { items: [address] };
    if (call.url === "customer/orders")
      throw Object.assign(new Error("stale"), {
        status: 409,
        errorCode: "L3DP_CONFLICT",
      });
    return quotation(
      call.inputs.map((input) =>
        row(input.modelId, input.materialId, input.quantity, 100),
      ),
    );
  });
  f.setup();
  await f.next();
  await f.place();
  assert.match(f.error.value, /修改收货地址.*\s+.*200 字节/);
  assert.equal(
    f.calls.filter((call) => call.url === "customer/orders").length,
    0,
  );
  address.address = "街".repeat(66) + "01";
  await f.place();
  assert.match(f.error.value, /打印规格已变化/);
  assert.equal(f.uncertain.value, false);
  assert.equal(f.step.value, 1);
  assert.equal(f.quotation.value, null);
  await f.place();
  assert.equal(
    f.calls.filter((call) => call.url === "customer/orders").length,
    1,
  );
});

test("checkout retires the confirmed total and reloads the policy once for each price failure", async (t) => {
  for (const errorCode of [
    "L3DP_INVALID",
    "L3DP_ZERO_QUOTE",
    "L3DP_MODEL_TOO_SMALL",
    "L3DP_NOT_FOUND",
    "L3DP_CONFLICT",
  ]) {
    await t.test(errorCode, async () => {
      const client = login();
      const f = fixture(
        async (call) => {
          if (call.url === "customer/addresses")
            return { items: [{ ...recipient, id: 8 }] };
          if (call.url === "customer/orders")
            throw Object.assign(new Error("原始原因"), {
              status: 200,
              errorCode,
            });
          if (call.url === "pricing")
            return { version: 2, postProcesses: [{ code: "keep" }] };
          if (call.url.startsWith("materials?"))
            return { items: f.materials.value, total: 3 };
          return quotation(
            call.inputs.map((i) =>
              row(i.modelId, i.materialId, i.quantity, 100),
            ),
          );
        },
        true,
        client,
      );
      f.setup();
      f.posts.value = ["polish", "keep"];
      f.expedited.value = true;
      f.remark.value = "独立包装";
      await f.next();
      await f.place();
      await f.place();
      assert.equal(f.step.value, 1);
      assert.equal(f.quotation.value, null);
      assert.equal(f.printSubtotal.value, undefined);
      assert.equal(f.uncertain.value, false);
      assert.equal(client.resumeCheckout(), null);
      assert.equal(f.policy.value.version, 2);
      assert.deepEqual([...f.posts.value], ["keep"]);
      assert.equal(f.expedited.value, true);
      assert.equal(f.addressId.value, 8);
      assert.equal(f.remark.value, "独立包装");
      assert.match(
        f.error.value,
        errorCode === "L3DP_CONFLICT" ? /报价或打印规格已变化/ : /原始原因/,
      );
      for (const endpoint of ["customer/orders", "pricing", "materials?"])
        assert.equal(
          f.calls.filter((call) => call.url.startsWith(endpoint)).length,
          1,
        );
    });
  }
});

test("a deactivated material clears only the affected lines and never assumes a missing page means deactivation", async () => {
  const last = { id: 101, version: 1, name: "跨页", processCode: "fdm" };
  let active = true;
  const f = fixture(async (call) => {
    if (call.url === "customer/addresses")
      return { items: [{ ...recipient, id: 8 }] };
    if (call.url === "customer/orders") {
      active = false;
      throw Object.assign(new Error("未找到材料"), {
        status: 409,
        errorCode: "L3DP_NOT_FOUND",
        messageParams: { unavailableMaterialIds: [101] },
      });
    }
    if (call.url === "pricing") return { version: 1, postProcesses: [] };
    if (call.url.startsWith("materials?")) {
      if (call.params.get("page") === "2")
        return { items: active ? [last] : [], total: active ? 101 : 100 };
      return {
        items: [{ id: 13, version: 1, name: "可替换材料", processCode: "fdm" }],
        total: 100,
      };
    }
    return quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
  }, true);
  f.setup();
  await f.loadMaterialPage(2);
  f.addMaterial(1);
  f.selections[1][1].quantity = 7;
  f.selections[2][0].materialId = 101;
  await f.next();
  await f.place();
  assert.equal(f.materialPage.value, 1);
  assert.equal(f.knownMaterials.value.has(101), false);
  assert.equal(f.selections[1][0].materialId, 11);
  assert.equal(f.selections[1][1].materialId, undefined);
  assert.equal(f.selections[1][1].quantity, 7);
  assert.equal(f.selections[2][0].materialId, undefined);
  assert.equal(f.selections[2][0].quantity, 3);
  assert.match(f.error.value, /材料已停用/);
  await f.next();
  assert.equal(f.step.value, 1);
  assert.equal(
    f.calls.filter((call) => call.url.startsWith("customer/quotation")).length,
    1,
  );
  f.selections[1][1].materialId = 13;
  f.selections[2][0].materialId = 13;
  await f.next();
  assert.equal(f.step.value, 2);
  assert.equal(f.quotation.value.items.length, 3);
});

test("registration and unconfirmed responses never trigger repricing", async () => {
  for (const [status, errorCode, uncertain] of [
    [200, "L3DP_REGISTRATION_REQUIRED", false],
    [500, "L3DP_INVALID", true],
    [0, "L3DP_NOT_FOUND", true],
    [200, "L3DP_UNAVAILABLE", true],
  ]) {
    const f = fixture(async (call) => {
      if (call.url === "customer/addresses")
        return { items: [{ ...recipient, id: 8 }] };
      if (call.url === "customer/orders")
        throw Object.assign(new Error("failure"), { status, errorCode });
      return quotation(
        call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
      );
    }, true);
    f.setup();
    await f.next();
    const confirmed = f.quotation.value;
    await f.place();
    assert.equal(f.step.value, 2);
    assert.equal(f.uncertain.value, uncertain);
    assert.equal(f.quotation.value, confirmed);
    assert.equal(f.calls.length, 3);
  }
});

test("missing originals return the customer to upload without freezing an unplaced order", async () => {
  const f = fixture(async (call) => {
    if (call.url === "customer/addresses") return { items: [recipient] };
    if (call.url === "customer/orders")
      throw Object.assign(new Error("missing archive"), {
        status: 409,
        errorCode: "L3DP_MODEL_SOURCE_MISSING",
      });
    return quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
  });
  f.setup();
  await f.next();
  await f.place();
  assert.equal(f.step.value, 0);
  assert.equal(f.uncertain.value, false);
  assert.equal(f.quotation.value, null);
  assert.equal(
    f.calls.filter((call) => call.url === "customer/orders").length,
    1,
  );
});

test("pending checkout survives navigation and same-tab reload only for the original login and customer", async () => {
  const tab = new Map();
  const client = login(tab);
  const waiting = deferred();
  const f = fixture(
    async (call) => {
      if (call.url === "customer/addresses")
        return { items: [{ ...recipient, id: 8 }] };
      if (call.url === "customer/orders") return waiting.promise;
      return quotation(
        call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
      );
    },
    true,
    client,
  );
  f.setup();
  f.remark.value = "保留包装备注";
  await f.next();
  const pending = f.place();
  const body = f.calls.at(-1).body;
  f.unmounted.forEach((cb) => cb());
  const reopened = fixture(
    async () => {
      throw new Error("outage");
    },
    true,
    client,
  );
  await reopened.mount();
  assert.equal(reopened.calls.length, 0);
  assert.equal(reopened.uncertain.value, true);
  assert.equal(reopened.checkoutKey.value, body.idempotencyKey);
  waiting.resolve({});
  await pending;
  await reopened.place();
  assert.equal(reopened.calls[0].body, body);
  assert.equal(reopened.uncertain.value, true);
  assert.equal(login(tab, 18).resumeCheckout(), null);
  assert.equal(login(tab, 17, 10).resumeCheckout(), null);
  assert.doesNotMatch(
    [...tab.values()].join(""),
    /13800000000|科技路|accessToken|refreshToken/,
  );
  const refreshed = fixture(async () => ({ id: 391 }), true, login(tab));
  await refreshed.mount();
  await refreshed.place();
  assert.equal(JSON.stringify(refreshed.calls[0].body), JSON.stringify(body));
  assert.equal(login(tab).resumeCheckout(), null);
  client.rememberCheckout(body);
  client.saveSession(null);
  assert.equal(login(tab).resumeCheckout(), null);
});

test("session storage failure retains the in-memory retry until a new login", () => {
  const tab = new Map();
  tab.set = () => {
    throw new Error("quota");
  };
  const client = login(tab);
  const body = { idempotencyKey: "order1", items: [{}] };
  client.rememberCheckout(body);
  assert.equal(client.resumeCheckout(), body);
  client.saveSession({ accessToken: "new", refreshToken: "new" });
  client.account.profile = { id: 17 };
  client.account.registration = { customerId: 9, registeredAt: 1 };
  assert.equal(client.resumeCheckout(), null);
});

test("a confirmed conflict after reload releases only the rejected request and reloads the catalog", async () => {
  const client = login();
  client.rememberCheckout({
    idempotencyKey: "original",
    addressId: 8,
    remark: "保留原备注",
    shippingProduct: "1",
    expedited: true,
    items: [
      {
        modelId: 23,
        materialId: 11,
        quantity: 3,
        postProcessCodes: ["removed"],
      },
      {
        modelId: 23,
        materialId: 101,
        quantity: 4,
        postProcessCodes: ["removed"],
      },
    ],
  });
  const f = fixture(
    async (call) => {
      if (call.url === "customer/orders")
        throw Object.assign(new Error("changed"), {
          status: 200,
          errorCode: "L3DP_CONFLICT",
        });
      if (call.url === "pricing") return { version: 3, postProcesses: [] };
      if (call.url.startsWith("materials?"))
        return { items: [{ id: 101, name: "材料" }], total: 1 };
      if (call.params.has("ids[]"))
        return { items: [{ id: 23, status: "ready" }], total: 1 };
      return { items: [{ id: 7, status: "ready" }], total: 1 };
    },
    true,
    client,
  );
  await f.mount();
  await f.place();
  assert.equal(f.calls[0].body.idempotencyKey, "original");
  assert.equal(f.uncertain.value, false);
  assert.equal(client.resumeCheckout(), null);
  assert.equal(f.restoredSubmission.value, null);
  assert.equal(f.quotation.value, null);
  assert.equal(f.policy.value.version, 3);
  assert.equal(f.selections[7][0].materialId, 101);
  assert.equal(f.step.value, 1);
  assert.equal(f.remark.value, "保留原备注");
  assert.equal(f.shippingProduct.value, "1");
  assert.equal(f.posts.value.length, 0);
  assert.equal(f.selections[23][0].materialId, 11);
  assert.equal(f.selections[23][0].quantity, 3);
  assert.equal(f.selections[23][1].quantity, 4);
  assert.equal(f.printItems.value.length, 2);
  assert.match(f.error.value, /报价或打印规格已变化/);
});

test("a model added after paging restores its missing material label from the priced line", async () => {
  const f = fixture(async (call) => {
    if (call.url.startsWith("materials?"))
      return {
        items: [{ id: 101, name: "后续材料", version: 1, processCode: "sla" }],
        total: 101,
      };
    return quotation(
      call.inputs.map((i) => ({
        ...row(i.modelId, i.materialId, i.quantity, 100),
        materialSnapshot: {
          version: 1,
          name: "首选材料",
          color: "白",
          processCode: "fdm",
        },
      })),
    );
  }, true);
  f.setup();
  f.selected.value = [1];
  f.selections[1][0].materialId = 12;
  f.selections[2][0].materialId = 11;
  await f.loadMaterialPage(2);
  assert.equal(f.knownMaterials.value.has(11), false);
  f.backToStep(0);
  f.selected.value = [1, 2];
  await f.next();
  await f.debounce();
  assert.equal(f.materialSummary.value.get(11).name, "首选材料");
  assert.equal(f.materialSummary.value.get(11).amountFen, 100);
  assert.equal(
    f.materialOptions(2, f.selections[2][0])[0].options[0].material,
    "首选材料 白",
  );
});

test("a failed post-commit read or incomplete order response preserves the original submission", async () => {
  let attempts = 0;
  const f = fixture(async (call) => {
    if (call.url === "customer/addresses")
      return { items: [{ ...recipient, id: 8 }] };
    if (call.url === "customer/orders") {
      attempts++;
      if (attempts === 1)
        throw Object.assign(new Error("read failed"), {
          status: 200,
          errorCode: "L3DP_DATABASE",
        });
      return attempts === 2 ? {} : { id: 300 };
    }
    return quotation(
      call.inputs.map((item) =>
        row(item.modelId, item.materialId, item.quantity, 100),
      ),
    );
  });
  f.setup();
  await f.next();
  for (let i = 0; i < 2; i++) {
    await f.place();
    assert.equal(f.uncertain.value, true);
    f.backToStep(1);
    assert.equal(f.step.value, 2);
  }
  await f.place();
  assert.equal(f.uncertain.value, false);
  const orders = f.calls.filter((call) => call.url === "customer/orders");
  assert.equal(orders.length, 3);
  assert.ok(orders.every((request) => request.body === orders[0].body));
});

test("a changed address reopens the book without discarding the quote or resending old details", async () => {
  const f = fixture(async (call) => {
    if (call.url === "customer/addresses")
      return { items: [{ ...recipient, id: 11 }] };
    if (call.url === "customer/orders")
      throw Object.assign(new Error("收货信息已变更"), {
        status: 200,
        errorCode: "L3DP_ADDRESS_CHANGED",
      });
    return quotation(
      call.inputs.map((item) =>
        row(item.modelId, item.materialId, item.quantity, 100),
      ),
    );
  });
  f.setup();
  f.remark.value = "保留备注";
  await f.next();
  const quote = f.quotation.value;
  await f.place();
  assert.equal(f.addressOpen.value, true);
  assert.equal(f.addressId.value, undefined);
  assert.equal(f.uncertain.value, false);
  assert.equal(f.quotation.value, quote);
  assert.equal(f.remark.value, "保留备注");
  await f.place();
  assert.equal(
    f.calls.filter((call) => call.url === "customer/orders").length,
    1,
  );
});

test("a late list refresh cannot replace the frozen checkout or suppress a retry", async () => {
  const delayed = deferred();
  let attempts = 0;
  const f = fixture(async (call) => {
    if (call.url.startsWith("customer/models?")) return delayed.promise;
    if (call.url === "customer/addresses")
      return { items: [{ ...recipient, id: 8 }] };
    if (call.url === "customer/orders") {
      if (++attempts === 1) throw new Error("response interrupted");
      return { id: 301 };
    }
    return quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
  }, true);
  f.setup();
  f.backToStep(0);
  const refreshing = f.reloadModels();
  await f.next();
  await f.next();
  const quote = f.quotation.value;
  await f.place();
  assert.equal(f.uncertain.value, true);
  const refreshed = [
    ...f.models.value,
    { id: 3, status: "ready", sizeBytes: 200 },
  ];
  delayed.resolve({ items: refreshed });
  await refreshing;
  assert.equal(f.models.value.length, 2);
  f.showModels(refreshed);
  assert.equal(f.quotation.value, quote);
  await f.place();
  const orders = f.calls.filter((call) => call.url === "customer/orders");
  assert.equal(orders.length, 2);
  assert.equal(orders[0].body, orders[1].body);
});

test("new prices, failed candidates and final quote errors retire the displayed subtotal and rows", async () => {
  let price = 100,
    failed = false;
  const f = fixture(async (call) => {
    if (failed) throw new Error("材料下架");
    return quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, price)),
    );
  });
  f.setup();
  await f.refreshSelectedPrices();
  assert.equal(f.printSubtotal.value, 200);
  price = 200;
  f.materialDropdown(1, 101, true);
  assert.equal(
    f.printSubtotal.value,
    200,
    "opening alternatives must not blank confirmed selection prices",
  );
  await settle();
  assert.match(f.priceError.value, /变化/);
  assert.equal(f.printSubtotal.value, undefined);
  assert.equal(
    f.materialOptions(1, f.selections[1][0])[0].options[0].amountFen,
    undefined,
  );
  await f.refreshSelectedPrices();
  assert.equal(f.printSubtotal.value, 400);
  failed = true;
  f.materialDropdown(1, 101, true);
  await settle();
  assert.match(f.priceError.value, /下架/);
  assert.equal(f.printSubtotal.value, undefined);
  failed = false;
  await f.refreshSelectedPrices();
  failed = true;
  await f.next();
  assert.equal(f.step.value, 1);
  assert.equal(f.printSubtotal.value, undefined);
  assert.equal(f.quotation.value, null);
});

test("a new material revision cannot silently change an equal-price selection", async () => {
  const f = fixture(async (call) => {
    const quote = quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
    quote.items[0].materialSnapshot = { version: 2, name: "新版", color: "黑" };
    return quote;
  });
  f.setup();
  await f.next();
  assert.equal(f.step.value, 1);
  assert.equal(f.quotation.value, null);
  assert.equal(f.materialSummary.value.get(11).name, "新版");
  assert.match(f.priceError.value, /变化/);
  assert.equal(f.calls.length, 1);
});

test("a changed fee policy requires refreshed options before checkout, even at equal amounts", async () => {
  const f = fixture(async (call) => {
    if (call.url === "pricing") return { version: 2, postProcesses: [] };
    if (call.url.startsWith("materials?"))
      return { items: f.materials.value, total: 3 };
    if (call.url === "customer/addresses") return { items: [] };
    const quote = quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
    quote.pricingSnapshot.policyVersion = 2;
    for (const item of quote.items) item.pricingSnapshot.policyVersion = 2;
    return quote;
  });
  f.setup();
  f.posts.value = ["old-service"];
  await f.next();
  assert.equal(f.step.value, 1);
  assert.equal(f.quotation.value, null);
  assert.match(f.priceError.value, /计价配置已变化/);
  await f.loadMaterialPage(1);
  assert.equal(f.policy.value.version, 2);
  assert.equal(f.posts.value.length, 0);
  await f.next();
  assert.equal(f.step.value, 2);
});

test("paged choices preserve selected labels and let a batch use materials after item 100", async () => {
  const pageOne = Array.from({ length: 100 }, (_, index) => ({
    id: index + 1,
    name: `m${index + 1}`,
    version: 1,
    processCode: "fdm",
  }));
  const f = fixture(async (call) => {
    if (call.url.startsWith("materials?")) {
      assert.equal(call.params.get("pageSize"), "100");
      const second = call.params.get("page") === "2";
      return {
        items: second
          ? [{ id: 101, name: "m101", version: 1, processCode: "sla" }]
          : pageOne,
        total: 101,
      };
    }
    return quotation(
      call.inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100)),
    );
  });
  f.setup();
  f.materials.value = pageOne;
  await f.loadMaterialPage(2);
  assert.equal(f.calls.length, 1);
  assert.equal(
    f.knownMaterials.value.size,
    3,
    "keep only the two chosen materials and current page",
  );
  assert.equal(f.materialPage.value, 2);
  const choices = f
    .materialOptions(1, f.selections[1][0])
    .flatMap((group) => group.options);
  assert.ok(choices.some((option) => option.value === 101));
  assert.ok(choices.some((option) => option.value === 11));
  f.addMaterial(1);
  assert.equal(f.selections[1][1].materialId, 101);
  f.batchOpen.value = true;
  const batch = planMaterialBatch(f.selections, [1, 2], {
    modelIds: [1, 2],
    materialIds: [101],
    mode: "append",
  });
  f.applyBatch(batch.changes);
  assert.equal(f.selections[2][1].materialId, 101);
  await f.loadMaterialPage(1);
  assert.equal(f.materialSummary.value.get(101).name, "m101");
  await f.refreshSelectedPrices();
  assert.equal(f.printSubtotal.value, 400);
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.calls.at(-1).inputs.length, 100);
});

test("invalid quantities and more than 100 print items cannot reach final quotation", async () => {
  const f = fixture(() => {
    throw new Error("unexpected API call");
  });
  f.setup();
  for (const quantity of [0, 1.5, 10001, null]) {
    f.selections[1][0].quantity = quantity;
    await f.next();
    assert.match(f.error.value, /数量/);
    assert.equal(f.calls.length, 0);
  }
  f.selections[1] = Array.from({ length: 100 }, (_, i) => ({
    id: i + 100,
    materialId: i + 200,
    quantity: 1,
  }));
  f.addMaterial(2);
  assert.equal(f.selections[2].length, 1);
  await f.next();
  assert.match(f.error.value, /100项/);
  assert.equal(f.calls.length, 0);
});

test("delivery changes invalidate freight, discard stale batches and preserve production urgency", async () => {
  const late = deferred();
  const f = fixture(async ({ url, inputs, params }, n) => {
    if (n === 1) return late.promise;
    if (url === "customer/addresses")
      return { items: [{ ...recipient, id: 8, isDefault: true }] };
    if (url === "customer/orders") return { id: 300 };
    const quote = quotation(
      inputs.map((item) =>
        row(item.modelId, item.materialId, item.quantity, 100 * item.quantity),
      ),
    );
    quote.pricingSnapshot.shippingProduct = params.get("shippingProduct");
    quote.shippingAmountFen = inputs.length === 2 ? 1500 : 9000;
    return quote;
  }, true);
  f.setup();
  f.expedited.value = true;
  await f.debounce();
  assert.equal(f.calls[0].params.get("shippingProduct"), "2");
  f.shippingProduct.value = "1";
  assert.equal(f.calls[0].signal.aborted, true);
  assert.equal(f.orderPreview.value, undefined);
  await f.debounce();
  assert.equal(f.orderPreview.value.shippingAmountFen, 1500);
  late.resolve(quotation([row(1, 11, 2, 100), row(2, 12, 3, 200)]));
  await settle();
  assert.equal(f.orderPreview.value.shippingAmountFen, 1500);
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.orderPreview.value.shippingAmountFen, 1500);
  await f.next();
  assert.equal(f.step.value, 2);
  await f.place();
  const order = f.calls.find((c) => c.url === "customer/orders");
  assert.equal(order.body.shippingProduct, "1");
  assert.equal(order.body.shippingAmountFen, 1500);
  assert.equal(order.body.expedited, true);
});

test("pending preview preserves only the display while invalidating all order data", async () => {
  const late = deferred();
  const f = fixture(async ({ inputs, params }, n) => {
    if (n === 2) return late.promise;
    if (n === 4) throw new Error("报价失败");
    const quote = quotation(
      inputs.map((i) =>
        row(i.modelId, i.materialId, i.quantity, i.quantity * 100),
      ),
    );
    quote.pricingSnapshot.shippingProduct = params.get("shippingProduct");
    quote.pricingSnapshot.shippingWeightG =
      200 + inputs.reduce((sum, input) => sum + input.quantity * 100, 0);
    return quote;
  }, true);
  f.setup();
  await f.debounce();
  assert.equal(f.orderPreview.value.pricingSnapshot.shippingWeightG, 700);
  f.shippingProduct.value = "1";
  f.expedited.value = true;
  f.posts.value = ["polish"];
  assert.equal(f.orderPreview.value, undefined);
  assert.equal(f.previewPending.value, true);
  await f.debounce();
  assert.equal(f.previewPending.value, true);
  f.selections[1][0].quantity = 4;
  assert.equal(f.quotation.value, null);
  await f.debounce();
  assert.equal(f.previewPending.value, false);
  assert.equal(f.orderPreview.value.pricingSnapshot.shippingWeightG, 900);
  late.resolve(quotation([]));
  await settle();
  assert.equal(f.orderPreview.value.pricingSnapshot.shippingWeightG, 900);
  f.selections[1][0].materialId = 13;
  await f.debounce();
  assert.equal(f.previewPending.value, false);
  assert.equal(f.orderPreview.value, undefined);
  assert.match(f.priceError.value, /报价失败/);
});

test("a different quoted delivery product blocks confirmation", async () => {
  const f = fixture(async ({ inputs }) =>
    quotation(inputs.map((i) => row(i.modelId, i.materialId, i.quantity, 100))),
  );
  f.setup();
  f.shippingProduct.value = "1";
  await f.next();
  assert.equal(f.step.value, 1);
  assert.equal(f.quotation.value, null);
  assert.match(f.priceError.value, /配送方式/);
});

test("whole-order percentage fees never change the per-material base price or come from an alternatives request", async () => {
  const f = fixture(async ({ inputs }) => {
    const quote = quotation(
      inputs.map((i) =>
        row(i.modelId, i.materialId, i.quantity, 1100 * i.quantity),
      ),
    );
    const selected = inputs.length === 2;
    quote.pricingSnapshot.basePrintingFen = selected ? 5500 : 6600;
    quote.pricingSnapshot.postProcesses = [
      {
        code: "polish",
        name: "精细打磨",
        rateBps: 500,
        amountFen: selected ? 300 : 350,
      },
    ];
    quote.rushAmountFen = selected ? 1100 : 1350;
    quote.totalAmountFen = selected ? 7700 : 9100;
    return quote;
  }, true);
  f.setup();
  f.posts.value = ["polish"];
  f.expedited.value = true;
  await f.debounce();
  assert.equal(f.printSubtotal.value, 5500);
  assert.equal(f.postAmounts.value.get("polish"), 300);
  assert.equal(f.orderPreview.value.rushAmountFen, 1100);
  assert.equal(f.orderPreview.value.totalAmountFen, 7700);
  f.materialDropdown(1, 101, true);
  await settle();
  assert.equal(f.postAmounts.value.get("polish"), 300);
  assert.equal(f.orderPreview.value.totalAmountFen, 7700);
  f.expedited.value = false;
  assert.equal(f.orderPreview.value, undefined);
  assert.equal(f.postAmounts.value.size, 0);
});
