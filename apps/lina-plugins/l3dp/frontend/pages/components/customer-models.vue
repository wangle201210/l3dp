<script setup lang="ts">
import type { Customer, CustomerModel } from "../catalog-client";

import { computed, onBeforeUnmount, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Alert, Button, Flex, message, Popconfirm } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import {
  listCustomerModels,
  reparseCustomerModel,
  loadCustomerModelPreview,
} from "../catalog-client";
import CustomerModelPreview from "./customer-model-preview.vue";
import ModelThumbnail from "../../shared/ModelThumbnail.vue";
import { createPagerConfig } from "../use-grid-layout";

const { hasAccessByCodes } = useAccess();
const customer = ref<Customer | null>(null);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const reparsing = ref<number | null>(null);
const previewOpen = ref(false);
const [Preview, previewApi] = useVbenModal({
  connectedComponent: CustomerModelPreview,
  onOpenChange(open) {
    previewOpen.value = open;
  },
});
let generation = 0,
  queryController: AbortController | undefined;
function closeView() {
  generation++;
  queryController?.abort();
  if (typeof previewApi.close === "function") previewApi.close();
  reparsing.value = null;
}
onBeforeUnmount(closeView);
const title = computed(
  () => `${customer.value?.nickname || "客户"} · 模型解析`,
);

const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      {
        field: "thumbnail",
        title: "模型",
        width: 96,
        align: "center",
        showOverflow: false,
        slots: { default: "thumbnail" },
      },
      {
        field: "id",
        title: "模型文件",
        minWidth: 185,
        slots: { default: "model" },
      },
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
        width: 200,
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
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          const id = customer.value?.id,
            current = generation;
          if (!id) return { items: [], total: 0 };
          queryController?.abort();
          const controller = new AbortController();
          queryController = controller;
          const result = await listCustomerModels(
            id,
            { page: page.currentPage, pageSize: page.pageSize },
            controller.signal,
          );
          return current === generation && customer.value?.id === id
            ? result
            : { items: [], total: 0 };
        },
      },
    },
    id: "l3dp-customer-model-grid",
  },
});

const [Modal, modalApi] = useVbenModal({
  showConfirmButton: false,
  onOpenChange: (open) => {
    closeView();
    if (open)
      customer.value =
        modalApi.getData<{ customer: Customer }>()?.customer ?? null;
    else customer.value = null;
  },
  onOpened: async () => {
    const current = generation;
    const options =
      await useDictStore().getDictOptionsAsync("l3dp_parse_status");
    if (current !== generation || !customer.value) return;
    statuses.value = options;
    await gridApi.reload();
  },
});

async function reparse(row: CustomerModel) {
  if (reparsing.value !== null) return;
  const current = generation,
    customerId = customer.value?.id;
  reparsing.value = row.id;
  try {
    await reparseCustomerModel(row);
    if (generation !== current || customer.value?.id !== customerId) return;
    message.success("已提交重新解析，请刷新查看结果");
    await gridApi.query();
  } finally {
    if (generation === current) reparsing.value = null;
  }
}
function preview(row: CustomerModel) {
  if (row.status !== "ready" || !customer.value) return;
  previewApi
    .setData({
      model: {
        ...row,
        name: row.filename || `模型 #${row.id}.${row.extension}`,
      },
    })
    .open();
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
        message="解析完成后可预览真实模型。文件自身失败最多3次，平台故障继续退避；重新解析重置本轮失败次数，解析中、已完成或已有订单引用的模型不能重置。"
      />
      <Flex justify="space-between" align="center" gap="small" wrap="wrap">
        <span>{{ customer?.nickname || `客户 #${customer?.id}` }}</span>
        <Button @click="gridApi.query()">刷新状态</Button>
      </Flex>
      <Grid :separator="false" table-title="">
        <template #thumbnail="{ row, isHidden }">
          <ModelThumbnail
            v-if="!isHidden"
            :key="`${customer?.id}:${row.id}`"
            :model="row"
            :load="loadCustomerModelPreview"
            :enabled="!!customer && !previewOpen"
            @preview="preview(row)"
          />
        </template>
        <template #model="{ row }">{{
          row.filename || `模型 #${row.id}.${row.extension}`
        }}</template>
        <template #status="{ row }"
          ><DictTag
            :dicts="displayStatuses"
            :value="row.status"
            :fallback="row.status"
        /></template>
        <template #action="{ row }">
          <Flex gap="small" justify="center" wrap="wrap">
            <ghost-button
              :disabled="row.status !== 'ready'"
              :data-testid="`l3dp-platform-preview-${row.id}`"
              @click="preview(row)"
              >预览</ghost-button
            >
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
          </Flex>
        </template>
      </Grid>
    </Flex>
    <Preview />
  </Modal>
</template>
