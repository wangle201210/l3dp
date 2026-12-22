<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import { computed, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { useAccessStore, useUserStore } from "@vben/stores";
import { Space } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { useTenantStore } from "#/store/tenant";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan, listCustomers } from "../catalog-client";
import CustomerModels from "./customer-models.vue";
import CustomerAccount from "./customer-account.vue";

const { hasAccessByCodes } = useAccess();
const access = useAccessStore();
const tenant = useTenantStore();
const user = useUserStore();
// The host adds this wildcard to the built-in super administrator's access codes.
const canManageAccounts = computed(
  () =>
    !!access.accessToken &&
    !!user.userInfo?.userId &&
    tenant.isPlatform &&
    !tenant.isImpersonation &&
    hasAccessByCodes(["*:*:*"]),
);
const [Account, accountApi] = useVbenModal({
  connectedComponent: CustomerAccount,
});
const [Models, modelsApi] = useVbenModal({
  connectedComponent: CustomerModels,
});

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
    showOverflow: "tooltip",
    columns: [
      {
        field: "nickname",
        title: "客户 / 账号",
        minWidth: 180,
        slots: { default: "customer" },
      },
      {
        field: "paidGoodsAmountFen",
        title: "消费记录",
        align: "right",
        width: 170,
        slots: { default: "consumption" },
      },
      {
        field: "registeredAt",
        title: "确认注册",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          cellValue ? formatTimestamp(cellValue) : "尚未确认",
      },
      {
        field: "lastOrderAt",
        title: "最近下单",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          cellValue ? formatTimestamp(cellValue) : "尚未下单",
      },
      {
        field: "shopName",
        title: "永久归属商户",
        minWidth: 230,
        slots: { default: "shop" },
      },
      {
        field: "boundAt",
        title: "商户绑定时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          cellValue ? formatTimestamp(cellValue) : "—",
      },
      {
        field: "remark",
        title: "业务备注",
        minWidth: 220,
        showOverflow: "tooltip",
      },
      {
        field: "action",
        title: "操作",
        width: canManageAccounts.value ? 176 : 100,
        align: "center",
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
    <Grid class="l3dp-grid" :separator="false" grid-class="p-0" table-title=""
      ><template #customer="{ row }"
        ><div class="font-medium">{{ row.nickname || `客户 #${row.id}` }}</div>
        <div class="l3dp-cell-meta">
          账号 {{ row.hostUserId }} · 客户 #{{ row.id }}
        </div></template
      >
      <template #consumption="{ row }"
        ><div class="l3dp-money">¥{{ fenToYuan(row.paidGoodsAmountFen) }}</div>
        <div class="l3dp-cell-meta">
          {{ row.ordersCount }} 笔订单 · 商品实付累计
        </div></template
      >
      <template #shop="{ row }"
        ><span v-if="row.shopId" class="font-medium"
          >{{ row.shopName
          }}<span class="ml-2 text-xs text-muted-foreground"
            >#{{ row.shopId }}</span
          ></span
        ><span v-else class="text-muted-foreground">平台直客</span></template
      >
      <template #action="{ row }">
        <Space :size="8">
          <ghost-button @click="modelsApi.setData({ customer: row }).open()"
            >模型</ghost-button
          >
          <ghost-button
            v-if="canManageAccounts"
            :data-testid="`l3dp-customer-account-${row.id}`"
            @click="accountApi.setData({ customer: row }).open()"
            >账号绑定</ghost-button
          >
        </Space>
      </template>
    </Grid>
    <Models />
    <Account
      v-if="canManageAccounts"
      :key="user.userInfo?.userId"
      @reload="gridApi.query(gridApi.formApi.getLatestSubmissionValues())"
    />
  </div>
</template>
