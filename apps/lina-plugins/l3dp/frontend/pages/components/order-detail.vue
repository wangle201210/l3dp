<script setup lang="ts">
import "../dialog.css";
import type { Order, OrderDetail, OrderItem } from "../order-client";

import {
  computed,
  nextTick,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
  watch,
} from "vue";
import { useAccessStore, useUserStore } from "@vben/stores";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import {
  Alert,
  Badge,
  Button,
  Collapse,
  CollapsePanel,
  Tag,
  Descriptions,
  DescriptionsItem,
  Flex,
  message,
  Popconfirm,
  Timeline,
  TimelineItem,
} from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import {
  canScheduleShipment,
  expectedShipmentText,
} from "../../shared/expected-shipment";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { downloadBlob } from "#/utils/download";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import {
  completeOrder,
  downloadOrderModel,
  getOrder,
  markOrderRead,
  progressOrder,
} from "../order-client";
import OrderExpectedShipment from "./order-expected-shipment.vue";
import OrderShipment from "./order-shipment.vue";
import OrderReviewModal from "./order-review-modal.vue";
import OrderFactoryModal from "./order-factory-modal.vue";
import OrderRefund from "./order-refund.vue";
import OrderPainting from "./order-painting.vue";

const emit = defineEmits<{ reload: []; read: [] }>();
const { hasAccessByCodes } = useAccess();
const access = useAccessStore();
const user = useUserStore();
const detail = ref<OrderDetail | null>(null);
const merchant = ref(false);
const saving = ref(false);
const downloading = ref(0);
const loadError = ref("");
const acknowledgementError = ref("");
const acknowledging = ref(false);
let modalOpened = false;
let acknowledgementController: AbortController | undefined;
let activeOrderId = 0;
let viewGeneration = 0;
let readSequence = 0;
let readController: AbortController | undefined;
function current(id: number, generation: number) {
  return activeOrderId === id && viewGeneration === generation;
}
function closeView() {
  activeOrderId = 0;
  viewGeneration++;
  readSequence++;
  readController?.abort();
  acknowledgementController?.abort();
  acknowledgementController = undefined;
  acknowledging.value = false;
  acknowledgementError.value = "";
  modalOpened = false;
  detail.value = null;
  loadError.value = "";
  saving.value = false;
  downloading.value = 0;
}
function visibleDetail() {
  if (!document.hidden) void acknowledgeDisplayed();
}
onMounted(() => document.addEventListener("visibilitychange", visibleDetail));
onBeforeUnmount(() => {
  closeView();
  document.removeEventListener("visibilitychange", visibleDetail);
});
onDeactivated(closeView);
// A token refresh can happen while the detail request is being retried by Vben.
watch(
  () => [access.accessToken, user.userInfo?.userId] as const,
  ([token, id], [, previousId]) => {
    if (!token || !id || id !== previousId) closeView();
  },
  { flush: "sync" },
);
const statuses = ref<Array<{ value: string; label: string }>>([]);
const products = ref<Array<{ value: string; label: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const eventTypes = ref<Array<{ value: string; label: string }>>([]);
const shipmentText = computed(
  () => detail.value && expectedShipmentText(detail.value.order),
);
const hasOrderActions = computed(() => {
  if (merchant.value || !detail.value) return false;
  const order = detail.value.order;
  return (
    (order.status === "pending_review" &&
      hasAccessByCodes(["l3dp:orders:review"])) ||
    (order.status === "pending_production" &&
      hasAccessByCodes(["l3dp:orders:write"]) &&
      (hasAccessByCodes(["l3dp:factories:read"]) || !!order.factoryId)) ||
    (order.status === "producing" && hasAccessByCodes(["l3dp:orders:write"])) ||
    (order.status === "shipped" &&
      !!order.deliveredAt &&
      hasAccessByCodes(["l3dp:orders:write"]))
  );
});
const [Review, reviewApi] = useVbenModal({
  connectedComponent: OrderReviewModal,
});
const [Factory, factoryApi] = useVbenModal({
  connectedComponent: OrderFactoryModal,
});
// Keep full measurements in the tooltip, even when the displayed value is rounded.
function measurement(value: string) {
  const n = Number(value);
  if (!Number.isFinite(n) || (n !== 0 && Math.abs(n) < 0.001)) return value;
  return String(Number(n.toFixed(3)));
}

const [Items, itemsApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    cellConfig: { verticalAlign: "center" },
    columns: [
      {
        field: "modelId",
        title: "模型原件",
        width: 108,
        slots: { default: "model" },
      },
      {
        field: "material",
        title: "材料与工艺",
        minWidth: 150,
        slots: { default: "material" },
      },
      {
        field: "printSpec",
        title: "尺寸（mm）与体积",
        minWidth: 215,
        slots: { default: "spec" },
      },
      {
        field: "postProcesses",
        title: "后处理",
        minWidth: 105,
        formatter: ({ row }: { row: OrderItem }) =>
          row.postProcesses.map((p) => p.name).join("、") || "无",
      },
      {
        field: "estimatedWeightG",
        title: "单件估重（g）",
        width: 122,
        align: "right",
      },
      { field: "quantity", title: "数量", width: 64, align: "right" },
      {
        field: "unitAmountFen",
        title: "单价",
        width: 102,
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "goodsAmountFen",
        title: "小计",
        width: 116,
        align: "right",
        slots: { default: "amount" },
      },
    ],
    toolbarConfig: { enabled: false },
    pagerConfig: { enabled: false },
    rowConfig: { keyField: "id" },
    showOverflow: false,
    id: "l3dp-order-items-grid",
  },
});
const [Modal, modalApi] = useVbenModal({
  title: "打印订单详情",
  showConfirmButton: false,
  onOpened: async () => {
    modalOpened = true;
    await acknowledgeDisplayed();
  },
  onOpenChange: async (open: boolean) => {
    closeView();
    // Connected child modals expose close only after their lazy instances have mounted.
    if (typeof reviewApi.close === "function") reviewApi.close();
    if (typeof factoryApi.close === "function") factoryApi.close();
    if (!open) return;
    const data = modalApi.getData<{ id: number; merchant: boolean }>();
    const generation = viewGeneration;
    activeOrderId = data.id;
    merchant.value = data.merchant;
    detail.value = null;
    modalApi.setState({ loading: true });
    try {
      const [states, events, sfProducts] = await Promise.all([
        useDictStore().getDictOptionsAsync("l3dp_order_status"),
        useDictStore().getDictOptionsAsync("l3dp_order_event"),
        useDictStore().getDictOptionsAsync("l3dp_sf_product"),
      ]);
      if (!current(data.id, generation)) return;
      statuses.value = states;
      eventTypes.value = events;
      products.value = sfProducts;
      await refresh(data.id, generation);
    } catch {
      if (current(data.id, generation))
        loadError.value = "订单详情读取失败，请刷新后重试";
    } finally {
      if (current(data.id, generation)) modalApi.setState({ loading: false });
    }
  },
});
async function refresh(id = activeOrderId, generation = viewGeneration) {
  if (!id || !current(id, generation)) return;
  const sequence = ++readSequence;
  readController?.abort();
  acknowledgementController?.abort();
  acknowledgementController = undefined;
  acknowledging.value = false;
  acknowledgementError.value = "";
  const controller = new AbortController();
  readController = controller;
  loadError.value = "";
  try {
    const result = await getOrder(merchant.value, id, controller.signal);
    if (!current(id, generation) || sequence !== readSequence) return;
    if (result.order.id !== id) {
      loadError.value = "返回的订单与当前详情不一致，请刷新后重试";
      return;
    }
    detail.value = result;
    itemsApi.setGridOptions({ data: result.items });
    modalApi.setState({ loading: false });
    await nextTick();
    if (current(id, generation) && sequence === readSequence)
      await acknowledgeDisplayed();
  } catch {
    if (
      current(id, generation) &&
      sequence === readSequence &&
      !controller.signal.aborted
    )
      loadError.value = "订单详情读取失败，请刷新后重试";
  } finally {
    if (readController === controller) readController = undefined;
  }
}
// The displayed response owns this acknowledgement version; no later list/summary lookup is allowed to replace it.
async function acknowledgeDisplayed() {
  const displayed = detail.value;
  if (
    !displayed ||
    !modalOpened ||
    document.hidden ||
    !displayed.order.hasUnread ||
    acknowledging.value
  )
    return;
  const id = displayed.order.id,
    generation = viewGeneration,
    sequence = readSequence,
    activityVersion = displayed.order.customerActivityVersion;
  if (
    !current(id, generation) ||
    !Number.isSafeInteger(activityVersion) ||
    activityVersion < 1
  )
    return;
  await nextTick();
  if (
    !modalOpened ||
    document.hidden ||
    acknowledging.value ||
    !current(id, generation) ||
    sequence !== readSequence ||
    detail.value !== displayed
  )
    return;
  const controller = new AbortController();
  acknowledgementController?.abort();
  acknowledgementController = controller;
  acknowledging.value = true;
  acknowledgementError.value = "";
  try {
    await markOrderRead(merchant.value, id, activityVersion, controller.signal);
    if (
      !current(id, generation) ||
      sequence !== readSequence ||
      detail.value !== displayed ||
      controller.signal.aborted
    )
      return;
    displayed.order.hasUnread = false;
    emit("read");
  } catch {
    if (
      current(id, generation) &&
      sequence === readSequence &&
      !controller.signal.aborted
    )
      acknowledgementError.value = "未读状态更新失败，可重试；订单操作不受影响";
  } finally {
    if (acknowledgementController === controller) {
      acknowledgementController = undefined;
      acknowledging.value = false;
    }
  }
}
async function downloadModel(item: OrderItem) {
  if (
    !detail.value ||
    merchant.value ||
    detail.value.order.id !== activeOrderId
  )
    return;
  const id = activeOrderId,
    generation = viewGeneration;
  downloading.value = item.id;
  try {
    const file = await downloadOrderModel(id, item.id);
    if (!current(id, generation)) return;
    downloadBlob(file.data, file.filename);
  } catch {
    if (current(id, generation))
      message.error("模型原件暂时不可下载，请刷新后重试");
  } finally {
    if (current(id, generation)) downloading.value = 0;
  }
}
function review(order: Order) {
  if (order.id !== activeOrderId || order.id !== detail.value?.order.id) return;
  reviewApi.setData({ order });
  reviewApi.open();
}
function factory(order: Order) {
  if (order.id !== activeOrderId || order.id !== detail.value?.order.id) return;
  factoryApi.setData({ order });
  factoryApi.open();
}
async function operation(next: "producing" | "pending_shipment" | "completed") {
  if (!detail.value || detail.value.order.id !== activeOrderId) return;
  const order = detail.value.order,
    id = activeOrderId,
    generation = viewGeneration;
  saving.value = true;
  try {
    if (next === "completed") await completeOrder(order);
    else await progressOrder(order, next);
    emit("reload");
    if (!current(id, generation)) return;
    await refresh(id, generation);
    if (current(id, generation)) message.success("订单状态已更新");
  } finally {
    if (current(id, generation)) saving.value = false;
  }
}
async function changed(id = activeOrderId) {
  emit("reload");
  if (id === activeOrderId) await refresh(id);
}
</script>

