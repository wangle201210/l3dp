<script setup lang="ts">
import "../dialog.css";
import type { ShippingRates } from "../pricing-client";
import { useVbenModal } from "@vben/common-ui";
import { Alert, Flex } from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { fenToYuan } from "../catalog-client";
import { yuanToFen } from "../pricing-client";

const emit = defineEmits<{ applied: [ShippingRates] }>();
function weight(fieldName: keyof ShippingRates, label: string, min = 1) {
  return {
    fieldName,
    label,
    component: "Input" as const,
    componentProps: { inputmode: "numeric" },
    rules: z
      .string()
      .refine(
        (v) =>
          /^\d{1,7}$/.test(v) && Number(v) >= min && Number(v) <= 1_000_000,
        `限${min}至1000000整数克`,
      ),
  };
}
function fee(fieldName: keyof ShippingRates, label: string) {
  return {
    fieldName,
    label,
    component: "Input" as const,
    componentProps: { inputmode: "decimal" },
    rules: z
      .string()
      .refine((v) => yuanToFen(v) !== null, "0至1000万元，最多2位小数"),
  };
}
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-5 md:grid-cols-2",
  commonConfig: { labelWidth: 144, componentProps: { class: "w-full" } },
  schema: [
    weight("standardFirstWeightG", "标快首重（克）"),
    fee("shippingFeeFen", "标快首重费（元）"),
    weight("standardExtraWeightG", "标快续重单位（克）"),
    fee("standardExtraFeeFen", "标快续重费（元）"),
    weight("expressFirstWeightG", "特快首重（克）"),
    fee("expressFirstFeeFen", "特快首重费（元）"),
    weight("expressExtraWeightG", "特快续重单位（克）"),
    fee("expressExtraFeeFen", "特快续重费（元）"),
    weight("packagingWeightG", "包装预留（克）", 0),
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "顺丰配送计价",
  confirmText: "应用到计价规则",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const rates = modalApi.getData<ShippingRates>();
    await formApi.resetForm();
    await formApi.setValues({
      standardFirstWeightG: String(rates.standardFirstWeightG),
      shippingFeeFen: fenToYuan(rates.shippingFeeFen),
      standardExtraWeightG: String(rates.standardExtraWeightG),
      standardExtraFeeFen: fenToYuan(rates.standardExtraFeeFen),
      expressFirstWeightG: String(rates.expressFirstWeightG),
      expressFirstFeeFen: fenToYuan(rates.expressFirstFeeFen),
      expressExtraWeightG: String(rates.expressExtraWeightG),
      expressExtraFeeFen: fenToYuan(rates.expressExtraFeeFen),
      packagingWeightG: String(rates.packagingWeightG),
    });
  },
  onConfirm: async () => {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values =
      await formApi.getValues<Record<keyof ShippingRates, string>>();
    emit("applied", {
      standardFirstWeightG: Number(values.standardFirstWeightG),
      shippingFeeFen: yuanToFen(values.shippingFeeFen)!,
      standardExtraWeightG: Number(values.standardExtraWeightG),
      standardExtraFeeFen: yuanToFen(values.standardExtraFeeFen)!,
      expressFirstWeightG: Number(values.expressFirstWeightG),
      expressFirstFeeFen: yuanToFen(values.expressFirstFeeFen)!,
      expressExtraWeightG: Number(values.expressExtraWeightG),
      expressExtraFeeFen: yuanToFen(values.expressExtraFeeFen)!,
      packagingWeightG: Number(values.packagingWeightG),
    });
    modalApi.close();
  },
});
</script>
<template>
  <Modal
    class="l3dp-dialog w-[780px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <Flex vertical gap="middle">
      <Alert
        type="info"
        show-icon
        message="每单加一次包装重量。超过首重后，不足一个续重单位按一个计算。" />
      <Form
    /></Flex>
    <p class="mb-0 text-xs text-muted-foreground">
      返回计价配置页后，点击「保存计价规则」生效。
    </p>
  </Modal>
</template>
