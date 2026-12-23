import { STLLoader } from "three/addons/loaders/STLLoader.js";
import {
  maxThumbnailTriangles,
  previewFile,
  type PreviewFile,
} from "./model-preview-file";
import {
  maxPreviewGroups,
  type PreviewGeometry,
  maxSTLTriangles,
  packPreviewMeshes,
  previewComplexityMessage,
} from "./model-preview-mesh";

export interface CADModule {
  ReadStepFile(
    bytes: Uint8Array,
    options: {
      linearUnit: "millimeter";
      linearDeflectionType: "bounding_box_ratio";
      linearDeflection: number;
      angularDeflection: number;
    },
  ): {
    success: boolean;
    meshes?: {
      attributes?: {
        position?: { array: number[] };
        normal?: { array: number[] };
      };
      index?: { array: number[] };
      color?: number[];
    }[];
  };
}

// Larger binary STL files already contain one complete triangle per 50-byte
// record. Transfer just the positions and let Three shade each original facet.
// At two million faces this avoids three extra 72 MB position/normal buffers.
function largeSTL(view: DataView, faces: number): PreviewGeometry {
  const positions = new Float32Array(faces * 9);
  for (let face = 0; face < faces; face++) {
    const offset = 84 + face * 50 + 12;
    for (let i = 0; i < 9; i++) {
      const value = view.getFloat32(offset + i * 4, true);
      if (!Number.isFinite(value))
        throw new Error("模型预览数据不完整，请联系平台检查原件。");
      positions[face * 9 + i] = value;
    }
  }
  return { meshes: [{ positions, flatShading: true }] };
}

// Runs only inside a disposable Worker. Tests supply the same unmodified npm WASM through its public factory.
export async function decodePreview(
  file: PreviewFile,
  loadCAD: () => Promise<CADModule>,
) {
  previewFile(file.data, file.format);
  if (file.format === "stl") {
    if (file.data.byteLength < 84)
      throw new Error("模型预览数据不完整，请联系平台检查原件。");
    const view = new DataView(file.data);
    const faces = view.getUint32(80, true);
    if (84 + faces * 50 === file.data.byteLength) {
      if (faces > maxSTLTriangles) throw new Error(previewComplexityMessage);
      if (faces > maxThumbnailTriangles) return largeSTL(view, faces);
    } else {
      // Reject broken binary counts before STLLoader can allocate from
      // an untrusted header. Accept its ASCII "solid" prefix, including BOM.
      const prefix = new TextDecoder().decode(new Uint8Array(file.data, 0, 9));
      if (!prefix.includes("solid"))
        throw new Error("模型预览数据不完整，请联系平台检查原件。");
    }
    const geometry = new STLLoader().parse(file.data);
    try {
      return packPreviewMeshes(
        [
          {
            positions: geometry.getAttribute("position").array,
            normals: geometry.getAttribute("normal")?.array,
          },
        ],
        file.format,
      );
    } finally {
      geometry.dispose();
    }
  }
  const cad = await loadCAD();
  const result = cad.ReadStepFile(new Uint8Array(file.data), {
    linearUnit: "millimeter",
    linearDeflectionType: "bounding_box_ratio",
    linearDeflection: 0.001,
    angularDeflection: 0.5,
  });
  if (!result.success || !Array.isArray(result.meshes) || !result.meshes.length)
    throw new Error("未能读取模型的真实几何，请联系平台检查原件。");
  if (result.meshes.length > maxPreviewGroups)
    throw new Error(previewComplexityMessage);
  // OCCT's public importer already applies instance placements to each mesh's positions.
  return packPreviewMeshes(
    result.meshes.map((mesh) => ({
      positions: mesh.attributes?.position?.array || [],
      indices: mesh.index?.array || [],
      normals: mesh.attributes?.normal?.array,
      color: mesh.color,
    })),
    file.format,
  );
}
