import type { PreviewFormat } from "./model-preview-file";

export interface PreviewMesh {
  positions: Float32Array;
  flatShading?: boolean;
  indices?: Uint32Array;
  normals?: Float32Array;
  color?: [number, number, number];
}
export interface PreviewGeometry {
  meshes: PreviewMesh[];
}
export const maxSTLTriangles = 2_000_000;
export const maxCADTriangles = 1_000_000;
export const maxPreviewGroups = 4096;
export const previewComplexityMessage =
  "模型过于复杂，暂不支持网页预览；原文件和报价不受影响。";
const invalidGeometry = "模型预览数据不完整，请联系平台检查原件。";

// Validate every mesh before allocating transferable copies. This is display data, never a pricing input.
export function packPreviewMeshes(
  source: {
    positions: ArrayLike<number>;
    indices?: ArrayLike<number>;
    normals?: ArrayLike<number>;
    color?: ArrayLike<number>;
  }[],
  format: PreviewFormat,
): PreviewGeometry {
  const limit = format === "stl" ? maxSTLTriangles : maxCADTriangles;
  if (!source.length || source.length > maxPreviewGroups)
    throw new Error(previewComplexityMessage);
  let triangles = 0,
    coordinates = 0;
  for (const mesh of source) {
    const positions = mesh.positions,
      indices = mesh.indices,
      normals = mesh.normals,
      color = mesh.color;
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
    // Normal storage is bound to the existing coordinate budget, not an independent unbounded attribute.
    if (normals && normals.length !== positions.length)
      throw new Error(invalidGeometry);
    for (let i = 0; i < positions.length; i++)
      if (
        !Number.isFinite(positions[i]) ||
        !Number.isFinite(Math.fround(positions[i]!)) ||
        (normals &&
          (!Number.isFinite(normals[i]) ||
            !Number.isFinite(Math.fround(normals[i]!))))
      )
        throw new Error(invalidGeometry);
    if (
      color &&
      (color.length !== 3 ||
        Array.from(color).some(
          (value) => !Number.isFinite(value) || value < 0 || value > 1,
        ))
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
      ...(mesh.normals ? { normals: new Float32Array(mesh.normals) } : {}),
      ...(mesh.color
        ? {
            color: [mesh.color[0]!, mesh.color[1]!, mesh.color[2]!] as [
              number,
              number,
              number,
            ],
          }
        : {}),
    })),
  };
}
