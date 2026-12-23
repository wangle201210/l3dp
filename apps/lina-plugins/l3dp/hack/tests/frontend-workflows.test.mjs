// Run the actual SFC setup scripts with isolated request timing and the host's validation library; no browser or E2E runner is needed.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";

const clientRequire = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const formRequire = createRequire(
  new URL(
    "../../../../lina-vben/packages/@core/ui-kit/form-ui/package.json",
    import.meta.url,
  ),
);
const appRequire = createRequire(
  new URL("../../../../lina-vben/apps/web-antd/package.json", import.meta.url),
);
const ts = clientRequire("typescript"),
  z = formRequire("zod").z,
  dayjs = appRequire("dayjs");

function deferred() {
  let resolve, reject;
  const promise = new Promise((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}
async function settle() {
  for (let i = 0; i < 12; i++) await Promise.resolve();
}

// Fixtures expose only the named SFC bindings and public framework contracts; all mutable state belongs to one test.
function component(path, names, dependencies = {}) {
  const modals = [],
    grids = [],
    forms = [],
    events = [],
    notices = [],
    unmounted = [];
  let values = {},
    latest = {};
  const formApi = {
    getValues: async () => ({ ...values }),
    getLatestSubmissionValues: () => ({ ...latest }),
    resetForm: async () => {
      values = {};
    },
    setFieldValue: async (key, value) => {
      values[key] = value;
    },
    setValues: async (next) => {
      values = { ...next };
    },
    setLatestSubmissionValues: (next) => {
      latest = { ...next };
    },
    updateSchema() {},
    validate: async () => ({ valid: true }),
  };
  const useVbenModal = (options) => {
    const entry = { options, data: {}, state: {}, closes: 0 };
    const api = {
      getData: () => entry.data,
      setData: (data) => {
        entry.data = data;
      },
      setState: (state) => Object.assign(entry.state, state),
      open() {},
      close: () => {
        entry.closes++;
      },
      lock() {},
    };
    // useVbenModal's connected-component proxy has no close method until the child mounts.
    if (options.connectedComponent) delete api.close;
    entry.api = api;
    modals.push(entry);
    return [{}, api];
  };
  const useVbenVxeGrid = (options) => {
    const entry = { options, data: [], busy: false };
    const api = {
      formApi,
      setGridOptions: (next) => {
        if (next.data) entry.data = next.data;
      },
      grid: { recalculate: async () => {} },
      query: async (params) => api.reload(params),
      // Installed VXE serializes commits and ignores a reload while loading. The fixture preserves that public behavior.
      reload: async (custom = {}) => {
        if (entry.busy) return;
        entry.busy = true;
        try {
          const result = await options.gridOptions.proxyConfig.ajax.query(
            { page: { currentPage: 1, pageSize: 10 } },
            { ...custom, ...latest },
          );
          entry.data = result.items;
          entry.busy = false;
          options.gridOptions.proxyConfig.ajax.querySuccess?.();
        } catch (error) {
          entry.busy = false;
          options.gridOptions.proxyConfig.ajax.queryError?.();
        }
      },
    };
    entry.api = api;
    grids.push(entry);
    return [{}, api];
  };
  const mocks = {
    vue: {
      ref: (value) => ({ value }),
      reactive: (value) => value,
      computed: (fn) => ({
        get value() {
          return fn();
        },
      }),
      onMounted() {},
      onActivated: (cb) => dependencies.__lifecycle?.activated?.(cb),
      onUnmounted: (callback) => unmounted.push(callback),
      onBeforeUnmount() {},
      onDeactivated: (cb) => dependencies.__lifecycle?.deactivated?.(cb),
      nextTick: async () => {},
      watch: (_source, cb) => dependencies.__lifecycle?.watch?.(cb),
    },
    "vue-router": { useRoute: () => ({ query: {} }) },
    "@vben/access": { useAccess: () => ({ hasAccessByCodes: () => true }) },
    "@vben/stores": { useAccessStore: () => ({}), useUserStore: () => ({}) },
    "@vben/common-ui": { useVbenModal },
    "ant-design-vue": {
      Grid: { useBreakpoint: () => ({}) },
      message: Object.fromEntries(
        ["success", "error", "warning"].map((key) => [
          key,
          (text) => notices.push(text),
        ]),
      ),
    },
    "#/adapter/vxe-table": { useVbenVxeGrid },
    "#/adapter/form": {
      z,
      useVbenForm: (options) => {
        forms.push(options);
        return [{}, formApi];
      },
    },
    "#/store/dict": {
      useDictStore: () => ({ getDictOptionsAsync: async () => [] }),
    },
    "../use-grid-layout": { createPagerConfig: () => ({}), useGridLayout() {} },
    "../use-order-attention": {
      observeOrderAttention: () => () => {},
      refreshOrderAttention() {},
    },
    "../catalog-client": {
      fenToYuan: (value) => value,
      listFactories: async () => ({ items: [] }),
    },
    dayjs,
    "../preview-cache": { forgetPreview() {}, rememberPreview() {} },
    ...dependencies,
  };
  if (path === "client/views/Quote.vue") {
    mocks["../client"] = {
      account: { revision: 0 },
      customerOwner: () => "17:9",
      ...mocks["../client"],
    };
  }
  const source = readFileSync(
    new URL(`../../frontend/${path}`, import.meta.url),
    "utf8",
  );
  const script = source.match(
    /<script setup lang="ts">([\s\S]*?)<\/script>/,
  )[1];
  const compiled = ts.transpileModule(
    `${script}\nglobalThis.bindings = {${names.join(",")}};`,
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
        esModuleInterop: true,
      },
    },
  ).outputText;
  const context = {
    IntersectionObserver: dependencies.__observer,
    Date: dependencies.__clock || Date,
    crypto,
    exports: {},
    defineProps: () => dependencies.__props || { merchant: false },
    defineEmits:
      () =>
      (...event) =>
        events.push(event),
    withDefaults: (props) => props,
    require: (name) => mocks[name] ?? {},
    location: { hash: "" },
    window: { setTimeout: () => 1, clearTimeout() {} },
    URLSearchParams,
    AbortController,
    FormData: class {
      append() {}
    },
    document: {
      hidden: false,
      addEventListener() {},
      removeEventListener() {},
    },
    setTimeout,
    clearTimeout,
  };
  vm.runInNewContext(compiled, context, { filename: path });
  return {
    bindings: context.bindings,
    modals,
    grids,
    forms,
    events,
    notices,
    unmounted,
    setValues: (next) => {
      values = next;
    },
  };
}
const order = (id) => ({
  order: { id, version: id + 10 },
  items: [{ id }],
  events: [],
});

test("retired OBJ and 3MF formats are refused before any upload or model registration request", async () => {
  const calls = [];
  const fixture = component(
    "client/views/Quote.vue",
    ["upload", "error", "uploading"],
    {
      "../client": {
        key: () => "format-fixture",
        errorText: (error) => error.message,
        api: async (url) => {
          calls.push(url);
        },
      },
    },
  );
  for (const name of [
    "retired.obj",
    "retired.OBJ",
    "retired.3mf",
    "retired.3MF",
  ]) {
    assert.equal(await fixture.bindings.upload({ name, size: 684 }), false);
    assert.match(fixture.bindings.error.value, /STL.*STP.*STEP/);
    assert.equal(fixture.bindings.uploading.value, false);
  }
  assert.deepEqual(calls, []);
});

test("model deletion clears only the confirmed selection and invalidates a late list response", async () => {
  const list = deferred(),
    removal = deferred(),
    calls = [];
  const fixture = component(
    "client/views/Quote.vue",
    [
      "showModels",
      "models",
      "loadModels",
      "selected",
      "selections",
      "deleteTarget",
      "deleteModel",
      "names",
    ],
    {
      "../client": {
        account: { revision: 1 },
        key: () => "delete-test",
        errorText: (error) => error.message,
        api: async (url, options) => {
          if (options?.method !== "DELETE") return list.promise;
          calls.push(url);
          return removal.promise;
        },
      },
    },
  );
  const b = fixture.bindings;
  const rows = [1, 2].map((id) => ({ id, version: 4, status: "ready" }));
  b.showModels(rows);
  b.selected.value = [1, 2];
  b.names[1] = "cube.stl";
  const refresh = b.loadModels();
  b.deleteTarget.value = rows[0];
  const deleting = b.deleteModel();
  await b.deleteModel();
  assert.deepEqual(calls, ["customer/models/1?version=4"]);
  removal.resolve({});
  await deleting;
  list.resolve({ items: rows });
  await refresh;
  assert.deepEqual(
    Array.from(b.models.value, (m) => m.id),
    [2],
  );
  assert.deepEqual(Array.from(b.selected.value), [2]);
  assert.equal(b.selections.value[1], undefined);
  assert.ok(b.selections.value[2]);
  assert.equal(b.names[1], undefined);
});

