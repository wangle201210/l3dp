// Render only real source geometry with the official Three loaders; viewing never supplies measurements or alters commercial data.
import {
  Box3,
  Color,
  DirectionalLight,
  DoubleSide,
  GridHelper,
  HemisphereLight,
  Line,
  Points,
  LoadingManager,
  Material,
  Mesh,
  MeshStandardMaterial,
  Object3D,
  PerspectiveCamera,
  Scene,
  Texture,
  Vector3,
  WebGLRenderer,
} from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { STLLoader } from "three/addons/loaders/STLLoader.js";
import { OBJLoader } from "three/addons/loaders/OBJLoader.js";
import { ThreeMFLoader } from "three/addons/loaders/3MFLoader.js";
import { previewFile, type PreviewFile } from "./model-preview-file";
import { inspectThreeMF } from "./model-preview-3mf";
const maxPreviewTriangles = 500000;
const neutralPixel =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR4nGP4DwQACfsD/fteaysAAAAASUVORK5CYII=";

// Dispose shared geometry/material/texture objects once, including resources created by official source loaders.
export function disposeObject(root: Object3D) {
  const geometries = new Set(),
    materials = new Set<Material>(),
    textures = new Set<Texture>();
  root.traverse((node) => {
    if (
      !(node instanceof Mesh) &&
      !(node instanceof Line) &&
      !(node instanceof Points)
    )
      return;
    if (node.geometry && !geometries.has(node.geometry)) {
      geometries.add(node.geometry);
      node.geometry.dispose();
    }
    for (const material of Array.isArray(node.material)
      ? node.material
      : [node.material]) {
      if (materials.has(material)) continue;
      materials.add(material);
      for (const value of Object.values(material))
        if (value instanceof Texture && !textures.has(value)) {
          textures.add(value);
          value.dispose();
        }
      material.dispose();
    }
  });
}

// A neutral surface keeps geometry readable; texture URLs never initiate external file or network access.
export function parsePreview(file: PreviewFile): Object3D {
  previewFile(file.data, file.format);
  const metadata =
    file.format === "3mf"
      ? inspectThreeMF(file.data, maxPreviewTriangles)
      : undefined;
  const manager = new LoadingManager();
  manager.setURLModifier((url) => {
    if (url.startsWith("blob:")) URL.revokeObjectURL(url);
    return neutralPixel;
  });
  let root: Object3D;
  try {
    if (file.format === "stl")
      root = new Mesh(new STLLoader(manager).parse(file.data));
    else if (file.format === "obj")
      root = new OBJLoader(manager).parse(new TextDecoder().decode(file.data));
    else root = new ThreeMFLoader(manager).parse(metadata!.data);
  } catch {
    throw new Error("未能读取模型的真实几何，请联系平台检查原件。");
  }
  if (metadata) {
    if (root.children.length !== metadata.printable.length) {
      disposeObject(root);
      throw new Error("此3MF的打印组合无法准确预览；原文件仍可用于下单。");
    }
    // Three clones build items in their source order. Removed instances have not reached the GPU;
    // their shared mesh buffers must remain intact for retained printable clones.
    root.children.slice().forEach((child, index) => {
      if (!metadata.printable[index]) child.removeFromParent();
    });
    root.scale.multiplyScalar(metadata.unitScale);
  }
  let triangles = 0;
  const neutral = new MeshStandardMaterial({
    color: new Color("#4387d9"),
    roughness: 0.65,
    metalness: 0.05,
    side: DoubleSide,
  });
  const helpers: Object3D[] = [];
  try {
    root.traverse((node) => {
      if (node instanceof Line || node instanceof Points) helpers.push(node);
      if (!(node instanceof Mesh)) return;
      const positions = node.geometry.getAttribute("position");
      if (!positions) return;
      triangles += (node.geometry.index?.count ?? positions.count) / 3;
      if (triangles > maxPreviewTriangles)
        throw new Error("模型过于复杂，暂不支持网页预览。");
      for (let i = 0; i < positions.array.length; i++)
        if (!Number.isFinite(positions.array[i]))
          throw new Error("模型预览数据不完整，请联系平台检查原件。");
      for (const material of Array.isArray(node.material)
        ? node.material
        : [node.material]) {
        for (const value of Object.values(material))
          if (value instanceof Texture) value.dispose();
        material.dispose();
      }
      node.material = neutral;
      node.geometry.computeVertexNormals();
    });
    // OBJ drawing helpers are not printable surfaces and must not distort the mesh's framing bounds.
    for (const helper of helpers) {
      helper.removeFromParent();
      disposeObject(helper);
    }
    const bounds = new Box3().setFromObject(root),
      size = bounds.getSize(new Vector3());
    if (
      !triangles ||
      !Number.isInteger(triangles) ||
      bounds.isEmpty() ||
      !Number.isFinite(size.length()) ||
      size.length() <= 0
    )
      throw new Error("未能读取模型的真实几何，请联系平台检查原件。");
    return root;
  } catch (error) {
    neutral.dispose();
    disposeObject(root);
    throw error;
  }
}

