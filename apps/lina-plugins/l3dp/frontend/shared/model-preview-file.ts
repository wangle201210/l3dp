// The two clients share a small binary boundary without eagerly importing the 3D renderer.
// STEP/STP previews are converted to STL by the server before this boundary.
export type PreviewFormat = "stl";
export interface PreviewFile {
  data: ArrayBuffer;
  format: PreviewFormat;
}
export interface PreviewModel {
  id: number;
  extension: string;
  name?: string;
  metrics?: { dimensionsMm: string[]; volumeCm3: string; unitAssumed: boolean };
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
  if (format !== "stl") throw new Error("暂未收到有效模型预览，请刷新后重试。");
  return { data, format };
}
