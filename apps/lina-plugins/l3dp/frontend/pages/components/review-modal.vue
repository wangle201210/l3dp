<script setup lang="ts">
import "../dialog.css";
import type { Review } from "../support-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message, Rate } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { updateReview } from "../support-client";

const emit = defineEmits<{ reload: [] }>();
const review = ref<Review | null>(null);
const conflict = ref(false);
let generation = 0;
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
    const current = ++generation;
    conflict.value = false;
    review.value = null;
    if (!open) return;
    const row = modalApi.getData<{ review: Review }>().review;
    await formApi.resetForm();
    const options = await useDictStore().getDictOptionsAsync(
      "l3dp_review_visibility",
    );
    if (generation !== current) return;
    formApi.updateSchema([
      { fieldName: "visibility", componentProps: { options } },
    ]);
    await formApi.setValues({ visibility: row.visibility, reply: row.reply });
    if (generation === current) review.value = { ...row };
  },
  onConfirm: async () => {
    const row = review.value;
    if (!row || conflict.value) return;
    modalApi.lock(true);
    try {
      const { valid } = await formApi.validate();
      if (!valid) return;
      const values = await formApi.getValues<{
        visibility: string;
        reply: string;
      }>();
      if (review.value !== row) return;
      const reply = values.reply ?? "";
      if (values.visibility === row.visibility && reply === row.reply) {
        modalApi.close();
        return;
      }
      await updateReview(row.id, {
        editToken: row.editToken,
        ...(values.visibility !== row.visibility
          ? { visibility: values.visibility }
          : {}),
        ...(reply !== row.reply ? { reply } : {}),
      });
      if (review.value !== row) return;
      message.success("评价处理已保存");
      emit("reload");
      modalApi.close();
    } catch (error) {
      if ((error as { errorCode?: string })?.errorCode !== "L3DP_CONFLICT")
        throw error;
      if (review.value === row) {
        conflict.value = true;
        emit("reload");
      }
    } finally {
      modalApi.lock(false);
    }
  },
});
</script>

<template>
  <Modal
    class="l3dp-dialog w-[660px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <section v-if="review" class="l3dp-dialog-section mb-6">
      <div class="l3dp-dialog-section-heading">
        <h3>客户原评</h3>
        <Rate :value="review.score" disabled class="!text-base" />
      </div>
      <div class="p-4 sm:p-5">
        <div
          class="mb-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground"
        >
          <span>订单 {{ review.orderNo || "—" }}</span
          ><span>客户 #{{ review.customerId }}</span>
        </div>
        <p class="m-0 whitespace-pre-wrap break-words text-sm leading-7">
          {{ review.content || "客户未填写评价内容" }}
        </p>
      </div>
    </section>
    <h3 class="l3dp-dialog-heading mb-4">平台处理</h3>
    <Alert
      v-if="conflict"
      type="warning"
      show-icon
      message="评价已由其他人更新，当前草稿已保留。请复制需要的内容后关闭窗口，重新打开并核对最新评价。"
    />
    <Form />
  </Modal>
</template>
