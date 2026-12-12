<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Factory } from "../catalog-client";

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
import { deleteFactory, listFactories } from "../catalog-client";
import FactoryModal from "./factory-modal.vue";

const { hasAccessByCodes } = useAccess();
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const [Editor, editorApi] = useVbenModal({ connectedComponent: FactoryModal });
const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "keyword",
        label: "工厂名称",
        component: "Input",
        componentProps: { placeholder: "搜索工厂名称", allowClear: true },
      },
      {
        fieldName: "status",
        label: "状态",
        component: "Select",
        componentProps: { options: [], allowClear: true },
      },
    ],
    commonConfig: { labelWidth: 72 },
    wrapperClass: "grid-cols-1 md:grid-cols-2 xl:grid-cols-3",
  },
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    columns: [
      {
        field: "name",
        title: "工厂",
        minWidth: 190,
        slots: { default: "factory" },
      },
      {
        field: "contactName",
        title: "取件联系人",
        width: 150,
        slots: { default: "contact" },
      },
      {
        field: "supportedProcessCodes",
        title: "可承接工艺",
        minWidth: 145,
        slots: { default: "processes" },
      },
      {
        field: "producingCount",
        title: "当前排产负载",
        align: "right",
        minWidth: 165,
        slots: { default: "load" },
      },
      {
        field: "address",
        title: "取件地址",
        minWidth: 200,
        slots: { default: "address" },
        showOverflow: "tooltip",
      },
      {
        field: "status",
        title: "状态",
        align: "center",
        width: 100,
        slots: { default: "status" },
      },
      {
        field: "updatedAt",
        title: "更新时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: 140,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: createPagerConfig(),
    rowConfig: { keyField: "id", height: 64 },
    proxyConfig: {
      ajax: {
        query: async (
          { page }: { page: { currentPage: number; pageSize: number } },
          values = {},
        ) =>
          listFactories({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-factory-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
onMounted(async () => {
  statuses.value =
    await useDictStore().getDictOptionsAsync("l3dp_record_status");
  gridApi.formApi.updateSchema([
    {
      fieldName: "status",
      componentProps: { options: statuses.value, allowClear: true },
    },
  ]);
});
function edit(row?: Factory) {
  editorApi.setData({ record: row });
  editorApi.open();
}
async function remove(row: Factory) {
  await deleteFactory(row.id);
  message.success("工厂已删除，历史订单保留");
  await gridApi.query();
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-factory-panel">
    <Grid class="l3dp-grid" :separator="false" grid-class="p-0" table-title="">
      <template #toolbar-tools
        ><a-button
          v-if="hasAccessByCodes(['l3dp:factories:write'])"
          type="primary"
          data-testid="l3dp-factory-add"
          @click="edit()"
          ><template #icon
            ><IconifyIcon :inline="true" icon="lucide:plus" /></template
          >新增工厂</a-button
        ></template
      >
      <template #factory="{ row }"
        ><div class="py-1">
          <div class="font-medium">{{ row.name }}</div>
          <div class="mt-1 text-xs text-muted-foreground">{{ row.code }}</div>
        </div></template
      >
      <template #contact="{ row }"
        ><div>{{ row.contactName }}</div>
        <div class="l3dp-cell-meta">{{ row.contactPhone }}</div></template
      >
      <template #processes="{ row }"
        ><span v-if="row.supportedProcessCodes.length">{{
          row.supportedProcessCodes.join(" / ")
        }}</span
        ><span v-else class="text-xs text-muted-foreground"
          >尚未配置</span
        ></template
      >
      <template #load="{ row }"
        ><div>
          在制 <b>{{ row.producingCount }}</b
          ><span class="ml-3 text-xs text-muted-foreground"
            >待产 {{ row.pendingProductionCount }}</span
          >
        </div>
        <div class="l3dp-cell-meta">
          待发 {{ row.pendingShipmentCount }} · 排单上限
          {{ row.maxConcurrentOrders || "未设置" }}
        </div></template
      >
      <template #address="{ row }">{{
        [row.province, row.city, row.district, row.address]
          .filter(Boolean)
          .join(" ")
      }}</template>
      <template #status="{ row }"
        ><DictTag :dicts="displayStatuses" :value="row.status" :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Space v-if="hasAccessByCodes(['l3dp:factories:write'])" :size="8"
          ><ghost-button @click="edit(row)">编辑</ghost-button
          ><Popconfirm
            title="删除工厂后不再用于新订单，历史记录保留，是否继续？"
            @confirm="remove(row)"
            ><ghost-button danger>删除</ghost-button></Popconfirm
          ></Space
        ><span v-else class="text-muted-foreground">只读</span></template
      >
    </Grid>
    <Editor @reload="gridApi.query()" />
  </div>
</template>
