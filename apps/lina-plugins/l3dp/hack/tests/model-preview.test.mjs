// Exercise the real STL loader and preview lifecycle; no fake geometry or browser test runner is used.
import assert from "node:assert/strict";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import vm from "node:vm";

const frontend = createRequire(
  new URL("../../frontend/package.json", import.meta.url),
);
const client = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const ts = client("typescript");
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

// Compile the production TypeScript with real ESM Three imports, so loader-created classes retain the same identity.
async function rendering(t) {
  const root = fileURLToPath(new URL("../../../../../", import.meta.url));
  const date = new Date().toISOString().slice(0, 10).replaceAll("-", "");
  const parent = join(root, "temp", date);
  mkdirSync(parent, { recursive: true });
  const target = mkdtempSync(join(parent, `${Date.now()}-preview-unit-`));
  t.after(() => rmSync(target, { recursive: true, force: true }));
  for (const name of [
    "model-preview-file",
    "model-preview-mesh",
    "model-preview-decode",
    "model-preview",
  ]) {
    let source = ts.transpileModule(
      readFileSync(
        new URL(`../../frontend/shared/${name}.ts`, import.meta.url),
        "utf8",
      ),
      {
        compilerOptions: {
          target: ts.ScriptTarget.ES2022,
          module: ts.ModuleKind.ESNext,
        },
      },
    ).outputText;
    source = source.replace(/"(\.\/model-preview[^"/]*)"/g, '"$1.mjs"');
    source = source.replace(
      /from "(three[^\"]*)"/g,
      (_, specifier) =>
        `from "${pathToFileURL(specifier === "three" ? join(dirname(frontend.resolve("three")), "three.module.js") : frontend.resolve(specifier)).href}"`,
    );
    writeFileSync(join(target, `${name}.mjs`), source);
  }
  const three = await import(
    pathToFileURL(join(dirname(frontend.resolve("three")), "three.module.js"))
      .href
  );
  return {
    ...(await import(pathToFileURL(join(target, "model-preview.mjs")).href)),
    ...(await import(
      pathToFileURL(join(target, "model-preview-file.mjs")).href
    )),
    ...(await import(
      pathToFileURL(join(target, "model-preview-mesh.mjs")).href
    )),
    ...(await import(
      pathToFileURL(join(target, "model-preview-decode.mjs")).href
    )),
    three,
  };
}

function tetraSTL() {
  const data = new ArrayBuffer(84 + 4 * 50),
    view = new DataView(data);
  view.setUint32(80, 4, true);
  const vertices = [
    [0, 0, 0],
    [7, 0, 0],
    [0, 11, 0],
    [0, 0, 13],
  ];
  for (const [i, face] of [
    [0, 2, 1],
    [0, 1, 3],
    [0, 3, 2],
    [1, 2, 3],
  ].entries())
    for (const [j, index] of face.entries())
      for (const [axis, value] of vertices[index].entries())
        view.setFloat32(84 + i * 50 + 12 + j * 12 + axis * 4, value, true);
  return data;
}

test("binary and ASCII STL show the actual mesh dimensions rather than a placeholder", async (t) => {
  const renderer = await rendering(t);
  const ascii =
    "solid uploaded\n" +
    [
      [
        [0, 0, 0],
        [0, 11, 0],
        [7, 0, 0],
      ],
      [
        [0, 0, 0],
        [7, 0, 0],
        [0, 0, 13],
      ],
      [
        [0, 0, 0],
        [0, 0, 13],
        [0, 11, 0],
      ],
      [
        [7, 0, 0],
        [0, 11, 0],
        [0, 0, 13],
      ],
    ]
      .map(
        (face) =>
          `facet normal 0 0 0\nouter loop\n${face.map((vertex) => `vertex ${vertex.join(" ")}`).join("\n")}\nendloop\nendfacet`,
      )
      .join("\n") +
    "\nendsolid uploaded";
  for (const data of [tetraSTL(), new TextEncoder().encode(ascii).buffer]) {
    const file = renderer.previewFile(data, "stl");
    const geometry = await renderer.decodePreview(file, () => {
      throw new Error("STL must not load CAD");
    });
    const object = renderer.createPreviewObject(geometry);
    const size = new renderer.three.Box3()
      .setFromObject(object)
      .getSize(new renderer.three.Vector3());
    assert.deepEqual(size.toArray(), [7, 11, 13]);
    let triangles = 0;
    object.traverse((entry) => {
      if (entry.isMesh)
        triangles += entry.geometry.attributes.position.count / 3;
    });
    assert.equal(triangles, 4);
    renderer.disposeObject(object);
  }
});

