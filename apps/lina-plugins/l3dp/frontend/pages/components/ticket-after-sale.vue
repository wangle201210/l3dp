<script setup lang="ts">
// Only the selected original print lines are eligible for free reprinting.
import { computed, onBeforeUnmount, ref } from "vue";
import { useAccess } from "@vben/access";
import {
  Alert,
  Button,
  Flex,
  Input,
  List,
  Popconfirm,
  Tag,
  message,
} from "ant-design-vue";
import { downloadBlob } from "#/utils/download";
import { downloadOrderModel } from "../order-client";
import { decideTicket, type Ticket } from "../support-client";
const props = defineProps<{ ticket: Ticket; editToken: string }>();
const emit = defineEmits<{ updated: [id: number] }>();
const { hasAccessByCodes } = useAccess();
const resolution = ref("");
const busy = ref(false);
const download = ref(0);
const canWrite = computed(() => hasAccessByCodes(["l3dp:support:write"]));
const stage = computed(() => {
  switch (props.ticket.afterSaleState) {
    case "pending":
      return "待审核";
    case "approved":
      return "补印中";
    case "ready":
      return "补寄中";
    case "rejected":
      return "已驳回";
    case "stopped":
      return "异常关闭";
    case "done":
      return "已补寄签收";
    default:
      return "";
  }
});
let disposed = false;
onBeforeUnmount(() => {
  disposed = true;
});
async function decide(state: "approved" | "rejected" | "ready") {
  if (busy.value || disposed || !props.editToken || !canWrite.value) return;
  const id = props.ticket.id;
  const note = resolution.value.trim();
  if (state === "rejected" && !note) {
    message.warning("请填写驳回原因");
    return;
  }
  if (
    state === "ready"
      ? props.ticket.afterSaleState !== "approved"
      : props.ticket.afterSaleState !== "pending"
  )
    return;
  busy.value = true;
  try {
    await decideTicket(id, {
      state,
      editToken: props.editToken,
      resolution: note,
    });
    if (disposed) return;
    message.success(
      state === "ready"
        ? "补印完成，请预约顺丰取件"
        : state === "rejected"
          ? "已驳回申请"
          : "已批准免费补印",
    );
    emit("updated", id);
  } finally {
    busy.value = false;
  }
}
async function getModel(itemId: number) {
  if (download.value) return;
  download.value = itemId;
  try {
    const file = await downloadOrderModel(props.ticket.orderId, itemId);
    if (!disposed) downloadBlob(file.data, file.filename);
  } catch {
    if (!disposed) message.error("暂时无法下载原件");
  } finally {
    download.value = 0;
  }
}
</script>

<template>
  <section class="l3dp-dialog-section" data-testid="l3dp-ticket-claim">
    <div class="l3dp-dialog-section-heading">
      <h3>免费补印</h3>
      <Tag color="blue">{{ stage }}</Tag>
    </div>
    <Flex vertical gap="middle" class="p-4">
      <List :data-source="ticket.afterSaleItems" size="small">
        <template #renderItem="{ item }">
          <List.Item>
            <Flex vertical gap="small">
              <strong class="break-all"
                >{{ item.modelFilename || "模型" }} #{{ item.modelId }}</strong
              >
              <span>{{ item.materialName }} · {{ item.quantity }} 件 </span>
              <Button
                v-if="
                  ticket.afterSaleState === 'approved' &&
                  hasAccessByCodes(['l3dp:orders:read'])
                "
                size="small"
                :loading="download === item.orderItemId"
                @click="getModel(item.orderItemId)"
                >下载补印原件</Button
              >
            </Flex>
          </List.Item>
        </template>
      </List>
      <Alert
        type="info"
        message="按原规格免费补印受损件，寄回原收货地址，不重复收款或计佣。"
      />
      <div v-if="ticket.resolution" class="whitespace-pre-wrap break-words">
        处理说明：{{ ticket.resolution }}
      </div>
      <template v-if="canWrite && ticket.afterSaleState === 'pending'">
        <Input.TextArea
          v-model:value="resolution"
          :rows="3"
          :maxlength="1000"
          :disabled="busy"
          placeholder="审核说明，驳回时必填，客户可见"
        />
        <Flex gap="small" wrap="wrap">
          <Popconfirm
            title="确认按以上明细免费补印？"
            @confirm="decide('approved')"
          >
            <Button
              type="primary"
              :loading="busy"
              data-testid="l3dp-claim-approve"
              >批准补印</Button
            >
          </Popconfirm>
          <Popconfirm
            title="确认驳回本次售后申请？"
            @confirm="decide('rejected')"
          >
            <Button danger :disabled="busy" data-testid="l3dp-claim-reject"
              >驳回申请</Button
            >
          </Popconfirm>
        </Flex>
      </template>
      <Popconfirm
        v-if="canWrite && ticket.afterSaleState === 'approved'"
        title="确认以上受损件已经完成补印，准备补寄？"
        @confirm="decide('ready')"
      >
        <Button type="primary" :loading="busy" data-testid="l3dp-claim-ready"
          >确认补印完成</Button
        >
      </Popconfirm>
    </Flex>
  </section>
</template>
