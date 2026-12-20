<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import {
  computed,
  onActivated,
  onDeactivated,
  onMounted,
  ref,
  onBeforeUnmount,
} from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Badge, Button, Flex, Tag } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import type { Ticket } from "../support-client";
import { listTickets } from "../support-client";
import {
  latestUnreadTicket,
  observeSupportPage,
  refreshSupportAttention,
} from "../use-support-attention";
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
        ) => {
          stopObserving();
          return listTickets({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          });
        },
        querySuccess: observePage,
        queryError: observePage,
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
// Ignore late snapshots across queries, tab changes and panel disposal.
let returning = false;
let unsubscribe: (() => void) | undefined;
function stopObserving() {
  unsubscribe?.();
  unsubscribe = undefined;
}
function observePage() {
  if (returning || unsubscribe) return;
  unsubscribe = observeSupportPage(
    () => visibleRows().map((row) => row.id),
    applyPage,
  );
}
function visibleRows(): Ticket[] {
  return ticketsApi.grid.getTableData().fullData as Ticket[];
}
function leave() {
  returning = true;
  stopObserving();
}
onDeactivated(leave);
onBeforeUnmount(leave);
onActivated(() => {
  if (!returning) return;
  returning = false;
  void ticketsApi.query(ticketsApi.formApi.getLatestSubmissionValues());
});
// Only replace local grid data when its order changes, preserving VXE filters, page and loading state.
function applyPage(unread: Record<number, number>) {
  const rows = visibleRows();
  for (const row of rows) {
    if (row.unreadMessageId !== unread[row.id])
      row.unreadMessageId = unread[row.id];
  }
  reorder(rows);
}
function reorder(rows: Ticket[]) {
  const sorted = [...rows].sort(
    (a, b) =>
      (b.unreadMessageId || 0) - (a.unreadMessageId || 0) || b.id - a.id,
  );
  if (sorted.some((row, index) => row.id !== rows[index]?.id))
    void ticketsApi.grid.loadData(sorted);
}
function read(id: number, messageId: number) {
  const row: Pick<Ticket, "unreadMessageId"> | null =
    ticketsApi.grid.getRowById(id);
  if (row?.unreadMessageId && row.unreadMessageId <= messageId) {
    row.unreadMessageId = undefined;
    reorder(visibleRows());
  }
  refreshSupportAttention();
}
function detail(id: number) {
  detailApi.setData({ id });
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
      ><template #toolbar-tools>
        <Button
          v-if="latestUnreadTicket"
          type="link"
          @click="detail(latestUnreadTicket.ticketId)"
          >查看最新未读</Button
        >
      </template>
      <template #title="{ row }"
        ><div class="py-1">
          <Flex align="center" gap="small" class="font-medium">
            <Badge
              v-if="row.unreadMessageId"
              status="error"
              aria-label="有未读客户消息"
              :data-testid="`l3dp-ticket-unread-${row.id}`"
            />
            <span class="truncate">{{ row.title }}</span>
          </Flex>
          <div class="mt-1 text-xs text-muted-foreground">
            {{ row.ticketNo }}
          </div>
        </div></template
      ><template #kind="{ row }"
        ><Tag v-if="row.afterSaleType" color="blue">免费补印</Tag>
        <DictTag
          v-else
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
          @click="detail(row.id)"
          >详情</ghost-button
        ></template
      ></Tickets
    >
    <Detail @read="read" @reload="ticketsApi.query()" />
  </div>
</template>