<template>
  <Modal
    class="l3dp-dialog l3dp-order-dialog w-[1100px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-order-detail"
    content-class="min-h-0 p-4 sm:px-6 sm:py-5"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <Alert
      v-if="loadError"
      :message="loadError"
      type="error"
      show-icon
      class="mb-4"
    />
    <Flex v-if="detail" vertical gap="large">
      <Alert
        v-if="acknowledgementError"
        :message="acknowledgementError"
        type="warning"
        show-icon
        data-testid="l3dp-order-read-error"
      >
        <template #action
          ><Button
            size="small"
            :loading="acknowledging"
            data-testid="l3dp-order-read-retry"
            @click="acknowledgeDisplayed"
            >重试标为已读</Button
          ></template
        >
      </Alert>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-3">
            <Badge :dot="detail.order.hasUnread" :offset="[6, 0]">
              <span
                class="l3dp-dialog-record text-lg font-semibold"
                :aria-label="
                  detail.order.hasUnread ? '此订单有未读客户动态' : undefined
                "
                >{{ detail.order.orderNo }}</span
              >
            </Badge>
            <DictTag
              :dicts="displayStatuses"
              :value="detail.order.status"
              :fallback="detail.order.status"
            />
            <Tag v-if="detail.order.feesSnapshot?.expedited" color="orange"
              >加急制作</Tag
            >
            <Tag color="blue" v-if="detail.order.feesSnapshot?.shippingProduct">
              {{
                products.find(
                  (product) =>
                    product.value ===
                    detail?.order.feesSnapshot.shippingProduct,
                )?.label || detail.order.feesSnapshot.shippingProduct
              }}
            </Tag>
          </div>
          <div
            class="mt-1 flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground"
          >
            <span>{{ formatTimestamp(detail.order.createdAt) }} 下单</span>
            <span>客户 #{{ detail.order.customerId }}</span>
            <span>{{ detail.order.shopName || "平台直客" }}</span>
            <span
              v-if="shipmentText"
              class="font-medium text-primary"
              data-testid="l3dp-expected-ship-detail"
              >{{ shipmentText }}</span
            >
          </div>
        </div>
        <Flex v-if="!merchant" align="center" wrap="wrap" gap="small">
          <OrderExpectedShipment
            v-if="
              canScheduleShipment(detail.order.status) &&
              hasAccessByCodes(['l3dp:orders:write'])
            "
            :key="`${detail.order.id}:${detail.order.version}`"
            :order="detail.order"
            :disabled="saving || !!loadError"
            @saved="changed"
          />
          <Button type="link" @click="refresh()">
            <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
            刷新详情
          </Button>
        </Flex>
      </div>
      <div>
        <div
          class="grid grid-cols-2 gap-4 rounded-lg bg-blue-50 px-4 py-3 sm:grid-cols-4 dark:bg-blue-950/40"
        >
          <div
            v-for="(entry, index) in [
              {
                label:
                  detail.order.painting && !detail.order.paintingAmountFen
                    ? '小计（不含上色费）'
                    : '订单应付',
                amount: detail.order.totalAmountFen,
              },
              { label: '已支付', amount: detail.order.paidAmountFen },
              { label: '商品实付', amount: detail.order.paidGoodsAmountFen },
              {
                label:
                  '商户佣金（' + detail.order.commissionRateBps / 100 + '%）',
                amount: detail.order.commissionAmountFen,
              },
            ]"
            :key="entry.label"
          >
            <div class="text-sm text-muted-foreground">{{ entry.label }}</div>
            <div
              class="mt-1 text-lg font-semibold tabular-nums"
              :class="{ 'text-primary': index === 0 }"
            >
              ¥{{ fenToYuan(entry.amount) }}
            </div>
          </div>
        </div>
        <Collapse
          v-if="detail.order.feesSnapshot?.policyVersion !== undefined"
          :key="detail.order.id"
          ghost
          data-testid="l3dp-order-fees"
        >
          <CollapsePanel key="fees" header="下单费用明细">
            <Descriptions size="small" :column="{ xs: 1, sm: 2, lg: 3 }">
              <DescriptionsItem label="材料费用">
                ¥{{
                  fenToYuan(detail.order.feesSnapshot.materialGoodsAmountFen)
                }}
              </DescriptionsItem>
              <DescriptionsItem label="开机费用（按件）"
                >¥{{
                  fenToYuan(detail.order.feesSnapshot.startFeeFen)
                }}</DescriptionsItem
              >
              <DescriptionsItem
                v-if="detail.order.feesSnapshot.basePrintingFen !== undefined"
                label="基础打印费"
              >
                ¥{{ fenToYuan(detail.order.feesSnapshot.basePrintingFen) }}
              </DescriptionsItem>
              <DescriptionsItem
                v-for="process in detail.order.feesSnapshot.postProcesses"
                :key="process.code"
                :label="process.name + '（' + process.rateBps / 100 + '%）'"
              >
                ¥{{ fenToYuan(process.amountFen) }}
              </DescriptionsItem>
              <DescriptionsItem
                v-if="detail.order.feesSnapshot.basePrintingFen === undefined"
                label="后处理费用（按件）"
                >¥{{
                  fenToYuan(detail.order.feesSnapshot.postProcessFen)
                }}</DescriptionsItem
              >
              <DescriptionsItem label="运费（每单）"
                >¥{{
                  fenToYuan(detail.order.shippingAmountFen)
                }}</DescriptionsItem
              >
              <DescriptionsItem
                v-if="detail.order.feesSnapshot.shippingWeightG"
                label="寄件估重"
              >
                {{ detail.order.feesSnapshot.shippingWeightG }} g
                <span class="text-muted-foreground"
                  >（含包装
                  {{ detail.order.feesSnapshot.packagingWeightG }} g）</span
                >
              </DescriptionsItem>
              <DescriptionsItem
                :label="
                  detail.order.feesSnapshot.expedited &&
                  detail.order.feesSnapshot.expeditedRateBps !== undefined
                    ? '加急费（' +
                      detail.order.feesSnapshot.expeditedRateBps / 100 +
                      '%）'
                    : '加急费（每单）'
                "
              >
                ¥{{ fenToYuan(detail.order.rushAmountFen) }} ·
                {{
                  detail.order.feesSnapshot.expedited ? "已选加急" : "未选加急"
                }}
              </DescriptionsItem>
              <DescriptionsItem label="商品费用合计"
                >¥{{ fenToYuan(detail.order.goodsAmountFen) }}</DescriptionsItem
              >
              <DescriptionsItem
                v-if="detail.order.painting"
                label="上色费（每单）"
              >
                {{
                  detail.order.paintingAmountFen > 0
                    ? `¥${fenToYuan(detail.order.paintingAmountFen)}`
                    : "未报价"
                }}
              </DescriptionsItem>
            </Descriptions>
          </CollapsePanel>
        </Collapse>
        <div v-else class="mt-2 flex gap-4 text-sm text-muted-foreground">
          <span>运费 ¥{{ fenToYuan(detail.order.shippingAmountFen) }}</span>
          <span>加急费 ¥{{ fenToYuan(detail.order.rushAmountFen) }}</span>
        </div>
      </div>
      <OrderPainting
        v-if="
          detail.order.painting &&
          !merchant &&
          hasAccessByCodes(['l3dp:orders:read'])
        "
        :key="`${detail.order.id}-${detail.order.version}`"
        :order="detail.order"
        @saved="changed"
      />
      <div
        v-if="hasOrderActions"
        class="rounded-md bg-muted/40 px-3 py-2"
        data-testid="l3dp-order-actions"
      >
        <Flex wrap="wrap" align="center" justify="space-between" gap="small">
          <Tag
            v-if="
              detail.order.status === 'pending_review' &&
              detail.items.some((item) => item.printSpec?.metrics?.estimated)
            "
            color="warning"
            >含估算体积，请核对模型原件</Tag
          >
          <span v-else class="text-xs font-medium text-muted-foreground"
            >当前可执行</span
          >
          <Flex wrap="wrap" gap="small" align="center"
            ><Button
              v-if="
                detail.order.status === 'pending_review' &&
                hasAccessByCodes(['l3dp:orders:review'])
              "
              type="primary"
              @click="review(detail.order)"
              >人工审图</Button
            ><Button
              v-if="
                detail.order.status === 'pending_production' &&
                hasAccessByCodes(['l3dp:orders:write']) &&
                hasAccessByCodes(['l3dp:factories:read'])
              "
              @click="factory(detail.order)"
              >{{ detail.order.factoryId ? "变更工厂" : "分配工厂" }}</Button
            ><Popconfirm
              v-if="
                detail.order.status === 'pending_production' &&
                detail.order.factoryId &&
                hasAccessByCodes(['l3dp:orders:write'])
              "
              title="确认工厂已开始生产？"
              @confirm="operation('producing')"
              ><Button type="primary" :loading="saving"
                >记录开始生产</Button
              ></Popconfirm
            ><Popconfirm
              v-if="
                detail.order.status === 'producing' &&
                hasAccessByCodes(['l3dp:orders:write'])
              "
              title="确认生产已完成，进入待发货？"
              @confirm="operation('pending_shipment')"
              ><Button type="primary" :loading="saving"
                >记录生产完成</Button
              ></Popconfirm
            ><Popconfirm
              v-if="
                detail.order.status === 'shipped' &&
                detail.order.deliveredAt &&
                hasAccessByCodes(['l3dp:orders:write'])
              "
              title="确认订单完成？签收满 72 小时且补印处理完毕后方可周结。"
              @confirm="operation('completed')"
              ><Button type="primary" :loading="saving"
                >确认订单完成</Button
              ></Popconfirm
            ></Flex
          >
        </Flex>
      </div>
      <Alert
        v-if="detail.order.reviewNote"
        type="info"
        show-icon
        :message="`审图说明：${detail.order.reviewNote}`"
      />
      <section class="l3dp-dialog-section">
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 class="l3dp-dialog-heading flex items-center gap-2">
            <IconifyIcon icon="lucide:box" class="text-primary" />打印清单
          </h3>
          <span class="text-sm text-muted-foreground"
            ><template
              v-if="detail.order.feesSnapshot?.basePrintingFen !== undefined"
              >小计仅含材料费和开机费 · </template
            >共 {{ detail.items.length }} 项 ·
            {{ detail.order.quantity }} 件</span
          >
        </div>
        <Items
          class="h-auto"
          grid-class="p-0"
          :separator="false"
          table-title=""
        >
          <template #model="{ row }">
            <Flex vertical align="start" gap="small">
              <span>#{{ row.modelId }}</span>
              <ghost-button
                v-if="!merchant && hasAccessByCodes(['l3dp:orders:read'])"
                :loading="downloading === row.id"
                @click="downloadModel(row)"
                >下载原件</ghost-button
              >
            </Flex>
          </template>
          <template #spec="{ row }">
            <div
              v-if="row.printSpec?.metrics?.dimensionsMm"
              :title="row.printSpec.metrics.dimensionsMm.join(' × ') + ' mm'"
            >
              {{
                row.printSpec.metrics.dimensionsMm.map(measurement).join(" × ")
              }}
            </div>
            <div v-else class="text-muted-foreground">未记录尺寸</div>
            <div
              v-if="row.printSpec?.metrics?.volumeCm3"
              class="mt-1 text-xs text-muted-foreground"
              :title="row.printSpec.metrics.volumeCm3 + ' cm³'"
            >
              {{ row.printSpec.metrics.estimated ? "估算体积" : "体积" }}
              {{ measurement(row.printSpec.metrics.volumeCm3) }} cm³
            </div>
            <div
              v-if="row.printSpec?.metrics?.unitAssumed"
              class="mt-1 text-xs text-amber-600"
            >
              原文件未标明单位，按毫米解释
            </div>
          </template>
          <template #material="{ row }">
            <div class="font-medium">
              {{ row.material.name || `材料 #${row.materialId}` }}
            </div>
            <div class="mt-1 text-xs text-muted-foreground">
              {{ row.material.color || "" }}
              {{ row.material.processCode?.toUpperCase() }}
            </div>
          </template>
          <template #amount="{ row }"
            ><span class="font-semibold text-primary"
              >¥{{ fenToYuan(row.goodsAmountFen) }}</span
            ></template
          >
        </Items>
      </section>
      <section class="l3dp-dialog-section">
        <div class="l3dp-dialog-section-heading">
          <h3 class="flex items-center gap-2">
            <IconifyIcon icon="lucide:truck" class="text-primary" />履约信息
          </h3>
        </div>
        <div class="pt-3">
          <Descriptions size="small" :column="{ xs: 1, sm: 3 }">
            <DescriptionsItem label="当前工厂">{{
              detail.order.factoryName || "尚未分配"
            }}</DescriptionsItem>
            <DescriptionsItem label="物流签收">
              {{
                detail.order.deliveredAt
                  ? formatTimestamp(detail.order.deliveredAt)
                  : "尚未签收"
              }}
            </DescriptionsItem>
            <DescriptionsItem label="订单完成">
              {{
                detail.order.completedAt
                  ? formatTimestamp(detail.order.completedAt)
                  : "尚未确认完成"
              }}
            </DescriptionsItem>
          </Descriptions>
          <div
            v-if="!merchant"
            class="flex flex-wrap items-baseline gap-x-4 gap-y-1"
          >
            <div class="text-sm text-muted-foreground">收件信息</div>
            <div class="text-sm font-medium">
              {{ detail.order.receiver.name }}
              <span class="ml-3 font-normal tabular-nums">{{
                detail.order.receiver.phone
              }}</span>
            </div>
            <div class="break-words text-sm leading-6 text-muted-foreground">
              {{
                [
                  detail.order.receiver.province,
                  detail.order.receiver.city,
                  detail.order.receiver.district,
                  detail.order.receiver.address,
                ]
                  .filter(Boolean)
                  .join(" ")
              }}
            </div>
          </div>
          <p
            v-if="detail.order.remark"
            class="mb-0 mt-4 whitespace-pre-wrap break-words rounded-lg bg-muted/35 px-4 py-3 text-sm leading-6"
          >
            <span class="text-muted-foreground">客户备注：</span
            >{{ detail.order.remark }}
          </p>
        </div>
      </section>
      <OrderShipment
        :key="`${detail.order.id}-${detail.order.deliveredAt}`"
        :order-id="detail.order.id"
        :order-status="detail.order.status"
        :shipping-product="detail.order.feesSnapshot?.shippingProduct"
        :shipping-weight-g="detail.order.feesSnapshot?.shippingWeightG"
        :merchant="merchant"
        @reload="changed(detail.order.id)"
      />
      <OrderRefund
        v-if="
          !merchant && ['refunding', 'refunded'].includes(detail.order.status)
        "
        :key="detail.order.id"
        :order-id="detail.order.id"
        @reload="changed(detail.order.id)"
      />
      <section class="l3dp-dialog-section">
        <div class="l3dp-dialog-section-heading">
          <h3>订单进度记录</h3>
          <span class="text-xs text-muted-foreground"
            >{{ detail.events.length }} 条记录</span
          >
        </div>
        <div class="px-5 pb-1 pt-5">
          <Timeline>
            <TimelineItem
              v-for="(item, index) in detail.events"
              :key="`${item.createdAt}-${index}`"
            >
              <div
                class="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-sm"
              >
                <span class="font-medium">{{
                  eventTypes.find((option) => option.value === item.type)
                    ?.label || item.type
                }}</span>
                <time class="text-xs tabular-nums text-muted-foreground">{{
                  formatTimestamp(item.createdAt)
                }}</time>
              </div>
              <p
                v-if="item.note"
                class="mb-0 mt-1 whitespace-pre-wrap break-words text-sm leading-6 text-muted-foreground"
              >
                {{ item.note }}
              </p>
            </TimelineItem>
          </Timeline>
        </div>
      </section>
    </Flex>
    <Review @saved="changed" /><Factory @saved="changed" />
  </Modal>
</template>
