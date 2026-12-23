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
        `from "${pathToFileURL(specifier === "three" ? join(dirname(frontend.resolve("three")), "three.module.js") : specifier === "three-viewport-gizmo" ? join(dirname(frontend.resolve(specifier)), "three-viewport-gizmo.js") : frontend.resolve(specifier)).href}"`,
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
      if (entry.isMesh) {
        triangles += entry.geometry.attributes.position.count / 3;
        assert.ok(
          entry.geometry.attributes.normal.array.some((value) => value !== 0),
          "zero facet normals use the ordinary Three normal fallback",
        );
      }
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
    let original;
    const geometry = await renderer.decodePreview(
      {
        format,
        data: data.buffer.slice(
          data.byteOffset,
          data.byteOffset + data.byteLength,
        ),
      },
      async () => ({
        ReadStepFile(...args) {
          original = cad.ReadStepFile(...args);
          return original;
        },
      }),
    );
    assert.equal(geometry.meshes.length, groups);
    for (const [i, mesh] of geometry.meshes.entries()) {
      assert.ok(mesh.positions instanceof Float32Array);
      assert.ok(mesh.indices instanceof Uint32Array);
      assert.ok(mesh.normals instanceof Float32Array);
      assert.deepEqual(
        mesh.positions,
        new Float32Array(original.meshes[i].attributes.position.array),
      );
      assert.deepEqual(
        mesh.indices,
        new Uint32Array(original.meshes[i].index.array),
      );
      assert.deepEqual(
        mesh.normals,
        new Float32Array(original.meshes[i].attributes.normal.array),
      );
      assert.deepEqual(mesh.color, original.meshes[i].color);
    }
    if (groups === 18) assert.ok(geometry.meshes.some((mesh) => mesh.color));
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
  // This public single-material STEP uses an actual mid-gray COLOUR_RGB surface,
  // unlike assembly files that also carry unused color palette records.
  const colored = readFileSync(
    frontend.resolve("occt-import-js/test/testfiles/cube-units/cube-mm.step"),
  );
  const gray = colored
    .toString("ascii")
    .match(/COLOUR_RGB\('',([\d.Ee+-]+),([\d.Ee+-]+),([\d.Ee+-]+)\)/);
  assert.ok(gray);
  const expectedHex = gray
    .slice(1)
    .map((value) =>
      Math.round(Number(value) * 255)
        .toString(16)
        .padStart(2, "0"),
    )
    .join("");
  const coloredGeometry = await renderer.decodePreview(
    {
      format: "step",
      data: colored.buffer.slice(
        colored.byteOffset,
        colored.byteOffset + colored.byteLength,
      ),
    },
    async () => cad,
  );
  const coloredObject = renderer.createPreviewObject(coloredGeometry);
  try {
    assert.equal(
      coloredObject.children
        .find((entry) => entry.isMesh)
        .material.color.getHexString(),
      expectedHex,
      "OCCT linear RGB must reproduce source STEP sRGB without a second gamma conversion",
    );
  } finally {
    renderer.disposeObject(coloredObject);
  }
  await assert.rejects(
    renderer.decodePreview(
      { format: "step", data: new TextEncoder().encode("not STEP").buffer },
      async () => cad,
    ),
    /真实几何/,
  );
});

test("source colors and normals remain bounded display attributes without changing geometry", async (t) => {
  const renderer = await rendering(t);
  const source = {
    positions: [0, 0, 0, 7, 0, 0, 0, 11, 0],
    indices: [0, 1, 2],
    normals: [1, 0, 0, 1, 0, 0, 1, 0, 0],
    color: [0.25, 0.5, 0.75],
  };
  const packed = renderer.packPreviewMeshes([source], "step").meshes[0];
  assert.deepEqual(Array.from(packed.positions), source.positions);
  assert.deepEqual(Array.from(packed.indices), source.indices);
  assert.deepEqual(Array.from(packed.normals), source.normals);
  assert.deepEqual(packed.color, source.color);
  assert.notEqual(packed.color, source.color);
  const geometryOnly = renderer.packPreviewMeshes(
    [{ positions: source.positions }],
    "stl",
  ).meshes[0];
  assert.equal(geometryOnly.normals, undefined);
  assert.equal(geometryOnly.color, undefined);
  for (const normals of [
    [],
    source.normals.slice(1),
    { ...source.normals, length: 100000000 },
    [NaN, ...source.normals.slice(1)],
    [Infinity, ...source.normals.slice(1)],
    [1e100, ...source.normals.slice(1)],
  ])
    assert.throws(
      () => renderer.packPreviewMeshes([{ ...source, normals }], "step"),
      /不完整/,
    );
  for (const color of [
    [1, 0],
    [0, 0, 0, 0],
    [-0.01, 0, 0],
    [1.01, 0, 0],
    [NaN, 0, 0],
    [Infinity, 0, 0],
  ])
    assert.throws(
      () => renderer.packPreviewMeshes([{ ...source, color }], "step"),
      /不完整/,
    );
});

