<script setup lang="ts">
import type { Review } from "../support-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { message, Rate } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { updateReview } from "../support-client";

const emit = defineEmits<{ reload: [] }>();
const review = ref<Review | null>(null);
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 90, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "visibility",
      label: "展示状态",
      component: "Select",
      rules: "selectRequired",
      componentProps: { options: [] },
    },
    {
      fieldName: "reply",
      label: "平台回复",
      component: "Textarea",
      componentProps: { rows: 4, maxlength: 2000 },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "处理订单评价",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    review.value = modalApi.getData<{ review: Review }>()?.review ?? null;
    await formApi.resetForm();
    const options = await useDictStore().getDictOptionsAsync(
      "l3dp_review_visibility",
    );
    formApi.updateSchema([
      { fieldName: "visibility", componentProps: { options } },
    ]);
    if (review.value)
      await formApi.setValues({
        visibility: review.value.visibility,
        reply: review.value.reply,
      });
  },
  onConfirm: async () => {
    if (!review.value) return;
    modalApi.lock(true);
    try {
      const { valid } = await formApi.validate();
      if (!valid) return;
      const values = await formApi.getValues<{
        visibility: string;
        reply: string;
      }>();
      await updateReview(review.value.id, values);
      message.success("评价处理已保存");
      emit("reload");
      modalApi.close();
    } finally {
      modalApi.lock(false);
    }
  },
});
</script>

<template>
  <Modal class="w-[640px] max-w-[calc(100vw-32px)]"
    ><div
      v-if="review"
      class="mb-5 rounded-lg border border-border bg-muted/25 p-4"
    >
      <div class="mb-3 flex items-center justify-between">
        <span class="text-sm text-muted-foreground"
          >订单 #{{ review.orderId }} · 客户 #{{ review.customerId }}</span
        ><Rate :value="review.score" disabled />
      </div>
      <p class="m-0 whitespace-pre-wrap break-words text-sm leading-6">
        {{ review.content || "客户未填写评价内容" }}
      </p>
    </div>
    <Form
  /></Modal>
</template>
