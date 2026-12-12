<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Statement } from "../finance-client";

import { computed, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { message, Popconfirm, Space } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import { confirmStatement, listStatements } from "../finance-client";
import SettlementDetail from "./settlement-detail.vue";
import SettlementGenerateModal from "./settlement-generate-modal.vue";
import SettlementPaymentModal from "./settlement-payment-modal.vue";

const props = defineProps<{ merchant: boolean }>();
const { hasAccessByCodes } = useAccess();
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const [Detail, detailApi] = useVbenModal({
  connectedComponent: SettlementDetail,
});
const [Generate, generateApi] = useVbenModal({
  connectedComponent: SettlementGenerateModal,
});
const [Payment, paymentApi] = useVbenModal({
  connectedComponent: SettlementPaymentModal,
});
const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      {
        field: "settlementNo",
        title: props.merchant ? "结算单 / 周期" : "结算单号",
        minWidth: props.merchant ? 250 : 210,
        slots: { default: "statement" },
      },
      {
        field: "shopId",
        title: "商户编号",
        align: "center",
        width: 100,
        visible: !props.merchant,
      },
      {
        field: "periodStart",
        title: "结算周期",
        minWidth: 190,
        visible: !props.merchant,
        slots: { default: "period" },
      },
      {
        field: "orderCount",
        title: "订单数",
        width: props.merchant ? 75 : 95,
        align: "right",
      },
      {
        field: "paidGoodsAmountFen",
        title: "商品实付（元）",
        visible: !props.merchant,
        width: 135,
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "commissionAmountFen",
        title: props.merchant ? "商户收益（元）" : "应付佣金（元）",
        width: props.merchant ? 145 : 135,
        className: "l3dp-commission-cell",
        align: "right",
        slots: { default: "commission" },
      },
      {
        field: "status",
        title: "状态",
        align: "center",
        width: props.merchant ? 95 : 110,
        className: "l3dp-settlement-state-cell",
        slots: { default: "status" },
      },
      {
        field: "paidAt",
        title: "实际打款时间",
        visible: !props.merchant,
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          cellValue ? formatTimestamp(cellValue) : "—",
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: props.merchant ? 130 : 160,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id", height: 64 },
    proxyConfig: {
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => listStatements(props.merchant, page.currentPage, page.pageSize),
      },
    },
    id: props.merchant
      ? "l3dp-shop-settlements-grid"
      : "l3dp-platform-settlements-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
onMounted(async () => {
  statuses.value = await useDictStore().getDictOptionsAsync(
    "l3dp_settlement_status",
  );
});
function detail(row: Statement) {
  detailApi.setData({ statement: row, merchant: props.merchant });
  detailApi.open();
}
function pay(row: Statement) {
  paymentApi.setData({ statement: row });
  paymentApi.open();
}
async function confirm(row: Statement) {
  await confirmStatement(row.id);
  message.success("结算单已确认");
  await gridApi.query();
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-settlement-panel">
    <Grid class="l3dp-grid" :separator="false" grid-class="p-0" table-title="">
      <template #toolbar-tools
        ><a-button
          v-if="
            !merchant &&
            hasAccessByCodes(['l3dp:finance:write']) &&
            hasAccessByCodes(['l3dp:shops:read'])
          "
          type="primary"
          data-testid="l3dp-generate-settlement"
          @click="generateApi.open()"
          ><template #icon
            ><IconifyIcon :inline="true" icon="lucide:plus" /></template
          >生成周结单</a-button
        ></template
      >
      <template #statement="{ row }"
        ><div class="l3dp-record-code">{{ row.settlementNo }}</div>
        <div v-if="merchant" class="l3dp-cell-meta">
          {{ row.periodStart }} — {{ row.periodEnd }}（不含结束日）
        </div></template
      >
      <template #period="{ row }"
        ><div>{{ row.periodStart }} — {{ row.periodEnd }}</div>
        <div class="l3dp-cell-meta">结束日不计入本周期</div></template
      >
      <template #commission="{ row }"
        ><span class="font-semibold tabular-nums text-primary"
          >¥{{ fenToYuan(row.commissionAmountFen) }}</span
        >
        <div v-if="merchant" class="l3dp-cell-meta">
          商品实付 ¥{{ fenToYuan(row.paidGoodsAmountFen) }}
        </div></template
      >
      <template #status="{ row }"
        ><DictTag :dicts="displayStatuses" :value="row.status" :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Space :size="8"
          ><ghost-button
            :data-testid="`l3dp-settlement-detail-${row.id}`"
            @click="detail(row)"
            >明细</ghost-button
          ><Popconfirm
            v-if="merchant && row.status === 'generated'"
            title="确认已核对本结算单的订单和佣金？"
            @confirm="confirm(row)"
            ><ghost-button :data-testid="`l3dp-settlement-confirm-${row.id}`"
              >确认</ghost-button
            ></Popconfirm
          ><ghost-button
            v-if="
              !merchant &&
              row.status !== 'paid' &&
              hasAccessByCodes(['l3dp:finance:pay'])
            "
            :data-testid="`l3dp-settlement-pay-${row.id}`"
            @click="pay(row)"
            >记录打款</ghost-button
          ></Space
        ></template
      >
    </Grid>
    <Detail />
    <Generate
      v-if="
        !merchant &&
        hasAccessByCodes(['l3dp:finance:write']) &&
        hasAccessByCodes(['l3dp:shops:read'])
      "
      @reload="gridApi.query()"
    />
    <Payment
      v-if="!merchant && hasAccessByCodes(['l3dp:finance:pay'])"
      @reload="gridApi.query()"
    />
  </div>
</template>