test("upload limits distinguish one 100MiB source from a 500MiB order and preserve deduplicated selections", async () => {
  const MiB = 1024 * 1024,
    calls = [],
    files = Array.from({ length: 5 }, (_, i) => ({
      id: i + 1,
      extension: "stl",
      status: "ready",
      sizeBytes: 100 * MiB,
    }));
  let registered = files[4];
  const fixture = component(
    "client/views/Quote.vue",
    ["upload", "next", "models", "selected", "error", "bytes", "loading"],
    {
      "../client": {
        key: () => "upload-fixture",
        errorText: (error) => error.message,
        api: async (url, options) => {
          calls.push(url);
          if (url === "customer/files")
            return { fileId: "file-center-reference" };
          if (url === "customer/models" && options.method === "POST")
            return registered;
          if (url.startsWith("customer/models?")) return { items: files };
          throw new Error("unexpected API");
        },
      },
    },
  );
  fixture.bindings.loading.value = false;
  await fixture.bindings.upload({ name: "oversize.stl", size: 100 * MiB + 1 });
  assert.equal(calls.length, 0);
  assert.match(fixture.bindings.error.value, /100MiB/);
  fixture.bindings.models.value = files;
  fixture.bindings.selected.value = [1, 2, 3, 4];
  await fixture.bindings.upload({ name: "exact-limit.stl", size: 100 * MiB });
  assert.equal(fixture.bindings.bytes.value, 500 * MiB);
  assert.equal(fixture.bindings.selected.value.length, 5);
  await fixture.bindings.upload({ name: "same-content.stl", size: 100 * MiB });
  assert.equal(fixture.bindings.selected.value.length, 5);
  registered = {
    id: 6,
    extension: "stl",
    status: "ready",
    sizeBytes: 100 * MiB,
  };
  files.push(registered);
  await fixture.bindings.upload({ name: "new-content.stl", size: 100 * MiB });
  assert.equal(fixture.bindings.models.value.length, 6);
  assert.equal(fixture.bindings.selected.value.includes(6), false);
  assert.match(fixture.bindings.error.value, /模型已上传.*500MiB/);
  fixture.bindings.selected.value.push(6);
  await fixture.bindings.next();
  assert.match(fixture.bindings.error.value, /每单.*500MiB/);
});

