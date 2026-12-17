<script setup lang="ts">
import "../dialog.css";
import type { PostProcess } from "../pricing-client";
import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenForm, z } from "#/adapter/form";
import { percentToBps } from "../pricing-client";
const emit = defineEmits<{ saved: [PostProcess] }>();
const current = ref<PostProcess>();
let codes: string[] = [];
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 100, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "code",
      label: "服务代码",
      component: "Input",
      rules: z
        .string()
        .regex(/^[a-z0-9][a-z0-9_-]{0,31}$/, "使用1–32位小写字母、数字、_或-")
        .refine(
          (value) => !codes.includes(value) || current.value?.code === value,
          "此服务代码已存在",
        ),
      componentProps: { maxlength: 32 },
    },
    {
      fieldName: "name",
      label: "服务名称",
      component: "Input",
      rules: z.string().min(1, "请填写服务名称").max(64, "最多64个字符"),
    },
    {
      fieldName: "rate",
      label: "费率（%）",
      componentProps: { inputmode: "decimal", placeholder: "例如 5 表示 5%" },
      component: "Input",
      rules: z
        .string()
        .refine((value) => !/[.]\d{3}/.test(value), "最多两位小数")
        .refine((value) => percentToBps(value) !== null, "限0至100%"),
    },
    {
      fieldName: "enabled",
      label: "允许选择",
      component: "Switch",
      componentProps: { class: "w-auto" },
      defaultValue: true,
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "后处理服务",
  onConfirm: save,
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const data = modalApi.getData<{ record?: PostProcess; codes: string[] }>();
    current.value = data.record;
    codes = data.codes;
    await formApi.resetForm();
    await formApi.updateSchema([
      {
        fieldName: "code",
        componentProps: { disabled: !!data.record, maxlength: 32 },
      },
    ]);
    await formApi.setValues({
      code: data.record?.code || "",
      name: data.record?.name || "",
      rate: String((data.record?.rateBps ?? 0) / 100),
      enabled: data.record?.enabled ?? true,
    });
  },
});
async function save() {
  const validation = await formApi.validate();
  if (!validation.valid) return;
  const values = await formApi.getValues<{
    code: string;
    name: string;
    rate: string;
    enabled: boolean;
  }>();
  const rateBps = percentToBps(values.rate);
  if (rateBps === null) return;
  emit("saved", {
    code: values.code,
    name: values.name.trim(),
    rateBps,
    enabled: values.enabled,
  });
  modalApi.close();
}
</script>
<template>
  <Modal
    class="l3dp-dialog w-[520px] max-w-[calc(100vw-32px)]"
    content-class="p-6"
    header-class="border-b border-border px-6 py-4"
    footer-class="border-t border-border px-6 py-3"
    ><Form />
    <p class="mt-3 text-xs leading-6 text-muted-foreground">
      按整单基础打印费计算，向上取整至 0.5 元。保存计价规则后生效。
    </p></Modal
  >
</template>
