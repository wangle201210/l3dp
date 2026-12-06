// Exercise the real Three loaders and preview lifecycle; no fake geometry or browser test runner is used.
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
const host = createRequire(
  new URL("../../../../lina-vben/package.json", import.meta.url),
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
    "model-preview-3mf",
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
    source = source.replaceAll(
      '"./model-preview-file"',
      '"./model-preview-file.mjs"',
    );
    source = source.replaceAll(
      '"./model-preview-3mf"',
      '"./model-preview-3mf.mjs"',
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
    ...(await import(
      pathToFileURL(join(target, "model-preview-3mf.mjs")).href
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

async function xmlDocument(t) {
  const { Window } = await import(
    pathToFileURL(host.resolve("happy-dom")).href
  );
  const window = new Window();
  const previous = {
    DOMParser: globalThis.DOMParser,
    XMLSerializer: globalThis.XMLSerializer,
    document: globalThis.document,
  };
  globalThis.DOMParser = window.DOMParser;
  globalThis.XMLSerializer = window.XMLSerializer;
  globalThis.document = window.document;
  t.after(() => {
    for (const [key, value] of Object.entries(previous))
      if (value === undefined) delete globalThis[key];
      else globalThis[key] = value;
    window.close();
  });
  return window;
}
const core = "http://schemas.microsoft.com/3dmanufacturing/core/2015/02";
function objectXML(id, offset = 0) {
  return `<object id="${id}" type="model"><mesh><vertices>${[
    [offset, 0, 0],
    [offset + 7, 0, 0],
    [offset, 11, 0],
    [offset, 0, 13],
  ]
    .map(([x, y, z]) => `<vertex x="${x}" y="${y}" z="${z}"/>`)
    .join("")}</vertices><triangles>${[
    [0, 2, 1],
    [0, 1, 3],
    [0, 3, 2],
    [1, 2, 3],
  ]
    .map(([a, b, c]) => `<triangle v1="${a}" v2="${b}" v3="${c}"/>`)
    .join("")}</triangles></mesh></object>`;
}
async function package3mf(
  resources,
  items = '<item objectid="1"/>',
  attributes = "",
  extras = {},
) {
  const { zipSync, strToU8 } = await import(
    pathToFileURL(frontend.resolve("three/addons/libs/fflate.module.js")).href
  );
  const data = zipSync({
    "_rels/.rels": strToU8(
      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="model" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel" Target="/3D/model.model"/></Relationships>',
    ),
    "3D/model.model": strToU8(
      `<model xmlns="${core}" ${attributes}><resources>${resources}</resources><build>${items}</build></model>`,
    ),
    ...extras,
  });
  return data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength);
}

test("binary STL and OBJ show the uploaded mesh dimensions rather than a placeholder", async (t) => {
  const renderer = await rendering(t);
  for (const file of [
    { format: "stl", data: tetraSTL() },
    {
      format: "obj",
      data: new TextEncoder().encode(
        "o Surface\nv 0 0 0\nv 7 0 0\nv 0 11 0\nv 0 0 13\nv 9999 9999 9999\nf 1 3 2\nf 1 2 4\nf 1 4 3\nf 2 3 4\no Guide\nl 1 5\n",
      ).buffer,
    },
  ]) {
    const object = renderer.parsePreview(file);
    const size = new renderer.three.Box3()
      .setFromObject(object)
      .getSize(new renderer.three.Vector3());
    assert.deepEqual(size.toArray(), [7, 11, 13]);
    renderer.disposeObject(object);
  }
});

test("3MF official loader reads actual packaged geometry", async (t) => {
  const renderer = await rendering(t);
  const { Window } = await import(
    pathToFileURL(host.resolve("happy-dom")).href
  );
  const window = new Window(),
    before = {
      DOMParser: globalThis.DOMParser,
      XMLSerializer: globalThis.XMLSerializer,
      document: globalThis.document,
    };
  globalThis.DOMParser = window.DOMParser;
  globalThis.XMLSerializer = window.XMLSerializer;
  globalThis.document = window.document;
  t.after(() => {
    for (const [key, value] of Object.entries(before))
      if (value === undefined) delete globalThis[key];
      else globalThis[key] = value;
    window.close();
  });
  const bytes = readFileSync(
    new URL(
      "../../backend/internal/service/modeling/internal/geometry/testdata/inward_shell.3mf",
      import.meta.url,
    ),
  );
  const object = renderer.parsePreview({
    format: "3mf",
    data: bytes.buffer.slice(
      bytes.byteOffset,
      bytes.byteOffset + bytes.byteLength,
    ),
  });
  const size = new renderer.three.Box3()
    .setFromObject(object)
    .getSize(new renderer.three.Vector3());
  assert.ok(size.x > 0 && size.y > 0 && size.z > 0);
  let positions = 0;
  object.traverse((entry) => {
    if (entry.isMesh) positions += entry.geometry.attributes.position.count;
  });
  assert.ok(positions >= 12);
  renderer.disposeObject(object);
});

test("3MF image resources are replaced before any uploaded SVG or URL can load", async (t) => {
  const renderer = await rendering(t);
  const { Window } = await import(
    pathToFileURL(host.resolve("happy-dom")).href
  );
  const { zipSync, strToU8 } = await import(
    pathToFileURL(frontend.resolve("three/addons/libs/fflate.module.js")).href
  );
  const window = new Window(),
    images = [],
    before = {
      DOMParser: globalThis.DOMParser,
      XMLSerializer: globalThis.XMLSerializer,
      document: globalThis.document,
    };
  globalThis.DOMParser = window.DOMParser;
  globalThis.XMLSerializer = window.XMLSerializer;
  globalThis.document = window.document;
  const createElement = window.document.createElementNS.bind(window.document);
  window.document.createElementNS = (...args) => {
    const node = createElement(...args);
    if (args[1] === "img") images.push(node);
    return node;
  };
  t.after(() => {
    for (const [key, value] of Object.entries(before))
      if (value === undefined) delete globalThis[key];
      else globalThis[key] = value;
    window.close();
  });
  const source = zipSync({
    "_rels/.rels": strToU8(
      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="root" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel" Target="/3D/model.model"/></Relationships>',
    ),
    "3D/_rels/model.model.rels": strToU8(
      '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="image" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dtexture" Target="/3D/Textures/upload.svg"/></Relationships>',
    ),
    "3D/Textures/upload.svg": strToU8(
      '<svg xmlns="http://www.w3.org/2000/svg"><image href="https://untrusted.invalid/image"/></svg>',
    ),
    "3D/model.model": strToU8(
      '<model unit="millimeter" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources><texture2d id="10" path="/3D/Textures/upload.svg" contenttype="image/svg+xml"/><texture2dgroup id="20" texid="10"><tex2coord u="0" v="0"/><tex2coord u="1" v="0"/><tex2coord u="0" v="1"/></texture2dgroup><object id="1" type="model"><mesh><vertices><vertex x="0" y="0" z="0"/><vertex x="7" y="0" z="0"/><vertex x="0" y="11" z="3"/></vertices><triangles><triangle v1="0" v2="1" v3="2" pid="20" p1="0" p2="1" p3="2"/></triangles></mesh></object></resources><build><item objectid="1"/></build></model>',
    ),
  });
  const object = renderer.parsePreview({
    format: "3mf",
    data: source.buffer.slice(
      source.byteOffset,
      source.byteOffset + source.byteLength,
    ),
  });
  assert.ok(images.length > 0);
  for (const image of images)
    assert.ok(image.src.startsWith("data:image/png;base64,"));
  object.traverse((entry) => {
    if (entry.isMesh) assert.equal(entry.material.map, null);
  });
  renderer.disposeObject(object);
});

test("3MF excludes non-printable instances while preserving every core build and component transform", async (t) => {
  await xmlDocument(t);
  const renderer = await rendering(t);
  const file = await package3mf(
    objectXML(1) + objectXML(2, 9999),
    '<item objectid="1" transform="1  0 0 0 1 0 0 0 1 10 20 30"/><item objectid="1" printable="1" transform="1 0 0 0 1 0 0 0 1 -5 0 0"/><item objectid="2" printable="false"/>',
  );
  const object = renderer.parsePreview({ format: "3mf", data: file });
  assert.equal(object.children.length, 2);
  const bounds = new renderer.three.Box3().setFromObject(object),
    size = bounds.getSize(new renderer.three.Vector3());
  assert.deepEqual(size.toArray(), [22, 31, 43]);
  assert.deepEqual(bounds.min.toArray(), [-5, 0, 0]);
  renderer.disposeObject(object);
  const nested = await package3mf(
    objectXML(1) +
      '<object id="3"><components><component objectid="1" transform="1 0 0 0 1 0 0 0 1 10 20 30"/></components></object>',
    '<item objectid="3" transform="1 0 0 0 1 0 0 0 1 -5 0 0"/>',
  );
  const transformed = renderer.parsePreview({ format: "3mf", data: nested });
  const box = new renderer.three.Box3().setFromObject(transformed);
  assert.deepEqual(box.min.toArray(), [5, 20, 30]);
  assert.deepEqual(
    box.getSize(new renderer.three.Vector3()).toArray(),
    [7, 11, 13],
  );
  renderer.disposeObject(transformed);
});

test("3MF length units normalize the actual scene to the same millimetre dimensions used by measured metadata", async (t) => {
  await xmlDocument(t);
  const renderer = await rendering(t);
  for (const [unit, scale] of [
    ["millimeter", 1],
    ["centimeter", 10],
    ["inch", 25.4],
    ["foot", 304.8],
    ["meter", 1000],
    ["micron", 0.001],
  ]) {
    const object = renderer.parsePreview({
      format: "3mf",
      data: await package3mf(
        objectXML(1),
        '<item objectid="1"/>',
        `unit="${unit}"`,
      ),
    });
    const size = new renderer.three.Box3()
      .setFromObject(object)
      .getSize(new renderer.three.Vector3());
    for (const [axis, measuredMM] of [
      7 * scale,
      11 * scale,
      13 * scale,
    ].entries())
      assert.ok(Math.abs(size.toArray()[axis] - measuredMM) < 1e-8);
    renderer.disposeObject(object);
  }
});

test("3MF multiple parts, Production paths and unsupported geometry extensions fail explicitly instead of showing a partial model", async (t) => {
  await xmlDocument(t);
  const renderer = await rendering(t);
  const multiple = await package3mf(objectXML(1), undefined, "", {
    "3D/another.model": new TextEncoder().encode("<model/>"),
  });
  assert.throws(
    () => renderer.parsePreview({ format: "3mf", data: multiple }),
    /多个模型部件/,
  );
  const path = await package3mf(
    objectXML(1) +
      '<object id="2"><components><component objectid="1" p:path="/3D/another.model"/></components></object>',
    '<item objectid="2"/>',
    'xmlns:p="http://schemas.microsoft.com/3dmanufacturing/production/2015/06"',
  );
  assert.throws(
    () => renderer.parsePreview({ format: "3mf", data: path }),
    /Production跨部件路径/,
  );
  const required = await package3mf(
    objectXML(1),
    undefined,
    'xmlns:v="https://untrusted.invalid/geometry" requiredextensions="v"',
  );
  assert.throws(
    () => renderer.parsePreview({ format: "3mf", data: required }),
    /尚未支持的模型扩展/,
  );
});

test("3MF rejects unsupported effective triangle property resources instead of silently omitting faces", async (t) => {
  const renderer = await rendering(t);
  await xmlDocument(t);
  const materialNamespace =
    "http://schemas.microsoft.com/3dmanufacturing/material/2015/02";
  const base =
    '<basematerials id="10"><base name="Blue" displaycolor="#2080FFFF"/></basematerials>';
  const attributes = `xmlns:m="${materialNamespace}"`;
  const styles = [
    '<m:compositematerials id="20" matid="10"><m:composite values="1"/></m:compositematerials>',
    '<m:multiproperties id="20" pids="10"><m:multi pindices="0"/></m:multiproperties>',
    '<m:pbmetallicdisplayproperties id="20"><m:pbmetallic/></m:pbmetallicdisplayproperties>',
    '<m:displayproperties id="20"/>',
    '<texture2d id="20" path="/3D/Textures/unused.png" contenttype="image/png"/>',
    objectXML(20),
  ];
  for (const style of styles) {
    const mixed = objectXML(1).replace(
      "<triangle ",
      '<triangle pid="20" p1="0" ',
    );
    const data = await package3mf(base + style + mixed, undefined, attributes);
    assert.throws(
      () => renderer.parsePreview({ format: "3mf", data }),
      /尚未支持的三角面属性资源.*原文件仍可用于下单/,
    );
  }
  // Three otherwise keeps two build children, but silently leaves the second group empty.
  for (const style of styles.slice(0, 2)) {
    const unsupportedObject = objectXML(2, 100).replaceAll(
      "<triangle ",
      '<triangle pid="20" p1="0" ',
    );
    const data = await package3mf(
      base + style + objectXML(1) + unsupportedObject,
      '<item objectid="1"/><item objectid="2"/>',
      attributes,
    );
    assert.throws(
      () => renderer.parsePreview({ format: "3mf", data }),
      /尚未支持的三角面属性资源.*原文件仍可用于下单/,
    );
  }
  const inherited = objectXML(1).replace(
    '<object id="1"',
    '<object pid="20" pindex="0" id="1"',
  );
  const inheritedData = await package3mf(
    base + styles[0] + inherited,
    undefined,
    attributes,
  );
  assert.throws(
    () => renderer.parsePreview({ format: "3mf", data: inheritedData }),
    /尚未支持的三角面属性资源/,
  );
  const unused = await package3mf(
    base + styles[0] + objectXML(1),
    undefined,
    attributes,
  );
  const overridden = await package3mf(
    base +
      styles[0] +
      inherited.replaceAll("<triangle ", '<triangle pid="10" p1="0" '),
    undefined,
    attributes,
  );
  for (const data of [unused, overridden]) {
    const object = renderer.parsePreview({ format: "3mf", data });
    const dimensions = new renderer.three.Box3()
      .setFromObject(object)
      .getSize(new renderer.three.Vector3());
    assert.deepEqual(dimensions.toArray(), [7, 11, 13]);
    renderer.disposeObject(object);
  }
});

test("3MF bounds all resource meshes before DOM/loader allocation, including unused geometry", async (t) => {
  const window = await xmlDocument(t),
    renderer = await rendering(t);
  let documents = 0;
  globalThis.DOMParser = class extends window.DOMParser {
    constructor(...args) {
      super(...args);
      documents++;
    }
  };
  const unusedFaces = await package3mf(objectXML(1) + objectXML(2));
  assert.throws(() => renderer.inspectThreeMF(unusedFaces, 4), /几何复杂度/);
  assert.equal(documents, 0);
  const unusedVertices = await package3mf(
    objectXML(1) +
      `<object id="2"><mesh><vertices>${'<vertex x="0" y="0" z="0"/>'.repeat(13)}</vertices><triangles><triangle v1="0" v2="1" v3="2"/></triangles></mesh></object>`,
  );
  assert.throws(() => renderer.inspectThreeMF(unusedVertices, 4), /几何复杂度/);
  assert.equal(documents, 0);
});

test("3MF unknown or metadata elements are counted before any DOM allocation", async (t) => {
  const window = await xmlDocument(t),
    renderer = await rendering(t);
  let documents = 0;
  globalThis.DOMParser = class extends window.DOMParser {
    constructor(...args) {
      super(...args);
      documents++;
    }
  };
  // A tiny compressed part with tens of thousands of non-geometry tags must not reach DOMParser.
  const bomb = await package3mf(objectXML(1) + "<a/>".repeat(40100));
  assert.throws(() => renderer.inspectThreeMF(bomb, 4), /元素数量/);
  assert.equal(documents, 0);
});

test("3MF unused deep/cyclic/exponential component prototypes are rejected before Three builds them", async (t) => {
  await xmlDocument(t);
  const renderer = await rendering(t);
  for (const [length, repeated, reason] of [
    [66, 1, /过深/],
    [16, 2, /网页.*限制|资源限制/],
  ]) {
    let resources = objectXML(1);
    for (let id = 2; id <= length; id++)
      resources += `<object id="${id}"><components>${`<component objectid="${id - 1}"/>`.repeat(repeated)}</components></object>`;
    const data = await package3mf(resources);
    assert.throws(() => renderer.parsePreview({ format: "3mf", data }), reason);
  }
  const cycle = await package3mf(
    '<object id="1"><components><component objectid="2"/></components></object><object id="2"><components><component objectid="1"/></components></object>',
  );
  assert.throws(
    () => renderer.parsePreview({ format: "3mf", data: cycle }),
    /循环引用/,
  );
});

test("3MF package entry/decode limits run before expanding archive data", async (t) => {
  const renderer = await rendering(t),
    extras = {};
  for (let i = 0; i < 127; i++) extras[`Metadata/${i}`] = new Uint8Array(0);
  const many = await package3mf(objectXML(1), undefined, "", extras);
  assert.throws(() => renderer.inspectThreeMF(many, 500000), /压缩资源限制/);
  const bytes = new Uint8Array(await package3mf(objectXML(1))),
    view = new DataView(bytes.buffer);
  for (let i = 0; i < bytes.byteLength - 46; i++)
    if (view.getUint32(i, true) === 0x02014b50) {
      view.setUint32(i + 24, 64 * 1024 * 1024 + 1, true);
      break;
    }
  assert.throws(
    () => renderer.inspectThreeMF(bytes.buffer, 500000),
    /压缩资源限制/,
  );
});

test("invalid, empty and unsupported preview data never becomes a fallback model", async (t) => {
  const renderer = await rendering(t);
  assert.throws(() => renderer.previewFile(new ArrayBuffer(0), "stl"));
  assert.throws(() =>
    renderer.previewFile(new ArrayBuffer(renderer.maxPreviewBytes + 1), "stl"),
  );
  assert.throws(() => renderer.previewFile(tetraSTL(), "svg"));
  assert.throws(() =>
    renderer.parsePreview({
      format: "stl",
      data: new TextEncoder().encode("not a model").buffer,
    }),
  );
  assert.throws(() =>
    renderer.parsePreview({
      format: "obj",
      data: new TextEncoder().encode("# no geometry\n").buffer,
    }),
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
  props.model = { id: 2, extension: "obj" };
  const openingSecond = context.exposed.load();
  second.resolve({ format: "obj", data: new Uint8Array([2]).buffer });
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
