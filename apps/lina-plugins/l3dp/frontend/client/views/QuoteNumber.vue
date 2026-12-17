<script setup lang="ts">
// Keep the last visible value local to this line. Only Quote.vue owns actual quotes.
import { ref, watch } from "vue";
import { money } from "../client";

const props = defineProps<{
  value?: number;
  pending: boolean;
  grams?: boolean;
}>();
const displayed = ref(props.value);
const rolling = ref(false);
watch(
  () => [props.value, props.pending] as const,
  ([target, pending], _, onCleanup) => {
    if (target === undefined && pending) return;
    const from = displayed.value;
    if (
      target === undefined ||
      from === undefined ||
      from === target ||
      window.matchMedia?.("(prefers-reduced-motion: reduce)").matches
    ) {
      displayed.value = target;
      return;
    }
    rolling.value = true;
    const start = performance.now();
    let frame: number;
    const tick = (now: number) => {
      const progress = Math.min(1, Math.max(0, (now - start) / 260));
      displayed.value =
        progress === 1
          ? target
          : Math.round(from + (target - from) * (1 - (1 - progress) ** 3));
      if (progress < 1) frame = requestAnimationFrame(tick);
      else rolling.value = false;
    };
    frame = requestAnimationFrame(tick);
    onCleanup(() => {
      cancelAnimationFrame(frame);
      rolling.value = false;
    });
  },
);
</script>

<template>
  <span :aria-busy="pending || rolling" class="quote-number">{{
    displayed === undefined
      ? grams
        ? "—"
        : "待报价"
      : grams
        ? displayed
        : money(displayed)
  }}</span>
</template>

<style scoped>
.quote-number {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
