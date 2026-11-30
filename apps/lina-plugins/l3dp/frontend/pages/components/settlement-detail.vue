<script setup lang="ts">
import type { Statement, StatementItem } from "../finance-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import { statementDetail } from "../finance-client";

const statement = ref<Statement | null>(null);
const merchant = ref(false);
const id = ref(0);
const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    columns: [
      { field: "orderId", title: "订单编号", width: 130 },
      {
        field: "completedAt",
        title: "订单完成时间",
        minWidth: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "paidGoodsAmountFen",
        title: "商品实付（元）",
        width: 160,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "commissionRateBps",
        title: "下单分成比例",
        width: 140,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `${cellValue / 100}%`,
      },
      {
        field: "commissionAmountFen",
        title: "佣金（元）",
        width: 150,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
    ],
    height: 330,
    pagerConfig: {},
    rowConfig: { keyField: "orderId" },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          if (!id.value) return { items: [] as StatementItem[], total: 0 };
          const result = await statementDetail(
            merchant.value,
            id.value,
            page.currentPage,
            page.pageSize,
          );
          statement.value = result.statement;
          return { items: result.items, total: result.total };
        },
      },
    },
    id: "l3dp-settlement-detail-grid",
  },
});
const [Modal, detailApi] = useVbenModal({
  title: "结算单明细",
  showConfirmButton: false,
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const data = detailApi.getData<{
      statement: Statement;
      merchant: boolean;
    }>();
    statement.value = data?.statement ?? null;
    merchant.value = data?.merchant ?? false;
    id.value = statement.value?.id ?? 0;
    await gridApi.query();
  },
});
</script>

<template>
  <Modal
    class="w-[950px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-settlement-detail"
  >
    <div
      v-if="statement"
      class="mb-5 rounded-lg border border-border bg-muted/25 p-4"
    >
      <div class="flex flex-wrap justify-between gap-3">
        <div>
          <div class="font-semibold">{{ statement.settlementNo }}</div>
          <div class="mt-1 text-sm text-muted-foreground">
            {{ statement.periodStart }} 至
            {{ statement.periodEnd }}（不含结束日）
          </div>
        </div>
        <div class="text-right">
          <div class="text-xs text-muted-foreground">佣金合计</div>
          <div class="mt-1 text-2xl font-semibold tabular-nums text-primary">
            ¥{{ fenToYuan(statement.commissionAmountFen) }}
          </div>
        </div>
      </div>
      <div
        class="mt-4 flex flex-wrap gap-x-8 gap-y-2 text-sm text-muted-foreground"
      >
        <span>{{ statement.orderCount }} 笔订单</span
        ><span>商品实付合计 ¥{{ fenToYuan(statement.paidGoodsAmountFen) }}</span
        ><span v-if="statement.paidAt"
          >打款时间 {{ formatTimestamp(statement.paidAt) }}</span
        ><span v-if="statement.paymentReference"
          >凭证 {{ statement.paymentReference }}</span
        >
      </div>
    </div>
    <Grid table-title="逐单佣金快照" />
  </Modal>
</template>
