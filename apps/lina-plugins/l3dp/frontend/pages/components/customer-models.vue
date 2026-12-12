<script setup lang="ts">
import type { Customer, CustomerModel } from "../catalog-client";

import { computed, onBeforeUnmount, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Flex, message, Popconfirm } from "ant-design-vue";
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

function formatFileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(2)} KiB`;
  return `${(bytes / 1024 / 1024).toFixed(2)} MiB`;
}

const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    // Keep thumbnails and actions in the same variable-height table row.
    showOverflow: false,
    columns: [
      {
        field: "id",
        title: "模型文件",
        minWidth: 300,
        slots: { default: "model" },
      },
      {
        field: "status",
        title: "解析状态",
        minWidth: 230,
        slots: { default: "status" },
      },
      {
        field: "attemptCount",
        title: "解析记录",
        width: 140,
        slots: { default: "attempts" },
      },
      {
        field: "action",
        title: "操作",
        width: 180,
        align: "center",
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
  footer: false,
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
    title="模型解析"
    title-tooltip="解析完成后可预览。文件失败 3 次后停止，平台故障会延后重试。仅未关联订单的失败或等待重试模型可重新解析，重新解析会重置本轮文件失败次数。"
    class="l3dp-dialog w-[1080px] max-w-[calc(100vw-32px)]"
    content-class="min-h-0 px-5 pb-5 sm:px-6 sm:pb-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    data-testid="l3dp-customer-models"
  >
    <Grid class="h-auto" grid-class="p-0" :separator="false" table-title="">
      <template #toolbar-actions>
        <span
          v-if="customer"
          class="truncate font-medium"
          :title="customer.nickname"
        >
          {{ customer.nickname || `客户 #${customer.id}` }}
        </span>
      </template>
      <template #model="{ row, isHidden }">
        <Flex align="center" gap="middle">
          <ModelThumbnail
            v-if="!isHidden"
            :key="`${customer?.id}:${row.id}`"
            :model="row"
            :load="loadCustomerModelPreview"
            :enabled="!!customer && !previewOpen"
            @preview="preview(row)"
          />
          <div class="min-w-0">
            <div class="whitespace-normal break-all font-medium">
              {{ row.filename || `模型 #${row.id}.${row.extension}` }}
            </div>
            <div class="mt-1 text-xs text-muted-foreground">
              {{ row.extension.toUpperCase() }} ·
              {{ formatFileSize(row.sizeBytes) }}
            </div>
          </div>
        </Flex>
      </template>
      <template #status="{ row }">
        <DictTag
          :dicts="displayStatuses"
          :value="row.status"
          :fallback="row.status"
        />
        <div v-if="row.error" class="mt-1 whitespace-normal break-all text-xs">
          {{ row.error }}
        </div>
        <div
          v-if="row.status === 'pending' && row.nextActionAt"
          class="mt-1 text-xs text-muted-foreground"
        >
          下次可重试 {{ formatTimestamp(row.nextActionAt) }}
        </div>
      </template>
      <template #attempts="{ row }">
        <div>总尝试 {{ row.attemptCount }} 次</div>
        <div class="mt-1 text-xs text-muted-foreground">
          文件失败 {{ row.sourceFailureCount }} / 3
        </div>
      </template>
      <template #action="{ row }">
        <Flex gap="small" justify="center" wrap="wrap">
          <ghost-button
            :disabled="row.status !== 'ready'"
            :data-testid="`l3dp-platform-preview-${row.id}`"
            @click="preview(row)"
          >
            预览
          </ghost-button>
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
            >
              重新解析
            </ghost-button>
          </Popconfirm>
        </Flex>
      </template>
    </Grid>
    <Preview />
  </Modal>
</template>
