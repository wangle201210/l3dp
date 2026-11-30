<script setup lang="ts">
import type { Order, OrderDetail, OrderItem } from "../order-client";

import { ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import {
  Alert,
  Button,
  message,
  Popconfirm,
  Space,
  Timeline,
  TimelineItem,
} from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { downloadBlob } from "#/utils/download";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import {
  completeOrder,
  downloadOrderModel,
  getOrder,
  progressOrder,
} from "../order-client";
import OrderShipment from "./order-shipment.vue";
import OrderReviewModal from "./order-review-modal.vue";
import OrderFactoryModal from "./order-factory-modal.vue";

const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const detail = ref<OrderDetail | null>(null);
const merchant = ref(false);
const saving = ref(false);
const downloading = ref(0);
const statuses = ref<Array<{ value: string; label: string }>>([]);
const eventTypes = ref<Array<{ value: string; label: string }>>([]);
const [Review, reviewApi] = useVbenModal({
  connectedComponent: OrderReviewModal,
});
const [Factory, factoryApi] = useVbenModal({
  connectedComponent: OrderFactoryModal,
});
const [Items, itemsApi] = useVbenVxeGrid({
  gridOptions: {
    columns: [
      {
        field: "modelId",
        title: "模型原件",
        width: 180,
        slots: { default: "model" },
      },
      {
        field: "material",
        title: "成交材料",
        minWidth: 200,
        slots: { default: "material" },
      },
      {
        field: "printSpec",
        title: "成交模型尺寸",
        minWidth: 220,
        slots: { default: "spec" },
      },
      { field: "quantity", title: "数量", width: 85 },
      { field: "estimatedWeightG", title: "单件估重（g）", width: 150 },
      {
        field: "unitAmountFen",
        title: "单价（元）",
        width: 140,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "goodsAmountFen",
        title: "商品小计（元）",
        width: 160,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
    ],
    height: 240,
    pagerConfig: { enabled: false },
    rowConfig: { keyField: "id" },
    id: "l3dp-order-items-grid",
  },
});
const [Modal, modalApi] = useVbenModal({
  title: "打印订单详情",
  showConfirmButton: false,
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const data = modalApi.getData<{ id: number; merchant: boolean }>();
    merchant.value = data.merchant;
    detail.value = null;
    modalApi.setState({ loading: true });
    try {
      [statuses.value, eventTypes.value] = await Promise.all([
        useDictStore().getDictOptionsAsync("l3dp_order_status"),
        useDictStore().getDictOptionsAsync("l3dp_order_event"),
      ]);
      await refresh(data.id);
    } finally {
      modalApi.setState({ loading: false });
    }
  },
});
async function refresh(id?: number) {
  const target = id ?? detail.value?.order.id;
  if (!target) return;
  const result = await getOrder(merchant.value, target);
  detail.value = result;
  itemsApi.setGridOptions({ data: result.items });
}
async function downloadModel(item: OrderItem) {
  if (!detail.value || merchant.value) return;
  downloading.value = item.id;
  try {
    const file = await downloadOrderModel(detail.value.order.id, item.id);
    downloadBlob(file.data, file.filename);
  } catch {
    message.error("模型原件暂时不可下载，请刷新后重试");
  } finally {
    downloading.value = 0;
  }
}
function review(order: Order) {
  reviewApi.setData({ order });
  reviewApi.open();
}
function factory(order: Order) {
  factoryApi.setData({ order });
  factoryApi.open();
}
async function operation(next: "producing" | "pending_shipment" | "completed") {
  if (!detail.value) return;
  saving.value = true;
  try {
    if (next === "completed") await completeOrder(detail.value.order);
    else await progressOrder(detail.value.order, next);
    await changed();
    message.success("订单状态已更新");
  } finally {
    saving.value = false;
  }
}
async function changed() {
  await refresh();
  emit("reload");
}
</script>

<template>
  <Modal
    class="w-[1080px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-order-detail"
  >
    <template v-if="detail">
      <div class="mb-5 flex flex-wrap items-start justify-between gap-4">
        <div>
          <div class="mb-2 flex items-center gap-3">
            <DictTag
              :dicts="statuses"
              :value="detail.order.status"
              :fallback="detail.order.status"
            /><span class="text-xs text-muted-foreground">{{
              formatTimestamp(detail.order.createdAt)
            }}</span>
          </div>
          <h2 class="m-0 text-xl font-semibold">{{ detail.order.orderNo }}</h2>
          <div class="mt-2 text-sm text-muted-foreground">
            客户 #{{ detail.order.customerId }} ·
            {{ detail.order.shopName || "平台直客" }}
          </div>
        </div>
        <div class="text-right">
          <div class="text-xs text-muted-foreground">订单应付</div>
          <div class="mt-1 text-3xl font-semibold tabular-nums">
            ¥{{ fenToYuan(detail.order.totalAmountFen) }}
          </div>
          <div class="mt-1 text-sm text-muted-foreground">
            已支付 ¥{{ fenToYuan(detail.order.paidAmountFen) }}
          </div>
        </div>
      </div>
      <div
        v-if="!merchant"
        class="mb-5 rounded-lg border border-border bg-muted/20 p-4"
      >
        <Space wrap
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
            ><Button :loading="saving">记录开始生产</Button></Popconfirm
          ><Popconfirm
            v-if="
              detail.order.status === 'producing' &&
              hasAccessByCodes(['l3dp:orders:write'])
            "
            title="确认生产已完成，进入待发货？"
            @confirm="operation('pending_shipment')"
            ><Button :loading="saving">记录生产完成</Button></Popconfirm
          ><Popconfirm
            v-if="
              detail.order.status === 'shipped' &&
              detail.order.deliveredAt &&
              hasAccessByCodes(['l3dp:orders:write'])
            "
            title="物流已签收，确认订单完成并进入商户结算范围？"
            @confirm="operation('completed')"
            ><Button type="primary" :loading="saving"
              >确认订单完成</Button
            ></Popconfirm
          ><Button @click="refresh()">刷新详情</Button></Space
        >
      </div>
      <Alert
        v-if="detail.order.reviewNote"
        class="mb-5"
        type="info"
        show-icon
        :message="`审图说明：${detail.order.reviewNote}`"
      />
      <div
        class="mb-5 grid gap-4 rounded-lg border border-border p-4 text-sm md:grid-cols-3"
      >
        <div>
          <div class="mb-2 text-muted-foreground">商品实付</div>
          <span class="font-semibold tabular-nums"
            >¥{{ fenToYuan(detail.order.paidGoodsAmountFen) }}</span
          >
        </div>
        <div>
          <div class="mb-2 text-muted-foreground">运费</div>
          <span class="tabular-nums"
            >¥{{ fenToYuan(detail.order.shippingAmountFen) }}</span
          >
        </div>
        <div>
          <div class="mb-2 text-muted-foreground">
            商户佣金（下单比例 {{ detail.order.commissionRateBps / 100 }}%）
          </div>
          <span class="font-semibold tabular-nums text-primary"
            >¥{{ fenToYuan(detail.order.commissionAmountFen) }}</span
          >
        </div>
        <div>
          <div class="mb-2 text-muted-foreground">当前工厂</div>
          {{ detail.order.factoryName || "尚未分配" }}
        </div>
        <div>
          <div class="mb-2 text-muted-foreground">物流签收</div>
          {{
            detail.order.deliveredAt
              ? formatTimestamp(detail.order.deliveredAt)
              : "尚未签收"
          }}
        </div>
        <div>
          <div class="mb-2 text-muted-foreground">订单完成</div>
          {{
            detail.order.completedAt
              ? formatTimestamp(detail.order.completedAt)
              : "尚未确认完成"
          }}
        </div>
      </div>
      <div
        v-if="!merchant"
        class="mb-5 rounded-lg bg-muted/25 px-4 py-3 text-sm leading-6"
      >
        <span class="mr-3 font-medium">收件信息</span
        >{{ detail.order.receiver.name }} {{ detail.order.receiver.phone }}
        <div class="mt-1 text-muted-foreground">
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
        class="mb-5 whitespace-pre-wrap rounded-lg bg-muted/25 px-4 py-3 text-sm leading-6"
      >
        客户备注：{{ detail.order.remark }}
      </p>
      <Items table-title="成交明细"
        ><template #model="{ row }"
          ><span class="mr-2">#{{ row.modelId }}</span
          ><ghost-button
            v-if="!merchant && hasAccessByCodes(['l3dp:orders:read'])"
            :loading="downloading === row.id"
            @click="downloadModel(row)"
            >下载原件</ghost-button
          ></template
        ><template #spec="{ row }"
          ><div v-if="row.printSpec?.metrics?.dimensionsMm">
            {{ row.printSpec.metrics.dimensionsMm.join(" × ") }} mm
          </div>
          <div v-else class="text-muted-foreground">未记录尺寸</div>
          <div
            v-if="row.printSpec?.metrics?.volumeCm3"
            class="mt-1 text-xs text-muted-foreground"
          >
            体积 {{ row.printSpec.metrics.volumeCm3 }} cm³
          </div>
          <div
            v-if="row.printSpec?.metrics?.unitAssumed"
            class="mt-1 text-xs text-amber-600"
          >
            原文件未标明单位，按毫米解释
          </div></template
        ><template #material="{ row }"
          ><div>{{ row.material.name || `材料 #${row.materialId}` }}</div>
          <div class="mt-1 text-xs text-muted-foreground">
            {{ row.material.color || "" }}
          </div></template
        ></Items
      >
      <OrderShipment
        :key="`${detail.order.id}-${detail.order.deliveredAt}`"
        :order-id="detail.order.id"
        :order-status="detail.order.status"
        :merchant="merchant"
        @reload="changed"
      />
      <section class="mt-6">
        <h3 class="mb-5 font-semibold">订单进度记录</h3>
        <Timeline
          ><TimelineItem
            v-for="(item, index) in detail.events"
            :key="`${item.createdAt}-${index}`"
            ><div class="flex flex-wrap gap-3 text-sm">
              <span class="font-medium">{{
                eventTypes.find((option) => option.value === item.type)
                  ?.label || item.type
              }}</span
              ><time class="text-xs text-muted-foreground">{{
                formatTimestamp(item.createdAt)
              }}</time>
            </div>
            <p
              v-if="item.note"
              class="mb-0 mt-1 whitespace-pre-wrap text-sm text-muted-foreground"
            >
              {{ item.note }}
            </p></TimelineItem
          ></Timeline
        >
      </section>
    </template>
    <Review @saved="changed" /><Factory @saved="changed" />
  </Modal>
</template>
