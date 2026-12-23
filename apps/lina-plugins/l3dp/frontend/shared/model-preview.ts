// Render only the bounded display mesh produced by the preview Worker; commercial measurements remain server-owned.
import {
  Box3,
  BufferAttribute,
  BufferGeometry,
  Group,
  Color,
  DirectionalLight,
  DoubleSide,
  EdgesGeometry,
  LineBasicMaterial,
  LineSegments,
  HemisphereLight,
  Line,
  Points,
  Material,
  Mesh,
  MeshStandardMaterial,
  Object3D,
  OrthographicCamera,
  Scene,
  Texture,
  Vector3,
  WebGLRenderer,
} from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { ViewportGizmo } from "three-viewport-gizmo";
import type { PreviewGeometry } from "./model-preview-mesh";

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

const maxOutlineTriangles = 120000;
const maxOutlineSegments = 30000;

// All placements and unit conversion have already been applied by the real decoder.
export function createPreviewObject(source: PreviewGeometry): Object3D {
  const root = new Group(),
    materials = new Map<string, MeshStandardMaterial>();
  const triangleCount = source.meshes.reduce(
    (sum, mesh) =>
      sum +
      (mesh.indices ? mesh.indices.length / 3 : mesh.positions.length / 9),
    0,
  );
  let outlineSegments = 0,
    outlineMaterial: LineBasicMaterial | undefined;
  try {
    for (const mesh of source.meshes) {
      const geometry = new BufferGeometry();
      geometry.setAttribute("position", new BufferAttribute(mesh.positions, 3));
      if (mesh.indices) geometry.setIndex(new BufferAttribute(mesh.indices, 1));
      // Preserve source shading. A common STL exporter writes only zero facet normals;
      // use Three's ordinary fallback only when no usable source normals exist.
      if (mesh.normals?.some((value) => value !== 0))
        geometry.setAttribute("normal", new BufferAttribute(mesh.normals, 3));
      else if (!mesh.flatShading) geometry.computeVertexNormals();
      const key = mesh.flatShading
        ? "flat"
        : mesh.color?.join(",") || "neutral";
      let material = materials.get(key);
      if (!material) {
        const color = mesh.color
          ? new Color().setRGB(...mesh.color)
          : new Color("#e6e6e2");
        material = new MeshStandardMaterial({
          color,
          flatShading: mesh.flatShading === true,
          roughness: 0.85,
          metalness: 0,
          side: DoubleSide,
        });
        materials.set(key, material);
      }
      const surface = new Mesh(geometry, material);
      root.add(surface);
      // Feature edges are generated once, never the full triangle wireframe.
      // Large/over-budget meshes keep their original surface without blocking preview.
      if (
        triangleCount <= maxOutlineTriangles &&
        outlineSegments < maxOutlineSegments
      ) {
        const edges = new EdgesGeometry(geometry, 30),
          segments = edges.getAttribute("position").count / 2;
        if (segments && outlineSegments + segments <= maxOutlineSegments) {
          outlineMaterial ||= new LineBasicMaterial({
            color: 0x3f4548,
            transparent: true,
            opacity: 0.72,
            depthWrite: false,
          });
          surface.add(new LineSegments(edges, outlineMaterial));
          outlineSegments += segments;
          material.polygonOffset = true;
          material.polygonOffsetFactor = 1;
          material.polygonOffsetUnits = 1;
        } else edges.dispose();
      }
    }
    const bounds = new Box3().setFromObject(root),
      size = bounds.getSize(new Vector3());
    if (
      bounds.isEmpty() ||
      !Number.isFinite(size.length()) ||
      size.length() <= 0
    )
      throw new Error("未能读取模型的真实几何，请联系平台检查原件。");
    return root;
  } catch (error) {
    disposeObject(root);
    if (!root.children.length)
      for (const material of materials.values()) material.dispose();
    throw error;
  }
}

