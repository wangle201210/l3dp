<script setup lang="ts">
import type { PreviewFile, PreviewModel } from "./model-preview-file";
import { maxPreviewMiB } from "./model-preview-file";
import type { PreviewViewer } from "./model-preview";
import { nextTick, onBeforeUnmount, ref, watch } from "vue";
import { Alert, Button, Flex, Spin, theme } from "ant-design-vue";

const props = defineProps<{
  model: PreviewModel | null;
  load: (id: number, signal: AbortSignal) => Promise<PreviewFile>;
}>();
const { token } = theme.useToken();
const stage = ref<HTMLElement>();
const loading = ref(false),
  error = ref(""),
  rotating = ref(false),
  ready = ref(false);

let generation = 0,
  controller: AbortController | undefined,
  viewer: PreviewViewer | undefined;
function dispose() {
  generation++;
  controller?.abort();
  controller = undefined;
  viewer?.dispose();
  viewer = undefined;
  rotating.value = false;
  ready.value = false;
}
async function load() {
  dispose();
  error.value = "";
  const model = props.model;
  if (!model) {
    loading.value = false;
    return;
  }
  const current = generation,
    abort = new AbortController();
  controller = abort;
  loading.value = true;
  try {
    // Heavy rendering code is fetched only when a user explicitly opens a preview.
    const [file, rendering, parser] = await Promise.all([
      props.load(model.id, abort.signal),
      import("./model-preview"),
      import("./model-preview-parser"),
    ]);
    if (
      generation !== current ||
      abort.signal.aborted ||
      props.model?.id !== model.id
    )
      return;
    const geometry = await parser.parsePreview(file, abort.signal);
    if (
      generation !== current ||
      abort.signal.aborted ||
      props.model?.id !== model.id
    )
      return;
    await nextTick();
    // Let loading paint before preparing GPU buffers; original geometry decoding stays in the Worker.
    await new Promise<void>((resolve) =>
      requestAnimationFrame(() => setTimeout(resolve, 0)),
    );
    if (generation !== current || !stage.value || abort.signal.aborted) return;
    viewer = rendering.createPreviewViewer(stage.value, geometry);
    ready.value = true;
  } catch (cause) {
    if (generation === current && !abort.signal.aborted)
      error.value =
        cause instanceof Error && /[\u3400-\u9fff]/u.test(cause.message)
          ? cause.message
          : "模型预览暂不可用，请稍后重试。";
  } finally {
    if (generation === current) loading.value = false;
  }
}

function autoRotate() {
  rotating.value = !rotating.value;
  viewer?.autoRotate(rotating.value);
}
function formatMeasurement(value: string) {
  const number = Number(value);
  if (!Number.isFinite(number)) return "—";
  if (
    number !== 0 &&
    (Math.abs(number) < 0.0001 || Math.abs(number) >= 10000000)
  )
    return number.toExponential(5).replace(/\.?0+(?=e)/, "");
  return new Intl.NumberFormat("zh-CN", { maximumSignificantDigits: 6 }).format(
    number,
  );
}
watch(() => props.model, load, { flush: "post", immediate: true });
onBeforeUnmount(dispose);
</script>

<template>
  <Flex vertical gap="middle">
    <Alert
      type="info"
      show-icon
      :message="`网页预览支持单文件${maxPreviewMiB}MiB以内，仅供核对外形；打印文件和报价不受影响。`"
    />
    <Alert v-if="error" :message="error" type="error" show-icon />
    <Spin :spinning="loading" tip="正在加载真实模型…">
      <div
        ref="stage"
        class="model-preview-stage"
        :style="{
          background: token.colorFillAlter,
          borderColor: token.colorBorderSecondary,
        }"
        data-testid="l3dp-model-preview-stage"
      />
    </Spin>
    <Flex justify="space-between" align="center" gap="small" wrap="wrap">
      <span>拖动旋转 · 滚轮或双指缩放</span>
      <Flex gap="small" wrap="wrap">
        <Button :disabled="!ready" @click="viewer?.zoom(0.8)">放大</Button>
        <Button :disabled="!ready" @click="viewer?.zoom(1.25)">缩小</Button>
        <Button :disabled="!ready" @click="viewer?.reset()">复位</Button>
        <Button
          :disabled="!ready"
          :type="rotating ? 'primary' : 'default'"
          @click="autoRotate"
          >{{ rotating ? "暂停旋转" : "自动旋转" }}</Button
        >
        <Button v-if="error" @click="load">重新加载</Button>
      </Flex>
    </Flex>
    <span v-if="model?.metrics?.dimensionsMm?.length"
      >尺寸
      {{ model.metrics.dimensionsMm.map(formatMeasurement).join(" × ") }}
      mm · 体积 {{ formatMeasurement(model.metrics.volumeCm3) }} cm³</span
    >
  </Flex>
</template>

<style scoped>
/* A 3D canvas needs a measurable viewport; all controls and typography keep native Ant styles. */
.model-preview-stage {
  position: relative;
  width: 100%;
  aspect-ratio: 4 / 3;
  min-height: 200px;
  max-height: 58vh;
  overflow: hidden;
  border: 1px solid;
  border-radius: 6px;
}
.model-preview-stage :deep(canvas) {
  display: block;
  width: 100%;
  height: 100%;
  touch-action: none;
}
</style>
