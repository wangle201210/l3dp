<script setup lang="ts">
import type { EchartsUIType } from "@vben/plugins/echarts";
import type { OperatingSnapshot } from "../insight-client";
import { nextTick, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { useAccess } from "@vben/access";
import { IconifyIcon } from "@vben/icons";
import { EchartsUI, useEcharts } from "@vben/plugins/echarts";
import { Alert, Button, Empty, Skeleton } from "ant-design-vue";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import { getOperatingSnapshot } from "../insight-client";

const props = withDefaults(defineProps<{ merchant?: boolean }>(), {
  merchant: false,
});
const router = useRouter();
const { hasAccessByCodes } = useAccess();
const snapshot = ref<OperatingSnapshot>();
const loading = ref(true);
const failed = ref(false);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const processes = ref<Array<{ label: string; value: string }>>([]);
const trend = ref<EchartsUIType>();
const share = ref<EchartsUIType>();
const { renderEcharts: renderTrend } = useEcharts(trend);
const { renderEcharts: renderShare } = useEcharts(share);
const queues = [
  {
    key: "review",
    label: "待审核",
    status: "pending_review",
    icon: "lucide:scan-line",
  },
  {
    key: "production",
    label: "待生产",
    status: "pending_production",
    icon: "lucide:clipboard-list",
  },
  {
    key: "producing",
    label: "生产中",
    status: "producing",
    icon: "lucide:factory",
  },
  {
    key: "shipment",
    label: "待发货",
    status: "pending_shipment",
    icon: "lucide:package",
  },
  {
    key: "completion",
    label: "待确认完成",
    status: "shipped",
    icon: "lucide:truck",
  },
] as const;
function orders(status?: string, keyword?: string) {
  void router.push({
    path: props.merchant ? "/l3dp/shop" : "/l3dp/orders",
    query: { status, keyword },
  });
}
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    const [result, orderDict, processDict] = await Promise.all([
      getOperatingSnapshot(props.merchant),
      useDictStore().getDictOptionsAsync("l3dp_order_status"),
      useDictStore().getDictOptionsAsync("l3dp_print_process"),
    ]);
    snapshot.value = result;
    statuses.value = orderDict;
    processes.value = processDict;
    loading.value = false;
    await nextTick();
    await renderTrend({
      color: ["#3066f6", "#16a394"],
      tooltip: { trigger: "axis" },
      legend: { top: 0, right: 0, itemWidth: 12, itemHeight: 8 },
      grid: { left: 12, right: 16, bottom: 8, top: 52, containLabel: true },
      xAxis: {
        type: "category",
        data: result.daily.map((day) => day.date.slice(5)),
        axisTick: { show: false },
      },
      yAxis: [
        {
          type: "value",
          name: "订单数",
          minInterval: 1,
          splitLine: { lineStyle: { type: "dashed" } },
        },
        { type: "value", name: "收款（元）", splitLine: { show: false } },
      ],
      series: [
        {
          name: "订单数",
          type: "bar",
          barMaxWidth: 22,
          itemStyle: { borderRadius: [4, 4, 0, 0] },
          data: result.daily.map((day) => day.orderCount),
        },
        {
          name: "收款（元）",
          type: "line",
          smooth: true,
          yAxisIndex: 1,
          symbolSize: 6,
          data: result.daily.map((day) =>
            Number(fenToYuan(day.receivedAmountFen)),
          ),
        },
      ],
    });
    const shares = result.processes.map((item) => ({
      name:
        processes.value.find((option) => option.value === item.code)?.label ||
        item.code ||
        "未指定工艺",
      value: item.itemCount,
    }));
    if (result.otherProcessItems)
      shares.push({ name: "其他工艺", value: result.otherProcessItems });
    if (shares.length)
      await renderShare({
        color: ["#3066f6", "#16a394", "#e7a23b", "#9970d7"],
        tooltip: { trigger: "item", formatter: "{b}：{c} 条明细（{d}%）" },
        legend: { bottom: 0, type: "scroll" },
        series: [
          {
            type: "pie",
            radius: ["47%", "68%"],
            center: ["50%", "43%"],
            label: { show: false },
            data: shares,
            itemStyle: { borderRadius: 4 },
          },
        ],
      });
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
</script>

<template>
  <div class="p-4 sm:p-5" data-testid="l3dp-overview-panel">
    <Skeleton v-if="loading" active :paragraph="{ rows: 8 }" />
    <Alert
      v-else-if="failed"
      type="error"
      show-icon
      message="经营数据暂时无法读取"
      ><template #description
        ><Button size="small" @click="load">重新加载</Button></template
      ></Alert
    >
    <template v-else-if="snapshot">
      <div
        class="mb-5 flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground"
      >
        <span
          >北京时间自然日 · 更新于
          {{ formatTimestamp(snapshot.generatedAt) }}</span
        >
        <Button size="small" @click="load"
          ><IconifyIcon icon="lucide:refresh-cw" class="mr-1" />刷新数据</Button
        >
      </div>
      <div class="mb-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <section class="rounded-[10px] border border-border bg-muted/20 p-5">
          <div class="flex justify-between text-xs text-muted-foreground">
            今日订单<IconifyIcon icon="lucide:clipboard-list" />
          </div>
          <div
            class="mt-3 text-[28px] font-semibold tabular-nums"
            data-testid="l3dp-today-orders"
          >
            {{ snapshot.today.orderCount
            }}<span class="ml-2 text-xs font-normal text-muted-foreground"
              >单</span
            >
          </div>
          <div class="mt-2 text-xs text-muted-foreground">
            近7日 {{ snapshot.last7Days.orderCount }} 单
          </div>
        </section>
        <section
          class="rounded-[10px] border border-primary/15 bg-primary/5 p-5"
        >
          <div class="flex justify-between text-xs text-muted-foreground">
            今日收款<IconifyIcon icon="lucide:wallet" class="text-primary" />
          </div>
          <div
            class="mt-3 text-[28px] font-semibold tabular-nums text-primary"
            data-testid="l3dp-today-received"
          >
            ¥{{ fenToYuan(snapshot.today.receivedAmountFen) }}
          </div>
          <div class="mt-2 text-xs text-muted-foreground">
            成功收款流水 · 含运费
          </div>
        </section>
        <section class="rounded-[10px] border border-border bg-muted/20 p-5">
          <div class="flex justify-between text-xs text-muted-foreground">
            今日退款<IconifyIcon icon="lucide:rotate-ccw" />
          </div>
          <div class="mt-3 text-[28px] font-semibold tabular-nums">
            ¥{{ fenToYuan(snapshot.today.refundedAmountFen) }}
          </div>
          <div class="mt-2 text-xs text-muted-foreground">
            按退款成功时刻统计
          </div>
        </section>
        <section class="rounded-[10px] border border-border bg-muted/20 p-5">
          <div class="flex justify-between text-xs text-muted-foreground">
            待打款佣金<IconifyIcon icon="lucide:landmark" />
          </div>
          <div class="mt-3 text-[28px] font-semibold tabular-nums">
            ¥{{ fenToYuan(snapshot.pending.payoutAmountFen) }}
          </div>
          <div class="mt-2 text-xs text-muted-foreground">
            {{ snapshot.pending.payout }} 张周结单待打款
          </div>
        </section>
      </div>
      <section class="mb-5 rounded-[10px] border border-border p-4">
        <h2 class="mb-4 text-sm font-semibold">当前待办</h2>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-5">
          <component
            :is="
              hasAccessByCodes([
                merchant ? 'l3dp:shop:view' : 'l3dp:orders:read',
              ])
                ? 'button'
                : 'div'
            "
            v-for="queue in queues"
            :key="queue.key"
            type="button"
            class="rounded-lg bg-muted/35 px-4 py-3 text-left transition-colors hover:bg-primary/5"
            @click="
              hasAccessByCodes([
                merchant ? 'l3dp:shop:view' : 'l3dp:orders:read',
              ]) && orders(queue.status)
            "
            ><div class="flex items-center gap-2 text-xs text-muted-foreground">
              <IconifyIcon :icon="queue.icon" />{{ queue.label }}
            </div>
            <div class="mt-2 text-xl font-semibold tabular-nums">
              {{ snapshot.pending[queue.key] }}
            </div></component
          >
        </div>
      </section>
      <div class="mb-5 grid gap-5 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <section class="min-w-0 rounded-[10px] border border-border p-4">
          <h2 class="mb-4 text-sm font-semibold">近7日订单与收款趋势</h2>
          <EchartsUI ref="trend" class="h-[280px]" />
          <div class="mt-2 text-xs text-muted-foreground">
            收款和退款分开统计，不代表利润。
          </div>
        </section>
        <section class="min-w-0 rounded-[10px] border border-border p-4">
          <h2 class="mb-4 text-sm font-semibold">成交工艺分布</h2>
          <EchartsUI
            v-if="snapshot.processes.length"
            ref="share"
            class="h-[280px]"
          /><Empty
            v-else
            class="py-14"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            description="近7日暂无订单明细"
          />
          <div class="mt-2 text-xs text-muted-foreground">
            按成交工艺快照统计明细行数。
          </div>
        </section>
      </div>
      <section class="rounded-[10px] border border-border p-4">
        <div class="mb-3 flex items-center justify-between">
          <h2 class="text-sm font-semibold">最近订单</h2>
          <Button
            v-if="
              hasAccessByCodes([
                merchant ? 'l3dp:shop:view' : 'l3dp:orders:read',
              ])
            "
            type="link"
            size="small"
            @click="orders()"
            >查看订单<IconifyIcon icon="lucide:arrow-up-right" class="ml-1"
          /></Button>
        </div>
        <div
          v-for="order in snapshot.recentOrders"
          :key="order.id"
          class="flex flex-wrap items-center justify-between gap-3 border-t border-border py-3 text-sm"
        >
          <div>
            <div class="l3dp-record-code">{{ order.orderNo }}</div>
            <div class="mt-1 text-xs text-muted-foreground">
              {{ formatTimestamp(order.createdAt) }}
            </div>
          </div>
          <div class="flex items-center gap-5">
            <span class="font-semibold tabular-nums"
              >¥{{ fenToYuan(order.totalAmountFen) }}</span
            ><DictTag
              :dicts="statuses"
              :value="order.status"
              :fallback="order.status"
            />
          </div>
        </div>
        <Empty
          v-if="!snapshot.recentOrders.length"
          class="py-8"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
          description="暂无订单，客户下单后将显示在这里"
        />
      </section>
    </template>
  </div>
</template>