// A sphere bound fits every orientation, including thin/long models and portrait viewports.
// Frustum changes preserve the user's independent zoom level.
export function fitPreviewCamera(
  camera: OrthographicCamera,
  size: Vector3,
  aspect: number,
) {
  const radius = size.length() / 2;
  // Leave room around the fitted model for the title and floating viewer controls.
  const halfHeight = (radius * 1.35) / Math.min(1, aspect);
  camera.left = -halfHeight * aspect;
  camera.right = halfHeight * aspect;
  camera.top = halfHeight;
  camera.bottom = -halfHeight;
  camera.updateProjectionMatrix();
}

export interface PreviewViewer {
  reset(): void;
  zoom(factor: number): void;
  autoRotate(enabled: boolean): void;
  dispose(): void;
}

// Both interactive and thumbnail views share the same display-only axis mapping and lighting.
function createPreviewScene(geometry: PreviewGeometry) {
  const model = createPreviewObject(geometry),
    scene = new Scene(),
    bounds = new Box3().setFromObject(model),
    size = bounds.getSize(new Vector3()),
    center = bounds.getCenter(new Vector3()),
    radius = size.length() / 2;
  model.position.sub(center);
  // Source and metrics remain Z-up; only this display parent maps into Three's Y-up frame.
  const display = new Group();
  display.rotation.x = -Math.PI / 2;
  display.add(model);
  scene.add(display);
  scene.add(new HemisphereLight(0xffffff, 0xa7acaf, 2));
  const key = new DirectionalLight(0xffffff, 2.2);
  key.position.set(radius * 3, radius * 4, radius * 3);
  const fill = new DirectionalLight(0xffffff, 0.8);
  fill.position.set(-radius * 3, radius, -radius * 2);
  scene.add(key, fill);
  return { scene, size, radius };
}

// Fixed bitmap resolution is independent of list UI sizing. No controls, DOM attachment or animation is created.
export async function renderPreviewThumbnail(
  geometry: PreviewGeometry,
): Promise<Blob> {
  const { scene, size, radius } = createPreviewScene(geometry);
  let renderer: WebGLRenderer | undefined;
  try {
    renderer = new WebGLRenderer({
      antialias: true,
      preserveDrawingBuffer: true,
    });
    renderer.setPixelRatio(1);
    renderer.setSize(256, 256, false);
    renderer.setClearColor(0xe3e7e7, 1);
    const camera = new OrthographicCamera(
      -radius,
      radius,
      radius,
      -radius,
      radius / 1000,
      radius * 20,
    );
    camera.position.set(0, 0, radius * 4);
    camera.lookAt(0, 0, 0);
    fitPreviewCamera(camera, size, 1);
    renderer.render(scene, camera);
    const canvas = renderer.domElement;
    return await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob((blob) => {
        if (blob) resolve(blob);
        else reject(new Error("模型缩略图暂时无法生成。"));
      }, "image/png");
    });
  } finally {
    disposeObject(scene);
    renderer?.dispose();
    renderer?.forceContextLoss();
  }
}

