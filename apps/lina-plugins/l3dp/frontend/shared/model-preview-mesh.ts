import type { PreviewFormat } from "./model-preview-file";

export interface PreviewMesh {
  positions: Float32Array;
  indices?: Uint32Array;
}
export interface PreviewGeometry {
  meshes: PreviewMesh[];
}
export const maxSTLTriangles = 500000;
export const maxCADTriangles = 200000;
export const maxPreviewGroups = 2048;
export const previewComplexityMessage =
  "模型过于复杂，暂不支持网页预览；原文件和报价不受影响。";
const invalidGeometry = "模型预览数据不完整，请联系平台检查原件。";

// Validate every mesh before allocating transferable copies. This is display data, never a pricing input.
export function packPreviewMeshes(
  source: { positions: ArrayLike<number>; indices?: ArrayLike<number> }[],
  format: PreviewFormat,
): PreviewGeometry {
  const limit = format === "stl" ? maxSTLTriangles : maxCADTriangles;
  if (!source.length || source.length > maxPreviewGroups)
    throw new Error(previewComplexityMessage);
  let triangles = 0,
    coordinates = 0;
  for (const mesh of source) {
    const positions = mesh.positions,
      indices = mesh.indices;
    if (
      !positions ||
      !Number.isSafeInteger(positions.length) ||
      !positions.length ||
      positions.length % 3
    )
      throw new Error(invalidGeometry);
    coordinates += positions.length;
    const count = indices ? indices.length : positions.length / 3;
    if (!Number.isSafeInteger(count) || !count || count % 3)
      throw new Error(invalidGeometry);
    triangles += count / 3;
    if (triangles > limit || coordinates > limit * 9)
      throw new Error(previewComplexityMessage);
    for (let i = 0; i < positions.length; i++)
      if (
        !Number.isFinite(positions[i]) ||
        !Number.isFinite(Math.fround(positions[i]!))
      )
        throw new Error(invalidGeometry);
    if (indices)
      for (let i = 0; i < indices.length; i++) {
        const index = indices[i]!;
        if (
          !Number.isInteger(index) ||
          index < 0 ||
          index >= positions.length / 3
        )
          throw new Error(invalidGeometry);
      }
  }
  return {
    meshes: source.map((mesh) => ({
      positions: new Float32Array(mesh.positions),
      ...(mesh.indices ? { indices: new Uint32Array(mesh.indices) } : {}),
    })),
  };
}