test("viewer preserves supplied source normals and mesh color while geometry stays unchanged", async (t) => {
  const renderer = await rendering(t);
  const packed = renderer.packPreviewMeshes(
    [
      {
        positions: [0, 0, 0, 7, 0, 0, 0, 11, 0],
        indices: [0, 1, 2],
        // A distinct source normal catches accidental smoothing or recomputation by the renderer.
        normals: [1, 0, 0, 1, 0, 0, 1, 0, 0],
        color: [0.25, 0.5, 0.75],
      },
      { positions: [0, 0, 1, 7, 0, 1, 0, 11, 1] },
    ],
    "step",
  );
  const object = renderer.createPreviewObject(packed);
  try {
    const meshes = object.children.filter((entry) => entry.isMesh);
    assert.equal(meshes.length, 2);
    assert.deepEqual(
      meshes[0].geometry.getAttribute("position").array,
      packed.meshes[0].positions,
    );
    assert.deepEqual(meshes[0].geometry.index.array, packed.meshes[0].indices);
    assert.deepEqual(
      meshes[0].geometry.getAttribute("normal").array,
      packed.meshes[0].normals,
    );
    assert.deepEqual(
      meshes[0].material.color.toArray(),
      packed.meshes[0].color,
    );
    assert.notEqual(meshes[0].material, meshes[1].material);
    assert.equal(meshes[1].geometry.getAttribute("normal").count, 3);
  } finally {
    renderer.disposeObject(object);
  }
});

test("STL decode retains the official loader's supplied facet normals", async (t) => {
  const renderer = await rendering(t);
  const data = tetraSTL(),
    view = new DataView(data);
  for (let i = 0; i < 4; i++) view.setFloat32(84 + i * 50, 1, true);
  const result = await renderer.decodePreview({ format: "stl", data }, () => {
    throw new Error("must not load CAD");
  });
  const { normals } = result.meshes[0];
  assert.equal(normals.length, result.meshes[0].positions.length);
  for (let i = 0; i < normals.length; i += 3)
    assert.deepEqual(Array.from(normals.slice(i, i + 3)), [1, 0, 0]);
});

test("orthographic framing contains long, thin and compact models at mobile and desktop aspect ratios", async (t) => {
  const renderer = await rendering(t);
  const { OrthographicCamera, Vector3 } = renderer.three;
  for (const dimensions of [
    [1000, 2, 3],
    [1, 800, 0.01],
    [0.001, 0.001, 0.00001],
    [40, 50, 80],
  ])
    for (const aspect of [320 / 844, 1, 1600 / 900])
      for (const direction of [
        [1, -1, 1],
        [0, 0, 1],
      ]) {
        const camera = new OrthographicCamera(-1, 1, 1, -1, 0.000001, 100000);
        camera.up.set(0, 1, 0);
        camera.position.set(...direction).multiplyScalar(2000);
        camera.lookAt(0, 0, 0);
        renderer.fitPreviewCamera(camera, new Vector3(...dimensions), aspect);
        camera.updateMatrixWorld(true);
        for (const x of [-1, 1])
          for (const y of [-1, 1])
            for (const z of [-1, 1]) {
              const projected = new Vector3(
                (x * dimensions[0]) / 2,
                (y * dimensions[1]) / 2,
                (z * dimensions[2]) / 2,
              ).project(camera);
              assert.ok(
                Math.abs(projected.x) < 1 && Math.abs(projected.y) < 1,
                `clipped model ${dimensions} at aspect ${aspect}: ${projected.toArray()}`,
              );
            }
        camera.zoom = 0.5;
        renderer.fitPreviewCamera(
          camera,
          new Vector3(...dimensions),
          aspect * 0.75,
        );
        assert.equal(camera.zoom, 0.5, "resizing must retain the user's zoom");
      }
});

