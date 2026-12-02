<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Review, Ticket } from "../support-client";

import { nextTick, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Tabs, TabPane } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { listReviews, listTickets } from "../support-client";
import TicketDetail from "./ticket-detail.vue";
import ReviewModal from "./review-modal.vue";

const active = ref("tickets");
const { hasAccessByCodes } = useAccess();
const statuses = ref<Array<{ value: string; label: string }>>([]);
const kinds = ref<Array<{ value: string; label: string }>>([]);
const visibility = ref<Array<{ value: string; label: string }>>([]);
const [Detail, detailApi] = useVbenModal({ connectedComponent: TicketDetail });
const [ReviewEditor, reviewApi] = useVbenModal({
  connectedComponent: ReviewModal,
});
const [Tickets, ticketsApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "keyword",
        label: "问题标题",
        component: "Input",
        componentProps: { allowClear: true },
      },
      {
        fieldName: "status",
        label: "处理状态",
        component: "Select",
        componentProps: { options: [], allowClear: true },
      },
      {
        fieldName: "kind",
        label: "工单类型",
        component: "Select",
        componentProps: { options: [], allowClear: true },
      },
      {
        fieldName: "orderId",
        label: "订单编号",
        component: "InputNumber",
        componentProps: { min: 1, precision: 0 },
      },
    ],
    commonConfig: { labelWidth: 72 },
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-4",
  },
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      {
        field: "title",
        title: "问题 / 工单号",
        minWidth: 270,
        slots: { default: "title" },
      },
      {
        field: "kind",
        title: "类型",
        width: 100,
        align: "center",
        slots: { default: "kind" },
      },
      { field: "customerId", title: "客户", width: 95, align: "center" },
      {
        field: "orderId",
        title: "订单编号",
        align: "center",
        width: 110,
        formatter: ({ cellValue }: { cellValue: number }) => cellValue || "—",
      },
      {
        field: "status",
        title: "状态",
        align: "center",
        width: 110,
        slots: { default: "status" },
      },
      { field: "assignedTo", title: "处理账号ID", width: 130, align: "center" },
      {
        field: "updatedAt",
        title: "最近更新",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: 95,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id", height: 64 },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          values = {},
        ) =>
          listTickets({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-service-ticket-grid",
  },
});
const [Reviews, reviewsApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "orderId",
        label: "订单编号",
        component: "InputNumber",
        componentProps: { min: 1, precision: 0 },
      },
      {
        fieldName: "customerId",
        label: "客户编号",
        component: "InputNumber",
        componentProps: { min: 1, precision: 0 },
      },
      {
        fieldName: "visibility",
        label: "展示状态",
        component: "Select",
        componentProps: { options: [], allowClear: true },
      },
    ],
    commonConfig: { labelWidth: 72 },
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-3",
  },
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      { field: "orderId", title: "订单编号", width: 120, align: "center" },
      { field: "customerId", title: "客户", width: 95, align: "center" },
      {
        field: "score",
        title: "评分",
        align: "right",
        width: 95,
        formatter: ({ cellValue }: { cellValue: number }) => `${cellValue} / 5`,
      },
      {
        field: "content",
        title: "客户评价",
        minWidth: 250,
        showOverflow: "tooltip",
      },
      {
        field: "reply",
        title: "平台回复",
        minWidth: 220,
        showOverflow: "tooltip",
      },
      {
        field: "visibility",
        title: "展示状态",
        align: "center",
        width: 120,
        slots: { default: "visibility" },
      },
      {
        field: "createdAt",
        title: "评价时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: 100,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id", height: 64 },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          values = {},
        ) =>
          listReviews({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-order-review-grid",
  },
});
const panel = ref<HTMLElement>();
const refreshLayout = useGridLayout(panel, () => {
  const api = active.value === "reviews" ? reviewsApi : ticketsApi;
  void api.grid.recalculate(true);
});
onMounted(async () => {
  [statuses.value, kinds.value, visibility.value] = await Promise.all([
    useDictStore().getDictOptionsAsync("l3dp_ticket_status"),
    useDictStore().getDictOptionsAsync("l3dp_ticket_kind"),
    useDictStore().getDictOptionsAsync("l3dp_review_visibility"),
  ]);
  ticketsApi.formApi.updateSchema([
    {
      fieldName: "status",
      componentProps: { options: statuses.value, allowClear: true },
    },
    {
      fieldName: "kind",
      componentProps: { options: kinds.value, allowClear: true },
    },
  ]);
});
function detail(row: Ticket) {
  detailApi.setData({ id: row.id });
  detailApi.open();
}
function editReview(row: Review) {
  reviewApi.setData({ review: row });
  reviewApi.open();
}
async function tabChanged(key: string | number) {
  if (key === "reviews") {
    await nextTick();
    await reviewsApi.formApi.updateSchema([
      {
        fieldName: "visibility",
        componentProps: { options: visibility.value, allowClear: true },
      },
    ]);
    await reviewsApi.query();
    await refreshLayout();
  }
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-support-panel">
    <Tabs
      v-model:active-key="active"
      class="l3dp-fill-tabs"
      @change="tabChanged"
    >
      <TabPane key="tickets" tab="客服与售后"
        ><Tickets
          class="l3dp-grid"
          :separator="false"
          grid-class="p-0"
          table-title=""
          ><template #title="{ row }"
            ><div class="py-1">
              <div class="font-medium">{{ row.title }}</div>
              <div class="mt-1 text-xs text-muted-foreground">
                {{ row.ticketNo }}
              </div>
            </div></template
          ><template #kind="{ row }"
            ><DictTag
              :dicts="kinds"
              :value="row.kind"
              :fallback="row.kind" /></template
          ><template #status="{ row }"
            ><DictTag
              :dicts="statuses"
              :value="row.status"
              :fallback="row.status" /></template
          ><template #action="{ row }"
            ><ghost-button
              :data-testid="`l3dp-ticket-open-${row.id}`"
              @click="detail(row)"
              >详情</ghost-button
            ></template
          ></Tickets
        ></TabPane
      >
      <TabPane key="reviews" tab="订单评价"
        ><Reviews
          class="l3dp-grid"
          :separator="false"
          grid-class="p-0"
          table-title=""
          ><template #visibility="{ row }"
            ><DictTag
              :dicts="visibility"
              :value="row.visibility"
              :fallback="row.visibility" /></template
          ><template #action="{ row }"
            ><ghost-button
              v-if="hasAccessByCodes(['l3dp:support:write'])"
              :data-testid="`l3dp-review-edit-${row.id}`"
              @click="editReview(row)"
              >处理</ghost-button
            ><span v-else class="text-muted-foreground">只读</span></template
          ></Reviews
        ></TabPane
      >
    </Tabs>
    <Detail @reload="ticketsApi.query()" /><ReviewEditor
      v-if="hasAccessByCodes(['l3dp:support:write'])"
      @reload="reviewsApi.query()"
    />
  </div>
</template>
