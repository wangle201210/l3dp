// Keep VXE's fixed-height budget in sync with responsive filters and pagination.
// Observe the surrounding controls, never the table body that recalculation resizes.
import type { Ref } from "vue";
import type { VxePagerProps } from "vxe-pc-ui";

import { nextTick, onBeforeUnmount, onMounted } from "vue";

// Native pager controls fit beside an expanded sidebar without wrapping the number group.
export function createPagerConfig(): Pick<
  VxePagerProps,
  "layouts" | "pagerCount"
> {
  return {
    layouts: ["Total", "Sizes", "PrevPage", "Number", "NextPage"],
    pagerCount: 5,
  };
}

export function useGridLayout(
  root: Ref<HTMLElement | undefined>,
  recalculate: () => void,
) {
  let observer: ResizeObserver | undefined;
  let frame = 0;
  let disposed = false;

  function schedule() {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(recalculate);
  }

  async function refresh() {
    await nextTick();
    if (disposed || !root.value) return;
    observer ??= new ResizeObserver(schedule);
    observer.disconnect();
    root.value
      .querySelectorAll(
        ".vxe-grid--form-wrapper, .vxe-grid--toolbar-wrapper, .vxe-grid--pager-wrapper",
      )
      .forEach((element) => observer!.observe(element));
    schedule();
  }

  onMounted(refresh);
  onBeforeUnmount(() => {
    disposed = true;
    observer?.disconnect();
    cancelAnimationFrame(frame);
  });
  return refresh;
}