test("invalid, empty and unsupported preview data never becomes a fallback model", async (t) => {
  const renderer = await rendering(t);
  assert.throws(() => renderer.previewFile(new ArrayBuffer(0), "stl"));
  assert.throws(() =>
    renderer.previewFile(new ArrayBuffer(renderer.maxPreviewBytes + 1), "stl"),
  );
  // Authorized original bytes accept all three formats; removed formats never select a decoder.
  for (const format of ["obj", "3mf", "svg", "", null]) {
    assert.throws(() => renderer.previewFile(tetraSTL(), format));
    await assert.rejects(
      renderer.decodePreview({ format, data: tetraSTL() }, () => {
        throw new Error("must not load CAD");
      }),
    );
  }
  for (const format of ["stl", "stp", "step"])
    assert.equal(renderer.previewFile(tetraSTL(), format).format, format);
  await assert.rejects(
    renderer.decodePreview(
      { format: "stl", data: new TextEncoder().encode("not a model").buffer },
      () => {
        throw new Error("unused");
      },
    ),
  );
  const nonfinite = tetraSTL();
  new DataView(nonfinite).setFloat32(96, Number.NaN, true);
  await assert.rejects(
    renderer.decodePreview({ format: "stl", data: nonfinite }, () => {
      throw new Error("unused");
    }),
  );
});

test("real npm OCCT reads STEP/STP millimetres, centimetres and placed assembly instances", async (t) => {
  const renderer = await rendering(t);
  const factory = frontend("occt-import-js");
  const cad = await factory({
    wasmBinary: readFileSync(
      frontend.resolve("occt-import-js/dist/occt-import-js.wasm"),
    ),
    print() {},
    printErr() {},
  });
  const cube = readFileSync(
    new URL(
      "../../backend/internal/service/modeling/internal/geometry/testdata/cube.step",
      import.meta.url,
    ),
    "utf8",
  );
  const assembly = readFileSync(
    frontend.resolve("occt-import-js/test/testfiles/cax-if/as1_pe_203.stp"),
  );
  for (const [format, data, expected, groups] of [
    ["step", new TextEncoder().encode(cube), [10, 10, 10], 1],
    [
      "stp",
      new TextEncoder().encode(
        cube.replaceAll("SI_UNIT(.MILLI.,.METRE.)", "SI_UNIT(.CENTI.,.METRE.)"),
      ),
      [100, 100, 100],
      1,
    ],
    ["step", assembly, [5080, 2209.8, 3810], 18],
  ]) {
    const geometry = await renderer.decodePreview(
      {
        format,
        data: data.buffer.slice(
          data.byteOffset,
          data.byteOffset + data.byteLength,
        ),
      },
      async () => cad,
    );
    assert.equal(geometry.meshes.length, groups);
    for (const mesh of geometry.meshes) {
      assert.ok(mesh.positions instanceof Float32Array);
      assert.ok(mesh.indices instanceof Uint32Array);
    }
    const object = renderer.createPreviewObject(geometry);
    const size = new renderer.three.Box3()
      .setFromObject(object)
      .getSize(new renderer.three.Vector3())
      .toArray();
    expected.forEach((dimension, i) =>
      assert.ok(Math.abs(size[i] - dimension) < 0.001),
    );
    renderer.disposeObject(object);
  }
  await assert.rejects(
    renderer.decodePreview(
      { format: "step", data: new TextEncoder().encode("not STEP").buffer },
      async () => cad,
    ),
    /真实几何/,
  );
});

