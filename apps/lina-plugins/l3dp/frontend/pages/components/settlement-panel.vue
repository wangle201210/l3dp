<script setup lang="ts">
import type { Statement } from "../finance-client";

import { onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { message, Popconfirm, Space } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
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
    columns: [
      { field: "settlementNo", title: "结算单号", minWidth: 230 },
      {
        field: "shopId",
        title: "商户编号",
        width: 100,
        visible: !props.merchant,
      },
      {
        field: "periodStart",
        title: "结算周期",
        minWidth: 230,
        slots: { default: "period" },
      },
      { field: "orderCount", title: "订单数", width: 95 },
      {
        field: "paidGoodsAmountFen",
        title: "商品实付（元）",
        width: 160,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "commissionAmountFen",
        title: "应付佣金（元）",
        width: 150,
        slots: { default: "commission" },
      },
      {
        field: "status",
        title: "状态",
        width: 110,
        slots: { default: "status" },
      },
      {
        field: "paidAt",
        title: "实际打款时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          cellValue ? formatTimestamp(cellValue) : "—",
      },
      {
        field: "action",
        title: "操作",
        width: 170,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: {},
    rowConfig: { keyField: "id" },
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
  <div class="min-h-[480px]" data-testid="l3dp-settlement-panel">
    <div
      class="mb-4 rounded-lg border border-primary/15 bg-primary/5 px-4 py-3 text-sm leading-6 text-muted-foreground"
    >
      每周日 24:00
      结算已完成、尚未结算的订单。分成按下单时的商品实付金额与比例计算；结算生成与实际打款分开。
    </div>
    <Grid
      class="h-[520px]"
      :table-title="merchant ? '本店结算与收益' : '商户周结单'"
    >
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
          ><IconifyIcon icon="lucide:plus" class="mr-1" />生成周结单</a-button
        ></template
      >
      <template #period="{ row }"
        ><div>{{ row.periodStart }} — {{ row.periodEnd }}</div>
        <div class="mt-1 text-xs text-muted-foreground">
          结束日不计入本周期
        </div></template
      >
      <template #commission="{ row }"
        ><span class="font-semibold tabular-nums text-primary"
          >¥{{ fenToYuan(row.commissionAmountFen) }}</span
        ></template
      >
      <template #status="{ row }"
        ><DictTag :dicts="statuses" :value="row.status" :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Space :size="0"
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
