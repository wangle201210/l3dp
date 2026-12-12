<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import { computed, onMounted, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import type { Ticket } from "../support-client";
import { listTickets } from "../support-client";
import TicketDetail from "./ticket-detail.vue";
const statuses = ref<Array<{ value: string; label: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const kinds = ref<Array<{ value: string; label: string }>>([]);
const [Detail, detailApi] = useVbenModal({ connectedComponent: TicketDetail });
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
        fieldName: "orderNo",
        label: "订单号",
        component: "Input",
        componentProps: { allowClear: true, maxlength: 40 },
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
        field: "orderNo",
        title: "订单号",
        align: "left",
        minWidth: 230,
        formatter: ({ cellValue }: { cellValue: string }) => cellValue || "—",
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
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void ticketsApi.grid.recalculate(true);
});
onMounted(async () => {
  [statuses.value, kinds.value] = await Promise.all([
    useDictStore().getDictOptionsAsync("l3dp_ticket_status"),
    useDictStore().getDictOptionsAsync("l3dp_ticket_kind"),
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
</script>
<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-support-panel">
    <Tickets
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
          :dicts="displayStatuses"
          :value="row.status"
          :fallback="row.status" /></template
      ><template #action="{ row }"
        ><ghost-button
          :data-testid="`l3dp-ticket-open-${row.id}`"
          @click="detail(row)"
          >详情</ghost-button
        ></template
      ></Tickets
    >
    <Detail @reload="ticketsApi.query()" />
  </div>
</template>
