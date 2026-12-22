<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Button,
  Carousel,
  Drawer,
  Flex,
  Image,
  Segmented,
  Typography,
} from "ant-design-vue";
import type { CarouselRef } from "ant-design-vue/es/carousel";
import {
  LeftOutlined,
  RightOutlined,
  ZoomInOutlined,
} from "@ant-design/icons-vue";
import menu from "../images/upload-guide/1.webp";
import save from "../images/upload-guide/2.webp";
import search from "../images/upload-guide/3.webp";
import file from "../images/upload-guide/4.webp";
import home from "../images/upload-guide/5.webp";
import upload from "../images/upload-guide/6.webp";
import progress from "../images/upload-guide/7.webp";
import select from "../images/upload-guide/8.webp";

defineProps<{ open: boolean }>();
defineEmits<{ close: [] }>();

// Keep the system file picker between tapping Upload and seeing the transfer progress.
const steps = [
  {
    image: menu,
    title: "打开微信里的模型文件",
    note: "在聊天中点开模型文件，再点右上角的「···」。微信提示无法预览时，也可以保存文件。",
  },
  {
    image: save,
    title: "把文件保存到手机",
    note: "点「保存」，记住文件名。如果手机提示选择位置，请记下保存的文件夹。",
  },
  {
    image: home,
    title: "进入在线打印",
    note: "打开闪立造首页，点「立即报价下单」。如果已在上传页面，直接看下一步。",
  },
  {
    image: upload,
    title: "点击上传区域",
    note: "点蓝色上传框，打开手机的文件选择器。支持 STL、STP 和 STEP 文件。",
  },
  {
    image: search,
    title: "搜索保存的文件",
    note: "在搜索框输入文件名的一部分，例如「圆锥轴」。也可以从保存文件的文件夹中查找。",
  },
  {
    image: file,
    title: "选择要上传的模型",
    note: "核对文件名和后缀，点选对应文件。若手机提示确认，再点「打开」或「完成」。",
  },
  {
    image: progress,
    title: "等待上传和解析",
    note: "上传进度达到 100% 后，系统会自动解析模型。请在「我的模型」里查看解析状态。",
  },
  {
    image: select,
    title: "勾选模型，确认下单",
    note: "解析完成后，勾选模型，点「选择材料」。设置材料和数量，点「获取报价」，核对地址和费用后提交订单。",
  },
];
const sections = [
  { label: "保存文件", value: 0 },
  { label: "上传模型", value: 2 },
  { label: "选中打印", value: 7 },
];
const carousel = ref<CarouselRef>();
const index = ref(0);
const current = computed(() => steps[index.value]);
const section = computed(() => (index.value < 2 ? 0 : index.value < 7 ? 2 : 7));
</script>

<template>
  <Drawer
    :open="open"
    title="操作说明"
    placement="bottom"
    height="94dvh"
    :content-wrapper-style="{ maxWidth: '600px', marginInline: 'auto' }"
    :drawer-style="{ borderRadius: '16px 16px 0 0' }"
    :body-style="{ padding: '12px 16px' }"
    :footer-style="{
      padding: '12px 16px max(12px, env(safe-area-inset-bottom))',
    }"
    destroy-on-close
    @after-open-change="
      (visible) => {
        if (!visible) index = 0;
      }
    "
    @close="$emit('close')"
  >
    <template #extra>
      <Typography.Text type="secondary" class="small"
        ><ZoomInOutlined /> 点图放大</Typography.Text
      >
    </template>
    <div class="upload-guide" data-testid="l3dp-h5-upload-guide">
      <Segmented
        :options="sections"
        :value="section"
        block
        @change="(value) => carousel?.goTo(Number(value), true)"
      />
      <div aria-live="polite">
        <h3>{{ current.title }}</h3>
        <div class="muted">{{ current.note }}</div>
      </div>
      <Carousel
        ref="carousel"
        :dots="false"
        :infinite="false"
        :speed="240"
        :after-change="(step) => (index = step)"
        :swipe="true"
        :touch-move="true"
      >
        <div v-for="(step, i) in steps" :key="step.image">
          <div class="guide-picture">
            <Image
              v-if="Math.abs(index - i) <= 1"
              :src="step.image"
              :alt="step.title"
              root-class-name="upload-guide-zoom"
              :preview-mask="false"
              :wrapper-style="{ height: '100%', maxWidth: '100%' }"
            />
          </div>
        </div>
      </Carousel>
    </div>
    <template #footer>
      <Flex align="center" justify="space-between" gap="small">
        <Button :disabled="index === 0" @click="carousel?.prev()"
          ><LeftOutlined />上一步</Button
        >
        <Typography.Text type="secondary" data-testid="l3dp-h5-instruction-step"
          >{{ index + 1 }} / {{ steps.length }}</Typography.Text
        >
        <Button
          v-if="index + 1 === steps.length"
          type="primary"
          @click="$emit('close')"
          >返回上传</Button
        >
        <Button v-else type="primary" @click="carousel?.next()"
          >下一步<RightOutlined
        /></Button>
      </Flex>
    </template>
  </Drawer>
</template>

<style scoped>
/* Fit the complete tall phone screenshot in the available drawer space, without cropping the arrows. */
.upload-guide {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  line-height: 1.55;
  grid-template-rows: auto auto minmax(210px, 1fr);
  gap: 12px;
  height: 100%;
  color: var(--ink);
}
.upload-guide h3 {
  font-size: 17px;
  margin-bottom: 4px;
}
.upload-guide :deep(.ant-carousel) {
  container-type: size;
}
.guide-picture {
  height: max(210px, calc(94dvh - 300px));
  height: 100cqh;
  display: flex;
  justify-content: center;
  background: var(--blue-soft);
  border-radius: 12px;
  padding: 8px;
}
.guide-picture :deep(img) {
  height: 100%;
  width: auto;
  max-width: 100%;
  object-fit: contain;
  border-radius: 6px;
  cursor: zoom-in;
}
/* Leave the marked top-right menu visible below the preview toolbar. */
:global(.upload-guide-zoom .ant-image-preview-img) {
  max-height: calc(100% - 100px);
}
:global(.upload-guide-zoom .ant-image-preview-operations) {
  background: #112b50;
}
</style>
