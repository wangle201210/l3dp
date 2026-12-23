// The two clients share a small binary boundary without eagerly importing the 3D renderer.
// The server returns authorized original bytes; geometry is decoded only in the preview Worker.
export type PreviewFormat = "stl" | "stp" | "step";
export interface PreviewFile {
  data: ArrayBuffer;
  format: PreviewFormat;
}
export interface ModelMetrics {
  dimensionsMm: string[];
  volumeCm3: string;
  unitAssumed: boolean;
  estimated?: boolean;
  triangles?: number;
}
export interface PreviewModel {
  id: number;
  extension: string;
  name?: string;
  metrics?: ModelMetrics;
}
// Only a deliberate preview may fetch an entire large source on mobile data.
export const maxThumbnailBytes = 32 * 1024 * 1024;
// Above this size skip automatic thumbnails and render binary STL without CPU normals.
export const maxThumbnailTriangles = 500_000;
export const maxPreviewBytes = 100 * 1024 * 1024;
export const maxPreviewMiB = maxPreviewBytes / 1024 / 1024;
export const previewTooLargeMessage = `网页预览支持最大 ${maxPreviewMiB}MiB 的文件，STL 最多 200 万面。超出限制不影响已上传的原件和报价。`;

// Server-owned preview headers choose the parser; never guess from user filenames or parse a JSON error as geometry.
export function previewFile(data: ArrayBuffer, format: unknown): PreviewFile {
  if (!(data instanceof ArrayBuffer) || !data.byteLength)
    throw new Error("暂未收到有效模型预览，请刷新后重试。");
  if (data.byteLength > maxPreviewBytes)
    throw new Error(previewTooLargeMessage);
  if (format !== "stl" && format !== "stp" && format !== "step")
    throw new Error("暂未收到有效模型预览，请刷新后重试。");
  return { data, format };
}
