<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Order, OrderQuery } from "../order-client";

import {
  computed,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
  watch,
} from "vue";
import { useRoute } from "vue-router";
import { useAccess } from "@vben/access";
import { Badge, Button, Flex, Typography, message } from "ant-design-vue";
import { downloadBlob } from "#/utils/download";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { expectedShipmentText } from "../../shared/expected-shipment";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan, listFactories } from "../catalog-client";
import { listOrders, exportOrders } from "../order-client";
import OrderDetail from "./order-detail.vue";
import {
  observeOrderAttention,
  refreshOrderAttention,
} from "../use-order-attention";

const props = defineProps<{ merchant: boolean }>();
const route = useRoute();
const initialized = ref(false);
const { hasAccessByCodes } = useAccess();
const statusCounts = ref<
  Array<{ status: string; count: number; hasUnread: boolean }>
>([]);
const filteredUnread = computed(() =>
  statusCounts.value.some((bucket) => bucket.hasUnread),
);
const filteredTotal = ref(0);
const selectedStatus = ref("");
const quickStatuses = computed(() =>
  statusCounts.value
    .filter(
      (bucket) =>
        bucket.status === "expired" ||
        bucket.count > 0 ||
        bucket.status === selectedStatus.value,
    )
    .map((bucket) => ({
      ...bucket,
      label:
        bucket.status === "expired"
          ? "失效订单"
          : statuses.value.find((x) => x.value === bucket.status)?.label ||
            bucket.status,
    })),
);
const exporting = ref(false);
const loaded = ref(false);
const pageActive = ref(true);
const detailVisible = ref(false);
const queryRunning = ref(false);
const filtering = ref(false);
let appliedFilters: OrderQuery = {};
let queuedFilters: Record<string, unknown> | undefined;
let reloadingFilters = false;
let queuedReadRefresh = false;
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const [Detail, detailApi] = useVbenModal({
  connectedComponent: OrderDetail,
  onOpenChange: (open: boolean) => {
    detailVisible.value = open;
  },
});
const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
    handleSubmit: submitFilters,
    handleReset: async () => {
      await gridApi.formApi.resetForm();
      await submitFilters();
    },
    schema: [
      {
        fieldName: "keyword",
        label: "订单号",
        component: "Input",
        componentProps: { placeholder: "搜索订单号", allowClear: true },
      },
      {
        fieldName: "status",
        label: "订单状态",
        component: "Select",
        componentProps: { options: [], allowClear: true },
      },
      {
        fieldName: "createdRange",
        label: "下单日期",
        component: "RangePicker",
        componentProps: {
          valueFormat: "YYYY-MM-DD",
          allowClear: true,
          class: "w-full",
        },
      },
      ...(!props.merchant && hasAccessByCodes(["l3dp:factories:read"])
        ? [
            {
              fieldName: "factoryId",
              label: "承接工厂",
              component: "ApiSelect" as const,
              componentProps: {
                api: listFactories,
                params: { page: 1, pageSize: 100 },
                resultField: "items",
                labelField: "name",
                valueField: "id",
                showSearch: true,
                allowClear: true,
                optionFilterProp: "label",
                placeholder: "选择工厂",
              },
            },
          ]
        : []),
      {
        fieldName: "customerId",
        label: "客户ID",
        component: "InputNumber",
        componentProps: {
          min: 1,
          precision: 0,
          placeholder: "输入客户编号",
          class: "w-full",
        },
      },
      {
        fieldName: "processCodes",
        label: "成交工艺",
        component: "Select",
        componentProps: {
          mode: "multiple",
          options: [],
          allowClear: true,
          maxTagCount: 2,
          placeholder: "选择工艺",
        },
      },
    ],
    commonConfig: { labelWidth: 72 },
    showCollapseButton: true,
    collapsed: true,
    collapsedRows: 1,
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-3",
  },
  gridOptions: {
    align: "left",
    cellConfig: { verticalAlign: "center" },
    showOverflow: "tooltip",
    columns: [
      {
        field: "orderNo",
        title: "订单 / 下单时间",
        minWidth: props.merchant ? 210 : 245,
        slots: { default: "order" },
      },
      {
        field: "shopName",
        title: "下单用户 / 归属商户",
        minWidth: 140,
        visible: !props.merchant,
        slots: { default: "customerShop" },
      },
      {
        field: "status",
        title: "订单状态",
        align: "center",
        width: 186,
        slots: { default: "status" },
      },
      {
        field: "totalAmountFen",
        title: "订单金额（元）",
        width: props.merchant ? 140 : 165,
        align: "right",
        slots: { default: "amount" },
      },
      {
        field: "commissionAmountFen",
        title: "商户佣金（元）",
        width: props.merchant ? 115 : 130,
        align: "right",
        className: "l3dp-commission-cell",
        visible: props.merchant,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "materialNames",
        title: "成交生产摘要",
        minWidth: 200,
        visible: !props.merchant,
        slots: { default: "production" },
      },
      {
        field: "factoryName",
        title: "当前工厂",
        minWidth: 130,
        visible: !props.merchant,
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: 80,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id", height: 80 },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          values = {},
        ) => {
          const filters = orderFilters(values);
          queryRunning.value = true;
          loaded.value = false;
          try {
            const result = await listOrders(props.merchant, {
              page: page.currentPage,
              pageSize: page.pageSize,
              ...filters,
            });
            appliedFilters = filters;
            selectedStatus.value = filters.status || "";
            loaded.value = true;
            statusCounts.value = result.statusCounts;
            filteredTotal.value = result.filteredTotal;
            return result;
          } finally {
            queryRunning.value = false;
          }
        },
        // VXE ignores reload while loading. Resume the last submitted filters only after its current commit has ended.
        querySuccess: () => {
          refreshOrderAttention(props.merchant);
          void finishQuery();
        },
        queryError: () => {
          void finishQuery();
        },
      },
    },
    id: props.merchant ? "l3dp-shop-orders-grid" : "l3dp-platform-orders-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
