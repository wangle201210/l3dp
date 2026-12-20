<script setup lang="ts">
import "../dialog.css";
import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, Flex, message } from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { useDictStore } from "#/store/dict";
import { createShipment } from "../logistics-client";

const emit = defineEmits<{ saved: [] }>();
const orderId = ref(0);
const ticketId = ref<number>();
// Freeze the previous booking at form open. A stale form cannot claim a newer attempt.
const previousShipmentId = ref<number>();
const selectedProduct = ref<string>();
const dictStore = useDictStore();
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 144, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "product",
      label: "顺丰产品编码",
      component: "Select",
      rules: "selectRequired",
      componentProps: {
        allowClear: true,
        options: [],
        placeholder: "请选择已开通的顺丰产品",
      },
    },
    {
      fieldName: "weightKg",
      label: "包裹重量（kg）",
      component: "Input",
      rules: z
        .string()
        .max(40, "重量不能超过40个字符")
        .regex(/^\d+(?:\.\d{1,3})?$/, "请输入最多3位小数的重量")
        .refine((value) => !/^0\d/.test(value), "请去掉重量开头多余的0")
        .refine((value) => /[1-9]/.test(value), "重量必须大于0"),
      help: "填写包装后的实际总重；首期每次寄件为1个包裹。",
    },
    {
      fieldName: "cargoName",
      label: "托寄物名称",
      component: "Input",
      rules: z
        .string()
        .trim()
        .min(1, "请输入托寄物名称")
        .refine(
          (value) => new TextEncoder().encode(value).length <= 128,
          "托寄物名称不能超过128字节（约42个汉字）",
        ),
    },
    {
      fieldName: "pickupStart",
      label: "预约取件时间",
      component: "DatePicker",
      rules: "required",
      componentProps: {
        showTime: { format: "HH:mm" },
        valueFormat: "x",
        format: "YYYY-MM-DD HH:mm",
        placeholder: "选择预约取件时间",
      },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "预约顺丰上门取件",
  confirmText: "提交寄件预约",
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const data = modalApi.getData<{
      orderId: number;
      ticketId?: number;
      previousShipmentId?: number;
      shippingProduct?: string;
      shippingWeightG?: number;
    }>();
    orderId.value = data.orderId;
    ticketId.value = data.ticketId;
    previousShipmentId.value = data.previousShipmentId;
    selectedProduct.value = data.shippingProduct;
    await formApi.resetForm();
    const products = await dictStore.getDictOptionsAsync("l3dp_sf_product");
    await formApi.updateSchema([
      {
        fieldName: "product",
        componentProps: {
          options: products,
          disabled: !!data.shippingProduct,
          allowClear: !data.shippingProduct,
        },
      },
    ]);
    await formApi.setValues({
      cargoName: data.ticketId ? "3D打印补印件" : "3D打印件",
      product: data.shippingProduct,
      weightKg: data.shippingWeightG
        ? String(data.shippingWeightG / 1000)
        : undefined,
    });
  },
  onConfirm: async () => {
    const { valid } = await formApi.validate();
    if (!valid || !orderId.value) return;
    const values = await formApi.getValues<{
      product: string;
      weightKg: string;
      cargoName: string;
      pickupStart: string;
    }>();
    modalApi.lock(true);
    try {
      const shipment = await createShipment(orderId.value, {
        ...(ticketId.value
          ? {
              ticketId: ticketId.value,
              previousShipmentId: previousShipmentId.value,
            }
          : {}),
        product: selectedProduct.value || values.product,
        package: {
          weightKg: values.weightKg,
          parcelQty: 1,
          cargoName: values.cargoName.trim(),
        },
        pickupStart: Number(values.pickupStart),
        pickupEnd: 0,
      });
      if (shipment.lastError) {
        message.warning(shipment.lastError);
      } else if (shipment.status === "cancelled") {
        message.warning("原预约已结束，请重新预约。");
      } else {
        message.success("寄件预约已提交，请核对顺丰受理状态");
      }
      emit("saved");
      modalApi.close();
    } catch (error) {
      // Invalid fields can be corrected in place. A lost response or conflict may
      // already have a live booking, so return to the authoritative shipment.
      const code = (error as { errorCode?: string })?.errorCode;
      if (code === "L3DP_INVALID") return;
      message.warning(
        ticketId.value && code === "L3DP_CONFLICT"
          ? "补寄状态已变化，请核对最新运单后再操作。"
          : "预约提交未确认，请核对寄件状态。如需更改，请先取消原预约再重新提交。",
      );
      emit("saved");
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
    data-testid="l3dp-shipment-create"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
      <h3 class="l3dp-dialog-heading">
        {{ ticketId ? "补印件寄件预约" : "寄件预约信息" }}
      </h3>
      <span class="text-xs text-muted-foreground">订单 #{{ orderId }}</span>
    </div>
    <Flex vertical gap="middle">
      <Alert
        type="info"
        show-icon
        message="平台统一向顺丰预约，寄件地址使用承接工厂资料，收件地址使用订单快照。运单由顺丰返回。"
        :description="
          selectedProduct
            ? '已锁定客户选择的配送方式，请按实际打包重量核对或修改包裹重量。'
            : undefined
        "
      />
      <Form />
    </Flex>
  </Modal>
</template>