test("thumbnail renders a detached 256px orthographic front view and releases resources on every exit", async (t) => {
  const renderingModule = await rendering(t),
    three = renderingModule.three;
  const compiled = ts.transpileModule(
    readFileSync(
      new URL("../../frontend/shared/model-preview.ts", import.meta.url),
      "utf8",
    ),
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText;
  const geometry = renderingModule.packPreviewMeshes(
    [
      {
        positions: [0, 0, 0, 7, 0, 0, 0, 11, 0, 0, 0, 13],
        indices: [0, 2, 1, 0, 1, 3, 0, 3, 2, 1, 2, 3],
        color: [0.25, 0.5, 0.75],
      },
    ],
    "step",
  );
  const originalPositions = geometry.meshes[0].positions.slice();
  let releasedGeometries = 0,
    releasedMaterials = 0;
  const disposeGeometry = three.BufferGeometry.prototype.dispose,
    disposeMaterial = three.Material.prototype.dispose;
  t.mock.method(three.BufferGeometry.prototype, "dispose", function () {
    releasedGeometries++;
    return disposeGeometry.call(this);
  });
  t.mock.method(three.Material.prototype, "dispose", function () {
    releasedMaterials++;
    return disposeMaterial.call(this);
  });
  for (const outcome of [
    "success",
    "render-error",
    "empty-blob",
    "encoder-error",
    "init-error",
  ]) {
    const instances = [],
      exports = {};
    const geometryBefore = releasedGeometries,
      materialBefore = releasedMaterials;
    vm.runInNewContext(compiled, {
      exports,
      require(name) {
        if (name === "three")
          return {
            ...three,
            WebGLRenderer: class {
              constructor(options) {
                assert.equal(options.preserveDrawingBuffer, true);
                if (outcome === "init-error")
                  throw new Error("unavailable GPU");
                this.disposed = 0;
                this.lost = 0;
                instances.push(this);
                this.domElement = {
                  toBlob: (callback, type) => {
                    assert.equal(type, "image/png");
                    if (outcome === "encoder-error")
                      throw new Error("encoder failed");
                    this.encoded = callback;
                    if (outcome === "empty-blob") callback(null);
                  },
                };
              }
              setPixelRatio(value) {
                assert.equal(value, 1);
              }
              setSize(width, height, updateStyle) {
                assert.deepEqual(
                  [width, height, updateStyle],
                  [256, 256, false],
                );
              }
              setClearColor(color, opacity) {
                assert.deepEqual([color, opacity], [0xe3e7e7, 1]);
              }
              render(scene, camera) {
                scene.updateMatrixWorld(true);
                camera.updateMatrixWorld(true);
                const bounds = new three.Box3().setFromObject(scene);
                assert.deepEqual(
                  bounds
                    .getSize(new three.Vector3())
                    .toArray()
                    .map((n) => Math.round(n)),
                  [7, 13, 11],
                );
                assert.equal(camera.isOrthographicCamera, true);
                assert.equal(camera.position.x, 0);
                assert.equal(camera.position.y, 0);
                assert.ok(camera.position.z > 0);
                const sourceMesh = scene.children[0].children[0].children[0];
                assert.deepEqual(
                  sourceMesh.material.color.toArray(),
                  geometry.meshes[0].color,
                );
                for (const x of [bounds.min.x, bounds.max.x])
                  for (const y of [bounds.min.y, bounds.max.y])
                    for (const z of [bounds.min.z, bounds.max.z]) {
                      const projected = new three.Vector3(x, y, z).project(
                        camera,
                      );
                      assert.ok(
                        Math.abs(projected.x) < 1 && Math.abs(projected.y) < 1,
                      );
                    }
                if (outcome === "render-error") throw new Error("draw failed");
              }
              dispose() {
                this.disposed++;
              }
              forceContextLoss() {
                this.lost++;
              }
            },
          };
        if (name === "three/addons/controls/OrbitControls.js")
          return {
            OrbitControls: class {
              constructor() {
                throw new Error("thumbnail must not create controls");
              }
            },
          };
        if (name === "three-viewport-gizmo")
          return {
            ViewportGizmo: class {
              constructor() {
                throw new Error("thumbnail must not create gizmo");
              }
            },
          };
        throw new Error(`unexpected import ${name}`);
      },
      requestAnimationFrame() {
        throw new Error("thumbnail must not animate");
      },
      document: {
        body: {
          appendChild() {
            throw new Error("thumbnail must stay detached");
          },
        },
      },
    });
    const result = exports.renderPreviewThumbnail(geometry);
    if (outcome === "success") {
      assert.equal(
        instances[0].disposed,
        0,
        "canvas must remain alive while PNG encoding is pending",
      );
      const png = new Blob(["PNG fixture"], { type: "image/png" });
      instances[0].encoded(png);
      assert.equal(await result, png);
    } else await assert.rejects(result);
    assert.equal(
      releasedGeometries - geometryBefore,
      2,
      "surface and outline buffers must both release exactly once",
    );
    assert.equal(
      releasedMaterials - materialBefore,
      2,
      "source and outline materials must both release exactly once",
    );
    for (const renderer of instances)
      assert.deepEqual([renderer.disposed, renderer.lost], [1, 1]);
    assert.deepEqual(geometry.meshes[0].positions, originalPositions);
  }
});

test("preview Worker transfers normal buffers alongside original positions and indices", async (t) => {
  const renderer = await rendering(t);
  const geometry = renderer.packPreviewMeshes(
    [
      {
        positions: [0, 0, 0, 7, 0, 0, 0, 11, 0],
        indices: [0, 1, 2],
        normals: [0, 0, 1, 0, 0, 1, 0, 0, 1],
        color: [1, 0, 0],
      },
    ],
    "step",
  );
  const responses = [],
    worker = {
      postMessage: (message, transfer) => responses.push({ message, transfer }),
    };
  const compiled = ts.transpileModule(
    readFileSync(
      new URL("../../frontend/shared/model-preview-worker.ts", import.meta.url),
      "utf8",
    ),
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
      },
    },
  ).outputText;
  vm.runInNewContext(compiled, {
    exports: {},
    self: worker,
    require(name) {
      if (name === "./model-preview-decode")
        return { decodePreview: async () => geometry };
      if (name === "./model-preview-cad-assets")
        return { default: { notices: ["license.txt"] } };
      if (name === "occt-import-js") return {};
      throw new Error(name);
    },
  });
  await worker.onmessage({ data: { file: { format: "step" } } });
  assert.equal(responses.length, 1);
  assert.equal(responses[0].message.ok, true);
  assert.equal(responses[0].message.geometry, geometry);
  const mesh = geometry.meshes[0];
  assert.deepEqual(Array.from(responses[0].transfer), [
    mesh.positions.buffer,
    mesh.indices.buffer,
    mesh.normals.buffer,
  ]);
});

