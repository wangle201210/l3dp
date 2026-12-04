<script setup lang="ts">
import type { Customer, CustomerModel } from "../catalog-client";

import { computed, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Alert, Button, Flex, message, Popconfirm } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { listCustomerModels, reparseCustomerModel } from "../catalog-client";
import { createPagerConfig } from "../use-grid-layout";

const { hasAccessByCodes } = useAccess();
const customer = ref<Customer | null>(null);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const reparsing = ref<number | null>(null);
const title = computed(
  () => `${customer.value?.nickname || "客户"} · 模型解析`,
);

const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      { field: "id", title: "模型", width: 125, slots: { default: "model" } },
      {
        field: "status",
        title: "解析状态",
        width: 110,
        align: "center",
        slots: { default: "status" },
      },
      {
        field: "sourceFailureCount",
        title: "文件失败",
        width: 105,
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) => `${cellValue} / 3`,
      },
      { field: "attemptCount", title: "总尝试", width: 90, align: "right" },
      {
        field: "error",
        title: "当前说明",
        minWidth: 240,
        formatter: ({ cellValue }: { cellValue: string }) => cellValue || "—",
      },
      {
        field: "nextActionAt",
        title: "下次可重试",
        width: 175,
        formatter: ({ row }: { row: CustomerModel }) =>
          row.status === "pending" && row.nextActionAt
            ? formatTimestamp(row.nextActionAt)
            : "—",
      },
      {
        field: "action",
        title: "操作",
        width: 110,
        align: "center",
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id" },
    proxyConfig: {
      autoLoad: false,
      ajax: {
        query: ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) =>
          customer.value
            ? listCustomerModels(customer.value.id, {
                page: page.currentPage,
                pageSize: page.pageSize,
              })
            : { items: [], total: 0 },
      },
    },
    id: "l3dp-customer-model-grid",
  },
});

const [Modal, modalApi] = useVbenModal({
  showConfirmButton: false,
  onOpenChange: (open) => {
    if (open)
      customer.value =
        modalApi.getData<{ customer: Customer }>()?.customer ?? null;
  },
  onOpened: async () => {
    statuses.value =
      await useDictStore().getDictOptionsAsync("l3dp_parse_status");
    await gridApi.reload();
  },
});

async function reparse(row: CustomerModel) {
  if (reparsing.value !== null) return;
  reparsing.value = row.id;
  try {
    await reparseCustomerModel(row);
    message.success("已提交重新解析，请刷新查看结果");
    await gridApi.query();
  } finally {
    reparsing.value = null;
  }
}
</script>

<template>
  <Modal
    :title="title"
    class="w-[1080px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-customer-models"
  >
    <Flex vertical gap="middle">
      <Alert
        type="info"
        show-icon
        message="文件自身失败最多3次，平台故障继续退避。重新解析会重置本轮失败次数；解析中、已完成或已有订单引用的模型不能重置。"
      />
      <Flex justify="space-between" align="center" gap="small" wrap="wrap">
        <span>{{ customer?.nickname || `客户 #${customer?.id}` }}</span>
        <Button @click="gridApi.query()">刷新状态</Button>
      </Flex>
      <Grid :separator="false" table-title="">
        <template #model="{ row }">#{{ row.id }}.{{ row.extension }}</template>
        <template #status="{ row }"
          ><DictTag
            :dicts="statuses"
            :value="row.status"
            :fallback="row.status"
        /></template>
        <template #action="{ row }">
          <Popconfirm
            v-if="
              hasAccessByCodes(['l3dp:orders:review']) &&
              (row.status === 'failed' ||
                (row.status === 'pending' && row.error))
            "
            title="检查原件或修复环境后，重新解析此模型？"
            @confirm="reparse(row)"
          >
            <ghost-button
              :loading="reparsing === row.id"
              :disabled="reparsing !== null"
              >重新解析</ghost-button
            >
          </Popconfirm>
          <span v-else class="text-muted-foreground">—</span>
        </template>
      </Grid>
    </Flex>
  </Modal>
</template>
