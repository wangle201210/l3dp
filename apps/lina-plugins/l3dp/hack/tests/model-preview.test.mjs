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
  for (const name of ["model-preview-file", "model-preview"]) {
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
    source = source.replaceAll(
      '"./model-preview-file"',
      '"./model-preview-file.mjs"',
    );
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
    const object = renderer.parsePreview(file);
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
  // Every response is STL, including server-converted STEP/STP; removed formats never select a loader.
  for (const format of ["obj", "3mf", "step", "stp", "svg", "", null]) {
    assert.throws(() => renderer.previewFile(tetraSTL(), format));
    assert.throws(() => renderer.parsePreview({ format, data: tetraSTL() }));
  }
  assert.throws(() =>
    renderer.parsePreview({
      format: "stl",
      data: new TextEncoder().encode("not a model").buffer,
    }),
  );
  const nonfinite = tetraSTL();
  new DataView(nonfinite).setFloat32(96, Number.NaN, true);
  assert.throws(() =>
    renderer.parsePreview({ format: "stl", data: nonfinite }),
  );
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
    signals = [],
    created = [],
    disposed = [],
    props = {
      model: null,
      load(id, signal) {
        signals.push(signal);
        return id === 1 ? first.promise : second.promise;
      },
    };
  const context = {
    exports: {},
    AbortController,
    // The component yields one paint before synchronous parsing; provide the browser timing primitives.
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
      if (name === "./model-preview")
        return {
          createPreviewViewer(_container, file) {
            const id = new Uint8Array(file.data)[0];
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
  second.resolve({ format: "stl", data: new Uint8Array([2]).buffer });
  await openingSecond;
  first.resolve({ format: "stl", data: new Uint8Array([1]).buffer });
  await openingFirst;
  assert.deepEqual(created, [2]);
  assert.equal(signals[0].aborted, true);
  props.model = null;
  await context.exposed.load();
  assert.equal(signals[1].aborted, true);
  assert.deepEqual(disposed, [2]);
  assert.equal(context.exposed.formatMeasurement("0.00000005"), "5e-8");
  assert.equal(context.exposed.formatMeasurement("10000000000"), "1e+10");
});
