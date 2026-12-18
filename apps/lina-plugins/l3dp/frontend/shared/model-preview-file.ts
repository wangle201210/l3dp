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
}
export interface PreviewModel {
  id: number;
  extension: string;
  name?: string;
  metrics?: ModelMetrics;
}
export const maxPreviewBytes = 32 * 1024 * 1024;
export const maxPreviewMiB = maxPreviewBytes / 1024 / 1024;
export const previewTooLargeMessage = `网页预览仅支持${maxPreviewMiB}MiB以内且复杂度适中的模型；打印文件仍保留。`;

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
