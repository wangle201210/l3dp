<script setup lang="ts">
import "../dialog.css";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { listShops } from "../catalog-client";
import { generateStatement } from "../finance-client";

const emit = defineEmits<{ reload: [] }>();
let searchSequence = 0;
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 120, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "shopId",
      label: "结算商户",
      component: "Select",
      rules: "selectRequired",
      componentProps: {
        showSearch: true,
        filterOption: false,
        options: [],
        onSearch: searchShops,
        placeholder: "输入商户名称搜索",
      },
    },
    {
      fieldName: "periodStart",
      label: "结算周起始日",
      component: "DatePicker",
      componentProps: { valueFormat: "YYYY-MM-DD", allowClear: true },
      help: "选择周一；不选则结算最近已结束的自然周。",
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "生成商户周结单",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    await formApi.resetForm();
    await searchShops("");
  },
  onConfirm: async () => {
    modalApi.lock(true);
    try {
      const { valid } = await formApi.validate();
      if (!valid) return;
      const values = await formApi.getValues<{
        shopId: number;
        periodStart?: string;
      }>();
      await generateStatement(values.shopId, values.periodStart || undefined);
      message.success("结算单已生成；重复生成返回原单，不重复计佣");
      emit("reload");
      modalApi.close();
    } finally {
      modalApi.lock(false);
    }
  },
});
async function searchShops(keyword: string) {
  const sequence = ++searchSequence;
  const result = await listShops({ page: 1, pageSize: 30, keyword });
  if (sequence !== searchSequence) return;
  formApi.updateSchema([
    {
      fieldName: "shopId",
      componentProps: {
        options: result.items.map((shop) => ({
          label: `${shop.name}（${shop.code}）`,
          value: shop.id,
        })),
      },
    },
  ]);
}
</script>

<template>
  <Modal
    class="l3dp-dialog w-[580px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-settlement-generate-modal"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div class="mb-5 flex items-center justify-between gap-3">
      <h3 class="l3dp-dialog-heading">结算范围</h3>
      <span
        class="rounded-md bg-primary/5 px-2.5 py-1 text-xs font-medium text-primary"
        >每周日 24:00</span
      >
    </div>
    <Form />
    <Alert
      class="mt-4 rounded-lg"
      type="info"
      show-icon
      message="仅纳入截止时刻前已完成且未结算的订单，并补入历史漏结订单。生成结算单不会执行打款。"
    />
  </Modal>
</template>
