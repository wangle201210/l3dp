import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";

const client = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const ts = client("typescript");
const compile = (source) =>
  ts.transpileModule(source, {
    compilerOptions: {
      target: ts.ScriptTarget.ES2022,
      module: ts.ModuleKind.CommonJS,
    },
  }).outputText;
function queueModule() {
  const exports = {};
  vm.runInNewContext(
    compile(
      readFileSync(
        new URL(
          "../../frontend/shared/model-thumbnail-queue.ts",
          import.meta.url,
        ),
        "utf8",
      ),
    ),
    { exports, DOMException, Promise },
  );
  return exports;
}
function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}
const tick = () => new Promise(setImmediate);

test("thumbnail work is serial through download, parse and PNG completion", async () => {
  const run = queueModule().createThumbnailQueue(),
    first = deferred(),
    started = [];
  const a = run(async () => {
    started.push(1);
    return first.promise;
  }, new AbortController().signal);
  const b = run(async () => {
    started.push(2);
    return "second";
  }, new AbortController().signal);
  await tick();
  assert.deepEqual(started, [1]);
  first.resolve("first");
  assert.deepEqual(await Promise.all([a, b]), ["first", "second"]);
  assert.deepEqual(started, [1, 2]);
});

test("cancelled queued thumbnails never execute and failures do not block later work", async () => {
  const run = queueModule().createThumbnailQueue(),
    first = deferred(),
    cancel = new AbortController();
  const a = run(() => first.promise, new AbortController().signal);
  let invoked = false;
  const b = run(async () => {
    invoked = true;
  }, cancel.signal);
  const rejected = assert.rejects(b, { name: "AbortError" });
  cancel.abort();
  await rejected;
  first.reject(new Error("decode failed"));
  await assert.rejects(a, /decode failed/);
  assert.equal(await run(async () => 3, new AbortController().signal), 3);
  assert.equal(invoked, false);
  await assert.rejects(
    run(async () => {
      throw new Error("must not run");
    }, cancel.signal),
    { name: "AbortError" },
  );
});

test("cancelling a running caller keeps its slot until the actual work settles", async () => {
  const run = queueModule().createThumbnailQueue(),
    first = deferred(),
    cancel = new AbortController();
  let secondStarted = false;
  const a = run(() => first.promise, cancel.signal);
  await tick();
  const rejected = assert.rejects(a, { name: "AbortError" });
  cancel.abort();
  const b = run(async () => {
    secondStarted = true;
    return 2;
  }, new AbortController().signal);
  await rejected;
  await tick();
  assert.equal(secondStarted, false);
  first.resolve(1);
  assert.equal(await b, 2);
});

