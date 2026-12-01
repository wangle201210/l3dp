<script setup lang="ts">
import "../dialog.css";
import type { Statement } from "../finance-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { fenToYuan } from "../catalog-client";
import { payStatement } from "../finance-client";

const emit = defineEmits<{ reload: [] }>();
const statement = ref<Statement | null>(null);
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  schema: [
    {
      fieldName: "paymentReference",
      label: "打款流水 / 凭证",
      component: "Input",
      rules: "required",
      componentProps: {
        maxlength: 128,
        placeholder: "填写已完成打款的真实流水号或凭证编号",
      },
    },
  ],
  commonConfig: { labelWidth: 120, componentProps: { class: "w-full" } },
});
const [Modal, modalApi] = useVbenModal({
  title: "记录实际打款",
  confirmText: "确认已打款",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    statement.value =
      modalApi.getData<{ statement: Statement }>()?.statement ?? null;
    await formApi.resetForm();
  },
  onConfirm: async () => {
    if (!statement.value) return;
    modalApi.lock(true);
    try {
      const { valid } = await formApi.validate();
      if (!valid) return;
      const values = await formApi.getValues<{ paymentReference: string }>();
      await payStatement(statement.value, values.paymentReference.trim());
      message.success("实际打款已记录");
      emit("reload");
      modalApi.close();
    } finally {
      modalApi.lock(false);
    }
  },
});
</script>

<template>
  <Modal
    class="l3dp-dialog w-[640px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-settlement-payment-modal"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div v-if="statement" class="l3dp-dialog-summary mb-5">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div class="l3dp-dialog-kicker">应付佣金</div>
          <div
            class="mt-1 text-[28px] font-semibold leading-9 tabular-nums text-primary"
          >
            ¥{{ fenToYuan(statement.commissionAmountFen) }}
          </div>
        </div>
        <div class="l3dp-dialog-record pt-1 text-xs text-muted-foreground">
          {{ statement.settlementNo }}
        </div>
      </div>
      <dl
        class="mt-5 grid grid-cols-[80px_minmax(0,1fr)] gap-y-3 border-t border-primary/10 pt-4 text-sm"
      >
        <dt class="text-muted-foreground">收款户名</dt>
        <dd class="m-0 font-medium">{{ statement.payee?.name || "未填写" }}</dd>
        <dt class="text-muted-foreground">收款账号</dt>
        <dd class="m-0 break-all tabular-nums">
          {{ statement.payee?.account || "未填写" }}
        </dd>
        <dt class="text-muted-foreground">收款备注</dt>
        <dd class="m-0 break-words">{{ statement.payee?.note || "—" }}</dd>
      </dl>
    </div>
    <Alert
      class="mb-5 rounded-lg"
      type="warning"
      show-icon
      message="请先完成实际打款，再登记凭证。此操作只记录结果，不会自动向商户转账。"
    />
    <Form />
  </Modal>
</template>