test("display meshes enforce triangle, group, coordinate and index budgets before transferable allocation", async (t) => {
  const renderer = await rendering(t);
  const triangle = { positions: [0, 0, 0, 1, 0, 0, 0, 1, 0] };
  assert.throws(
    () =>
      renderer.packPreviewMeshes(
        Array(renderer.maxPreviewGroups + 1).fill(triangle),
        "step",
      ),
    /复杂/,
  );
  assert.throws(
    () =>
      renderer.packPreviewMeshes(
        [{ positions: { length: (renderer.maxCADTriangles + 1) * 9 } }],
        "step",
      ),
    /复杂/,
  );
  assert.throws(
    () =>
      renderer.packPreviewMeshes(
        [{ positions: { length: (renderer.maxSTLTriangles + 1) * 9 } }],
        "stl",
      ),
    /复杂/,
  );
  for (const indices of [
    [0, 1, 3],
    [0, -1, 2],
    [0, 1.5, 2],
    [0, 1],
  ])
    assert.throws(
      () => renderer.packPreviewMeshes([{ ...triangle, indices }], "step"),
      /不完整/,
    );
  for (const number of [NaN, Infinity, 1e100])
    assert.throws(
      () =>
        renderer.packPreviewMeshes(
          [{ positions: [0, 0, 0, number, 0, 0, 0, 1, 0] }],
          "step",
        ),
      /不完整/,
    );
  const binary = new ArrayBuffer(84 + (renderer.maxSTLTriangles + 1) * 50);
  new DataView(binary).setUint32(80, renderer.maxSTLTriangles + 1, true);
  await assert.rejects(
    renderer.decodePreview({ format: "stl", data: binary }, () => {
      throw new Error("unused");
    }),
    /复杂/,
  );
});

