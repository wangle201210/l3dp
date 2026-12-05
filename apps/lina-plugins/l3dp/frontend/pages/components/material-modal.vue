<script setup lang="ts">
import "../dialog.css";
import type { Material, MaterialInput } from "../catalog-client";

import { computed, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message } from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { FileUpload } from "#/components/upload";
import { useDictStore } from "#/store/dict";
import { createMaterial, updateMaterial } from "../catalog-client";

const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const current = ref<Material | null>(null);
const imageFileId = ref<string | string[]>("");
const title = computed(() => (current.value ? "编辑材料" : "新增材料"));
const dictStore = useDictStore();
const decimalRule = z
  .string()
  .max(40, "最多输入40个字符")
  .regex(/^\d+(?:\.\d{1,6})?$/, "请输入最多6位小数的正数")
  .refine((value) => /[1-9]/.test(value), "数值必须大于0");
const densityRule = decimalRule.refine(
  (value) => value.split(".")[0]!.replace(/^0+/, "").length <= 8,
  "密度整数部分最多8位，小数部分最多6位",
);
const priceRule = decimalRule.refine(
  (value) => value.split(".")[0]!.replace(/^0+/, "").length <= 10,
  "克价整数部分最多10位，小数部分最多6位",
);
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-6 md:grid-cols-2",
  commonConfig: { labelWidth: 110, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "materialProfileSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "材料资料" }),
    },
    {
      fieldName: "code",
      label: "材料编码",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 32 },
    },
    {
      fieldName: "name",
      label: "材料名称",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 128 },
    },
    {
      fieldName: "processCode",
      label: "打印工艺",
      component: "Select",
      componentProps: { allowClear: true, options: [] },
    },
    {
      fieldName: "color",
      label: "材料颜色",
      component: "Input",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "materialPricingSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "计价与估重" }),
    },
    {
      fieldName: "densityGCm3",
      label: "密度（g/cm³）",
      component: "Input",
      rules: densityRule,
      componentProps: {
        placeholder: "例如 1.24",
        inputmode: "decimal",
        maxlength: 40,
      },
    },
    {
      fieldName: "pricePerGramFen",
      label: "克价（分/克）",
      component: "Input",
      rules: priceRule,
      componentProps: {
        placeholder: "例如 20 表示 0.20 元/克",
        inputmode: "decimal",
        maxlength: 40,
      },
    },
    {
      fieldName: "weightFactor",
      label: "耗材估重系数",
      component: "Input",
      rules: decimalRule,
      help: "用于估重；1 表示按模型体积与材料密度计算。",
      componentProps: { inputmode: "decimal", maxlength: 40 },
    },
    {
      fieldName: "status",
      label: "材料状态",
      component: "Select",
      rules: "selectRequired",
      componentProps: { options: [] },
    },
    {
      fieldName: "materialDisplaySection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "展示设置" }),
    },
    {
      fieldName: "sort",
      label: "展示顺序",
      component: "InputNumber",
      componentProps: { precision: 0, min: 0 },
    },
    {
      fieldName: "description",
      label: "材料说明",
      component: "Textarea",
      formItemClass: "md:col-span-2",
      componentProps: { rows: 3 },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  onConfirm: save,
  onOpenChange: async (open) => {
    if (!open) return;
    modalApi.setState({ loading: true });
    try {
      await formApi.resetForm();
      current.value = modalApi.getData<{ record?: Material }>()?.record ?? null;
      const [statuses, processes] = await Promise.all([
        dictStore.getDictOptionsAsync("l3dp_record_status"),
        dictStore.getDictOptionsAsync("l3dp_print_process"),
      ]);
      formApi.updateSchema([
        { fieldName: "status", componentProps: { options: statuses } },
        {
          fieldName: "processCode",
          componentProps: { options: processes, allowClear: true },
        },
        {
          fieldName: "code",
          componentProps: { disabled: !!current.value, maxlength: 32 },
        },
      ]);
      const row = current.value;
      imageFileId.value = row?.imageFileId ?? "";
      await formApi.setValues({
        code: row?.code ?? "",
        name: row?.name ?? "",
        processCode: row?.processCode || undefined,
        color: row?.color ?? "",
        densityGCm3: row?.densityGCm3 ?? "",
        pricePerGramFen: row?.pricePerGramFen ?? "",
        weightFactor: row?.pricingParams?.weightFactor ?? "1",
        status: row?.status ?? "active",
        sort: row?.sort ?? 0,
        description: row?.description ?? "",
      });
    } finally {
      modalApi.setState({ loading: false });
    }
  },
});
async function save() {
  modalApi.lock(true);
  try {
    const { valid } = await formApi.validate();
    if (!valid) return;
    const values = await formApi.getValues<
      MaterialInput & { weightFactor: string }
    >();
    const payload: MaterialInput = {
      code: values.code.trim(),
      name: values.name.trim(),
      processCode: values.processCode ?? "",
      color: values.color ?? "",
      densityGCm3: values.densityGCm3,
      pricePerGramFen: values.pricePerGramFen,
      pricingParams: { weightFactor: values.weightFactor },
      status: values.status,
      sort: values.sort ?? 0,
      description: values.description ?? "",
      version: current.value?.version ?? 0,
      imageFileId: Array.isArray(imageFileId.value)
        ? (imageFileId.value[0] ?? "")
        : imageFileId.value,
    };
    if (current.value) await updateMaterial(current.value.id, payload);
    else await createMaterial(payload);
    message.success(current.value ? "材料已更新" : "材料已创建");
    emit("reload");
    modalApi.close();
  } finally {
    modalApi.lock(false);
  }
}
</script>

<template>
  <Modal
    :title="title"
    class="l3dp-dialog w-[760px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-material-modal"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <Alert
      class="mb-5 rounded-lg"
      type="info"
      show-icon
      message="计价参数只影响后续订单；已成交订单保留原价格和材料快照。"
    />
    <Form />
    <section
      v-if="hasAccessByCodes(['system:file:upload'])"
      class="mt-5 rounded-[10px] border border-dashed border-border bg-muted/20 p-4"
    >
      <div class="mb-3 text-sm font-semibold">材料图片</div>
      <FileUpload
        v-model:value="imageFileId"
        :max-count="1"
        :max-size="5"
        :enable-drag-upload="true"
        accept=".png,.jpg,.jpeg,.webp"
        scene="other"
      />
    </section>
  </Modal>
</template>
