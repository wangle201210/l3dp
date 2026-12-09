import { STLLoader } from "three/addons/loaders/STLLoader.js";
import { previewFile, type PreviewFile } from "./model-preview-file";
import {
  maxPreviewGroups,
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

// Runs only inside a disposable Worker. Tests supply the same unmodified npm WASM through its public factory.
export async function decodePreview(
  file: PreviewFile,
  loadCAD: () => Promise<CADModule>,
) {
  previewFile(file.data, file.format);
  if (file.format === "stl") {
    if (file.data.byteLength >= 84) {
      const faces = new DataView(file.data).getUint32(80, true);
      if (84 + faces * 50 === file.data.byteLength && faces > maxSTLTriangles)
        throw new Error(previewComplexityMessage);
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
