<script lang="ts">
// Storage may be disabled in an embedded browser. Keep the current page usable either way.
const shown = new Set<number>();
</script>

<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { Button, Tour, type TourStepProps } from "ant-design-vue";

const props = defineProps<{ customerId: number; root: HTMLElement }>();
const open = ref(false);
const current = ref(0);
const style = { width: "min(336px, calc(100vw - 32px))" };
const targets = [".quote-upload", ".quote-models", ".quote-actions"].map(
  (selector) => props.root.querySelector<HTMLElement>(selector),
);
const steps: TourStepProps[] = [
  {
    title: "选择模型文件",
    description:
      "点击上方区域，选择 STL、STP 或 STEP 文件。每次上传一个，最大 100 MiB。",
    target: targets[0] ?? undefined,
    placement: "bottom",
    style,
  },
  {
    title: "查看解析结果",
    description:
      "在「我的模型」查看进度。解析完成后，点「预览」核对模型和尺寸。",
    target: targets[1] ?? undefined,
    placement: "top",
    style,
  },
  {
    title: "选择材料和数量",
    description: "确认已勾选要打印的模型，点「选择材料」设置材料和数量。",
    target: targets[2] ?? undefined,
    placement: "top",
    nextButtonProps: { children: () => "知道了" },
    style,
  },
];

// The content scrolls between a fixed header and footer. Position the target before Tour measures it.
watch(
  current,
  (index) => {
    if (index === 0) props.root.scrollIntoView({ block: "start" });
    else targets[index]?.scrollIntoView({ block: "center" });
  },
  { flush: "sync" },
);

onMounted(() => {
  const id = props.customerId;
  if (!id || shown.has(id) || targets.some((target) => !target)) return;
  const key = `l3dp.h5.uploadTour.${id}`;
  try {
    if (localStorage.getItem(key)) return;
    localStorage.setItem(key, "1");
  } catch {
    // Fall back to the in-memory marker until the document is reloaded.
  }
  shown.add(id);
  open.value = true;
});

function close() {
  open.value = false;
  props.root.scrollIntoView({ block: "start" });
}
</script>

<template>
  <Tour
    v-if="open"
    open
    v-model:current="current"
    :steps="steps"
    :gap="{ offset: 4, radius: 10 }"
    :scroll-into-view-options="{ block: 'center', behavior: 'instant' }"
    @close="close"
  >
    <template #indicatorsRender>
      <Button
        type="link"
        size="small"
        data-testid="l3dp-h5-tour-skip"
        @click="close"
        >跳过</Button
      >
      <span data-testid="l3dp-h5-tour-progress"
        >{{ current + 1 }}/{{ steps.length }}</span
      >
    </template>
  </Tour>
</template>