test("preview Worker releases on success, failures, abort and 60-second timeout including first WASM loading", async (t) => {
  const renderer = await rendering(t),
    workers = [],
    timers = [];
  const compiled = ts.transpileModule(
    readFileSync(
      new URL("../../frontend/shared/model-preview-parser.ts", import.meta.url),
      "utf8",
    ).replaceAll(
      "import.meta.url",
      '"https://local.invalid/model-preview-parser.js"',
    ),
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText;
  const exports = {};
  vm.runInNewContext(compiled, {
    exports,
    URL,
    DOMException,
    setTimeout(callback, delay) {
      const timer = { callback, delay, cleared: false };
      timers.push(timer);
      return timer;
    },
    clearTimeout(timer) {
      timer.cleared = true;
    },
    Worker: class {
      constructor(url, options) {
        this.url = url;
        this.options = options;
        this.terminated = 0;
        workers.push(this);
      }
      postMessage(message, transfer) {
        this.message = message;
        this.transfer = transfer;
      }
      terminate() {
        this.terminated++;
      }
    },
    require(name) {
      if (name === "./model-preview-file") return renderer;
      throw new Error(name);
    },
  });
  const aborted = new AbortController();
  aborted.abort();
  await assert.rejects(
    exports.parsePreview({ format: "step", data: tetraSTL() }, aborted.signal),
    { name: "AbortError" },
  );
  assert.equal(workers.length, 0);
  const geometry = {
    meshes: [{ positions: new Float32Array([0, 0, 0, 1, 0, 0, 0, 1, 0]) }],
  };
  const success = exports.parsePreview(
    { format: "step", data: tetraSTL() },
    new AbortController().signal,
  );
  assert.equal(workers[0].options.type, "module");
  assert.equal(workers[0].transfer[0], workers[0].message.file.data);
  const late = workers[0].onmessage;
  late({ data: { ok: true, geometry } });
  assert.equal(await success, geometry);
  assert.equal(workers[0].terminated, 1);
  assert.equal(timers[0].cleared, true);
  late({ data: { ok: false, message: "迟到错误" } });
  assert.equal(workers[0].terminated, 1);
  for (const outcome of [
    "abort",
    "timeout",
    "parse-error",
    "worker-error",
    "message-error",
  ]) {
    const abort = new AbortController();
    const promise = exports.parsePreview(
      { format: "step", data: tetraSTL() },
      abort.signal,
    );
    const worker = workers.at(-1),
      timer = timers.at(-1);
    assert.equal(timer.delay, 60000);
    const expected =
      outcome === "abort"
        ? { name: "AbortError" }
        : outcome === "timeout"
          ? /解析超时/
          : /解析|读取|超限/;
    const failed = assert.rejects(promise, expected);
    if (outcome === "abort") abort.abort();
    if (outcome === "timeout") timer.callback(); // No ready message: first WASM download/initialization is also bounded.
    if (outcome === "parse-error")
      worker.onmessage({ data: { ok: false, message: "模型网格超限" } });
    if (outcome === "worker-error") worker.onerror({});
    if (outcome === "message-error") worker.onmessageerror({});
    await failed;
    assert.equal(worker.terminated, 1);
    assert.equal(worker.onmessage, null);
    assert.equal(timer.cleared, true);
  }
});

test("shared mesh resources are released once", async (t) => {
  const renderer = await rendering(t),
    { Group, Mesh, BufferGeometry, MeshBasicMaterial, Texture } =
      renderer.three;
  const root = new Group(),
    geometry = new BufferGeometry(),
    texture = new Texture(),
    material = new MeshBasicMaterial({ map: texture });
  let geometries = 0,
    materials = 0,
    textures = 0;
  geometry.addEventListener("dispose", () => geometries++);
  material.addEventListener("dispose", () => materials++);
  texture.addEventListener("dispose", () => textures++);
  root.add(new Mesh(geometry, material), new Mesh(geometry, material));
  renderer.disposeObject(root);
  assert.deepEqual([geometries, materials, textures], [1, 1, 1]);
});

function deferred() {
  let resolve;
  const promise = new Promise((done) => {
    resolve = done;
  });
  return { promise, resolve };
}
test("closing or switching preview cancels old work and releases the current renderer", async () => {
  const source = readFileSync(
    new URL("../../frontend/shared/ModelPreviewContent.vue", import.meta.url),
    "utf8",
  ).match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1];
  const compiled = ts.transpileModule(
    `${source}\nglobalThis.exposed={stage,load,loading,error,ready,formatMeasurement};`,
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText;
  const first = deferred(),
    second = deferred(),
    parsingThird = deferred(),
    thirdStarted = deferred(),
    signals = [],
    parserSignals = [],
    created = [],
    disposed = [],
    props = {
      model: null,
      load(id, signal) {
        signals.push(signal);
        if (id === 3)
          return Promise.resolve({
            format: "stp",
            data: new Uint8Array([3]).buffer,
          });
        return id === 1 ? first.promise : second.promise;
      },
    };
  const context = {
    exports: {},
    AbortController,
    // The component yields one paint before preparing GPU buffers.
    setTimeout,
    requestAnimationFrame: (callback) => setTimeout(() => callback(0), 0),
    defineProps: () => props,
    defineEmits: () => () => {},
    require(name) {
      if (name === "./model-preview-file") return previewMessages;
      if (name === "vue")
        return {
          ref: (value) => ({ value }),
          computed: (fn) => ({
            get value() {
              return fn();
            },
          }),
          nextTick: async () => {},
          watch() {},
          onBeforeUnmount() {},
        };
      if (name === "ant-design-vue")
        return { theme: { useToken: () => ({ token: {} }) } };
      if (name === "./model-preview-parser")
        return {
          parsePreview: async (file, signal) => {
            parserSignals.push(signal);
            if (new Uint8Array(file.data)[0] === 3) {
              thirdStarted.resolve();
              return parsingThird.promise;
            }
            return {
              meshes: [
                { positions: new Float32Array([new Uint8Array(file.data)[0]]) },
              ],
            };
          },
        };
      if (name === "./model-preview")
        return {
          createPreviewViewer(_container, file) {
            const id = file.meshes[0].positions[0];
            created.push(id);
            return { dispose: () => disposed.push(id) };
          },
        };
      throw new Error(`unexpected import ${name}`);
    },
  };
  vm.runInNewContext(compiled, context);
  context.exposed.stage.value = {};
  props.model = { id: 1, extension: "stl" };
  const openingFirst = context.exposed.load();
  props.model = { id: 2, extension: "step" };
  const openingSecond = context.exposed.load();
  second.resolve({ format: "step", data: new Uint8Array([2]).buffer });
  await openingSecond;
  first.resolve({ format: "stl", data: new Uint8Array([1]).buffer });
  await openingFirst;
  assert.deepEqual(created, [2]);
  assert.equal(signals[0].aborted, true);
  props.model = null;
  await context.exposed.load();
  assert.equal(signals[1].aborted, true);
  assert.deepEqual(disposed, [2]);
  props.model = { id: 3, extension: "stp" };
  const openingThird = context.exposed.load();
  await thirdStarted.promise;
  props.model = null;
  await context.exposed.load();
  assert.equal(parserSignals.at(-1).aborted, true);
  parsingThird.resolve({ meshes: [{ positions: new Float32Array([3]) }] });
  await openingThird;
  assert.deepEqual(created, [2]);
  assert.equal(context.exposed.formatMeasurement("0.00000005"), "5e-8");
  assert.equal(context.exposed.formatMeasurement("10000000000"), "1e+10");
});
