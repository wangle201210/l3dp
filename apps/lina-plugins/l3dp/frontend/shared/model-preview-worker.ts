/// <reference path="./occt-import-js.d.ts" />
import { decodePreview } from "./model-preview-decode";
import type { PreviewFile } from "./model-preview-file";
import createOCCT from "occt-import-js";
import assets from "./model-preview-cad-assets";

const worker = self as unknown as {
  onmessage: ((event: MessageEvent<{ file: PreviewFile }>) => void) | null;
  postMessage(message: unknown, transfer?: Transferable[]): void;
};
worker.onmessage = async ({ data }) => {
  try {
    const geometry = await decodePreview(data.file, async () => {
      return createOCCT({
        locateFile: () => assets.wasm,
        print: () => {},
        printErr: () => {},
      });
    });
    const transfer = geometry.meshes.flatMap((mesh) => [
      mesh.positions.buffer,
      ...(mesh.indices ? [mesh.indices.buffer] : []),
      ...(mesh.normals ? [mesh.normals.buffer] : []),
    ]) as ArrayBuffer[];
    // Include source notice URLs as metadata so both client builds emit the unmodified license resources.
    const notices = data.file.format === "stl" ? [] : assets.notices;
    worker.postMessage({ ok: true, geometry, notices }, transfer);
  } catch (cause) {
    worker.postMessage({
      ok: false,
      message:
        cause instanceof Error && /[\u3400-\u9fff]/u.test(cause.message)
          ? cause.message
          : "未能读取模型的真实几何，请联系平台检查原件。",
    });
  }
};
