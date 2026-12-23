<script setup lang="ts">
import type { PreviewFile, PreviewModel } from "./model-preview-file";
import { maxPreviewMiB } from "./model-preview-file";
import type { PreviewViewer } from "./model-preview";
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import {
  Alert,
  Button,
  Divider,
  Flex,
  Popover,
  Spin,
  Tooltip,
  Typography,
  theme,
} from "ant-design-vue";
import {
  HomeOutlined,
  PauseOutlined,
  QuestionCircleOutlined,
  ReloadOutlined,
  ZoomInOutlined,
  ZoomOutOutlined,
} from "@ant-design/icons-vue";

const props = defineProps<{
  model: PreviewModel | null;
  load: (id: number, signal: AbortSignal) => Promise<PreviewFile>;
}>();
const { token } = theme.useToken();
const filename = computed(
  () =>
    props.model?.name ||
    (props.model
      ? `模型 #${props.model.id}.${props.model.extension}`
      : "模型预览"),
);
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
  <Flex vertical class="model-preview-content">
    <div class="model-preview-viewport">
      <div
        ref="stage"
        class="model-preview-stage"
        data-testid="l3dp-model-preview-stage"
      />
      <div class="model-preview-heading">
        <Typography.Title
          :level="4"
          :content="filename"
          :ellipsis="{ tooltip: filename }"
        />
      </div>
      <Flex
        v-if="loading"
        class="model-preview-status"
        vertical
        align="center"
        justify="center"
        gap="middle"
        role="status"
      >
        <Spin size="large" />
        <Typography.Text>正在加载真实模型…</Typography.Text>
      </Flex>
      <Flex
        v-else-if="error"
        class="model-preview-status"
        vertical
        align="center"
        justify="center"
        gap="middle"
      >
        <Alert :message="error" type="error" show-icon />
        <Button @click="load">重新加载</Button>
      </Flex>
      <div class="model-preview-tools-position">
        <Flex
          class="model-preview-tools"
          align="center"
          gap="small"
          role="toolbar"
          aria-label="模型预览操作"
          :style="{
            background: token.colorBgContainer,
            boxShadow: token.boxShadowSecondary,
          }"
        >
          <Tooltip title="回到原点">
            <Button
              type="text"
              shape="circle"
              size="large"
              :disabled="!ready"
              aria-label="回到原点"
              @click="viewer?.reset()"
            >
              <template #icon><HomeOutlined /></template>
            </Button>
          </Tooltip>
          <Tooltip :title="rotating ? '暂停旋转' : '自动旋转'">
            <Button
              :type="rotating ? 'primary' : 'text'"
              shape="circle"
              size="large"
              :disabled="!ready"
              :aria-label="rotating ? '暂停旋转' : '自动旋转'"
              :aria-pressed="rotating"
              @click="autoRotate"
            >
              <template #icon>
                <PauseOutlined v-if="rotating" />
                <ReloadOutlined v-else />
              </template>
            </Button>
          </Tooltip>
          <Divider type="vertical" />
          <Tooltip title="放大">
            <Button
              type="text"
              shape="circle"
              size="large"
              :disabled="!ready"
              aria-label="放大"
              @click="viewer?.zoom(0.8)"
            >
              <template #icon><ZoomInOutlined /></template>
            </Button>
          </Tooltip>
          <Tooltip title="缩小">
            <Button
              type="text"
              shape="circle"
              size="large"
              :disabled="!ready"
              aria-label="缩小"
              @click="viewer?.zoom(1.25)"
            >
              <template #icon><ZoomOutOutlined /></template>
            </Button>
          </Tooltip>
          <Popover title="查看帮助" trigger="click" placement="topRight">
            <template #content>
              <Flex vertical gap="small" class="model-preview-help">
                <Typography.Text>拖动旋转 · 滚轮或双指缩放</Typography.Text>
                <Typography.Text type="secondary">
                  单文件最大 {{ maxPreviewMiB }} MiB，STL 最多 200 万面，STP /
                  STEP 最多 100 万个显示面。
                </Typography.Text>
                <Typography.Text type="secondary">
                  打印文件、模型指标与报价不受预览影响。
                </Typography.Text>
              </Flex>
            </template>
            <Button
              type="text"
              shape="circle"
              size="large"
              aria-label="查看帮助"
            >
              <template #icon><QuestionCircleOutlined /></template>
            </Button>
          </Popover>
        </Flex>
      </div>
    </div>
    <Flex
      class="model-preview-summary"
      align="center"
      justify="space-between"
      gap="small"
      wrap="wrap"
      :style="{ background: token.colorBgContainer }"
    >
      <Typography.Text type="secondary">仅供外形核对 · 单位 mm</Typography.Text>
      <Typography.Text
        v-if="model?.metrics?.dimensionsMm?.length"
        type="secondary"
      >
        尺寸
        {{ model.metrics.dimensionsMm.map(formatMeasurement).join(" × ") }} mm ·
        {{ model.metrics.estimated ? "估算体积" : "体积" }}
        {{ formatMeasurement(model.metrics.volumeCm3) }} cm³
      </Typography.Text>
    </Flex>
  </Flex>
</template>

<style scoped>
/* The native full-screen shell supplies the height. Only the 3D viewport and its floating overlays need local layout. */
.model-preview-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.model-preview-viewport {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow: hidden;
  background: #e3e7e7;
}
.model-preview-stage {
  position: absolute;
  inset: 0;
}
.model-preview-stage :deep(canvas) {
  display: block;
  width: 100%;
  height: 100%;
  touch-action: none;
}
.model-preview-heading {
  position: absolute;
  inset-block-start: 20px;
  /* Reserve the orientation cube and its outer gutter on both sides. */
  inset-inline: 108px;
  text-align: center;
}
.model-preview-tools-position {
  position: absolute;
  inset-inline: 12px;
  inset-block-end: 24px;
  display: flex;
  justify-content: center;
  pointer-events: none;
}
.model-preview-tools {
  max-width: 100%;
  padding: 8px 12px;
  border-radius: 999px;
  pointer-events: auto;
}
.model-preview-status {
  position: absolute;
  inset: 80px 24px;
}
.model-preview-summary {
  padding: 12px 20px;
}
.model-preview-help {
  max-width: 260px;
}
</style>
