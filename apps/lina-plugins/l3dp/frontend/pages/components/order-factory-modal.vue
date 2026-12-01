<script setup lang="ts">
import "../dialog.css";
import type { Order } from "../order-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { message } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { listFactories } from "../catalog-client";
import { assignFactory } from "../order-client";

const emit = defineEmits<{ saved: [] }>();
const order = ref<Order | null>(null);
let sequence = 0;
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "factoryId",
      label: "承接工厂",
      component: "Select",
      rules: "selectRequired",
      componentProps: {
        showSearch: true,
        filterOption: false,
        options: [],
        onSearch: search,
        placeholder: "搜索能承接整单的工厂",
      },
    },
    {
      fieldName: "note",
      label: "协调说明",
      component: "Textarea",
      componentProps: { rows: 3, maxlength: 1000 },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "分配承接工厂",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    order.value = modalApi.getData<{ order: Order }>()?.order ?? null;
    await formApi.resetForm();
    await search("");
    if (order.value?.factoryId)
      await formApi.setValues({ factoryId: order.value.factoryId });
  },
  onConfirm: async () => {
    if (!order.value) return;
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values = await formApi.getValues<{
      factoryId: number;
      note?: string;
    }>();
    modalApi.lock(true);
    try {
      await assignFactory(
        order.value,
        values.factoryId,
        values.note?.trim() || "",
      );
      message.success("承接工厂已分配");
      emit("saved");
      modalApi.close();
    } finally {
      modalApi.lock(false);
    }
  },
});
async function search(keyword: string) {
  const ticket = ++sequence;
  const result = await listFactories({
    page: 1,
    pageSize: 30,
    keyword,
    status: "active",
  });
  if (ticket !== sequence) return;
  formApi.updateSchema([
    {
      fieldName: "factoryId",
      componentProps: {
        options: result.items.map((factory) => ({
          label: `${factory.name}（${factory.code}）`,
          value: factory.id,
        })),
      },
    },
  ]);
}
</script>

<template>
  <Modal
    class="l3dp-dialog w-[600px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div v-if="order" class="l3dp-dialog-summary mb-5">
      <div class="l3dp-dialog-kicker">打印订单</div>
      <div class="l3dp-dialog-record mt-1 text-base font-semibold">
        {{ order.orderNo }}
      </div>
      <div class="mt-2 text-xs text-muted-foreground">
        {{ order.factoryName || "尚未分配承接工厂" }}
      </div>
    </div>
    <Form />
    <p class="l3dp-dialog-note mb-0 mt-4">
      工厂需能承接订单全部模型与材料。开始生产后不能通过改派回退生产状态。
    </p>
  </Modal>
</template>