function component(
  t,
  {
    load,
    render = async () => new Blob(["png"]),
    parse = async () => ({ meshes: [] }),
  },
) {
  const props = {
    model: { id: 1, extension: "stl", status: "ready", sizeBytes: 100 },
    load,
    enabled: true,
  };
  const watches = [],
    callbacks = {},
    images = [],
    revoked = [];
  let mounted,
    unmounted,
    observer,
    disconnected = false;
  const document = {
    hidden: false,
    addEventListener: (name, fn) => {
      callbacks[name] = fn;
    },
    removeEventListener: (name, fn) => {
      if (callbacks[name] === fn) delete callbacks[name];
    },
  };
  const context = {
    exports: {},
    AbortController,
    DOMException,
    URL: {
      createObjectURL(blob) {
        assert.ok(blob instanceof Blob);
        const url = "blob:thumbnail-" + (images.length + 1);
        images.push(url);
        return url;
      },
      revokeObjectURL(url) {
        revoked.push(url);
      },
    },
    document,
    IntersectionObserver: class {
      constructor(callback) {
        observer = callback;
      }
      observe() {}
      disconnect() {
        disconnected = true;
      }
    },
    defineProps: () => props,
    withDefaults: (value) => value,
    defineEmits: () => () => {},
    require(name) {
      if (name === "vue")
        return {
          ref: (value) => ({ value }),
          computed: (fn) => ({
            get value() {
              return fn();
            },
          }),
          onMounted: (fn) => {
            mounted = fn;
          },
          onBeforeUnmount: (fn) => {
            unmounted = fn;
          },
          watch(get, callback) {
            watches.push({ get, callback, last: JSON.stringify(get()) });
          },
        };
      if (name === "./model-preview-file")
        return {
          maxPreviewBytes: 100 * 1024 * 1024,
          maxThumbnailBytes: 32 * 1024 * 1024,
          maxThumbnailTriangles: 500_000,
        };
      if (name === "./model-thumbnail-queue") return queueModule();
      if (name === "./model-preview-parser") return { parsePreview: parse };
      if (name === "./model-preview") return { renderPreviewThumbnail: render };
      if (name === "ant-design-vue" || name === "@ant-design/icons-vue")
        return {};
      throw new Error("Unexpected import " + name);
    },
  };
  const source = readFileSync(
    new URL("../../frontend/shared/ModelThumbnail.vue", import.meta.url),
    "utf8",
  ).match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  vm.runInNewContext(
    compile(source + "\nglobalThis.state={element,image,loading};"),
    context,
  );
  context.state.element.value = {};
  mounted();
  let closed = false;
  const close = () => {
    if (!closed) {
      closed = true;
      unmounted();
    }
  };
  t.after(close);
  return {
    props,
    images,
    revoked,
    state: context.state,
    document,
    show(value = true) {
      observer([{ isIntersecting: value }]);
    },
    hidePage(value) {
      document.hidden = value;
      callbacks.visibilitychange();
    },
    async flush() {
      for (const item of watches) {
        const next = JSON.stringify(item.get());
        if (item.last !== next) {
          item.last = next;
          item.callback();
        }
      }
      await tick();
      await tick();
    },
    close,
    get disconnected() {
      return disconnected;
    },
    get listeners() {
      return Object.keys(callbacks);
    },
  };
}

test("visible thumbnails retain completed images across polling but release them on model switch and unmount", async (t) => {
  const loads = [],
    pending = deferred();
  const ui = component(t, {
    load(id, signal) {
      loads.push({ id, signal });
      return id === 2 ? pending.promise : Promise.resolve({});
    },
  });
  await ui.flush();
  assert.equal(loads.length, 0, "offscreen models never download");
  ui.show();
  await ui.flush();
  assert.equal(loads.length, 1);
  assert.equal(ui.images.length, 1);
  ui.props.model = { ...ui.props.model };
  await ui.flush();
  ui.show(false);
  await ui.flush();
  ui.show();
  await ui.flush();
  assert.equal(
    loads.length,
    1,
    "polling and scrolling do not regenerate a finished image",
  );
  ui.props.model = { ...ui.props.model, id: 2 };
  await ui.flush();
  assert.deepEqual(ui.revoked, ["blob:thumbnail-1"]);
  ui.props.enabled = false;
  await ui.flush();
  assert.equal(
    loads[1].signal.aborted,
    true,
    "full preview pauses background work",
  );
  pending.resolve({});
  await ui.flush();
  assert.equal(
    ui.images.length,
    1,
    "late work cannot publish after cancellation",
  );
  ui.props.model = { ...ui.props.model, id: 3 };
  ui.props.enabled = true;
  await ui.flush();
  assert.equal(ui.images.length, 2);
  ui.close();
  assert.equal(ui.disconnected, true);
  assert.deepEqual(ui.listeners, []);
  assert.deepEqual(ui.revoked, ["blob:thumbnail-1", "blob:thumbnail-2"]);
});

