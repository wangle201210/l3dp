<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Avatar, Spin, Typography } from "ant-design-vue";
import { FileOutlined } from "@ant-design/icons-vue";
import {
  maxPreviewBytes,
  maxThumbnailBytes,
  maxThumbnailTriangles,
  type PreviewFile,
} from "./model-preview-file";
import { runThumbnail } from "./model-thumbnail-queue";

const props = withDefaults(
  defineProps<{
    model: {
      id: number;
      extension: string;
      status: string;
      sizeBytes: number;
      metrics?: { triangles?: number };
      filename?: string;
      name?: string;
    };
    load: (
      id: number,
      signal: AbortSignal,
      localOnly?: boolean,
    ) => Promise<PreviewFile | undefined>;
    cache?: {
      key: string;
      read: () => Promise<Blob | undefined>;
      save: (blob: Blob) => Promise<unknown> | void;
    };
    enabled?: boolean;
  }>(),
  { enabled: true },
);
const emit = defineEmits<{ preview: [] }>();
const element = ref<HTMLElement>(),
  image = ref(""),
  loading = ref(false);
const title = computed(
  () =>
    props.model.filename ||
    props.model.name ||
    `模型 #${props.model.id}.${props.model.extension}`,
);
const visible = ref(false),
  foreground = ref(true);
let observer: IntersectionObserver | undefined,
  controller: AbortController | undefined,
  generation = 0,
  failed = false;

function cancel() {
  generation++;
  controller?.abort();
  controller = undefined;
  loading.value = false;
}
function clear() {
  cancel();
  if (image.value) URL.revokeObjectURL(image.value);
  image.value = "";
  failed = false;
}
async function update() {
  const { model, cache } = props;
  const large =
    model.sizeBytes > maxThumbnailBytes ||
    (model.extension === "stl" &&
      (model.metrics?.triangles ?? 0) > maxThumbnailTriangles);
  if (!props.enabled || !visible.value || !foreground.value) {
    cancel();
    return;
  }
  if (
    image.value ||
    failed ||
    loading.value ||
    model.status !== "ready" ||
    model.sizeBytes > maxPreviewBytes ||
    (large && !cache) ||
    !["stl", "stp", "step"].includes(model.extension)
  )
    return;
  const current = ++generation,
    abort = new AbortController();
  controller = abort;
  loading.value = true;
  try {
    // Cached rows need neither a queue slot nor the heavy 3D modules.
    const cached = await cache?.read();
    abort.signal.throwIfAborted();
    const blob =
      cached ??
      (await runThumbnail(async () => {
        const file = await props.load(model.id, abort.signal, large);
        abort.signal.throwIfAborted();
        // Missing large files wait for a deliberate preview to populate local storage.
        if (!file) return;
        const [parser, renderer] = await Promise.all([
          import("./model-preview-parser"),
          import("./model-preview"),
        ]);
        abort.signal.throwIfAborted();
        const geometry = await parser.parsePreview(file, abort.signal);
        abort.signal.throwIfAborted();
        const result = await renderer.renderPreviewThumbnail(geometry);
        abort.signal.throwIfAborted();
        if (cache) void cache.save(result);
        return result;
      }, abort.signal));
    if (blob && current === generation && !abort.signal.aborted)
      image.value = URL.createObjectURL(blob);
  } catch {
    if (current === generation && !abort.signal.aborted) failed = true;
  } finally {
    if (current === generation) {
      loading.value = false;
      controller = undefined;
    }
  }
}
function visibility() {
  foreground.value = !document.hidden;
}
watch(
  () =>
    [
      props.cache?.key,
      props.model.id,
      props.model.status,
      props.model.sizeBytes,
      props.model.metrics?.triangles,
      props.model.extension,
    ].join(":"),
  () => {
    clear();
    void update();
  },
);
watch(() => [props.enabled, visible.value, foreground.value], update);
onMounted(() => {
  visibility();
  document.addEventListener("visibilitychange", visibility);
  if (typeof IntersectionObserver !== "undefined" && element.value) {
    observer = new IntersectionObserver(([entry]) => {
      visible.value = !!entry?.isIntersecting;
    });
    observer.observe(element.value);
  }
});
onBeforeUnmount(() => {
  observer?.disconnect();
  document.removeEventListener("visibilitychange", visibility);
  clear();
});
</script>

<template>
  <span
    ref="element"
    class="model-thumbnail"
    :data-testid="`l3dp-thumbnail-${model.id}`"
  >
    <Typography.Link
      v-if="model.status === 'ready'"
      href="#"
      :aria-label="`预览 ${title}`"
      :title="`${title} · 点击预览模型`"
      @click.prevent="emit('preview')"
    >
      <Spin :spinning="loading" size="small">
        <Avatar
          shape="square"
          :size="64"
          :src="image || undefined"
          :alt="`${title} 正视图`"
          ><template #icon><FileOutlined /></template
        ></Avatar>
      </Spin>
    </Typography.Link>
    <Avatar v-else shape="square" :size="64"
      ><template #icon><FileOutlined /></template
    ></Avatar>
  </span>
</template>

<style scoped>
/* Keep the framework avatar as one fixed-size image item in the list's flex layout. */
.model-thumbnail {
  display: inline-flex;
  flex-shrink: 0;
}
</style>
