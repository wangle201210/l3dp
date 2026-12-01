<script setup lang="ts">
import "../dialog.css";
import type { Shop, ShopInput } from "../catalog-client";

import { computed, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, message } from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { createShop, updateShop } from "../catalog-client";

const emit = defineEmits<{ reload: [] }>();
const current = ref<Shop | null>(null);
const title = computed(() => (current.value ? "编辑商户" : "新增商户"));
const dictStore = useDictStore();

const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-6 md:grid-cols-2",
  commonConfig: { labelWidth: 100, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "shopProfileSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "门店资料" }),
    },
    {
      fieldName: "code",
      label: "商户编码",
      component: "Input",
      formItemClass: "l3dp-code-field",
      rules: z
        .string()
        .regex(
          /^[A-Za-z0-9_-]{1,30}$/,
          "仅支持1至30位字母、数字、下划线或连字符",
        ),
      componentProps: { maxlength: 30, placeholder: "例如 SHOP001" },
      help: "编码将用于正式微信接单码，建立后保持不变。",
    },
    {
      fieldName: "name",
      label: "商户名称",
      component: "Input",
      rules: "required",
      componentProps: { maxlength: 128 },
    },
    {
      fieldName: "contactName",
      label: "联系人",
      component: "Input",
      componentProps: { maxlength: 64 },
    },
    {
      fieldName: "contactPhone",
      label: "联系电话",
      component: "Input",
      componentProps: { maxlength: 32 },
    },
    {
      fieldName: "address",
      label: "门店地址",
      component: "Textarea",
      formItemClass: "md:col-span-2",
      componentProps: { maxlength: 512, rows: 2 },
    },
    {
      fieldName: "shopSettlementSection",
      component: "Divider",
      hideLabel: true,
      formItemClass: "md:col-span-2 l3dp-form-divider",
      componentProps: { orientation: "left", plain: true },
      renderComponentContent: () => ({ default: () => "分成与收款" }),
    },
    {
      fieldName: "commissionRateBps",
      label: "分成万分比",
      component: "InputNumber",
      rules: "required",
      componentProps: { min: 0, max: 10000, precision: 0 },
      help: "1000 表示 10%。仅影响后续新订单。",
    },
    {
      fieldName: "status",
      label: "商户状态",
      component: "Select",
      rules: "selectRequired",
      componentProps: { options: [] },
    },
    {
      fieldName: "payeeName",
      label: "收款户名",
      component: "Input",
      componentProps: { maxlength: 100 },
    },
    {
      fieldName: "payeeAccount",
      label: "收款账号",
      component: "Input",
      componentProps: { maxlength: 128 },
    },
    {
      fieldName: "payeeNote",
      label: "收款备注",
      component: "Textarea",
      formItemClass: "md:col-span-2",
      componentProps: {
        maxlength: 512,
        rows: 2,
        placeholder: "开户行等打款所需信息",
      },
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
      current.value = modalApi.getData<{ record?: Shop }>()?.record ?? null;
      const statuses =
        await dictStore.getDictOptionsAsync("l3dp_record_status");
      formApi.updateSchema([
        { fieldName: "status", componentProps: { options: statuses } },
        {
          fieldName: "code",
          componentProps: { disabled: !!current.value, maxlength: 30 },
        },
      ]);
      const row = current.value;
      await formApi.setValues({
        code: row?.code ?? "",
        name: row?.name ?? "",
        contactName: row?.contactName ?? "",
        contactPhone: row?.contactPhone ?? "",
        address: row?.address ?? "",
        commissionRateBps: row?.commissionRateBps ?? 1000,
        status: row?.status ?? "active",
        payeeName: row?.payee?.name ?? "",
        payeeAccount: row?.payee?.account ?? "",
        payeeNote: row?.payee?.note ?? "",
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
      ShopInput & { payeeName: string; payeeAccount: string; payeeNote: string }
    >();
    const payload: ShopInput = {
      code: values.code.trim(),
      name: values.name.trim(),
      contactName: values.contactName ?? "",
      contactPhone: values.contactPhone ?? "",
      address: values.address ?? "",
      commissionRateBps: values.commissionRateBps,
      status: values.status,
      qrcodeFileId: current.value?.qrcodeFileId ?? "",
      payee: {
        name: values.payeeName ?? "",
        account: values.payeeAccount ?? "",
        note: values.payeeNote ?? "",
      },
      version: current.value?.version ?? 0,
    };
    if (current.value) await updateShop(current.value.id, payload);
    else await createShop(payload);
    message.success(current.value ? "商户已更新" : "商户已创建");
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
    data-testid="l3dp-shop-modal"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <Alert
      class="mb-5 rounded-lg"
      type="info"
      show-icon
      message="商户编码建立后保持不变；停用或删除商户不会解除已有客户归属。"
    />
    <Form />
    <p class="l3dp-dialog-note mb-0 mt-4">
      接单码在商户列表中生成，生成后商户可在“我的打印店”预览和下载。
    </p>
  </Modal>
</template>
