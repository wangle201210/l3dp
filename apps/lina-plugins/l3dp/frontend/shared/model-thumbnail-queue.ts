// Only one thumbnail may download, decode or use a GPU context at a time.
// Aborting a running caller never releases its slot before its work actually settles.
export function createThumbnailQueue() {
  const pending: Array<() => void> = [];
  let running = false;
  function drain() {
    if (running) return;
    pending.shift()?.();
  }
  return function run<T>(
    work: () => Promise<T>,
    signal: AbortSignal,
  ): Promise<T> {
    return new Promise((resolve, reject) => {
      const abort = () => {
        const index = pending.indexOf(start);
        if (index >= 0) pending.splice(index, 1);
        reject(new DOMException("Aborted", "AbortError"));
      };
      const start = () => {
        running = true;
        Promise.resolve()
          .then(() => {
            signal.throwIfAborted();
            return work();
          })
          .then(resolve, reject)
          .finally(() => {
            signal.removeEventListener("abort", abort);
            running = false;
            drain();
          });
      };
      if (signal.aborted) {
        abort();
        return;
      }
      signal.addEventListener("abort", abort, { once: true });
      pending.push(start);
      drain();
    });
  };
}

export const runThumbnail = createThumbnailQueue();
