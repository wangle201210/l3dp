<script setup lang="ts">
import { useGridLayout } from "../use-grid-layout";
import { ref } from "vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { formatTimestamp } from "#/utils/time";
import { listCustomers } from "../catalog-client";

const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "keyword",
        label: "客户账号ID",
        component: "Input",
        componentProps: { placeholder: "搜索客户账号ID", allowClear: true },
      },
    ],
    commonConfig: { labelWidth: 88 },
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-3",
  },
  gridOptions: {
    align: "left",
    border: false,
    showOverflow: "tooltip",
    columns: [
      { field: "id", title: "客户编号", width: 120 },
      { field: "hostUserId", title: "账号ID", width: 140 },
      {
        field: "shopName",
        title: "永久归属商户",
        minWidth: 230,
        slots: { default: "shop" },
      },
      {
        field: "boundAt",
        title: "首次绑定时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          cellValue ? formatTimestamp(cellValue) : "—",
      },
      {
        field: "remark",
        title: "业务备注",
        minWidth: 220,
        showOverflow: "ellipsis",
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
          listCustomers({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-customer-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-customer-panel">
    <div class="l3dp-policy">
      客户首次扫码后永久归属该商户，重复扫码不会改变归属。未绑定客户按平台直客展示。
    </div>
    <Grid
      class="l3dp-grid h-[520px]"
      :separator="false"
      grid-class="p-0"
      table-title="客户与商户归属"
      ><template #shop="{ row }"
        ><span v-if="row.shopId" class="font-medium"
          >{{ row.shopName
          }}<span class="ml-2 text-xs text-muted-foreground"
            >#{{ row.shopId }}</span
          ></span
        ><span v-else class="text-muted-foreground">平台直客</span></template
      ></Grid
    >
  </div>
</template>
