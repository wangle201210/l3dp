<script setup lang="ts">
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
    class="w-[620px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-settlement-payment-modal"
  >
    <Alert
      class="mb-5"
      type="warning"
      show-icon
      message="请先完成实际打款，再登记凭证。此操作只记录结果，不会自动向商户转账。"
    />
    <div
      v-if="statement"
      class="mb-5 rounded-lg border border-border bg-muted/25 p-4"
    >
      <div class="text-sm text-muted-foreground">
        {{ statement.settlementNo }}
      </div>
      <div class="my-3 text-2xl font-semibold tabular-nums">
        ¥{{ fenToYuan(statement.commissionAmountFen)
        }}<span class="ml-2 text-sm font-normal text-muted-foreground"
          >应付佣金</span
        >
      </div>
      <dl class="grid grid-cols-[80px_1fr] gap-y-2 text-sm">
        <dt class="text-muted-foreground">收款户名</dt>
        <dd class="m-0">{{ statement.payee?.name || "未填写" }}</dd>
        <dt class="text-muted-foreground">收款账号</dt>
        <dd class="m-0 break-all">
          {{ statement.payee?.account || "未填写" }}
        </dd>
        <dt class="text-muted-foreground">收款备注</dt>
        <dd class="m-0">{{ statement.payee?.note || "—" }}</dd>
      </dl>
    </div>
    <Form />
  </Modal>
</template>