export interface PreviewViewer {
  reset(): void;
  zoom(factor: number): void;
  autoRotate(enabled: boolean): void;
  dispose(): void;
}

// One visible modal owns one GPU context; idle viewing renders on interaction rather than continuously.
export function createPreviewViewer(
  container: HTMLElement,
  file: PreviewFile,
): PreviewViewer {
  const model = parsePreview(file);
  let renderer: WebGLRenderer;
  try {
    renderer = new WebGLRenderer({ antialias: true, alpha: true });
  } catch {
    disposeObject(model);
    throw new Error("当前浏览器暂不支持3D预览，请更换浏览器后重试。");
  }
  const scene = new Scene(),
    bounds = new Box3().setFromObject(model),
    size = bounds.getSize(new Vector3()),
    center = bounds.getCenter(new Vector3());
  const extent = Math.max(size.x, size.y, size.z);
  model.position.sub(center);
  scene.add(model);
  scene.add(new HemisphereLight(0xffffff, 0x7d91aa, 2.5));
  const light = new DirectionalLight(0xffffff, 3);
  light.position.set(extent * 2, -extent, extent * 3);
  scene.add(light);
  const grid = new GridHelper(extent * 2, 10, 0xa6b6cd, 0xd4dfec);
  grid.rotation.x = Math.PI / 2;
  grid.position.z = -size.z / 2 - extent * 0.01;
  scene.add(grid);
  const camera = new PerspectiveCamera(
    45,
    1,
    Math.max(extent / 1000, 0.00001),
    extent * 100,
  );
  camera.up.set(0, 0, 1);
  const controls = new OrbitControls(camera, renderer.domElement);
  controls.enablePan = false;
  controls.minDistance = extent * 0.15;
  controls.maxDistance = extent * 20;
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2));
  renderer.setClearColor(0, 0);
  renderer.domElement.setAttribute(
    "aria-label",
    "模型3D预览，可拖动旋转、滚轮或双指缩放",
  );
  renderer.domElement.setAttribute("role", "img");
  container.appendChild(renderer.domElement);
  let frame = 0,
    disposed = false,
    rotating = false,
    lastTime = 0;
  const render = () => {
    if (!disposed) renderer.render(scene, camera);
  };
  const resize = () => {
    const width = Math.max(container.clientWidth, 1),
      height = Math.max(container.clientHeight, 1);
    camera.aspect = width / height;
    camera.updateProjectionMatrix();
    renderer.setSize(width, height, false);
    render();
  };
  const reset = () => {
    const distance =
      (extent / (2 * Math.tan((camera.fov * Math.PI) / 360))) *
      1.6 *
      Math.max(1, 1 / camera.aspect);
    camera.position.set(distance * 0.7, -distance, distance * 0.65);
    controls.target.set(0, 0, 0);
    controls.update();
    render();
  };
  const animate = (time: number) => {
    if (disposed || !rotating || document.hidden) {
      frame = 0;
      return;
    }
    controls.update(lastTime ? Math.min((time - lastTime) / 1000, 0.1) : 0);
    lastTime = time;
    frame = requestAnimationFrame(animate);
  };
  const resume = () => {
    if (document.hidden) {
      cancelAnimationFrame(frame);
      frame = 0;
      lastTime = 0;
    } else if (rotating && !frame && !disposed)
      frame = requestAnimationFrame(animate);
  };
  controls.addEventListener("change", render);
  document.addEventListener("visibilitychange", resume);
  const observer = new ResizeObserver(resize);
  observer.observe(container);
  resize();
  reset();
  return {
    reset,
    zoom(factor) {
      const offset = camera.position.clone().sub(controls.target),
        distance = offset.length();
      offset.setLength(
        Math.min(
          controls.maxDistance,
          Math.max(controls.minDistance, distance * factor),
        ),
      );
      camera.position.copy(controls.target).add(offset);
      controls.update();
      render();
    },
    autoRotate(enabled) {
      rotating = enabled;
      controls.autoRotate = enabled;
      if (!enabled) {
        cancelAnimationFrame(frame);
        frame = 0;
        lastTime = 0;
      } else resume();
    },
    dispose() {
      disposed = true;
      cancelAnimationFrame(frame);
      observer.disconnect();
      controls.removeEventListener("change", render);
      controls.dispose();
      document.removeEventListener("visibilitychange", resume);
      disposeObject(scene);
      renderer.dispose();
      renderer.forceContextLoss();
      renderer.domElement.remove();
    },
  };
}
