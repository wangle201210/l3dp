import { previewFile, type PreviewFile } from "./model-preview-file";
import type { PreviewGeometry } from "./model-preview-mesh";

export const previewParseTimeout = 60000;

// One preview owns one Worker. Completion, failure, timeout and cancellation all release its WASM heap.
export function parsePreview(
  file: PreviewFile,
  signal: AbortSignal,
): Promise<PreviewGeometry> {
  previewFile(file.data, file.format);
  if (signal.aborted)
    return Promise.reject(new DOMException("Aborted", "AbortError"));
  return new Promise((resolve, reject) => {
    const worker = new Worker(
      new URL("./model-preview-worker.ts", import.meta.url),
      { type: "module" },
    );
    let done = false;
    const finish = (error?: Error, geometry?: PreviewGeometry) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      signal.removeEventListener("abort", abort);
      worker.onmessage = null;
      worker.onerror = null;
      worker.onmessageerror = null;
      worker.terminate();
      if (error) reject(error);
      else resolve(geometry!);
    };
    const abort = () => finish(new DOMException("Aborted", "AbortError"));
    const timer = setTimeout(
      () =>
        finish(
          new Error(
            "模型预览解析超时，当前设备暂时无法预览；原文件和报价不受影响。",
          ),
        ),
      previewParseTimeout,
    );
    signal.addEventListener("abort", abort, { once: true });
    worker.onmessage = ({
      data,
    }: MessageEvent<{
      ok: boolean;
      geometry?: PreviewGeometry;
      message?: string;
    }>) => {
      if (data.ok && data.geometry) finish(undefined, data.geometry);
      else finish(new Error(data.message || "模型预览暂不可用，请稍后重试。"));
    };
    worker.onerror = () =>
      finish(new Error("当前浏览器无法解析此模型，请更换浏览器后重试。"));
    worker.onmessageerror = () =>
      finish(new Error("模型预览数据无法读取，请稍后重试。"));
    try {
      worker.postMessage({ file }, [file.data]);
    } catch {
      finish(new Error("模型预览暂不可用，请稍后重试。"));
    }
  });
}
