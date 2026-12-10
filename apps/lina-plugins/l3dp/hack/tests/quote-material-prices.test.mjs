// Execute the actual quote setup and line-indexing helper with controlled response order; no local volume/weight calculation substitutes server prices.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";
const ts = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
)("typescript");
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
const row = (modelId, materialId, quantity, goodsAmountFen) => ({
  modelId,
  materialId,
  quantity,
  goodsAmountFen,
  unitAmountFen: goodsAmountFen / quantity,
});
function quotation(items) {
  return {
    items,
    totalAmountFen: 999999999,
    goodsAmountFen: 999999000,
    shippingAmountFen: 800,
    rushAmountFen: 1500,
  };
}

function fixture(respond) {
  const calls = [],
    timers = new Map(),
    watches = [],
    unmounted = [],
    deactivated = [];
  let timerID = 0;
  const raw = readFileSync(
    new URL("../../frontend/client/views/Quote.vue", import.meta.url),
    "utf8",
  ).match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  const names = [
    "step",
    "selected",
    "models",
    "materials",
    "selections",
    "posts",
    "expedited",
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
        onMounted() {},
        onUnmounted: (cb) => unmounted.push(cb),
        onDeactivated: (cb) => deactivated.push(cb),
      },
      "./quote-material-prices": helper,
      "../client": {
        account: { revision: 1 },
        key: () => "checkout-key",
        label: (_type, code) => code,
        money: (fen) => `¥${(fen / 100).toFixed(2)}`,
        errorText: (cause) => cause.message,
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
          const call = { url, params, inputs, signal: options?.signal };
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
    calls,
    timers,
    watches,
    unmounted,
    deactivated,
    setup() {
      result.step.value = 1;
      result.models.value = [
        { id: 1, status: "ready" },
        { id: 2, status: "ready" },
      ];
      result.selected.value = [1, 2];
      result.materials.value = [
        { id: 11, name: "PLA", color: "白", processCode: "fdm" },
        { id: 12, name: "树脂", color: "灰", processCode: "sla" },
        { id: 13, name: "金属", color: "银", processCode: "slm" },
      ];
      result.selections[1] = { materialId: 11, quantity: 2 };
      result.selections[2] = { materialId: 12, quantity: 3 };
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
  f.materialDropdown(1, true);
  await settle();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1].inputs.length, 3);
  assert.ok(f.calls[1].inputs.every((input) => input.modelId === 1));
  assert.equal(f.calls[1].params.getAll("modelIds[]").length, 3);
  assert.equal(f.optionPrices.value["1:12"].goodsAmountFen, 124);
  assert.match(f.materialOptions(1)[1].options[0].label, /树脂.*¥1\.24/);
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
  f.selections[1].quantity = 4;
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
  f.materialDropdown(1, true);
  f.materialDropdown(2, true);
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
    name: `material${i}`,
    processCode: "fdm",
  }));
  f.materialDropdown(1, true);
  await settle();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0].inputs.length, 100);
  f.materials.value.push({ id: 101, name: "too many", processCode: "fdm" });
  f.materialDropdown(1, true);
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
  final.selections[1].quantity = 5;
  final.scheduleMaterialPrices();
  assert.equal(final.calls[0].signal.aborted, true);
  pending.resolve(quotation([row(1, 11, 2, 100), row(2, 12, 3, 200)]));
  await confirming;
  assert.equal(final.step.value, 1);
  assert.equal(final.quotation.value, null);
});