let stopObserving: (() => boolean) | undefined;
function observeVisiblePage() {
  if (stopObserving) return;
  stopObserving = observeOrderAttention(props.merchant, () => {
    void refreshIdlePage().catch(() => {
      // A failed navigation refresh preserves the current data and any unfinished form edits.
    });
  });
}
function stopObservingPage() {
  stopObserving?.();
  stopObserving = undefined;
}
onMounted(observeVisiblePage);
onActivated(() => {
  pageActive.value = true;
  observeVisiblePage();
});
onDeactivated(() => {
  pageActive.value = false;
  stopObservingPage();
});
onBeforeUnmount(stopObservingPage);
onMounted(async () => {
  const dict = useDictStore();
  const [states, processes] = await Promise.all([
    dict.getDictOptionsAsync("l3dp_order_status"),
    dict.getDictOptionsAsync("l3dp_print_process"),
  ]);
  statuses.value = states;
  processOptions.value = processes;
  gridApi.formApi.updateSchema([
    { fieldName: "processCodes", componentProps: { options: processes } },
    {
      fieldName: "status",
      componentProps: { options: statuses.value, allowClear: true },
    },
  ]);
  await importRouteFilters();
  initialized.value = true;
});
watch(
  () => [route.query.status, route.query.keyword],
  async () => {
    if (initialized.value) await importRouteFilters();
  },
);
// Dashboard links can prefill only a known status and bounded order keyword; authorization remains server-owned.
async function importRouteFilters() {
  const status =
    typeof route.query.status === "string" &&
    statuses.value.some((x) => x.value === route.query.status)
      ? route.query.status
      : null;
  const keyword =
    typeof route.query.keyword === "string" && route.query.keyword.length <= 128
      ? route.query.keyword
      : "";
  await gridApi.formApi.setFieldValue("status", status);
  await gridApi.formApi.setFieldValue("keyword", keyword);
  await submitFilters();
}
function orderFilters(values: Record<string, unknown>): OrderQuery {
  const range = values.createdRange as string[] | undefined;
  let createdFrom: number | undefined, createdTo: number | undefined;
  if (range?.length === 2) {
    const from = new Date(`${range[0]}T00:00:00`);
    const end = new Date(`${range[1]}T00:00:00`);
    end.setDate(end.getDate() + 1);
    if (Number.isFinite(from.getTime()) && Number.isFinite(end.getTime())) {
      createdFrom = from.getTime();
      createdTo = end.getTime();
    }
  }
  return {
    keyword: (values.keyword as string) || undefined,
    status: (values.status as string) || undefined,
    customerId: (values.customerId as number) || undefined,
    factoryId: (values.factoryId as number) || undefined,
    processCodes: (values.processCodes as string[]) || undefined,
    createdFrom,
    createdTo,
  };
}
async function shortcut(status: string) {
  // Vben's setValues skips nullish values; the field setter explicitly clears a Select.
  await gridApi.formApi.setFieldValue("status", status || null);
  await submitFilters();
}
// Vben merges the latest submitted values after custom query parameters, so keep both sources synchronized.
async function submitFilters() {
  const values = await gridApi.formApi.getValues();
  queuedFilters = values;
  filtering.value = true;
  await drainFilters();
}
async function drainFilters(): Promise<void> {
  if (reloadingFilters || queryRunning.value) return;
  reloadingFilters = true;
  try {
    while (queuedFilters) {
      const values = queuedFilters;
      queuedFilters = undefined;
      gridApi.formApi.setLatestSubmissionValues(values);
      await gridApi.reload(values);
    }
  } finally {
    reloadingFilters = false;
    filtering.value = !!queuedFilters;
  }
}
async function finishQuery() {
  await drainFilters();
  if (queuedReadRefresh && !queryRunning.value && !filtering.value) {
    queuedReadRefresh = false;
    await readAcknowledged();
  }
}
async function exportCurrent() {
  if (!loaded.value || queryRunning.value || filtering.value) return;
  exporting.value = true;
  try {
    const file = await exportOrders(appliedFilters);
    downloadBlob(file.data, file.filename);
  } catch {
    message.error("订单导出未完成，请检查权限或缩小筛选范围（最多10000条）");
  } finally {
    exporting.value = false;
  }
}
function processLabel(code: string) {
  return processOptions.value.find((x) => x.value === code)?.label || code;
}
const processOptions = ref<Array<{ label: string; value: string }>>([]);
function detail(row: Order) {
  detailApi.setData({ id: row.id, merchant: props.merchant });
  detailApi.open();
}
async function readAcknowledged() {
  if (queryRunning.value || filtering.value) {
    queuedReadRefresh = true;
    return;
  }
  // Read acknowledgements retain the currently submitted filters/page; query success also refreshes the shared dots.
  await gridApi.query(gridApi.formApi.getLatestSubmissionValues());
}
// Returning to a page/tab drives this bounded current-page query, including when its unread boolean stays true.
// Do not apply unsubmitted form values, reset pagination, or replace data underneath an active detail/filter interaction.
async function refreshIdlePage() {
  if (
    !pageActive.value ||
    document.hidden ||
    !initialized.value ||
    !loaded.value ||
    queryRunning.value ||
    filtering.value ||
    exporting.value ||
    detailVisible.value
  )
    return;
  const values = await gridApi.formApi.getValues();
  if (
    JSON.stringify(orderFilters(values)) !== JSON.stringify(appliedFilters) ||
    document.activeElement?.closest(".vxe-grid--form-wrapper")
  )
    return;
  if (
    !pageActive.value ||
    document.hidden ||
    queryRunning.value ||
    filtering.value ||
    detailVisible.value
  )
    return;
  await gridApi.query(gridApi.formApi.getLatestSubmissionValues());
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-order-panel">
    <div class="l3dp-status-filters" data-testid="l3dp-order-status-shortcuts">
      <Button
        size="small"
        :type="!selectedStatus ? 'primary' : 'text'"
        :aria-pressed="!selectedStatus"
        @click="shortcut('')"
        ><Badge :dot="filteredUnread" :offset="[6, 0]">
          <span
            :aria-label="
              filteredUnread ? '全部订单，有未读客户动态' : '全部订单'
            "
            >全部 {{ filteredTotal }}</span
          >
        </Badge></Button
      >
      <Button
        v-for="bucket in quickStatuses"
        :key="bucket.status"
        size="small"
        :type="selectedStatus === bucket.status ? 'primary' : 'text'"
        :aria-pressed="selectedStatus === bucket.status"
        :data-testid="`l3dp-order-state-${bucket.status}`"
        @click="shortcut(bucket.status)"
        ><Badge :dot="bucket.hasUnread" :offset="[6, 0]">
          <span
            :aria-label="
              bucket.hasUnread ? `${bucket.label}，有未读客户动态` : undefined
            "
            >{{ bucket.label }} {{ bucket.count }}</span
          ></Badge
        ></Button
      >
    </div>
    <Grid
      class="l3dp-grid l3dp-order-grid"
      :separator="false"
      grid-class="p-0"
      table-title=""
    >
      <template #toolbar-tools>
        <Button
          v-if="!merchant && hasAccessByCodes(['l3dp:orders:export'])"
          :loading="exporting"
          :disabled="!loaded || queryRunning || filtering"
          data-testid="l3dp-order-export"
          @click="exportCurrent"
          >导出筛选订单</Button
        >
      </template>
      <template #customerShop="{ row }">
        <div class="truncate" :title="row.customerUsername">
          {{ row.customerUsername || `客户 #${row.customerId}` }}
        </div>
        <div class="l3dp-cell-meta truncate" :title="row.shopName">
          {{ row.shopName || "平台直客" }}
        </div>
      </template>
      <template #production="{ row }">
        <div>{{ row.materialNames?.join(" / ") || "未记录材料" }}</div>
        <div class="l3dp-cell-meta">
          {{ row.processCodes?.map(processLabel).join(" / ") || "未记录工艺" }}
        </div>
      </template>
      <template #order="{ row }"
        ><Flex
          align="center"
          gap="small"
          class="l3dp-record-code font-medium"
          data-testid="l3dp-order-number"
        >
          <Badge
            v-if="row.hasUnread"
            status="error"
            :aria-label="`订单${row.orderNo}，有未读客户动态`"
          />
          <Typography.Text
            class="min-w-0 flex-1"
            :content="row.orderNo"
            :ellipsis="{ tooltip: row.orderNo }"
          />
        </Flex>
        <div class="l3dp-cell-meta">
          {{ formatTimestamp(row.createdAt) }}
        </div>
        <div class="l3dp-cell-meta" data-testid="l3dp-order-line-summary">
          {{ row.itemCount }} 项 · {{ row.quantity }} 件 · 预计
          {{ row.estimatedWeightG }} g
        </div></template
      >
      <template #amount="{ row }"
        ><div class="l3dp-money">¥{{ fenToYuan(row.totalAmountFen) }}</div>
        <div v-if="row.painting" class="l3dp-cell-meta">
          {{
            row.paintingAmountFen > 0
              ? `含上色费 ¥${fenToYuan(row.paintingAmountFen)}`
              : "未含上色费"
          }}
        </div>
      </template>
      <template #status="{ row }"
        ><DictTag
          :dicts="displayStatuses"
          :value="row.status"
          :fallback="row.status"
        />
        <div
          v-if="expectedShipmentText(row)"
          class="l3dp-cell-meta truncate"
          :title="expectedShipmentText(row)"
          :data-testid="`l3dp-expected-ship-${row.id}`"
        >
          {{ expectedShipmentText(row) }}
        </div>
      </template>
      <template #action="{ row }"
        ><ghost-button
          :data-testid="`l3dp-order-open-${row.id}`"
          @click="detail(row)"
          >详情</ghost-button
        ></template
      ></Grid
    ><Detail @reload="readAcknowledged" @read="readAcknowledged" />
  </div>
</template>
