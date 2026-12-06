<script setup lang="ts">
import type { OrderRefund } from "../order-client";
import { nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useAccess } from "@vben/access";
import { useVbenForm } from "#/adapter/form";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  Flex,
  message,
  Popconfirm,
} from "ant-design-vue";
import { fenToYuan } from "../catalog-client";
import { getOrderRefund, reconcileOrderRefund } from "../order-client";

const props = defineProps<{ orderId: number }>();
const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const row = ref<OrderRefund | null>(null);
const failed = ref(false);
const loading = ref(false);
const reconciling = ref(false);
let generation = 0;
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  schema: [
    {
      fieldName: "refundNo",
      label: "支付平台退款单号",
      component: "Input",
      rules: "required",
      componentProps: {
        maxlength: 64,
        placeholder: "填写三润后台已处理成功的退款商户单号",
      },
    },
  ],
});

async function load() {
  const current = ++generation;
  loading.value = true;
  failed.value = false;
  row.value = null;
  try {
    const result = await getOrderRefund(props.orderId);
    if (current !== generation) return;
    row.value = result;
    // Ant Card hides its children while loading; the official form must mount before setValues can resolve.
    loading.value = false;
    await nextTick();
    if (
      current === generation &&
      row.value?.status === "failed" &&
      hasAccessByCodes(["l3dp:finance:pay"])
    ) {
      await formApi.setValues({
        refundNo: result.resolutionRefundNo || result.refundNo,
      });
    }
  } catch {
    if (current === generation) failed.value = true;
  } finally {
    if (current === generation) loading.value = false;
  }
}

async function reconcile() {
  if (!row.value || reconciling.value) return;
  // Lock before awaiting validation so a double confirmation cannot submit twice.
  reconciling.value = true;
  const current = generation;
  const original = row.value;
  try {
    const { valid } = await formApi.validate();
    if (!valid || current !== generation) return;
    const values = await formApi.getValues<{ refundNo: string }>();
    if (current !== generation) return;
    await reconcileOrderRefund(
      original.orderId,
      original.version,
      values.refundNo.trim(),
    );
    if (current !== generation) return;
    message.success("已核实原支付的全额退款完成");
    emit("reload");
    await load();
  } finally {
    reconciling.value = false;
  }
}

watch(
  () => props.orderId,
  () => {
    void load();
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  generation++;
});
</script>

<template>
  <Card title="退款处理" :loading="loading" data-testid="l3dp-order-refund">
    <Flex vertical gap="middle">
      <template v-if="row">
        <Descriptions :column="1" size="small">
          <Descriptions.Item label="原退款单号">{{
            row.refundNo
          }}</Descriptions.Item>
          <Descriptions.Item label="原单全额"
            >¥{{ fenToYuan(row.amountFen) }}</Descriptions.Item
          >
          <Descriptions.Item label="状态">{{
            row.status === "failed"
              ? "退款失败，待平台人工处理"
              : row.status === "success"
                ? "已核实全额退款"
                : "退款处理中，等待支付平台结果"
          }}</Descriptions.Item>
          <Descriptions.Item v-if="row.resolutionRefundNo" label="核对凭据">{{
            row.resolutionRefundNo
          }}</Descriptions.Item>
        </Descriptions>
        <Alert
          v-if="row.status === 'failed'"
          type="warning"
          show-icon
          :message="row.error || '支付平台已确认退款失败，已停止自动查询。'"
        />
        <template
          v-if="
            row.status === 'failed' && hasAccessByCodes(['l3dp:finance:pay'])
          "
        >
          <Alert
            type="info"
            show-icon
            message="请先在三润后台核对或处理退款，再填写已成功的退款商户单号。这里只查询并核实原支付及全额，不会再次发起退款，也不能手动标记成功。"
          />
          <Form />
          <Flex
            ><Popconfirm
              title="确认按该退款单号向支付平台核实并收尾？核实成功后订单将记为已退款。"
              :disabled="reconciling"
              @confirm="reconcile"
              ><Button type="primary" :loading="reconciling"
                >核对退款结果</Button
              ></Popconfirm
            ></Flex
          >
        </template>
      </template>
      <template v-else-if="failed"
        ><Alert
          type="error"
          show-icon
          message="退款信息读取失败，请重新读取。"
        /><Flex><Button @click="load">重新读取</Button></Flex></template
      >
    </Flex>
  </Card>
</template>
