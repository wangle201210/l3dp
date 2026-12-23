// H5 original files and front-view PNGs. Neither authorization nor display meshes are cached.
import { maxPreviewBytes } from "../shared/model-preview-file";

const database = "l3dp.h5.preview";
const store = "sources";
const images = "thumbnails";
const capacity = 1024 * 1024 * 1024;
const lifetime = 100 * 24 * 60 * 60 * 1000;
type Entry = {
  owner: string;
  id: number;
  saved: number;
  size: number;
  blob: Blob;
};

// One recent file also works in a webview that denies persistent storage.
let recent: Entry | undefined;

// Each operation is a single transaction. Blocked, full or broken storage
// must never prevent an upload, a server download or logging out.
function access<T>(
  mode: IDBTransactionMode,
  run: (files: IDBObjectStore) => IDBRequest<T> | void,
  name = store,
): Promise<T | undefined> {
  return new Promise<T | undefined>((resolve) => {
    let active = true;
    const finish = (value?: T) => {
      active = false;
      clearTimeout(timer);
      resolve(value);
    };
    const timer = setTimeout(() => finish(), 3000);
    try {
      const open = indexedDB.open(database, 2);
      open.onupgradeneeded = () => {
        // Preserve the original files saved by version 1.
        for (const table of [store, images]) {
          if (open.result.objectStoreNames.contains(table)) continue;
          const files = open.result.createObjectStore(table, {
            keyPath: ["owner", "id"],
          });
          files.createIndex("age", ["saved", "size"]);
        }
      };
      open.onerror = open.onblocked = () => finish();
      open.onsuccess = () => {
        const db = open.result;
        try {
          if (!active) return;
          const tx = db.transaction(name, mode);
          tx.onabort = () => finish();
          const result = run(tx.objectStore(name));
          tx.oncomplete = () => finish(result?.result);
        } catch {
          finish();
        } finally {
          db.close();
        }
      };
    } catch {
      finish();
    }
  });
}

export function rememberPreview(owner: string, id: number, blob: Blob) {
  if (
    !owner ||
    !blob.size ||
    blob.size > maxPreviewBytes ||
    !globalThis.crypto?.subtle
  )
    return;
  const saved = Date.now();
  // Drop File metadata. A Blob can be read repeatedly even after the Worker
  // takes ownership of a previous ArrayBuffer.
  let entry: Entry;
  try {
    entry = { owner, id, saved, size: blob.size, blob: blob.slice() };
  } catch {
    return;
  }
  recent = entry;
  void save(store, entry, capacity);
}

function save(
  name: string,
  entry: Entry & { version?: string },
  limit: number,
) {
  return access(
    "readwrite",
    (files) => {
      files.put(entry);
      // Scan metadata only, newest first. IndexedDB serializes writes across tabs.
      const scan = files.index("age").openKeyCursor(null, "prev");
      let bytes = 0,
        count = 0;
      scan.onsuccess = () => {
        const cursor = scan.result;
        if (!cursor) return;
        const [time, size] = cursor.key as number[];
        bytes += size;
        if (++count > 100 || bytes > limit || time <= entry.saved - lifetime)
          files.delete(cursor.primaryKey);
        cursor.continue();
      };
    },
    name,
  );
}

// The list has already checked ownership and readiness. Only an identical
// source/version may reuse the bitmap, regardless of source Blob eviction.
export async function readThumbnail(
  owner: string,
  id: number,
  version: string,
) {
  if (!owner) return;
  const row = await access<Entry & { version: string }>(
    "readonly",
    (files) => files.get([owner, id]),
    images,
  );
  if (
    row?.version !== version ||
    !(row.saved > Date.now() - lifetime) ||
    !(row.blob instanceof Blob) ||
    row.blob.type !== "image/png" ||
    !row.blob.size
  )
    return;
  return row.blob;
}
export function saveThumbnail(
  owner: string,
  id: number,
  version: string,
  blob: Blob,
) {
  if (!owner || blob.type !== "image/png" || !blob.size) return;
  return save(
    images,
    { owner, id, version, saved: Date.now(), size: blob.size, blob },
    16 * 1024 * 1024,
  );
}

export function forgetPreview(owner: string, id?: number) {
  if (!owner) return;
  if (recent?.owner === owner && (id === undefined || recent.id === id))
    recent = undefined;
  for (const name of [store, images])
    void access(
      "readwrite",
      (files) => {
        files.delete(
          id === undefined
            ? IDBKeyRange.bound([owner, 0], [owner, Number.MAX_SAFE_INTEGER])
            : [owner, id],
        );
      },
      name,
    );
}

export async function localPreview(
  owner: string,
  id: number,
  signal: AbortSignal,
) {
  if (!owner || !globalThis.crypto?.subtle) return;
  const entry =
    recent?.owner === owner && recent.id === id
      ? recent
      : await access<Entry>("readonly", (files) => files.get([owner, id]));
  if (!entry || signal.aborted) return;
  try {
    if (
      entry.saved > Date.now() - lifetime &&
      entry.blob.size > 0 &&
      entry.blob.size <= maxPreviewBytes
    ) {
      const data = await entry.blob.arrayBuffer();
      if (signal.aborted) return;
      // Validate the actual bytes even if a local file changed or the browser
      // returned a corrupt copy. The server compares against its own digest.
      const digest = new Uint8Array(
        await crypto.subtle.digest("SHA-256", data),
      );
      const hex = Array.from(digest, (byte) =>
        byte.toString(16).padStart(2, "0"),
      ).join("");
      return { data, tag: '"' + hex + '"' };
    }
  } catch {
    // A missing backing file or unavailable Web Crypto is a cache miss.
  }
  forgetPreview(owner, id);
}
