<script setup lang="ts">
import "../dialog.css";
import type { Factory, FactoryInput } from "../catalog-client";

import { computed, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { message } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { createFactory, updateFactory } from "../catalog-client";
import { shippingAddressIssue } from "../../shared/shipping-address";

const emit = defineEmits<{ reload: [] }>();
const current = ref<Factory | null>(null);
const title = computed(() => (current.value ? "编辑工厂" : "新增工厂"));
const dictStore = useDictStore();
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-6 md:grid-cols-2",
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "factoryProfileSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "工厂资料" }),
    },
    {
      fieldName: "code",
      label: "工厂编码",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 32 },
    },
    {
      fieldName: "name",
      label: "工厂名称",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 128 },
    },
    {
      fieldName: "contactName",
      label: "取件联系人",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "contactPhone",
      label: "取件电话",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 20 },
    },
    {
      fieldName: "supportedProcessCodes",
      label: "支持工艺",
      component: "Select",
      defaultValue: [],
      componentProps: {
        mode: "multiple",
        options: [],
        placeholder: "选择本厂实际可承接工艺",
      },
      formItemClass: "md:col-span-2",
    },
    {
      fieldName: "maxConcurrentOrders",
      label: "排单上限",
      component: "InputNumber",
      defaultValue: 0,
      componentProps: { min: 0, max: 10000, precision: 0 },
      help: "待生产与生产中订单数上限，0不设上限；只影响推荐，不冒充设备产能。",
    },
    {
      fieldName: "factoryPickupSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "取件地址与协调" }),
    },
    {
      fieldName: "province",
      label: "省",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "city",
      label: "市",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "district",
      label: "区 / 县",
      component: "Input",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "status",
      label: "状态",
      component: "Select",
      rules: "selectRequired",
      componentProps: { options: [] },
    },
    {
      fieldName: "address",
      label: "取件地址",
      component: "Textarea",
      rules: "required",
      formItemClass: "md:col-span-2",
      componentProps: { maxlength: 200, rows: 2 },
    },
    {
      fieldName: "remark",
      label: "协调备注",
      component: "Textarea",
      formItemClass: "md:col-span-2",
      componentProps: { maxlength: 1000, rows: 3 },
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
      current.value = modalApi.getData<{ record?: Factory }>()?.record ?? null;
      const [statuses, processes] = await Promise.all([
        dictStore.getDictOptionsAsync("l3dp_record_status"),
        dictStore.getDictOptionsAsync("l3dp_print_process"),
      ]);
      formApi.updateSchema([
        {
          fieldName: "supportedProcessCodes",
          componentProps: { options: processes, mode: "multiple" },
        },
        { fieldName: "status", componentProps: { options: statuses } },
        {
          fieldName: "code",
          componentProps: { disabled: !!current.value, maxlength: 32 },
        },
      ]);
      await formApi.setValues(
        current.value ?? {
          code: "",
          name: "",
          contactName: "",
          contactPhone: "",
          province: "",
          city: "",
          district: "",
          address: "",
          status: "active",
          remark: "",
          supportedProcessCodes: [],
          maxConcurrentOrders: 0,
        },
      );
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
    const values = await formApi.getValues<FactoryInput>();
    const payload: FactoryInput = {
      version: current.value?.version ?? 0,
      code: values.code.trim(),
      name: values.name.trim(),
      contactName: values.contactName.trim(),
      contactPhone: values.contactPhone.trim(),
      province: values.province ?? "",
      city: values.city ?? "",
      district: values.district ?? "",
      address: values.address.trim(),
      status: values.status,
      remark: values.remark ?? "",
      supportedProcessCodes: values.supportedProcessCodes ?? [],
      maxConcurrentOrders: values.maxConcurrentOrders ?? 0,
    };
    const issue = shippingAddressIssue(
      payload.contactName,
      payload.contactPhone,
      payload.province,
      payload.city,
      payload.address,
    );
    if (issue) {
      message.error(issue);
      return;
    }
    if (current.value) await updateFactory(current.value.id, payload);
    else await createFactory(payload);
    message.success(current.value ? "工厂已更新" : "工厂已创建");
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
    class="l3dp-dialog w-[720px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-factory-modal"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
    ><Form
  /></Modal>
</template>
