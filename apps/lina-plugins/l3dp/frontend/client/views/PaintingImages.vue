<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from "vue";
import { Flex, Image, Button, Spin } from "ant-design-vue";
import { api } from "../client";

const props = defineProps<{ orderId: number; count: number }>();
const images = ref<string[]>(Array(props.count).fill(""));
const controller = new AbortController();
async function load(index: number) {
  const { signal } = controller;
  images.value[index] = "";
  try {
    const response = await api<Response>(
      `customer/orders/${props.orderId}/painting-images/${index + 1}`,
      { responseReturn: "response", signal },
    );
    const blob = await response.blob();
    if (
      !["image/jpeg", "image/png"].includes(blob.type.split(";")[0]) ||
      blob.size === 0 ||
      blob.size > 5 * 1024 * 1024
    )
      throw new Error("效果图格式有误");
    if (!signal.aborted) images.value[index] = URL.createObjectURL(blob);
  } catch {
    if (!signal.aborted) images.value[index] = "error";
  }
}
onMounted(() => images.value.forEach((_, index) => void load(index)));
onBeforeUnmount(() => {
  controller.abort();
  for (const src of images.value)
    if (src.startsWith("blob:")) URL.revokeObjectURL(src);
});
</script>
<template>
  <Image.PreviewGroup>
    <Flex gap="small" wrap="wrap">
      <template v-for="(src, index) in images" :key="index">
        <Spin v-if="!src" />
        <Button v-else-if="src === 'error'" size="small" @click="load(index)"
          >重试效果图 {{ index + 1 }}</Button
        >
        <Image
          v-else
          :src="src"
          :width="72"
          :preview-mask="false"
          :alt="`上色效果图 ${index + 1}`"
        />
      </template>
    </Flex>
  </Image.PreviewGroup>
</template>