test("failed, oversized and nonready thumbnails degrade without retry loops or model mutation", async (t) => {
  let count = 0;
  const ui = component(t, {
    load: async () => {
      count++;
      throw new Error("network failed");
    },
  });
  ui.show();
  await ui.flush();
  assert.equal(count, 1);
  ui.show(false);
  await ui.flush();
  ui.show();
  await ui.flush();
  assert.equal(count, 1);
  assert.equal(ui.images.length, 0);
  ui.props.model = {
    ...ui.props.model,
    id: 2,
    sizeBytes: 32 * 1024 * 1024 + 1,
  };
  await ui.flush();
  assert.equal(count, 1);
  ui.props.model = {
    ...ui.props.model,
    id: 3,
    sizeBytes: 25_000_134,
    metrics: { triangles: 500_001 },
  };
  await ui.flush();
  assert.equal(count, 1);
  ui.props.model = {
    ...ui.props.model,
    id: 4,
    sizeBytes: 100,
    metrics: undefined,
    status: "processing",
  };
  await ui.flush();
  assert.equal(count, 1);
  assert.equal(ui.props.model.status, "processing");
});

test("leaving the viewport and hiding the page cancel work before publishing any image", async (t) => {
  const jobs = [],
    signals = [];
  const ui = component(t, {
    load(_id, signal) {
      const job = deferred();
      jobs.push(job);
      signals.push(signal);
      return job.promise;
    },
  });
  ui.show();
  await ui.flush();
  ui.show(false);
  await ui.flush();
  assert.equal(signals[0].aborted, true);
  jobs[0].resolve({});
  await ui.flush();
  assert.equal(ui.images.length, 0);
  ui.show();
  await ui.flush();
  ui.hidePage(true);
  await ui.flush();
  assert.equal(signals[1].aborted, true);
  jobs[1].resolve({});
  await ui.flush();
  ui.hidePage(false);
  await ui.flush();
  assert.equal(jobs.length, 3);
  ui.close();
  assert.equal(signals[2].aborted, true);
  jobs[2].resolve({});
  await tick();
  assert.equal(ui.images.length, 0);
});

test("H5 reads the matching PNG before loading or parsing the original and invalidates on version change", async (t) => {
  const calls = [],
    saved = [];
  const ui = component(t, {
    load: async (id, signal, localOnly) => {
      calls.push(localOnly);
      return {};
    },
    parse: async () => {
      calls.push("parse");
      return { meshes: [] };
    },
  });
  ui.props.model.sizeBytes = 92 * 1024 * 1024;
  ui.props.cache = {
    key: "v1",
    read: async () => new Blob(["image"]),
    save: (blob) => saved.push(blob),
  };
  ui.show();
  await ui.flush();
  assert.equal(ui.images.length, 1);
  assert.deepEqual(calls, []);
  ui.props.cache = {
    ...ui.props.cache,
    key: "v2",
    read: async () => undefined,
  };
  await ui.flush();
  assert.deepEqual(calls, [true, "parse"]);
  assert.equal(saved.length, 1);
  assert.equal(ui.images.length, 2);
  assert.equal(ui.revoked.length, 1);
});

test("H5 skips a missing large local source until the viewer closes, without caching cancelled work", async (t) => {
  let source,
    loads = 0,
    saves = 0;
  const render = deferred();
  const ui = component(t, {
    load: async (id, signal, localOnly) => {
      assert.equal(localOnly, true);
      loads++;
      return source;
    },
    render: () => render.promise,
  });
  ui.props.model.metrics = { triangles: 500001 };
  ui.props.cache = {
    key: "v1",
    read: async () => undefined,
    save: () => saves++,
  };
  ui.show();
  await ui.flush();
  assert.equal(ui.images.length, 0);
  assert.equal(loads, 1);
  ui.props.enabled = false;
  await ui.flush();
  source = {};
  ui.props.enabled = true;
  await ui.flush();
  assert.equal(loads, 2);
  ui.close();
  render.resolve(new Blob(["image"]));
  await tick();
  assert.equal(saves, 0);
  assert.equal(ui.images.length, 0);
});