test("a re-upload outside the latest 100 stays selectable, polls by ID and keeps its print choices", async (t) => {
  const recent = Array.from({ length: 100 }, (_, i) => ({
    id: i + 10,
    status: "ready",
    sizeBytes: 1024,
  }));
  const registered = { id: 3, status: "pending", sizeBytes: 44 };
  let status = "ready";
  const requests = [];
  const fixture = component(
    "client/views/Quote.vue",
    [
      "upload",
      "pollModels",
      "reloadModels",
      "models",
      "selected",
      "selections",
      "chosen",
      "bytes",
      "next",
      "step",
      "loading",
    ],
    {
      "../client": {
        key: () => "older-model",
        errorText: (error) => error.message,
        query: ({ ids }) => ids.map((id) => `ids[]=${id}`).join("&"),
        api: async (url) => {
          if (url === "customer/files") return { fileId: "upload" };
          if (url === "customer/models") return registered;
          if (url.endsWith("pageSize=100")) return { items: recent };
          requests.push(url);
          return { items: [{ ...registered, status }] };
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  const b = fixture.bindings;
  b.loading.value = false;
  await b.upload({ name: "renamed.stl", size: 44 });
  assert.equal(b.models.value.length, 101);
  assert.equal(b.chosen.value[0].id, 3);
  assert.equal(b.bytes.value, 44);
  b.selections.value[3][0].quantity = 2;
  await b.pollModels();
  assert.deepEqual(requests, ["customer/models?ids[]=3"]);
  assert.equal(b.chosen.value[0].status, "ready");
  await b.reloadModels();
  assert.equal(b.selections.value[3][0].quantity, 2);
  assert.equal(b.chosen.value[0].id, 3);
  await b.next();
  assert.equal(b.step.value, 1);
  b.step.value = 0;
  status = "failed";
  await b.reloadModels();
  assert.equal(b.selected.value.length, 0);
  assert.equal(b.models.value[0].status, "failed");
});

test("a delayed recent page cannot reselect a manually unchecked upload", async (t) => {
  const recent = deferred();
  const registered = { id: 3, status: "ready", sizeBytes: 44 };
  const fixture = component(
    "client/views/Quote.vue",
    ["upload", "models", "selected", "selectModel", "bytes", "printItems"],
    {
      "../client": {
        key: () => "fresh-upload",
        errorText: (error) => error.message,
        api: async (url) => {
          if (url === "customer/files") return { fileId: "new-file" };
          if (url === "customer/models") return registered;
          return recent.promise;
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  const b = fixture.bindings;
  const uploading = b.upload({ name: "new.stl", size: registered.sizeBytes });
  await settle();
  assert.equal(b.models.value[0].id, registered.id);
  assert.equal(b.selected.value[0], registered.id);
  b.selectModel(registered.id, false);
  recent.resolve({ items: [registered] });
  await uploading;
  assert.equal(b.selected.value.length, 0);
  assert.equal(b.bytes.value, 0);
  assert.equal(b.printItems.value.length, 0);
  b.selectModel(registered.id, true);
  const duplicate = b.upload({
    name: "renamed.stl",
    size: registered.sizeBytes,
  });
  b.selectModel(registered.id, false);
  await duplicate;
  assert.equal(b.selected.value.length, 0);
  assert.equal(b.bytes.value, 0);
});

test("a delayed history refresh keeps a model reselected before entering the material step", async (t) => {
  const history = deferred();
  const recent = Array.from({ length: 100 }, (_, i) => ({
    id: i + 10,
    status: "ready",
    sizeBytes: 1024,
  }));
  const old = [1, 2].map((id) => ({ id, status: "ready", sizeBytes: 30 }));
  const requests = [];
  let uploadIndex = 0;
  const fixture = component(
    "client/views/Quote.vue",
    [
      "upload",
      "reloadModels",
      "selected",
      "printItems",
      "bytes",
      "next",
      "step",
      "loading",
    ],
    {
      "../client": {
        key: () => "history-refresh",
        errorText: (error) => error.message,
        query: ({ ids }) => ids.map((id) => `ids[]=${id}`).join("&"),
        api: async (url) => {
          if (url === "customer/files") return { fileId: "upload" };
          if (url === "customer/models") return old[uploadIndex++];
          if (url.endsWith("pageSize=100")) return { items: recent };
          requests.push(url);
          return history.promise;
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  const b = fixture.bindings;
  b.loading.value = false;
  await b.upload({ name: "first.stl", size: 30 });
  await b.upload({ name: "second.stl", size: 30 });
  b.selected.value = [2];
  const refreshing = b.reloadModels();
  await settle();
  assert.deepEqual(requests, ["customer/models?ids[]=2"]);
  b.selected.value = [2, 1];
  await b.next();
  assert.equal(b.step.value, 1);
  history.resolve({ items: [old[1]] });
  await refreshing;
  assert.deepEqual(
    Array.from(b.printItems.value, (item) => item.modelId),
    [2, 1],
  );
  assert.equal(b.bytes.value, 60);
});

test("upload progress follows transport bytes then shows registration until the model is recorded", async (t) => {
  const fileRequest = deferred(),
    modelRequest = deferred(),
    calls = [];
  const model = { id: 11, status: "ready", extension: "stl", sizeBytes: 1024 };
  const fixture = component(
    "client/views/Quote.vue",
    ["upload", "uploading", "uploadPercent", "uploadName", "selected"],
    {
      "../client": {
        key: () => "upload-progress",
        errorText: (error) => error.message,
        api: async (url, options) => {
          calls.push({ url, options });
          if (url === "customer/files") return fileRequest.promise;
          if (url === "customer/models") return modelRequest.promise;
          return { items: [model] };
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  const pending = fixture.bindings.upload({ name: "model.stl", size: 1024 });
  assert.equal(fixture.bindings.uploading.value, true);
  assert.equal(fixture.bindings.uploadPercent.value, 0);
  assert.equal(fixture.bindings.uploadName.value, "model.stl");
  calls[0].options.onUploadProgress(25);
  assert.equal(fixture.bindings.uploadPercent.value, 25);
  calls[0].options.onUploadProgress(99);
  assert.equal(fixture.bindings.uploadPercent.value, 99);
  fileRequest.resolve({ fileId: "private-source" });
  await settle();
  assert.equal(fixture.bindings.uploadPercent.value, 100);
  assert.equal(
    fixture.bindings.uploading.value,
    true,
    "registration must still be pending",
  );
  modelRequest.resolve(model);
  await pending;
  assert.equal(fixture.bindings.uploading.value, false);
  assert.deepEqual([...fixture.bindings.selected.value], [11]);
  assert.match(fixture.notices[0], /模型已就绪/);
});

test("an already failed model or one failing between registration and reload is never auto-selected", async (t) => {
  for (const initialStatus of ["pending", "failed"]) {
    const model = {
      id: 11,
      status: "failed",
      extension: "stl",
      sizeBytes: 1024,
    };
    const fixture = component(
      "client/views/Quote.vue",
      ["upload", "selected", "uploading"],
      {
        "../client": {
          key: () => "failed-upload",
          errorText: (error) => error.message,
          api: async (url) =>
            url === "customer/files"
              ? { fileId: "private-source" }
              : url === "customer/models"
                ? { ...model, status: initialStatus }
                : { items: [model] },
        },
      },
    );
    t.after(() => fixture.unmounted.forEach((callback) => callback()));
    await fixture.bindings.upload({ name: "invalid.stl", size: 1024 });
    assert.equal(fixture.bindings.selected.value.length, 0);
    assert.equal(fixture.bindings.uploading.value, false);
    assert.match(fixture.notices[0], /解析失败/);
  }
});

test("refreshing models deselects only failed files and never re-selects a retried model automatically", async () => {
  const files = [
    { id: 1, status: "failed" },
    { id: 2, status: "ready" },
    { id: 3, status: "pending" },
  ];
  const fixture = component(
    "client/views/Quote.vue",
    ["loadModels", "models", "selected"],
    {
      "../client": {
        key: () => "failed-refresh",
        api: async () => ({ items: files }),
      },
    },
  );
  fixture.bindings.selected.value = [1, 2, 3];
  await fixture.bindings.loadModels();
  assert.deepEqual([...fixture.bindings.selected.value], [2, 3]);
  files[0].status = "ready";
  const selection = fixture.bindings.selected.value;
  await fixture.bindings.loadModels();
  assert.equal(
    fixture.bindings.selected.value,
    selection,
    "unchanged refresh must not invalidate current choices",
  );
  assert.deepEqual([...selection], [2, 3]);
});

test("failed upload resets busy state; leaving the page aborts and ignores late upload progress or success", async (t) => {
  let first = true;
  const later = deferred(),
    calls = [];
  const fixture = component(
    "client/views/Quote.vue",
    ["upload", "uploading", "uploadPercent", "error", "selected"],
    {
      "../client": {
        key: () => "interrupted-upload",
        errorText: (error) => error.message,
        api: async (url, options) => {
          calls.push({ url, options });
          if (first) {
            first = false;
            throw new Error("upload interrupted");
          }
          return later.promise;
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  await fixture.bindings.upload({ name: "retry.stl", size: 1024 });
  assert.equal(fixture.bindings.uploading.value, false);
  assert.match(fixture.bindings.error.value, /interrupted/);
  const pending = fixture.bindings.upload({ name: "retry.stl", size: 1024 });
  assert.equal(fixture.bindings.uploadPercent.value, 0);
  const upload = calls[1];
  upload.options.onUploadProgress(20);
  fixture.unmounted.forEach((callback) => callback());
  assert.equal(upload.options.signal.aborted, true);
  upload.options.onUploadProgress(80);
  assert.equal(fixture.bindings.uploadPercent.value, 20);
  later.resolve({ fileId: "private-source" });
  await pending;
  assert.equal(calls.length, 2, "an abandoned upload cannot register a model");
  assert.equal(fixture.bindings.selected.value.length, 0);
  assert.equal(fixture.notices.length, 0);
});

test("expected shipment saves future Beijing minutes once, clears explicitly and ignores stale results", async () => {
  class Clock extends Date {
    static now() {
      return Date.parse("2026-12-26T14:00:00Z");
    }
  }
  const shipment = {};
  const source = readFileSync(
    new URL("../../frontend/shared/expected-shipment.ts", import.meta.url),
    "utf8",
  );
  vm.runInNewContext(
    ts.transpileModule(source, {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    }).outputText,
    { exports: shipment, Date: Clock },
  );
  const target = {
    ...order(15).order,
    status: "producing",
    expectedShipAt: Date.parse("2026-12-26T15:00:00Z"),
  };
  assert.equal(shipment.expectedShipmentText(target), "预计12月26日23点前发出");
  assert.equal(
    shipment.expectedShipmentText({
      ...target,
      expectedShipAt: Date.parse("2026-12-31T16:05:00Z"),
    }),
    "预计2027年1月1日0点5分前发出",
  );
  for (const status of ["shipped", "completed", "cancelled", "expired"])
    assert.equal(shipment.expectedShipmentText({ ...target, status }), "");
  assert.equal(
    shipment.expectedShipmentText({ ...target, expectedShipAt: 0 }),
    "",
  );
  const requests = [];
  const pending = deferred();
  const fixture = component(
    "pages/components/order-expected-shipment.vue",
    ["save"],
    {
      __props: { order: target, disabled: false },
      __clock: Clock,
      "../../shared/expected-shipment": shipment,
      "../order-client": {
        setExpectedShipment: (value, deadline) => {
          requests.push([value, deadline]);
          if (requests.length === 3) return pending.promise;
        },
      },
    },
  );
  const modal = fixture.modals[0];
  const { rules } = fixture.forms[0].schema[0];
  for (const invalid of [undefined, "", "2026-12-26 22:00", "2027-02-29 23:00"])
    assert.equal(rules.safeParse(invalid).success, false);
  assert.equal(rules.safeParse("2026-12-26 22:01").success, true);
  await modal.options.onOpenChange(true);
  await Promise.all([modal.options.onConfirm(), modal.options.onConfirm()]);
  assert.deepEqual(requests, [[target, target.expectedShipAt]]);
  await modal.options.onOpenChange(false);
  await modal.options.onOpenChange(true);
  await fixture.bindings.save(true);
  assert.deepEqual(requests[1], [target, 0]);
  await modal.options.onOpenChange(false);
  await modal.options.onOpenChange(true);
  fixture.setValues({ deadline: "2027-01-01 00:05" });
  const stale = modal.options.onConfirm();
  await settle();
  assert.deepEqual(requests[2], [target, Date.parse("2026-12-31T16:05:00Z")]);
  await modal.options.onOpenChange(false);
  pending.resolve();
  await stale;
  assert.deepEqual(fixture.events, [
    ["saved", 15],
    ["saved", 15],
  ]);
  assert.equal(modal.closes, 2);
});

test("first order opening works before lazy child modal APIs expose close", async () => {
  const fixture = component("pages/components/order-detail.vue", ["detail"], {
    "../order-client": { getOrder: async (_merchant, id) => order(id) },
  });
  assert.equal(fixture.modals[0].api.close, undefined);
  assert.equal(fixture.modals[1].api.close, undefined);
  const modal = fixture.modals[2];
  modal.data = { id: 1, merchant: false };
  await modal.options.onOpenChange(true);
  assert.equal(fixture.bindings.detail.value.order.id, 1);
  // After real child connection the same path closes it normally.
  let closed = 0;
  fixture.modals[0].api.close = () => {
    closed++;
  };
  await modal.options.onOpenChange(false);
  assert.equal(closed, 1);
  assert.equal(fixture.bindings.detail.value, null);
});

test("order details ignore an older order's success, error and loading after reopening", async () => {
  for (const oldFails of [false, true]) {
    const first = deferred(),
      second = deferred(),
      requests = [],
      mutations = [];
    const fixture = component(
      "pages/components/order-detail.vue",
      ["detail", "loadError", "operation", "refresh", "changed"],
      {
        "../order-client": {
          getOrder: (_merchant, id, signal) => {
            requests.push({ id, signal });
            return id === 1 ? first.promise : second.promise;
          },
          progressOrder: async (value) => mutations.push(value.id),
          completeOrder: async (value) => mutations.push(value.id),
        },
      },
    );
    const modal = fixture.modals[2];
    modal.data = { id: 1, merchant: false };
    const openingFirst = modal.options.onOpenChange(true);
    await settle();
    await modal.options.onOpenChange(false);
    modal.data = { id: 2, merchant: false };
    const openingSecond = modal.options.onOpenChange(true);
    await settle();
    assert.equal(requests[0].signal.aborted, true);
    if (oldFails) first.reject(new Error("old order failed"));
    else first.resolve(order(1));
    await openingFirst;
    assert.equal(fixture.bindings.detail.value, null);
    assert.equal(fixture.bindings.loadError.value, "");
    assert.equal(modal.state.loading, true);
    second.resolve(order(2));
    await openingSecond;
    assert.equal(fixture.bindings.detail.value.order.id, 2);
    assert.equal(fixture.grids[0].data[0].id, 2);
    const action = fixture.bindings.operation("producing");
    await settle();
    await action;
    assert.deepEqual(mutations, [2]);
    await fixture.bindings.changed(1);
    assert.equal(requests.length, 3); // The old child callback did not query or act on the new order.
  }
});

test("closing an order prevents a late result from recreating action targets", async () => {
  const pending = deferred(),
    mutations = [];
  const fixture = component(
    "pages/components/order-detail.vue",
    ["detail", "operation"],
    {
      "../order-client": {
        getOrder: () => pending.promise,
        progressOrder: async (value) => mutations.push(value.id),
      },
    },
  );
  const modal = fixture.modals[2];
  modal.data = { id: 3, merchant: false };
  const opening = modal.options.onOpenChange(true);
  await settle();
  await modal.options.onOpenChange(false);
  pending.resolve(order(3));
  await opening;
  await fixture.bindings.operation("producing");
  assert.equal(fixture.bindings.detail.value, null);
  assert.equal(mutations.length, 0);
});

test("only a known review choice can submit a decision, including with a non-empty note", async () => {
  const decisions = [];
  const f = component("pages/components/order-review-modal.vue", [], {
    "../order-client": {
      reviewOrder: async (target, approved) =>
        decisions.push([target.id, approved]),
    },
  });
  const modal = f.modals[0];
  modal.data = { order: { id: 33 } };
  await modal.options.onOpenChange(true);
  for (const decision of [undefined, "pending", "approved", "rejected"]) {
    f.setValues({ decision, note: "审图意见" });
    await modal.options.onConfirm();
  }
  assert.deepEqual(decisions, [
    [33, true],
    [33, false],
  ]);
});

test("late suggestions keep the selected factory and cannot follow a different order", async () => {
  const first = deferred(),
    second = deferred(),
    last = deferred();
  const f = component(
    "pages/components/order-factory-modal.vue",
    ["suggestions", "suggesting", "formApi"],
    {
      "../catalog-client": {
        listFactories: async () => ({ items: [] }),
        suggestFactories: (id) => [first, second, last][id - 1].promise,
      },
    },
  );
  const modal = f.modals[0];
  const open = (id) => {
    modal.data = { order: { id, factoryId: 10 + id } };
    return modal.options.onOpenChange(true);
  };
  const a = open(1);
  await settle();
  f.setValues({ factoryId: 43, note: "改派" });
  first.resolve({ candidates: [] });
  await a;
  assert.equal((await f.bindings.formApi.getValues()).factoryId, 43);
  await modal.options.onOpenChange(false);
  const b = open(2);
  await settle();
  await modal.options.onOpenChange(false);
  const c = open(3);
  await settle();
  second.resolve({ candidates: [{ factory: { id: 22 } }] });
  await b;
  assert.equal(f.bindings.suggesting.value, true);
  assert.equal(f.bindings.suggestions.value, undefined);
  last.resolve({ candidates: [{ factory: { id: 33 } }] });
  await c;
  assert.equal(f.bindings.suggestions.value.candidates[0].factory.id, 33);
  assert.equal((await f.bindings.formApi.getValues()).factoryId, 13);
});

test("shop member search excludes the current operator", async () => {
  let options;
  const f = component("pages/components/shop-members.vue", ["searchUsers"], {
    "@vben/access": { useAccess: () => ({ hasAccessByCodes: () => true }) },
    "@vben/stores": { useUserStore: () => ({ userInfo: { userId: "42" } }) },
    "#/adapter/form": {
      useVbenForm: () => [
        {},
        {
          updateSchema: ([field]) => {
            options = field.componentProps.options;
          },
        },
      ],
    },
    "#/api/system/user": {
      userList: async () => ({
        items: [
          { id: 42, username: "self" },
          { id: 43, username: "shop" },
        ],
      }),
    },
  });
  await f.bindings.searchUsers("");
  assert.deepEqual(
    options.map((option) => option.value),
    ["43"],
  );
});

test("member administration loads mapped accounts without a user-search form", async () => {
  const calls = [];
  const f = component("pages/components/shop-members.vue", ["toggle"], {
    "@vben/access": { useAccess: () => ({ hasAccessByCodes: () => false }) },
    "#/adapter/form": {
      useVbenForm: () => [
        {},
        {
          resetForm() {
            throw Error("unmounted form");
          },
        },
      ],
    },
    "../catalog-client": {
      listShopMembers: async (id) => {
        calls.push(id);
        return {
          items: [{ shopId: id, hostUserId: "42", status: "active" }],
          total: 1,
        };
      },
      setShopMember: async (id, row) =>
        calls.push([id, row.hostUserId, row.status]),
    },
  });
  const modal = f.modals[0];
  modal.data = { shop: { id: 5 } };
  await modal.options.onOpenChange(true);
  await modal.options.onOpened?.();
  assert.deepEqual(calls, [5]);
  await f.bindings.toggle({ shopId: 9, hostUserId: "8", status: "active" });
  await f.bindings.toggle(f.grids[0].data[0]);
  assert.deepEqual(calls, [5, [5, "42", "disabled"], 5]);
});

test("editing an existing shop with a full 32-character scan code is valid", () => {
  const f = component("pages/components/shop-modal.vue", []);
  const field = f.forms[0].schema.find((field) => field.fieldName === "code");
  assert.equal(field.rules.safeParse("A".repeat(32)).success, true);
  assert.equal(field.rules.safeParse("A".repeat(33)).success, false);
  assert.equal(field.componentProps.maxlength, 32);
});

test("a late settlement cannot replace the current statement or provide its rows", async () => {
  const first = deferred();
  const f = component("pages/components/settlement-detail.vue", ["statement"], {
    "../finance-client": {
      statementDetail: async (_, id) =>
        id === 1
          ? first.promise
          : {
              statement: { id, commissionAmountFen: 600 },
              items: [{ orderId: 22 }],
              total: 1,
            },
    },
  });
  const modal = f.modals[0];
  const query = () =>
    f.grids[0].options.gridOptions.proxyConfig.ajax.query({
      page: { currentPage: 1, pageSize: 10 },
    });
  modal.data = { statement: { id: 1 }, merchant: true };
  await modal.options.onOpenChange(true);
  const old = query();
  await modal.options.onOpenChange(false);
  modal.data = { statement: { id: 2 }, merchant: true };
  await modal.options.onOpenChange(true);
  assert.equal((await query()).items[0].orderId, 22);
  first.resolve({ statement: { id: 1 }, items: [{ orderId: 11 }], total: 1 });
  assert.equal((await old).items.length, 0);
  assert.equal(f.bindings.statement.value.id, 2);
  assert.equal(f.bindings.statement.value.commissionAmountFen, 600);
});

test("H5 refreshes order facts after a rejected cancellation and retires the previous QR", async () => {
  const calls = [];
  const f = component(
    "client/views/Orders.vue",
    [
      "detail",
      "action",
      "paymentCodeUrl",
      "paymentOpen",
      "error",
      "paymentNotice",
    ],
    {
      __props: { orderId: 42 },
      "../client": {
        errorText: (e) => e.message,
        api: async (path, options) => {
          calls.push([path, options?.method || "GET"]);
          if (options?.method === "DELETE") throw new Error("cancel conflict");
          return { order: { id: 42, status: "pending_review", paidAt: 1234 } };
        },
      },
    },
  );
  const b = f.bindings;
  b.detail.value = { order: { id: 42, status: "pending_payment" } };
  b.paymentCodeUrl.value = "old";
  b.paymentNotice.value = "waiting";
  await b.action("cancel");
  assert.equal(b.detail.value.order.status, "pending_review");
  assert.equal(b.paymentCodeUrl.value, "");
  assert.equal(b.paymentNotice.value, "");
  assert.match(b.error.value, /cancel conflict/);
  assert.deepEqual(calls, [
    ["customer/orders/42", "DELETE"],
    ["customer/orders/42", "GET"],
  ]);
  assert.equal(f.notices.length, 0);
});

test("H5 without session storage displays a validated QR and queries the active number across navigation", async () => {
  const modules = (name) => {
    const context = {
      exports: {},
      require: (key) =>
        key === "vue"
          ? clientRequire("vue")
          : key === "./preview-cache"
            ? { forgetPreview() {} }
            : {},
      URL,
      URLSearchParams,
      location: { href: "https://client.example/x/l3dp/h5" },
      navigator: { userAgent: "test" },
      get sessionStorage() {
        throw new DOMException("denied", "SecurityError");
      },
    };
    const source = readFileSync(
      new URL(`../../frontend/client/${name}.ts`, import.meta.url),
      "utf8",
    );
    vm.runInNewContext(
      ts.transpileModule(source, {
        compilerOptions: {
          target: ts.ScriptTarget.ES2022,
          module: ts.ModuleKind.CommonJS,
        },
      }).outputText,
      context,
    );
    return context.exports;
  };
  const client = modules("client");
  const payment = modules("payment");
  client.saveSession({ accessToken: "first", refreshToken: "first-r" });
  client.account.profile = { id: 17 };
  client.account.registration = { registeredAt: 1, customerId: 9 };
  const order = { id: 42, status: "pending_payment", totalAmountFen: 700 };
  const created = {
    orderId: 42,
    paymentNo: "P42",
    status: "waiting",
    channel: "wx_native",
    amountFen: 700,
    sandbox: false,
    codeUrl: "weixin://wxpay/bizpayurl?pr=mock",
  };
  const calls = [];
  const delayed = deferred();
  function open(create) {
    const b = component(
      "client/views/Orders.vue",
      [
        "detail",
        "paymentCodeUrl",
        "payWithWeChat",
        "checkPayment",
        "paymentError",
        "payment",
        "error",
      ],
      {
        __props: { orderId: 42 },
        "../payment": payment,
        "../client": {
          ...client,
          api: async (path, options) => {
            calls.push(path);
            if (options?.method === "POST") return create();
            if (path === "customer/payments/P42")
              return { ...created, status: "unknown", codeUrl: "" };
            if (path === "customer/payments/ALI42")
              return {
                ...created,
                paymentNo: "ALI42",
                channel: "ali_wap",
                codeUrl: "",
              };
            if (path === "customer/orders/42") return { order };
            throw new Error(path);
          },
        },
      },
    ).bindings;
    b.detail.value = { order };
    return b;
  }
  const first = open(() => created);
  await first.payWithWeChat();
  assert.equal(first.paymentCodeUrl.value, created.codeUrl);
  assert.equal(first.paymentError.value, "");
  const second = open(() => {
    throw new client.RequestError(
      "conflict",
      200,
      1,
      "L3DP_PAYMENT_CHANNEL_CONFLICT",
      { channel: "ali_wap", paymentNo: "ALI42" },
    );
  });
  await second.checkPayment();
  assert.equal(second.payment.value.status, "unknown");
  assert.equal(second.detail.value.order.status, "pending_payment");
  await second.payWithWeChat();
  assert.match(second.paymentError.value, /请查询付款结果/);
  await second.checkPayment();
  assert.equal(second.payment.value.paymentNo, "ALI42");
  assert.deepEqual(calls, [
    "customer/orders/42/payment",
    "customer/payments/P42",
    "customer/orders/42",
    "customer/orders/42/payment",
    "customer/payments/ALI42",
    "customer/orders/42",
  ]);
  const old = open(() => delayed.promise);
  const late = old.payWithWeChat();
  client.saveSession(null);
  client.saveSession({ accessToken: "new", refreshToken: "new-r" });
  client.account.profile = { id: 18 };
  client.account.registration = { registeredAt: 1, customerId: 10 };
  delayed.resolve(created);
  await late;
  assert.equal(client.paymentNumber(42), "");
  assert.equal(old.paymentCodeUrl.value, "");
});

test("confirmed payment blocks another creation and cancellation while the order read is unavailable", async () => {
  const requests = [];
  const f = component(
    "client/views/Orders.vue",
    [
      "detail",
      "payment",
      "payWithWeChat",
      "action",
      "openPayment",
      "paymentOpen",
    ],
    {
      __props: { orderId: 42 },
      "../payment": { pendingPaymentChannel: () => null },
      "../client": {
        RequestError: Error,
        errorText: (e) => e.message,
        api: async (path) => {
          requests.push(path);
          throw Error("offline");
        },
      },
    },
  );
  const b = f.bindings;
  b.detail.value = { order: { id: 42, status: "pending_payment" } };
  b.payment.value = { orderId: 42, status: "success" };
  b.openPayment();
  await b.payWithWeChat();
  await b.action("cancel");
  assert.deepEqual(requests, []);
  assert.equal(b.paymentOpen.value, false);
});

test("H5 order pagination ignores slow responses and retains the displayed page on failure", async () => {
  const first = deferred();
  const f = component(
    "client/views/Orders.vue",
    ["page", "load", "result", "error", "loading"],
    {
      "../client": {
        query: ({ page }) => String(page),
        errorText: (e) => e.message,
        api: async (url) => {
          if (url.endsWith("?2")) return first.promise;
          if (url.endsWith("?4")) throw Error("offline");
          return { items: [{ id: 30 }] };
        },
      },
    },
  ).bindings;
  const old = f.load(2);
  await f.load(3);
  first.resolve({ items: [{ id: 20 }] });
  await old;
  assert.equal(f.result.value.items[0].id, 30);
  await f.load(4);
  assert.equal(f.error.value, "offline");
  assert.equal(f.page.value, 3);
  assert.equal(f.result.value.items[0].id, 30);
  assert.equal(f.loading.value, false);
});

test("H5 and workspace keep the expired shortcut at zero and send the exact status", async () => {
  const buckets = [
    { status: "cancelled", count: 0 },
    { status: "expired", count: 0 },
  ];
  let route;
  const client = component(
    "client/views/Orders.vue",
    ["result", "statuses", "selectStatus", "canPay"],
    { "../client": { go: (value) => (route = value) } },
  ).bindings;
  client.result.value = { statusCounts: buckets };
  assert.equal(client.statuses.value.length, 2);
  assert.equal(client.statuses.value[1].label, "失效订单（0）");
  client.selectStatus(client.statuses.value[1].value);
  assert.equal(route, "orders?status=expired");
  assert.equal(client.canPay({ status: "expired" }), false);
  assert.equal(
    client.canPay({
      status: "pending_payment",
      paymentExpiresAt: Date.now() - 1,
    }),
    false,
  );
  assert.equal(
    client.canPay({
      status: "pending_payment",
      paymentExpiresAt: Date.now() + 60000,
    }),
    true,
  );

  let query;
  const panel = component(
    "pages/components/order-panel.vue",
    ["statusCounts", "quickStatuses", "shortcut"],
    {
      "../order-client": {
        listOrders: async (_merchant, params) => {
          query = params;
          return { items: [], statusCounts: buckets, filteredTotal: 0 };
        },
      },
    },
  ).bindings;
  panel.statusCounts.value = buckets;
  assert.equal(panel.quickStatuses.value.length, 1);
  assert.equal(panel.quickStatuses.value[0].label, "失效订单");
  await panel.shortcut(panel.quickStatuses.value[0].status);
  assert.equal(query.status, "expired");
});

test("rapid order filters retain the last submission and export exactly the displayed result scope", async () => {
  const first = deferred(),
    requests = [],
    exports = [];
  const fixture = component(
    "pages/components/order-panel.vue",
    ["submitFilters", "exportCurrent", "selectedStatus"],
    {
      "../order-client": {
        listOrders: async (_merchant, filters) => {
          requests.push(filters);
          if (requests.length === 1) await first.promise;
          return {
            items: [{ status: filters.status }],
            statusCounts: [],
            filteredTotal: 1,
          };
        },
        exportOrders: async (filters) => {
          exports.push(filters);
          return { data: {}, filename: "orders.csv" };
        },
      },
      "#/utils/download": { downloadBlob() {} },
    },
  );
  fixture.setValues({ status: "pending_review" });
  const firstLoad = fixture.bindings.submitFilters();
  await settle();
  fixture.setValues({ status: "producing" });
  await fixture.bindings.submitFilters();
  fixture.setValues({ status: "completed" });
  await fixture.bindings.submitFilters();
  await fixture.bindings.exportCurrent();
  assert.equal(exports.length, 0);
  first.resolve();
  await firstLoad;
  assert.equal(requests.length, 2);
  assert.equal(requests[1].status, "completed");
  assert.equal(fixture.grids[0].data[0].status, "completed");
  assert.equal(fixture.bindings.selectedStatus.value, "completed");
  await fixture.bindings.exportCurrent();
  assert.equal(exports[0].status, "completed");
});

test("an external grid query drains pending filters and a failed last filter cannot export old scope", async () => {
  const first = deferred(),
    exports = [],
    requests = [];
  const fixture = component(
    "pages/components/order-panel.vue",
    ["submitFilters", "exportCurrent"],
    {
      "../order-client": {
        listOrders: async (_merchant, filters) => {
          requests.push(filters);
          if (requests.length === 1) await first.promise;
          else throw new Error("latest filters unavailable");
          return {
            items: [{ status: filters.status }],
            statusCounts: [],
            filteredTotal: 1,
          };
        },
        exportOrders: async (filters) => {
          exports.push(filters);
          return { data: {}, filename: "orders.csv" };
        },
      },
      "#/utils/download": { downloadBlob() {} },
    },
  );
  const initial = fixture.grids[0].api.reload({ status: "pending_review" });
  await settle();
  fixture.setValues({ status: "completed" });
  await fixture.bindings.submitFilters();
  first.resolve();
  await initial;
  await settle();
  assert.equal(requests.length, 2);
  assert.equal(requests[1].status, "completed");
  await fixture.bindings.exportCurrent();
  assert.equal(exports.length, 0);
});

test("navigation refresh preserves submitted filters and busy-page edits; toolbar queries refresh dots once", async () => {
  const requests = [];
  let dotRefreshes = 0;
  const fixture = component(
    "pages/components/order-panel.vue",
    [
      "submitFilters",
      "refreshIdlePage",
      "initialized",
      "detailVisible",
      "queryRunning",
      "pageActive",
    ],
    {
      "../use-order-attention": {
        observeOrderAttention: () => () => {},
        refreshOrderAttention: () => dotRefreshes++,
      },
      "../order-client": {
        listOrders: async (_merchant, params) => {
          requests.push(params);
          return { items: [], statusCounts: [], filteredTotal: 0 };
        },
      },
    },
  );
  fixture.bindings.initialized.value = true;
  fixture.setValues({ status: "producing", keyword: "kept" });
  await fixture.bindings.submitFilters();
  assert.equal(dotRefreshes, 1);
  await fixture.bindings.refreshIdlePage();
  assert.equal(requests.length, 2);
  assert.equal(requests[1].status, "producing");
  assert.equal(requests[1].keyword, "kept");
  fixture.setValues({ status: "completed", keyword: "draft" });
  await fixture.bindings.refreshIdlePage();
  assert.equal(
    requests.length,
    2,
    "do not apply unsaved filter drafts from a notification",
  );
  fixture.setValues({ status: "producing", keyword: "kept" });
  fixture.bindings.detailVisible.value = true;
  await fixture.bindings.refreshIdlePage();
  fixture.bindings.detailVisible.value = false;
  fixture.bindings.queryRunning.value = true;
  await fixture.bindings.refreshIdlePage();
  fixture.bindings.queryRunning.value = false;
  fixture.bindings.pageActive.value = false;
  await fixture.bindings.refreshIdlePage();
  assert.equal(requests.length, 2);
  fixture.bindings.pageActive.value = true;
  // The framework toolbar uses this same public query path.
  await fixture.grids[0].api.query();
  assert.equal(dotRefreshes, 3);
  assert.equal(
    requests.length,
    3,
    "refreshing dots must not query the table twice",
  );
});

function conversationPages() {
  const source = readFileSync(
    new URL("../../frontend/shared/conversation-pages.ts", import.meta.url),
    "utf8",
  );
  const exports = {};
  vm.runInNewContext(
    ts.transpileModule(source, {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    }).outputText,
    { exports },
  );
  return exports;
}

test("customer support bridges missing pages with interleaved IDs, retries and a bounded read count", async () => {
  const history = Array.from({ length: 243 }, (_, i) => ({ id: 1 + 3 * i }));
  const pages = [];
  let failed = false;
  const { bindings: b } = component(
    "client/views/Support.vue",
    ["readConversation", "activeTicket", "selected"],
    {
      "../../shared/conversation-pages": conversationPages(),
      "../client": {
        RequestError: Error,
        errorText: (error) => error.message,
        api: async (url) => {
          const before = Number(url.match(/beforeId=(\d+)/)?.[1] || Infinity);
          if (Number.isFinite(before)) {
            pages.push(before);
            if (!failed && pages.length === 2) {
              failed = true;
              throw new Error("offline");
            }
          }
          const all = history.filter((m) => m.id < before).reverse();
          return {
            messages: all.slice(0, 50),
            nextBeforeId: all.length > 50 ? all[49].id : 0,
          };
        },
      },
    },
  );
  b.activeTicket.value = 7;
  b.selected.value = { messages: history.slice(0, 2), nextBeforeId: 0 };
  await b.readConversation(7, 0);
  assert.equal(b.selected.value.messages.length, 2);
  await b.readConversation(7, 0);
  assert.equal(pages.length, 4);
  assert.equal(b.selected.value.messages.length, 152);
  await b.readConversation(7, 0);
  assert.equal(pages.length, 6);
  assert.equal(b.selected.value.nextBeforeId, 0);
  assert.deepEqual(
    Array.from(b.selected.value.messages, (m) => m.id).sort((a, b) => a - b),
    history.map((m) => m.id),
  );
});

test("a slow notice page cannot overwrite a later page or advance the pager after failure", async () => {
  const pending = deferred();
  const b = component(
    "client/views/Mine.vue",
    ["page", "loadNotices", "notices", "error"],
    {
      "../client": {
        account: {},
        profileNickname: () => "",
        errorText: (e) => e.message,
        request: async (url) => {
          if (url.includes("pageNum=2&")) return pending.promise;
          if (url.includes("pageNum=4&")) throw Error("offline");
          return { list: [{ id: 30 }], total: 38 };
        },
      },
    },
  ).bindings;
  const old = b.loadNotices(2);
  await b.loadNotices(3);
  pending.resolve({ list: [{ id: 20 }], total: 38 });
  await old;
  assert.equal(b.notices.value[0].id, 30);
  await b.loadNotices(4);
  assert.equal(b.error.value, "offline");
  assert.equal(b.page.value, 3);
});

test("a reprint booking keeps the retired shipment selected when its form opened", async () => {
  const sent = [];
  const order = component(
    "pages/components/order-shipment.vue",
    ["create", "detail"],
    {
      __props: {
        orderId: 7,
        ticketId: 8,
        orderStatus: "pending_shipment",
        merchant: false,
      },
    },
  );
  const modal = component("pages/components/shipment-create-modal.vue", [], {
    "../logistics-client": {
      createShipment: async (id, input) => {
        sent.push([id, input.ticketId, input.previousShipmentId]);
        return { status: "ordered" };
      },
    },
  });
  order.bindings.detail.value = { shipment: { id: 17, status: "exception" } };
  order.bindings.create();
  modal.modals[0].data = order.modals[0].data;
  await modal.modals[0].options.onOpenChange(true);
  order.bindings.detail.value = { shipment: { id: 19, status: "exception" } };
  modal.setValues({
    cargoName: "补印件",
    weightKg: "0.2",
    pickupStart: "1795996800000",
    product: "2",
  });
  await modal.modals[0].options.onConfirm();
  assert.deepEqual(sent, [[7, 8, 17]]);
});

test("manual logistics refresh propagates confirmed pickup and delivery to the parent", async () => {
  for (const [status, orderStatus, expected] of [
    ["ordered", "pending_shipment", 0],
    ["picked_up", "pending_shipment", 1],
    ["delivered", "shipped", 1],
  ]) {
    const { bindings, events } = component(
      "pages/components/order-shipment.vue",
      ["refresh"],
      {
        __props: { orderId: 7, orderStatus, merchant: false },
        "../logistics-client": {
          getShipment: async () => ({ shipment: { id: 3, status } }),
        },
      },
    );
    await bindings.refresh();
    assert.deepEqual(events, expected ? [["reload"]] : []);
  }
});

test("an earlier logistics refresh cannot hide verified pickup", async () => {
  const pending = deferred();
  let queries = 0;
  const b = component(
    "pages/components/order-shipment.vue",
    ["load", "detail"],
    {
      "../logistics-client": {
        getShipment: async () =>
          ++queries === 1
            ? pending.promise
            : { shipment: { id: 11, status: "picked_up" } },
      },
    },
  ).bindings;
  const old = b.load();
  await b.load();
  pending.resolve({ shipment: { id: 11, status: "ordered" } });
  await old;
  assert.equal(b.detail.value.shipment.status, "picked_up");
});

test("a route lookup failure still displays the newly confirmed mother waybill", async () => {
  let trackingNo = "";
  const { bindings, events, notices } = component(
    "pages/components/order-shipment.vue",
    ["act", "load", "detail"],
    {
      "../logistics-client": {
        getShipment: async () => ({ shipment: { id: 51, trackingNo } }),
        retryShipment: async () => {
          trackingNo = "SF-mother";
          throw new Error("routes unavailable");
        },
      },
    },
  );
  await bindings.load();
  await assert.rejects(bindings.act("retry"), /routes unavailable/);
  assert.equal(bindings.detail.value.shipment.trackingNo, "SF-mother");
  assert.deepEqual(events, [["reload"]]);
  assert.deepEqual(notices, []);
});

test("a rejected shipment cancellation refreshes both shipment and parent order", async () => {
  let delivered = false;
  const { bindings, events, notices } = component(
    "pages/components/order-shipment.vue",
    ["act", "load", "detail"],
    {
      "../logistics-client": {
        getShipment: async () => ({
          shipment: { id: 51, status: delivered ? "delivered" : "ordered" },
        }),
        cancelShipment: async (id) => {
          assert.equal(id, 51);
          delivered = true;
          throw new Error("already delivered");
        },
      },
    },
  );
  await bindings.load();
  await assert.rejects(bindings.act("cancel"), /already delivered/);
  assert.equal(bindings.detail.value.shipment.status, "delivered");
  assert.deepEqual(events, [["reload"]]);
  assert.deepEqual(notices, []);
});

test("support page reconciles all rows, including other-tab reads, without polling the grid", async () => {
  const hooks = {},
    row = { id: 17 },
    other = { id: 18 };
  let queries = 0,
    summaries = 0,
    rows = [other, row],
    reloads = 0;
  const fixture = component("pages/components/ticket-panel.vue", ["read"], {
    __lifecycle: {
      activated: (cb) => (hooks.activate = cb),
      deactivated: (cb) => (hooks.deactivate = cb),
    },
    "../support-client": {
      listTickets: async () => {
        queries++;
        return { items: rows };
      },
    },
    "../use-support-attention": {
      latestUnreadTicket: { value: undefined },
      refreshSupportAttention: () => summaries++,
      observeSupportPage: ({ apply }) => {
        hooks.summary = (unread, pageIds) =>
          apply({ unread, pageIds, total: 2 }, new AbortController().signal);
        hooks.ids = () => rows.map((r) => r.id);
        return () => {
          hooks.summary = undefined;
        };
      },
    },
  });
  const grid = fixture.grids[0];
  grid.api.grid.getProxyInfo = () => ({
    pager: { total: 2, pageSize: 10, currentPage: 1 },
  });
  grid.api.grid.getRowById = (id) => rows.find((r) => r.id === id);
  grid.api.grid.getTableData = () => ({ fullData: rows });
  grid.api.grid.loadData = (sorted) => {
    reloads++;
    rows = sorted;
  };
  hooks.activate();
  grid.options.gridOptions.proxyConfig.ajax.querySuccess();
  await hooks.summary({ 17: 47, 18: 46 }, [17, 18]);
  assert.equal(row.unreadMessageId, 47);
  assert.equal(other.unreadMessageId, 46);
  assert.deepEqual([...hooks.ids()], [17, 18]);
  await hooks.summary({ 17: 47 }, [17, 18]);
  assert.equal(other.unreadMessageId, undefined);
  assert.equal(reloads, 1);
  fixture.bindings.read(17, 46);
  assert.equal(row.unreadMessageId, 47);
  fixture.bindings.read(17, 47);
  assert.equal(row.unreadMessageId, undefined);
  await hooks.summary({}, [18, 17]);
  assert.deepEqual([...hooks.ids()], [18, 17]);
  assert.equal(summaries, 2);
  assert.equal(queries, 0);
  hooks.deactivate();
  assert.equal(hooks.summary, undefined);
  hooks.activate();
  await settle();
  assert.equal(queries, 1);
});

test("support page evicts read tickets across pages and rejects an old correction after filters change", async () => {
  let page;
  const queries = [],
    stale = deferred();
  const fixture = component("pages/components/ticket-panel.vue", [], {
    "../support-client": {
      listTickets: async (params, signal) => {
        queries.push({ ...params });
        if (!signal && params.keyword === "PETG") throw new Error("offline");
        if (!signal)
          return {
            items: [{ id: 1, unreadMessageId: 24 }, { id: 3 }],
            total: 3,
          };
        if (queries.length === 3) return stale.promise;
        return { items: [{ id: 3 }, { id: 2 }], total: 3 };
      },
    },
    "../use-support-attention": {
      observeSupportPage: (target) => {
        page = target;
        return () => {
          page = undefined;
        };
      },
    },
  });
  const grid = fixture.grids[0];
  const pager = { currentPage: 1, pageSize: 2, total: 3 };
  grid.api.grid.getProxyInfo = () => ({ pager });
  grid.api.grid.getTableData = () => ({ fullData: grid.data });
  grid.api.grid.loadData = (items) => {
    grid.data = items;
  };
  const ajax = grid.options.gridOptions.proxyConfig.ajax;
  grid.data = (
    await ajax.query({ page: pager }, { keyword: "PLA", kind: "consultation" })
  ).items;
  ajax.querySuccess();
  const signal = new AbortController().signal;
  await page.apply({ pageIds: [3, 2], unread: {}, total: 3 }, signal);
  assert.deepEqual(
    grid.data.map((r) => r.id),
    [3, 2],
  );
  assert.deepEqual(queries[1], {
    keyword: "PLA",
    kind: "consultation",
    page: 1,
    pageSize: 2,
  });
  await page.apply({ pageIds: [3, 2], unread: {}, total: 4 }, signal);
  assert.equal(pager.total, 4);
  assert.equal(queries.length, 2);
  const old = page.apply(
    { pageIds: [1, 3], unread: { 1: 27 }, total: 4 },
    signal,
  );
  grid.data = (await ajax.query({ page: pager }, { keyword: "ABS" })).items;
  ajax.querySuccess();
  stale.resolve({ items: [{ id: 4 }], total: 1 });
  await old;
  assert.deepEqual(
    grid.data.map((r) => r.id),
    [1, 3],
  );
  assert.equal(page.query.keyword, "ABS");
  await assert.rejects(
    ajax.query({ page: pager }, { keyword: "PETG" }),
    /offline/,
  );
  ajax.queryError();
  assert.equal(page.query.keyword, "PETG");
  await page.apply({ pageIds: [3, 2], unread: {}, total: 3 }, signal);
  assert.deepEqual(
    grid.data.map((r) => r.id),
    [3, 2],
  );
});

test("support acknowledges only the displayed customer message, retries failures and ignores late visibility events", async () => {
  const calls = [],
    observers = [];
  let unreadMessageId = 42,
    changeUser;
  const fixture = component(
    "pages/components/ticket-detail.vue",
    ["timeline", "refresh", "document"],
    {
      __lifecycle: { watch: (cb) => (changeUser = cb) },
      __observer: class {
        constructor(cb) {
          this.show = (isIntersecting = true) =>
            cb([{ target: this.item, isIntersecting }], this);
          observers.push(this);
        }
        observe(item) {
          this.item = item;
        }
        disconnect() {}
      },
      "../../shared/conversation-pages": conversationPages(),
      "#/api/system/user": { userList: async () => ({ items: [] }) },
      "../support-client": {
        getTicket: async (id) => ({
          ticket: { id, unreadMessageId, status: "processing" },
          editToken: "stable",
          messages: [
            { id: unreadMessageId, senderType: "customer", ticketId: id },
          ],
          nextBeforeId: 0,
        }),
        markTicketRead: async (id, messageId) => {
          calls.push([id, messageId]);
          if (calls.length === 1) throw new Error("network");
        },
      },
    },
  );
  const modal = fixture.modals[0],
    b = fixture.bindings;
  b.timeline.value = {
    querySelectorAll: () => [
      { dataset: { messageId: unreadMessageId }, scrollIntoView() {} },
    ],
  };
  modal.data = { id: 7 };
  await modal.options.onOpenChange(true);
  assert.equal(observers.length, 0, "loading the DTO is not a read");
  modal.options.onOpened();
  await settle();
  observers[0].show(false);
  b.document.hidden = true;
  observers[0].show();
  assert.deepEqual(calls, []);
  b.document.hidden = false;
  observers[0].show();
  await settle();
  assert.deepEqual(fixture.events, [], "failed PUT must keep the dot");
  await b.refresh(7, 1);
  observers[1].show();
  await settle();
  assert.deepEqual(fixture.events, [["read", 7, 42]]);
  await b.refresh(7, 1);
  assert.equal(observers.length, 2, "do not resubmit an acknowledged message");
  unreadMessageId = 54;
  await b.refresh(7, 1);
  observers[2].show();
  await settle();
  assert.deepEqual(fixture.events.at(-1), ["read", 7, 54]);
  unreadMessageId = 56;
  await b.refresh(7, 1);
  await modal.options.onOpenChange(false);
  observers[3].show();
  await modal.options.onOpenChange(true);
  modal.options.onOpened();
  await settle();
  changeUser(["other", 2], ["original", 1]);
  observers[4].show();
  assert.equal(modal.closes, 1);
  assert.deepEqual(calls, [
    [7, 42],
    [7, 42],
    [7, 54],
  ]);
});

test("a long conversation needs continuous visibility across the earlier page before advancing the cursor", async () => {
  const calls = [],
    observers = [];
  const f = component(
    "pages/components/ticket-detail.vue",
    ["timeline", "more", "unseenHistory"],
    {
      __observer: class {
        items = new Map();
        constructor(cb) {
          this.show = (id) =>
            cb([{ target: this.items.get(id), isIntersecting: true }], this);
          observers.push(this);
        }
        observe(item) {
          this.items.set(item.dataset.messageId, item);
        }
        disconnect() {}
      },
      "../../shared/conversation-pages": conversationPages(),
      "#/api/system/user": { userList: async () => ({ items: [] }) },
      "../support-client": {
        getTicket: async () => ({
          ticket: { id: 7, unreadMessageId: 53, status: "processing" },
          firstUnreadMessageId: 1,
          editToken: "sample",
          messages: Array.from({ length: 50 }, (_, n) => ({
            id: 53 - n,
            senderType: "customer",
            ticketId: 7,
          })),
          nextBeforeId: 4,
        }),
        olderMessages: async () => ({
          messages: [1, 2, 3].map((id) => ({
            id,
            ticketId: 7,
            senderType: id === 2 ? "operator" : "customer",
          })),
          nextBeforeId: 0,
        }),
        markTicketRead: async (id, mid) => {
          calls.push([id, mid]);
        },
      },
    },
  );
  const modal = f.modals[0],
    b = f.bindings;
  b.timeline.value = {
    querySelectorAll: () =>
      Array.from({ length: 53 }, (_, n) => ({
        dataset: { messageId: n + 1 },
        scrollIntoView() {},
      })),
  };
  modal.data = { id: 7 };
  await modal.options.onOpenChange(true);
  modal.options.onOpened();
  await settle();
  assert.equal(b.unseenHistory.value, true);
  for (let n = 4; n <= 53; n++) observers[0].show(n);
  assert.deepEqual(calls, []);
  await b.more();
  await settle();
  assert.equal(b.unseenHistory.value, false);
  observers[1].show(3);
  assert.deepEqual(calls, []);
  observers[1].show(1);
  await settle();
  assert.deepEqual(calls, [[7, 53]]);
});

test("an acknowledged operator reply only clears the text that was actually sent", async () => {
  const delivered = deferred(),
    sent = [];
  const f = component(
    "pages/components/ticket-detail.vue",
    ["send", "messageApi"],
    {
      "../../shared/conversation-pages": conversationPages(),
      "#/api/system/user": { userList: async () => ({ items: [] }) },
      "../support-client": {
        getTicket: async () => ({
          ticket: { id: 7, status: "processing" },
          messages: [],
          editToken: "a",
        }),
        sendMessage: async (_, payload) => {
          sent.push(payload);
          return delivered.promise;
        },
      },
    },
  );
  f.modals[0].data = { id: 7 };
  await f.modals[0].options.onOpenChange(true);
  f.setValues({ content: "第一条" });
  const first = f.bindings.send();
  await settle();
  f.setValues({ content: "第二条草稿" });
  const duplicate = f.bindings.send();
  delivered.resolve();
  await Promise.all([first, duplicate]);
  assert.equal((await f.bindings.messageApi.getValues()).content, "第二条草稿");
  assert.deepEqual(
    sent.map((s) => s.content),
    ["第一条"],
  );
  await f.bindings.send();
  assert.equal((await f.bindings.messageApi.getValues()).content || "", "");
  assert.deepEqual(
    sent.map((s) => s.content),
    ["第一条", "第二条草稿"],
  );
  assert.notEqual(sent[0].clientMessageKey, sent[1].clientMessageKey);
});

test("support polls preserve the original draft token until explicit reload", async () => {
  const updates = [];
  let editToken = "first";
  const fixture = component(
    "pages/components/ticket-detail.vue",
    ["refresh", "staleDraft", "saveState", "reloadState", "stateApi"],
    {
      "../../shared/conversation-pages": conversationPages(),
      "#/api/system/user": { userList: async () => ({ items: [] }) },
      "../support-client": {
        getTicket: async () => ({
          ticket: { id: 7, status: "processing", resolution: editToken },
          messages: [{ id: 9 }],
          nextBeforeId: 0,
          editToken,
        }),
        updateTicket: async (_, data) => {
          updates.push(data);
          if (data.editToken !== editToken)
            // Vben's RequestClient rejects with response.data.
            throw { errorCode: "L3DP_CONFLICT" };
        },
      },
    },
  );
  const b = fixture.bindings;
  fixture.modals[0].data = { id: 7 };
  await fixture.modals[0].options.onOpenChange(true);
  fixture.setValues({ status: "processing", resolution: "草稿" });
  editToken = "another";
  await b.saveState();
  assert.equal(updates[0].editToken, "first");
  assert.equal(b.staleDraft.value, true);
  await b.refresh(7, 1);
  assert.equal((await b.stateApi.getValues()).resolution, "草稿");
  await b.reloadState();
  assert.equal((await b.stateApi.getValues()).resolution, "another");
  assert.equal(b.staleDraft.value, false);
  await b.saveState();
  assert.equal(updates[1].editToken, "another");
});

test("review visibility changes preserve reply attribution and stale drafts stay open", async () => {
  const writes = [];
  const f = component(
    "pages/components/review-modal.vue",
    ["formApi", "conflict"],
    {
      "../support-client": {
        updateReview: async (id, data) => {
          writes.push([id, { ...data }]);
          if (writes.length > 1) throw { errorCode: "L3DP_CONFLICT" };
        },
      },
    },
  );
  const modal = f.modals[0];
  modal.data = {
    review: {
      id: 7,
      reply: "原回复",
      visibility: "visible",
      editToken: "snapshot",
    },
  };
  await modal.options.onOpenChange(true);
  await f.bindings.formApi.setFieldValue("visibility", "hidden");
  await modal.options.onConfirm();
  assert.deepEqual(writes, [
    [7, { editToken: "snapshot", visibility: "hidden" }],
  ]);
  await modal.options.onOpenChange(true);
  await f.bindings.formApi.setFieldValue("reply", "草稿");
  await modal.options.onConfirm();
  assert.deepEqual(writes[1], [7, { editToken: "snapshot", reply: "草稿" }]);
  assert.equal(f.bindings.conflict.value, true);
  assert.equal((await f.bindings.formApi.getValues()).reply, "草稿");
  assert.equal(modal.closes, 1);
});

test("a delayed new ticket cannot clear edits or replace a newer conversation", async (t) => {
  for (const scenario of ["edit", "switch", "during-refresh", "normal"]) {
    const pending = deferred(),
      list = deferred();
    const f = component(
      "client/views/Support.vue",
      [
        "beginCreate",
        "creating",
        "create",
        "form",
        "open",
        "activeTicket",
        "selected",
      ],
      {
        "../../shared/conversation-pages": conversationPages(),
        "../client": {
          key: () => "fixture",
          api: async (url, opt) => {
            if (opt?.method === "POST") return pending.promise;
            if (url.includes("?")) return list.promise;
            return {
              ticket: { id: Number(url.split("/").pop()) },
              messages: [],
              nextBeforeId: 0,
            };
          },
        },
      },
    );
    t.after(() => f.unmounted.forEach((cb) => cb()));
    const b = f.bindings;
    b.beginCreate();
    b.form.title = "A";
    b.form.content = "A1";
    const request = b.create();
    if (scenario === "edit") b.form.content = "A2";
    if (scenario === "switch") {
      b.creating.value = false;
      await b.open(20);
    }
    pending.resolve({ id: 10 });
    await settle();
    if (scenario === "during-refresh") b.form.content = "A2";
    list.resolve({ items: [], total: 0 });
    await request;
    if (scenario === "normal" || scenario === "switch") {
      assert.equal(b.selected.value.ticket.id, scenario === "normal" ? 10 : 20);
      assert.equal(b.form.content, scenario === "normal" ? "" : "A1");
    } else {
      assert.equal(b.form.content, "A2");
      assert.equal(b.activeTicket.value, 0);
      assert.equal(b.creating.value, true);
    }
  }
});

test("customer support preserves identical retries but issues fresh keys for edited messages and tickets", async (t) => {
  const posted = [];
  let counter = 0;
  const fixture = component(
    "client/views/Support.vue",
    ["create", "send", "form", "selected", "activeTicket", "text"],
    {
      "../client": {
        key: () => `draft-${++counter}`,
        RequestError: Error,
        errorText: (error) => error.message,
        api: async (_url, options) => {
          posted.push(options.body);
          throw new Error("response lost");
        },
      },
    },
  );
  t.after(() => fixture.unmounted.forEach((callback) => callback()));
  const b = fixture.bindings;
  b.form.title = "咨询";
  b.form.content = "旧问题";
  await b.create();
  await b.create();
  b.form.title = "另一个问题";
  await b.create();
  b.activeTicket.value = 11;
  b.selected.value = { messages: [] };
  b.text.value = "第一条";
  await b.send();
  await b.send();
  b.text.value = "下一条";
  await b.send();
  assert.deepEqual(
    posted.map((entry) => entry.clientMessageKey),
    ["draft-1", "draft-1", "draft-2", "draft-3", "draft-3", "draft-4"],
  );
});

test("customer support can return from page two to page one and ignores old page results", async () => {
  const pending = new Map(),
    calls = [];
  const fixture = component(
    "client/views/Support.vue",
    ["load", "page", "tickets", "loading"],
    {
      "../client": {
        key: () => "fixture-key",
        api: (url) => {
          calls.push(url);
          const d = deferred();
          pending.set(url, d);
          return d.promise;
        },
      },
    },
  );
  const second = fixture.bindings.load(2),
    first = fixture.bindings.load(1);
  pending.get(calls[1]).resolve({ items: [{ id: 1 }], total: 15 });
  await first;
  pending.get(calls[0]).resolve({ items: [{ id: 11 }], total: 15 });
  await second;
  assert.equal(fixture.bindings.page.value, 1);
  assert.equal(fixture.bindings.tickets.value[0].id, 1);
  assert.equal(fixture.bindings.loading.value, false);
  assert.ok(calls[0].includes("page=2"));
  assert.ok(calls[1].includes("page=1"));
});

test("settlement uses Monday selection and material validation matches server precision", () => {
  const dates = component("pages/components/settlement-generate-modal.vue", []);
  const field = dates.forms[0].schema.find(
    (entry) => entry.fieldName === "periodStart",
  );
  assert.equal(field.rules.safeParse("2026-11-23").success, true);
  assert.equal(field.rules.safeParse(undefined).success, true);
  assert.equal(field.rules.safeParse(null).success, true);
  assert.equal(field.rules.safeParse("2026-12-01").success, false);
  assert.equal(field.componentProps.disabledDate(dayjs("2026-12-01")), true);
  const materials = component("pages/components/material-modal.vue", []);
  const schema = materials.forms[0].schema;
  const density = schema.find(
    (entry) => entry.fieldName === "densityGCm3",
  ).rules;
  const price = schema.find(
    (entry) => entry.fieldName === "pricePerGramFen",
  ).rules;
  for (const [rule, limit] of [
    [density, 8],
    [price, 10],
  ]) {
    assert.equal(rule.safeParse("9".repeat(limit) + ".999999").success, true);
    assert.equal(rule.safeParse("9".repeat(limit + 1)).success, false);
    assert.equal(rule.safeParse("0.000001").success, true);
    assert.equal(rule.safeParse("000001.1").success, true);
    for (const value of ["0", "-1", "1e3", "1.1234567", "0".repeat(41) + "1"])
      assert.equal(rule.safeParse(value).success, false);
  }
});

test("settlement rejects noncanonical and unfinished weeks until Shanghai Monday midnight", () => {
  let now = Date.parse("2030-01-07T00:00:00+08:00") - 1;
  class Clock extends Date {
    static now() {
      return now;
    }
  }
  const fixture = component(
    "pages/components/settlement-generate-modal.vue",
    [],
    { __clock: Clock },
  );
  const field = fixture.forms[0].schema.find(
    (entry) => entry.fieldName === "periodStart",
  );
  assert.equal(field.rules.safeParse("2029-12-31").success, false);
  assert.equal(field.componentProps.disabledDate(dayjs("2029-12-31")), true);
  now++;
  assert.equal(field.rules.safeParse("2029-12-31").success, true);
  assert.equal(field.componentProps.disabledDate(dayjs("2029-12-31")), false);
  for (const value of [
    "2030-01-07",
    "2030-01-14",
    "2030-02-31",
    "2029-2-5",
    "not-a-date",
  ])
    assert.equal(field.rules.safeParse(value).success, false);
});
