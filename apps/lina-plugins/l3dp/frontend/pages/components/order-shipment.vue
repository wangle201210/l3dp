<script setup lang="ts">
import type { ShipmentDetail } from "../logistics-client";
import { computed, ref, watch } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import {
  Alert,
  Button,
  Empty,
  Flex,
  message,
  Popconfirm,
  Skeleton,
  Space,
  Timeline,
  TimelineItem,
} from "ant-design-vue";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import {
  cancelShipment,
  getShipment,
  retryShipment,
  recordFactoryHandover,
} from "../logistics-client";
import ShipmentCreateModal from "./shipment-create-modal.vue";

const props = defineProps<{
  orderId: number;
  orderStatus: string;
  merchant: boolean;
}>();
const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const canWrite = computed(
  () => !props.merchant && hasAccessByCodes(["l3dp:logistics:write"]),
);
const detail = ref<ShipmentDetail | null>(null);
const loading = ref(false);
const busy = ref(false);
const failed = ref(false);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const eventTypes = ref<Array<{ label: string; value: string }>>([]);
const [Create, createApi] = useVbenModal({
  connectedComponent: ShipmentCreateModal,
});
watch(
  () => [props.orderId, props.orderStatus],
  () => load(),
  { immediate: true },
);
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    const [shipment, statusOptions, eventOptions] = await Promise.all([
      getShipment(props.merchant, props.orderId),
      useDictStore().getDictOptionsAsync("l3dp_shipment_status"),
      useDictStore().getDictOptionsAsync("l3dp_shipment_event"),
    ]);
    detail.value = shipment;
    statuses.value = statusOptions;
    eventTypes.value = eventOptions;
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
function create() {
  createApi.setData({ orderId: props.orderId });
  createApi.open();
}
async function saved() {
  await load();
  emit("reload");
}
async function act(action: "retry" | "cancel" | "handover") {
  if (!detail.value?.shipment.id) return;
  busy.value = true;
  try {
    if (action === "retry") await retryShipment(detail.value.shipment.id);
    else if (action === "cancel")
      await cancelShipment(detail.value.shipment.id);
    else await recordFactoryHandover(detail.value.shipment.id);
    await saved();
    message.success(
      action === "retry"
        ? "顺丰受理状态已核对"
        : action === "cancel"
          ? "顺丰已确认取消寄件"
          : "已登记工厂交件，揽收以顺丰回执为准",
    );
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <section class="l3dp-dialog-section my-5" data-testid="l3dp-order-shipment">
    <div class="l3dp-dialog-section-heading">
      <h3>顺丰寄件与物流</h3>
      <Space
        ><Button size="small" :loading="loading" @click="load">刷新物流</Button
        ><Button
          v-if="
            canWrite &&
            orderStatus === 'pending_shipment' &&
            !failed &&
            (!detail?.shipment.id || detail.shipment.status === 'cancelled')
          "
          size="small"
          type="primary"
          @click="create"
          >预约取件</Button
        ></Space
      >
    </div>
    <div class="p-4 sm:p-5">
      <Skeleton v-if="loading" :paragraph="{ rows: 2 }" active />
      <Alert
        v-else-if="failed"
        type="warning"
        show-icon
        message="暂时无法读取物流信息，请刷新后重试。"
      />
      <template v-else-if="detail?.shipment.id">
        <div class="mb-4 flex flex-wrap items-start justify-between gap-4">
          <div class="space-y-2">
            <div class="flex items-center gap-3">
              <DictTag
                :dicts="statuses"
                :value="detail.shipment.status"
                :fallback="detail.shipment.status"
              /><span class="l3dp-dialog-record text-base font-semibold">{{
                detail.shipment.trackingNo || "等待顺丰返回运单号"
              }}</span>
            </div>
            <div class="l3dp-dialog-record text-xs text-muted-foreground">
              {{ detail.shipment.requestNo }}
            </div>
          </div>
          <Flex v-if="canWrite" wrap="wrap" gap="small" align="center"
            ><Popconfirm
              v-if="
                !detail.shipment.handedOverAt &&
                ['ordered', 'picked_up', 'delivered'].includes(
                  detail.shipment.status,
                )
              "
              title="确认工厂已向顺丰交件？此操作仅登记交件，不改变顺丰揽收或签收状态。"
              @confirm="act('handover')"
              ><Button size="small" :loading="busy"
                >平台登记工厂已交件</Button
              ></Popconfirm
            ><Button
              v-if="
                !['delivered', 'cancelled'].includes(detail.shipment.status)
              "
              size="small"
              :loading="busy"
              @click="act('retry')"
              >核对受理 / 重试</Button
            ><Popconfirm
              v-if="
                !detail.shipment.pickedUpAt &&
                !['delivered', 'cancelled'].includes(detail.shipment.status)
              "
              title="向顺丰申请取消本次寄件？须顺丰确认后方可重新预约。"
              @confirm="act('cancel')"
              ><Button size="small" danger :loading="busy"
                >取消寄件</Button
              ></Popconfirm
            ></Flex
          >
        </div>
        <p
          v-if="detail.shipment.handedOverAt"
          class="mb-4 text-xs text-muted-foreground"
        >
          工厂交件登记：{{ formatTimestamp(detail.shipment.handedOverAt) }}
        </p>
        <Alert
          v-if="detail.shipment.lastError && !merchant"
          class="mb-4"
          type="warning"
          show-icon
          :message="detail.shipment.lastError"
        />
        <Timeline
          v-if="detail.events.length"
          class="mt-5 rounded-lg bg-muted/25 px-4 pb-1 pt-5"
          ><TimelineItem
            v-for="(item, index) in detail.events"
            :key="`${item.at}-${index}`"
            ><div
              class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1"
            >
              <span class="text-sm font-medium">{{
                eventTypes.find((option) => option.value === item.type)
                  ?.label || item.type
              }}</span
              ><time class="text-xs text-muted-foreground">{{
                formatTimestamp(item.at)
              }}</time>
            </div>
            <p class="mb-0 mt-1 text-sm text-muted-foreground">
              {{ item.description }}
            </p></TimelineItem
          ></Timeline
        >
        <p v-else class="mb-0 text-sm text-muted-foreground">
          暂无物流轨迹。签收后仍需客户或平台确认订单完成。
        </p>
      </template>
      <Empty
        v-else
        description="尚未预约寄件"
        :image="Empty.PRESENTED_IMAGE_SIMPLE"
      />
    </div>
    <Create v-if="canWrite" @saved="saved" />
  </section>
</template>
