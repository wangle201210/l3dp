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
  Input,
  message,
  Popconfirm,
  Skeleton,
  Space,
  Timeline,
  TimelineItem,
  TypographyText,
} from "ant-design-vue";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import {
  cancelShipment,
  getShipment,
  retryShipment,
  recordFactoryHandover,
  resolveReprintException,
} from "../logistics-client";
import ShipmentCreateModal from "./shipment-create-modal.vue";

const props = defineProps<{
  orderId: number;
  ticketId?: number;
  shipmentRevision?: string;
  orderStatus: string;
  shippingProduct?: string;
  shippingWeightG?: number;
  merchant: boolean;
}>();
const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const detail = ref<ShipmentDetail | null>(null);
const canWrite = computed(
  () =>
    !props.merchant &&
    hasAccessByCodes(["l3dp:logistics:write"]) &&
    (!props.ticketId ||
      (props.orderStatus === "pending_shipment" &&
        detail.value?.shipment.status !== "delivered")),
);
const reason = ref("");
const resolving = ref(false);
const awaitingRebook = computed(
  () => detail.value?.shipment.status === "exception",
);
const canResolve = computed(
  () =>
    canWrite.value &&
    !!props.ticketId &&
    hasAccessByCodes(["l3dp:support:write"]) &&
    (detail.value?.shipment.status === "picked_up" || awaitingRebook.value) &&
    !!detail.value?.shipment.pickedUpAt &&
    !detail.value.shipment.deliveredAt,
);
const loading = ref(false);
const busy = ref(false);
const failed = ref(false);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const eventTypes = ref<Array<{ label: string; value: string }>>([]);
const [Create, createApi] = useVbenModal({
  connectedComponent: ShipmentCreateModal,
});
let readSequence = 0;
watch(
  () => [props.orderId, props.ticketId, props.orderStatus, props.merchant],
  () => load(),
  { immediate: true },
);
// A change made in another session is reflected by the existing ticket poll.
watch(
  () => props.shipmentRevision,
  (revision) => {
    const parcel = detail.value?.shipment;
    if (
      revision &&
      revision !== `${parcel?.id}:${parcel?.status}` &&
      !busy.value
    )
      void load();
  },
);
async function load() {
  const current = ++readSequence;
  loading.value = true;
  failed.value = false;
  try {
    const [shipment, statusOptions, eventOptions] = await Promise.all([
      getShipment(props.merchant, props.orderId, props.ticketId),
      useDictStore().getDictOptionsAsync("l3dp_shipment_status"),
      useDictStore().getDictOptionsAsync("l3dp_shipment_event"),
    ]);
    if (current !== readSequence) return;
    if (
      detail.value?.shipment.id !== shipment.shipment.id ||
      detail.value?.shipment.status !== shipment.shipment.status
    ) {
      reason.value = "";
      resolving.value = false;
    }
    detail.value = shipment;
    statuses.value = statusOptions;
    eventTypes.value = eventOptions;
    return shipment.shipment;
  } catch {
    if (current === readSequence) failed.value = true;
  } finally {
    if (current === readSequence) loading.value = false;
  }
}
async function refresh() {
  const shipment = await load();
  // Refresh the commercial version and completion controls when polling has
  // advanced fulfillment since the order dialog was opened.
  if (
    shipment?.status === "delivered" ||
    (shipment?.status === "picked_up" &&
      props.orderStatus === "pending_shipment")
  )
    emit("reload");
}
async function resolveException(action: "rebook" | "close") {
  const parcel = detail.value?.shipment;
  if (
    !parcel ||
    !canResolve.value ||
    (awaitingRebook.value && action !== "close") ||
    !props.ticketId ||
    busy.value ||
    loading.value
  )
    return;
  const note = reason.value.trim();
  if (!note) return message.warning("请填写核实结果");
  busy.value = true;
  try {
    await resolveReprintException(parcel.id, {
      ticketId: props.ticketId,
      version: parcel.version,
      action,
      reason: note,
    });
    resolving.value = false;
    reason.value = "";
    message.success(
      action === "rebook"
        ? "原运单已结束，请重新预约取件"
        : "补印工单已异常关闭",
    );
  } finally {
    await saved();
    busy.value = false;
  }
}
function create() {
  createApi.setData({
    orderId: props.orderId,
    ticketId: props.ticketId,
    previousShipmentId: props.ticketId
      ? detail.value?.shipment.id || 0
      : undefined,
    shippingProduct: detail.value?.shippingProduct || props.shippingProduct,
    shippingWeightG: props.shippingWeightG,
  });
  createApi.open();
}
async function saved() {
  await load();
  emit("reload");
}
async function act(action: "retry" | "cancel" | "handover") {
  if (busy.value || !detail.value?.shipment.id) return;
  busy.value = true;
  try {
    if (action === "retry") await retryShipment(detail.value.shipment.id);
    else if (action === "cancel")
      await cancelShipment(detail.value.shipment.id);
    else await recordFactoryHandover(detail.value.shipment.id);
    await saved();
    if (action !== "handover" && detail.value?.shipment.lastError) {
      message.warning(detail.value.shipment.lastError);
      return;
    }
    message.success(
      action === "retry"
        ? "顺丰受理状态已核对"
        : action === "cancel"
          ? "顺丰已确认取消寄件"
          : "已登记工厂交件，揽收以顺丰回执为准",
    );
  } catch (error) {
    // A failed route query can still persist a verified waybill. Cancellation can also discover delivery.
    if (action === "cancel" || action === "retry") await saved();
    throw error;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <section class="l3dp-dialog-section" data-testid="l3dp-order-shipment">
    <div class="l3dp-dialog-section-heading">
      <h3>{{ ticketId ? "补印件顺丰寄件与物流" : "顺丰寄件与物流" }}</h3>
      <Space
        ><Button size="small" :loading="loading" @click="refresh"
          >刷新物流</Button
        ><Button
          v-if="
            canWrite &&
            orderStatus === 'pending_shipment' &&
            !loading &&
            !failed &&
            detail &&
            !busy &&
            (!detail.shipment.id ||
              detail.shipment.status === 'cancelled' ||
              (ticketId && detail.shipment.status === 'exception'))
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
      <Flex v-else-if="detail?.shipment.id" vertical gap="middle">
        <Flex
          wrap="wrap"
          justify="space-between"
          align="flex-start"
          gap="middle"
        >
          <div class="space-y-2">
            <div class="flex items-center gap-3">
              <DictTag
                :dicts="displayStatuses"
                :value="detail.shipment.status"
                :fallback="detail.shipment.status"
              /><span class="l3dp-dialog-record text-base font-semibold">{{
                detail.shipment.trackingNo ||
                (detail.shipment.status === "cancelled"
                  ? "本次预约已结束"
                  : "等待顺丰返回运单号")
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
                !['delivered', 'cancelled', 'exception'].includes(
                  detail.shipment.status,
                )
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
            >
            <Button
              v-if="canResolve"
              size="small"
              :disabled="busy"
              @click="resolving = !resolving"
            >
              {{
                resolving
                  ? "收起异常处理"
                  : awaitingRebook
                    ? "无需重寄，直接结案"
                    : "处理补寄异常"
              }}
            </Button>
          </Flex>
        </Flex>
        <Flex v-if="resolving && canResolve" vertical gap="small">
          <Alert
            type="warning"
            show-icon
            :message="
              awaitingRebook
                ? '请确认客户已同意不再补寄，并填写结案原因。'
                : '请先向顺丰核实丢件或退回，并与客户确认处理方式。此操作不会取消顺丰运单。'
            "
          />
          <Input.TextArea
            v-model:value="reason"
            :rows="2"
            :maxlength="500"
            :disabled="busy"
            placeholder="填写核实结果与协商情况，仅平台可见"
          />
          <Space wrap>
            <Popconfirm
              v-if="!awaitingRebook"
              title="结束本次运单并保留补印工单？之后需另行预约取件。"
              :disabled="busy || !reason.trim()"
              @confirm="resolveException('rebook')"
            >
              <Button type="primary" :disabled="busy || !reason.trim()"
                >转为待重新寄送</Button
              >
            </Popconfirm>
            <Popconfirm
              title="确认已与客户协商，无需再补寄？关闭后将结束售后，按正常规则参与周结。"
              :disabled="busy || !reason.trim()"
              @confirm="resolveException('close')"
            >
              <Button danger :disabled="busy || !reason.trim()"
                >异常关闭工单</Button
              >
            </Popconfirm>
          </Space>
        </Flex>
        <TypographyText v-if="detail.shipment.handedOverAt" type="secondary">
          工厂交件登记：{{ formatTimestamp(detail.shipment.handedOverAt) }}
        </TypographyText>
        <Alert
          v-if="detail.shipment.lastError && !merchant"
          type="warning"
          show-icon
          :message="detail.shipment.lastError"
        />
        <Timeline v-if="detail.events.length"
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
        <TypographyText
          v-else-if="detail.shipment.status !== 'exception'"
          type="secondary"
        >
          {{
            ticketId
              ? "暂无物流轨迹。补印件签收后将自动关闭该工单。"
              : "暂无物流轨迹。签收后仍需客户或平台确认订单完成。"
          }}
        </TypographyText>
      </Flex>
      <Empty
        v-else
        description="尚未预约寄件"
        :image="Empty.PRESENTED_IMAGE_SIMPLE"
      />
    </div>
    <Create v-if="canWrite" @saved="saved" />
  </section>
</template>
