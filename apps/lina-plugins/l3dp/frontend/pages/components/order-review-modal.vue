<script setup lang="ts">
import "../dialog.css";
import type { Order } from "../order-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { reviewOrder } from "../order-client";

const emit = defineEmits<{ saved: [orderId: number] }>();
const order = ref<Order | null>(null);
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 90, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "decision",
      label: "审图结论",
      component: "RadioGroup",
      rules: "selectRequired",
      componentProps: {
        optionType: "button",
        buttonStyle: "solid",
        options: [],
      },
    },
    {
      fieldName: "note",
      label: "审图说明",
      component: "Textarea",
      componentProps: {
        rows: 4,
        maxlength: 1000,
        placeholder: "审核不通过时必须填写原因",
      },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "平台人工审图",
  onOpenChange: async (open: boolean) => {
    if (!open) {
      order.value = null;
      return;
    }
    order.value = modalApi.getData<{ order: Order }>()?.order ?? null;
    await formApi.resetForm();
    const options =
      await useDictStore().getDictOptionsAsync("l3dp_review_status");
    formApi.updateSchema([
      {
        fieldName: "decision",
        componentProps: {
          options: options.filter((item) =>
            ["approved", "rejected"].includes(item.value),
          ),
          optionType: "button",
          buttonStyle: "solid",
        },
      },
    ]);
  },
  onConfirm: async () => {
    const target = order.value;
    if (!target) return;
    const { valid } = await formApi.validate();
    if (!valid || order.value !== target) return;
    const values = await formApi.getValues<{
      decision: string;
      note?: string;
    }>();
    if (order.value !== target) return;
    if (values.decision !== "approved" && values.decision !== "rejected")
      return;
    if (values.decision === "rejected" && !values.note?.trim()) {
      message.warning("请填写审核不通过的原因");
      return;
    }
    modalApi.lock(true);
    try {
      await reviewOrder(
        target,
        values.decision === "approved",
        values.note?.trim() || "",
      );
      emit("saved", target.id);
      if (order.value !== target) return;
      message.success(
        values.decision === "approved"
          ? "审核通过，订单进入待生产"
          : "订单已驳回，发起全额退款",
      );
      modalApi.close();
    } finally {
      if (order.value === target) modalApi.lock(false);
    }
  },
});
</script>

<template>
  <Modal
    class="l3dp-dialog w-[620px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div
      v-if="order"
      class="mb-5 flex flex-wrap items-center justify-between gap-3 rounded-[10px] border border-border px-4 py-3"
    >
      <span class="text-xs text-muted-foreground">审阅订单</span>
      <span class="l3dp-dialog-record text-sm font-medium">{{
        order.orderNo
      }}</span>
    </div>
    <Alert
      class="mb-6 rounded-lg"
      type="warning"
      show-icon
      message="审核通过后不可直接退款，签收后受损件可申请免费补印。请先确认模型、材料和工厂履约方案；不通过将全额原路退款。"
    />
    <Form />
  </Modal>
</template>