test("full-size interactive STL uses only the original positions and rejects invalid data", async (t) => {
  const renderer = await rendering(t);
  assert.equal(renderer.maxPreviewBytes, 100 * 1024 * 1024);
  assert.equal(renderer.maxSTLTriangles, 2_000_000);
  const data = new ArrayBuffer(84 + 50 * renderer.maxSTLTriangles);
  const view = new DataView(data);
  view.setUint32(80, renderer.maxSTLTriangles, true);
  const last = data.byteLength - 50 + 12;
  view.setFloat32(96, -5, true);
  view.setFloat32(last, 7, true);
  view.setFloat32(last + 16, 11, true);
  view.setFloat32(last + 32, 13, true);
  const decode = () =>
    renderer.decodePreview({ format: "stl", data }, () => {
      throw new Error("unexpected CAD load");
    });
  const geometry = await decode();
  const [mesh] = geometry.meshes;
  assert.equal(mesh.positions.length, 2_000_000 * 9);
  assert.equal(mesh.positions[0], -5);
  assert.deepEqual(
    Array.from(mesh.positions.slice(-9)),
    [7, 0, 0, 0, 11, 0, 0, 0, 13],
  );
  assert.equal(mesh.normals, undefined);
  const object = renderer.createPreviewObject(geometry);
  const surface = object.children[0];
  assert.equal(surface.material.flatShading, true);
  assert.equal(surface.geometry.getAttribute("normal"), undefined);
  assert.equal(surface.geometry.getAttribute("position").array, mesh.positions);
  assert.equal(surface.children.length, 0);
  renderer.disposeObject(object);
  view.setFloat32(last, Infinity, true);
  await assert.rejects(decode(), /不完整/);
  const malformed = tetraSTL();
  new DataView(malformed).setUint32(80, 0xffffffff, true);
  await assert.rejects(
    renderer.decodePreview({ format: "stl", data: malformed }, () => {}),
    /不完整/,
  );
});

test("CAD accepts a million display faces without weakening its upper bound", async (t) => {
  const renderer = await rendering(t);
  const data = new ArrayBuffer(100 * 1024 * 1024);
  assert.equal(renderer.previewFile(data, "step").data, data);
  const mesh = {
    positions: [0, 0, 0, 1, 0, 0, 0, 1, 0],
    indices: new Uint32Array(3_000_000),
  };
  for (let i = 0; i < mesh.indices.length; i++) mesh.indices[i] = i % 3;
  assert.equal(
    renderer.packPreviewMeshes([mesh], "stp").meshes[0].indices.length,
    3_000_000,
  );
  assert.throws(
    () =>
      renderer.packPreviewMeshes([mesh, { positions: mesh.positions }], "step"),
    /复杂/,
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
      if (name === "@ant-design/icons-vue") return {};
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
