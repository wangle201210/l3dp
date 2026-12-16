<script setup lang="ts">
import type { Order } from "../order-client";

import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import {
  Alert,
  Button,
  Card,
  Flex,
  Image,
  ImagePreviewGroup,
  Popconfirm,
  Spin,
  message,
} from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { fenToYuan } from "../catalog-client";
import { getPaintingImage, quotePainting } from "../order-client";
import { yuanToFen } from "../pricing-client";

// The parent keys this component by order and version. A quote belongs to that snapshot only.
const props = defineProps<{ order: Order }>();
const emit = defineEmits<{ saved: [orderId: number] }>();
const { hasAccessByCodes } = useAccess();
const canQuote = computed(
  () =>
    props.order.status === "pending_painting" &&
    hasAccessByCodes(["l3dp:orders:review"]),
);
const images = ref<string[]>([]);
const loading = ref(false);
const failed = ref(false);
const controller = new AbortController();
const saving = ref(false);
const submitted = ref(false);
const amount = ref(0);
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 136 },
  schema: [
    {
      fieldName: "price",
      label: "整单上色费（元）",
      component: "Input",
      componentProps: {
        inputmode: "decimal",
        placeholder: "请输入上色费，最多两位小数",
        "data-testid": "l3dp-painting-amount",
      },
      rules: z
        .string()
        .refine(
          (v) => (yuanToFen(v) ?? 0) > 0,
          "请输入0.01至10000000元，最多两位小数",
        ),
    },
  ],
  handleValuesChange(values) {
    amount.value = yuanToFen(values.price || "") ?? 0;
  },
});

async function loadImages() {
  const count = props.order.paintingImageCount;
  if (!count || loading.value) return;
  loading.value = true;
  failed.value = false;
  try {
    const files = await Promise.all(
      Array.from({ length: Math.min(count, 3) }, (_, index) =>
        getPaintingImage(props.order.id, index + 1, controller.signal),
      ),
    );
    if (!controller.signal.aborted)
      images.value = files.map((file) => URL.createObjectURL(file));
  } catch {
    if (!controller.signal.aborted) failed.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(loadImages);
onBeforeUnmount(() => {
  controller.abort();
  for (const url of images.value) URL.revokeObjectURL(url);
});

async function confirm() {
  if (saving.value || submitted.value || !canQuote.value || !amount.value)
    return;
  const order = props.order;
  const confirmed = amount.value;
  saving.value = true;
  try {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const { price } = await formApi.getValues<{ price: string }>();
    if (
      controller.signal.aborted ||
      !canQuote.value ||
      order !== props.order ||
      confirmed !== yuanToFen(price)
    )
      return;
    await quotePainting(order, confirmed);
    if (controller.signal.aborted) return;
    submitted.value = true;
    message.success("上色费已计入订单，客户现在可以支付");
    emit("saved", order.id);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <Card title="上色服务" size="small" data-testid="l3dp-order-painting">
    <template #extra>
      <span v-if="order.paintingAmountFen > 0" class="font-medium text-primary">
        上色费 ¥{{ fenToYuan(order.paintingAmountFen) }}
      </span>
      <span v-else class="text-muted-foreground">{{
        submitted ? "已报价" : "未报价"
      }}</span>
    </template>
    <Flex vertical gap="middle">
      <Alert
        v-if="failed"
        type="warning"
        show-icon
        message="上色效果图加载失败"
      >
        <template #action
          ><Button size="small" @click="loadImages">重试</Button></template
        >
      </Alert>
      <Spin v-else-if="loading" />
      <ImagePreviewGroup v-else-if="images.length">
        <Flex wrap="wrap" align="center" gap="small">
          <Image
            v-for="(url, index) in images"
            :key="url"
            :src="url"
            :width="96"
            :height="96"
            class="object-contain"
            :alt="`上色效果图 ${index + 1}`"
          />
        </Flex>
      </ImagePreviewGroup>
      <span v-else class="text-muted-foreground">客户未上传上色效果图</span>
      <template v-if="canQuote && !submitted">
        <span class="text-muted-foreground"
          >请先通过微信与客户确认上色要求和费用。确认报价后客户即可支付，上色费无法再次修改。</span
        >
        <Form />
        <Flex align="center" wrap="wrap" justify="space-between" gap="small">
          <span v-if="amount" class="font-medium text-primary">
            报价后应付 ¥{{ fenToYuan(order.totalAmountFen + amount) }}
          </span>
          <Popconfirm
            :disabled="!amount || saving"
            :title="`确认计入上色费 ¥${fenToYuan(amount)}，订单应付 ¥${fenToYuan(order.totalAmountFen + amount)}？`"
            @confirm="confirm"
          >
            <Button
              type="primary"
              :loading="saving"
              :disabled="!amount"
              data-testid="l3dp-painting-confirm"
              >确认上色报价</Button
            >
          </Popconfirm>
        </Flex>
      </template>
    </Flex>
  </Card>
</template>
