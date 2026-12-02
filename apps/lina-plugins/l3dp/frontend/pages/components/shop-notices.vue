<script setup lang="ts">
import { createPagerConfig } from "../use-grid-layout";
import { computed, onMounted, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { pluginApiPath, requestClient } from "#/api/request";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";

interface PublishedNotice {
  id: number;
  title: string;
  type: number;
  content: string;
  fileIds: string;
  updatedAt: number;
}
const selected = ref<PublishedNotice | null>(null);
const types = ref<Array<{ label: string; value: string }>>([]);
const previewHTML = computed(
  () =>
    `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src https: http: data:; style-src 'unsafe-inline'"><style>body{font:15px/1.8 system-ui,sans-serif;color:#334155;padding:12px;overflow-wrap:anywhere}img{max-width:100%;height:auto}table{border-collapse:collapse;max-width:100%}td,th{border:1px solid #ddd;padding:8px}a{pointer-events:none;color:inherit}</style></head><body>${selected.value?.content || ""}</body></html>`,
);
const [Modal, modalApi] = useVbenModal({
  title: "公告详情",
  showConfirmButton: false,
});
const [Grid] = useVbenVxeGrid({
  gridOptions: {
    columns: [
      { field: "title", title: "公告标题", minWidth: 360 },
      { field: "type", title: "类型", width: 110, slots: { default: "type" } },
      {
        field: "updatedAt",
        title: "发布时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        width: 95,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id" },
    id: "l3dp-published-notices",
    proxyConfig: {
      ajax: {
        query: async ({
          page,
        }: {
          page: { currentPage: number; pageSize: number };
        }) => {
          const result = await requestClient.get<{
            list: PublishedNotice[];
            total: number;
          }>(pluginApiPath("linapro-content-notice", "published-notices"), {
            params: { pageNum: page.currentPage, pageSize: page.pageSize },
          });
          return { items: result.list, total: result.total };
        },
      },
    },
  },
});
onMounted(async () => {
  types.value = await useDictStore().getDictOptionsAsync("sys_notice_type");
});
function read(row: PublishedNotice) {
  selected.value = row;
  modalApi.setState({ title: row.title });
  modalApi.open();
}
</script>
<template>
  <div class="l3dp-panel" data-testid="l3dp-shop-notices">
    <Grid class="l3dp-grid" table-title="平台公告"
      ><template #type="{ row }"
        ><DictTag :dicts="types" :value="String(row.type)" /></template
      ><template #action="{ row }"
        ><ghost-button
          :data-testid="`l3dp-notice-read-${row.id}`"
          @click="read(row)"
          >阅读</ghost-button
        ></template
      ></Grid
    ><Modal class="w-[900px] max-w-[calc(100vw-32px)]"
      ><div v-if="selected">
        <div class="mb-4 text-xs text-muted-foreground">
          {{ formatTimestamp(selected.updatedAt) }}
        </div>
        <iframe
          class="h-[520px] w-full rounded-lg border border-border bg-white"
          title="平台公告正文"
          sandbox=""
          :srcdoc="previewHTML"
        /></div
    ></Modal>
  </div>
</template>