// One visible modal owns one GPU context; idle viewing renders on interaction rather than continuously.
export function createPreviewViewer(
  container: HTMLElement,
  geometry: PreviewGeometry,
): PreviewViewer {
  const { scene, size, radius } = createPreviewScene(geometry);
  const dense = geometry.meshes.some((mesh) => mesh.flatShading);
  let renderer: WebGLRenderer;
  try {
    renderer = new WebGLRenderer({ antialias: !dense });
  } catch {
    disposeObject(scene);
    throw new Error("当前浏览器暂不支持3D预览，请更换浏览器后重试。");
  }
  const camera = new OrthographicCamera(
    -radius,
    radius,
    radius,
    -radius,
    radius / 1000,
    radius * 20,
  );
  const controls = new OrbitControls(camera, renderer.domElement);
  controls.enablePan = false;
  controls.minZoom = 0.1;
  controls.maxZoom = 20;
  renderer.setPixelRatio(
    Math.min(window.devicePixelRatio || 1, dense ? 1.5 : 2),
  );
  renderer.setClearColor(0xe3e7e7, 1);
  renderer.domElement.setAttribute(
    "aria-label",
    "模型3D预览，可拖动旋转、滚轮或双指缩放",
  );
  renderer.domElement.setAttribute("role", "img");
  container.appendChild(renderer.domElement);
  const gizmo = new ViewportGizmo(camera, renderer, {
    container,
    type: "cube",
    placement: "top-right",
    size: 88,
    animated: true,
    speed: 1.4,
    font: {
      family: '"Microsoft YaHei", "PingFang SC", sans-serif',
      weight: 500,
    },
    x: {
      label: "右",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    nx: {
      label: "左",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    y: {
      label: "上",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    ny: {
      label: "下",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    z: {
      label: "前",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    nz: {
      label: "后",
      color: "#fafbfc",
      labelColor: "#657079",
      hover: { color: "#dce9f4" },
    },
    background: {
      color: "#f6f7f8",
      opacity: 1,
      hover: { color: "#f6f7f8", opacity: 1 },
    },
    corners: { color: "#ffffff", hover: { color: "#dce9f4" } },
    edges: {
      color: "#ffffff",
      opacity: 0.55,
      hover: { color: "#dce9f4", opacity: 1 },
    },
  });
  gizmo.attachControls(controls);
  let frame = 0,
    disposed = false,
    rotating = false,
    lastTime = 0;
  const schedule = () => {
    if (!frame && !disposed && !document.hidden)
      frame = requestAnimationFrame(animate);
  };
  const animate = (time: number) => {
    frame = 0;
    if (disposed || document.hidden) return;
    if (rotating && !gizmo.animating)
      controls.update(lastTime ? Math.min((time - lastTime) / 1000, 0.1) : 0);
    lastTime = time;
    renderer.render(scene, camera);
    gizmo.render();
    if (rotating) schedule();
  };
  const resize = () => {
    const width = Math.max(container.clientWidth, 1),
      height = Math.max(container.clientHeight, 1);
    fitPreviewCamera(camera, size, width / height);
    renderer.setSize(width, height, false);
    gizmo.update(false);
    schedule();
  };
  const reset = () => {
    // Finish any in-flight cube transition through its public animation option,
    // so a later animation frame cannot overwrite the requested home view.
    if (gizmo.animating) {
      const animated = gizmo.animated;
      gizmo.animated = false;
      gizmo.render();
      gizmo.animated = animated;
    }
    camera.zoom = 1;
    camera.position.set(radius * 3, radius * 2.4, radius * 3);
    controls.target.set(0, 0, 0);
    fitPreviewCamera(
      camera,
      size,
      Math.max(container.clientWidth, 1) / Math.max(container.clientHeight, 1),
    );
    controls.update();
    gizmo.update(false);
    schedule();
  };
  const resume = () => {
    if (document.hidden) {
      cancelAnimationFrame(frame);
      frame = 0;
      lastTime = 0;
    } else schedule();
  };
  controls.addEventListener("change", schedule);
  gizmo.addEventListener("change", schedule);
  document.addEventListener("visibilitychange", resume);
  const observer = new ResizeObserver(resize);
  observer.observe(container);
  resize();
  reset();
  return {
    reset,
    zoom(factor) {
      camera.zoom = Math.min(
        controls.maxZoom,
        Math.max(controls.minZoom, camera.zoom / factor),
      );
      camera.updateProjectionMatrix();
      controls.update();
      schedule();
    },
    autoRotate(enabled) {
      rotating = enabled;
      controls.autoRotate = enabled;
      lastTime = 0;
      schedule();
    },
    dispose() {
      if (disposed) return;
      disposed = true;
      cancelAnimationFrame(frame);
      observer.disconnect();
      document.removeEventListener("visibilitychange", resume);
      controls.removeEventListener("change", schedule);
      gizmo.removeEventListener("change", schedule);
      gizmo.enabled = false;
      disposeObject(gizmo);
      gizmo.clear();
      gizmo.dispose();
      controls.dispose();
      disposeObject(scene);
      renderer.dispose();
      renderer.forceContextLoss();
      renderer.domElement.remove();
    },
  };
}
