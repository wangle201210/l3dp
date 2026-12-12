<script setup lang="ts">
import "../dialog.css";
import type { Statement, StatementItem } from "../finance-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import { statementDetail } from "../finance-client";
import { createPagerConfig } from "../use-grid-layout";

const statement = ref<Statement | null>(null);
const merchant = ref(false);
const id = ref(0);
let generation = 0;
const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      { field: "orderNo", title: "订单号", minWidth: 230, align: "left" },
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
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "commissionRateBps",
        title: "下单分成比例",
        align: "right",
        width: 140,
        formatter: ({ cellValue }: { cellValue: number }) =>
          `${cellValue / 100}%`,
      },
      {
        field: "commissionAmountFen",
        title: "佣金（元）",
        width: 150,
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
    ],
    height: 330,
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "orderId", height: 48 },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          if (!id.value) return { items: [] as StatementItem[], total: 0 };
          const current = generation;
          const result = await statementDetail(
            merchant.value,
            id.value,
            page.currentPage,
            page.pageSize,
          );
          if (current !== generation || result.statement.id !== id.value)
            return { items: [], total: 0 };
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
  onOpenChange: (open: boolean) => {
    generation++;
    if (!open) {
      id.value = 0;
      statement.value = null;
      return;
    }
    const data = detailApi.getData<{
      statement: Statement;
      merchant: boolean;
    }>();
    statement.value = data?.statement ?? null;
    merchant.value = data?.merchant ?? false;
    id.value = statement.value?.id ?? 0;
  },
  onOpened: async () => {
    // The grid is mounted after the modal opens; reset pagination for each statement.
    if (id.value) await gridApi.reload();
  },
});
</script>

<template>
  <Modal
    class="l3dp-dialog w-[980px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-settlement-detail"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <template v-if="statement">
      <div class="mb-5">
        <div class="l3dp-dialog-kicker mb-1">商户周结</div>
        <h2 class="l3dp-dialog-record m-0 text-lg font-semibold leading-7">
          {{ statement.settlementNo }}
        </h2>
        <div class="mt-2 text-xs text-muted-foreground">
          {{ statement.periodStart }} 至 {{ statement.periodEnd }}（不含结束日）
        </div>
      </div>
      <div class="l3dp-dialog-summary mb-5 grid gap-5 sm:grid-cols-3">
        <div>
          <div class="l3dp-dialog-kicker">佣金合计</div>
          <div
            class="mt-1 text-[28px] font-semibold leading-9 tabular-nums text-primary"
          >
            ¥{{ fenToYuan(statement.commissionAmountFen) }}
          </div>
        </div>
        <div class="sm:border-l sm:border-primary/10 sm:pl-6">
          <div class="l3dp-dialog-kicker">商品实付合计</div>
          <div class="mt-2 text-lg font-semibold tabular-nums">
            ¥{{ fenToYuan(statement.paidGoodsAmountFen) }}
          </div>
        </div>
        <div class="sm:border-l sm:border-primary/10 sm:pl-6">
          <div class="l3dp-dialog-kicker">结算订单</div>
          <div class="mt-2 text-lg font-semibold tabular-nums">
            {{ statement.orderCount }}
            <span class="ml-1 text-xs font-normal text-muted-foreground"
              >笔订单</span
            >
          </div>
        </div>
      </div>
      <dl
        v-if="statement.paidAt || statement.paymentReference"
        class="l3dp-dialog-facts mb-5 rounded-[10px] border border-border px-5 py-4"
      >
        <div v-if="statement.paidAt">
          <dt>打款时间</dt>
          <dd>{{ formatTimestamp(statement.paidAt) }}</dd>
        </div>
        <div v-if="statement.paymentReference">
          <dt>打款凭证</dt>
          <dd class="l3dp-dialog-record">{{ statement.paymentReference }}</dd>
        </div>
      </dl>
    </template>
    <div class="l3dp-dialog-section">
      <Grid v-if="id" :key="id" table-title="逐单佣金快照" />
    </div>
  </Modal>
</template>
