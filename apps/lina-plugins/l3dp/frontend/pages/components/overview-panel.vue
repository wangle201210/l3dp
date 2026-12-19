<script setup lang="ts">
import type { EchartsUIType } from "@vben/plugins/echarts";
import type { OperatingSnapshot } from "../insight-client";
import { computed, nextTick, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { useAccess } from "@vben/access";
import { IconifyIcon } from "@vben/icons";
import { EchartsUI, useEcharts } from "@vben/plugins/echarts";
import {
  Alert,
  Badge,
  Button,
  Col,
  Empty,
  Flex,
  Row,
  Skeleton,
  Statistic,
} from "ant-design-vue";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { fenToYuan } from "../catalog-client";
import {
  latestUnreadTicket,
  refreshSupportAttention,
} from "../use-support-attention";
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
const displayStatuses = computed(() => statusTags(statuses.value));
const processes = ref<Array<{ label: string; value: string }>>([]);
const trend = ref<EchartsUIType>();
const share = ref<EchartsUIType>();
const { renderEcharts: renderTrend } = useEcharts(trend);
const { renderEcharts: renderShare } = useEcharts(share);
const chartColors = ["#1464e8", "#0b9d90", "#46b7ec", "#334a99", "#f2a335"];
const queues = [
  {
    key: "review",
    label: "待审核",
    status: "pending_review",
  },
  {
    key: "production",
    label: "待生产",
    status: "pending_production",
  },
  {
    key: "producing",
    label: "生产中",
    status: "producing",
  },
  {
    key: "shipment",
    label: "待发货",
    status: "pending_shipment",
  },
  {
    key: "completion",
    label: "待确认完成",
    status: "shipped",
  },
] as const;
function orders(status?: string, keyword?: string) {
  void router.push({
    path: props.merchant ? "/l3dp/shop/orders" : "/l3dp/orders",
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
      color: chartColors,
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
          lineStyle: { width: 3 },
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
        color: chartColors,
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
function refreshDashboard() {
  if (!props.merchant) refreshSupportAttention();
  void load();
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
        ><Button size="small" @click="refreshDashboard"
          >重新加载</Button
        ></template
      ></Alert
    >
    <template v-else-if="snapshot">
      <div
        class="mb-5 flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground"
      >
        <span
          >北京时间 · 更新于 {{ formatTimestamp(snapshot.generatedAt) }}</span
        >
        <Button size="small" type="primary" ghost @click="refreshDashboard"
          ><template #icon
            ><IconifyIcon :inline="true" icon="lucide:refresh-cw" /></template
          >刷新数据</Button
        >
      </div>
      <Row :gutter="[0, 20]" class="rounded-lg bg-(--l3dp-blue-soft) py-3">
        <Col :xs="12" :xl="6" class="px-3 sm:px-5">
          <Statistic
            :value="snapshot.today.orderCount"
            suffix="单"
            group-separator=""
            :value-style="{ color: 'var(--l3dp-blue)' }"
            data-testid="l3dp-today-orders"
            ><template #title
              ><span class="text-(color:--l3dp-heading)"
                >今日订单</span
              ></template
            ></Statistic
          >
          <div class="mt-2 text-xs text-muted-foreground">
            近7日 {{ snapshot.last7Days.orderCount }} 单
          </div>
        </Col>
        <Col :xs="12" :xl="6" class="px-3 sm:px-5">
          <Statistic
            :value="fenToYuan(snapshot.today.receivedAmountFen)"
            :precision="2"
            prefix="¥"
            group-separator=""
            :value-style="{ color: 'var(--l3dp-teal)' }"
            data-testid="l3dp-today-received"
            ><template #title
              ><span class="text-(color:--l3dp-heading)"
                >今日收款</span
              ></template
            ></Statistic
          >
          <div class="mt-2 text-xs text-muted-foreground">含运费</div>
        </Col>
        <Col :xs="12" :xl="6" class="px-3 sm:px-5">
          <Statistic
            :value="fenToYuan(snapshot.today.refundedAmountFen)"
            :precision="2"
            prefix="¥"
            group-separator=""
            ><template #title
              ><span class="text-(color:--l3dp-heading)"
                >今日退款</span
              ></template
            ></Statistic
          >
          <div class="mt-2 text-xs text-muted-foreground">已成功退款</div>
        </Col>
        <Col :xs="12" :xl="6" class="px-3 sm:px-5">
          <Statistic
            :value="fenToYuan(snapshot.pending.payoutAmountFen)"
            :precision="2"
            prefix="¥"
            group-separator=""
            ><template #title
              ><span class="text-(color:--l3dp-heading)"
                >待打款佣金</span
              ></template
            ></Statistic
          >
          <div class="mt-2 text-xs text-muted-foreground">
            {{ snapshot.pending.payout }} 张周结单
          </div>
        </Col>
      </Row>
      <section class="mb-6 border-b border-border py-4">
        <h2 class="mb-3 flex items-center gap-2 text-sm font-semibold">
          <IconifyIcon
            icon="lucide:list-todo"
            class="text-base text-orange-600 dark:text-orange-400"
          />
          当前待办
        </h2>
        <Flex wrap="wrap" gap="middle" align="center">
          <template v-for="queue in queues" :key="queue.key">
            <Button
              v-if="
                snapshot.pending[queue.key] &&
                hasAccessByCodes([
                  merchant ? 'l3dp:shop:view' : 'l3dp:orders:read',
                ])
              "
              type="link"
              size="small"
              @click="orders(queue.status)"
            >
              <span class="text-(color:--l3dp-blue)">{{ queue.label }}</span>
              <span
                class="ml-2 font-semibold tabular-nums text-orange-700 dark:text-orange-400"
                >{{ snapshot.pending[queue.key] }}</span
              >
            </Button>
            <span v-else class="text-sm text-muted-foreground">
              {{ queue.label }}
              <span class="ml-2 tabular-nums">{{
                snapshot.pending[queue.key]
              }}</span>
            </span>
          </template>
          <Button
            v-if="!merchant && hasAccessByCodes(['l3dp:support:read'])"
            type="link"
            size="small"
            data-testid="l3dp-support-shortcut"
            @click="router.push('/l3dp/support')"
          >
            <Badge :dot="!!latestUnreadTicket" :offset="[6, 0]">
              <span
                class="text-(color:--l3dp-blue)"
                :aria-label="
                  latestUnreadTicket ? '客服工单有未读客户消息' : undefined
                "
                >客服工单</span
              >
            </Badge>
          </Button>
        </Flex>
      </section>
      <div class="mb-6 grid gap-6 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <section class="min-w-0">
          <h2 class="mb-4 flex items-center gap-2 text-sm font-semibold">
            <IconifyIcon
              icon="lucide:chart-no-axes-combined"
              class="text-base text-(color:--l3dp-blue)"
            />
            近7日订单与收款趋势
          </h2>
          <EchartsUI ref="trend" class="h-[280px]" />
        </section>
        <section class="min-w-0">
          <h2 class="mb-4 flex items-center gap-2 text-sm font-semibold">
            <IconifyIcon
              icon="lucide:chart-pie"
              class="text-base text-(color:--l3dp-blue)"
            />
            成交工艺分布
          </h2>
          <EchartsUI
            v-if="snapshot.processes.length"
            ref="share"
            class="h-[280px]"
          /><Empty
            v-else
            class="py-12"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            description="暂无成交明细"
          />
          <div class="mt-2 text-xs text-muted-foreground">
            按成交明细行数统计
          </div>
        </section>
      </div>
      <section class="border-t border-border pt-5">
        <div class="mb-3 flex items-center justify-between">
          <h2 class="flex items-center gap-2 text-sm font-semibold">
            <IconifyIcon
              icon="lucide:clipboard-list"
              class="text-base text-(color:--l3dp-blue)"
            />
            最近订单
          </h2>
          <Button
            v-if="
              hasAccessByCodes([
                merchant ? 'l3dp:shop:view' : 'l3dp:orders:read',
              ])
            "
            type="link"
            size="small"
            @click="orders()"
            >查看订单</Button
          >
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
              :dicts="displayStatuses"
              :value="order.status"
              :fallback="order.status"
            />
          </div>
        </div>
        <Empty
          v-if="!snapshot.recentOrders.length"
          class="py-4"
          :image="Empty.PRESENTED_IMAGE_SIMPLE"
          description="暂无订单"
        />
      </section>
    </template>
  </div>
</template>
