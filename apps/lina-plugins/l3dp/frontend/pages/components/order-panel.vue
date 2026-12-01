<script setup lang="ts">
import { useGridLayout } from "../use-grid-layout";
import type { Order } from "../order-client";

import { onMounted, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import { listOrders } from "../order-client";
import OrderDetail from "./order-detail.vue";

const props = defineProps<{ merchant: boolean }>();
const statuses = ref<Array<{ label: string; value: string }>>([]);
const [Detail, detailApi] = useVbenModal({ connectedComponent: OrderDetail });
const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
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
    ],
    commonConfig: { labelWidth: 72 },
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-3",
  },
  gridOptions: {
    align: "left",
    border: false,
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
        title: "归属商户",
        minWidth: 140,
        visible: !props.merchant,
        formatter: ({ cellValue }: { cellValue: string }) =>
          cellValue || "平台直客",
      },
      {
        field: "status",
        title: "订单状态",
        width: props.merchant ? 90 : 110,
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
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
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
        width: 80,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: {},
    rowConfig: { keyField: "id" },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          values = {},
        ) =>
          listOrders(props.merchant, {
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: props.merchant ? "l3dp-shop-orders-grid" : "l3dp-platform-orders-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
onMounted(async () => {
  statuses.value =
    await useDictStore().getDictOptionsAsync("l3dp_order_status");
  gridApi.formApi.updateSchema([
    {
      fieldName: "status",
      componentProps: { options: statuses.value, allowClear: true },
    },
  ]);
});
function detail(row: Order) {
  detailApi.setData({ id: row.id, merchant: props.merchant });
  detailApi.open();
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-order-panel">
    <Grid
      class="l3dp-grid h-[520px]"
      :separator="false"
      grid-class="p-0"
      :table-title="merchant ? '本店客户订单' : '打印订单'"
    >
      <template #order="{ row }"
        ><div class="l3dp-record-code font-medium">{{ row.orderNo }}</div>
        <div class="l3dp-cell-meta">
          {{ formatTimestamp(row.createdAt) }}
        </div></template
      >
      <template #amount="{ row }"
        ><div class="l3dp-money">¥{{ fenToYuan(row.totalAmountFen) }}</div>
        <div class="l3dp-cell-meta">
          商品实付 ¥{{ fenToYuan(row.paidGoodsAmountFen) }}
        </div></template
      >
      <template #status="{ row }"
        ><DictTag
          :dicts="statuses"
          :value="row.status"
          :fallback="row.status" /></template
      ><template #action="{ row }"
        ><ghost-button
          :data-testid="`l3dp-order-open-${row.id}`"
          @click="detail(row)"
          >详情</ghost-button
        ></template
      ></Grid
    ><Detail @reload="gridApi.query()" />
  </div>
</template>
