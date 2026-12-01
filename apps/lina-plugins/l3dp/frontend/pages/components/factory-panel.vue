<script setup lang="ts">
import { useGridLayout } from "../use-grid-layout";
import type { Factory } from "../catalog-client";

import { onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { message, Popconfirm, Space } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { deleteFactory, listFactories } from "../catalog-client";
import FactoryModal from "./factory-modal.vue";

const { hasAccessByCodes } = useAccess();
const statuses = ref<Array<{ label: string; value: string }>>([]);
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
    border: false,
    showOverflow: "tooltip",
    columns: [
      {
        field: "name",
        title: "工厂",
        minWidth: 190,
        slots: { default: "factory" },
      },
      { field: "contactName", title: "取件联系人", width: 120 },
      { field: "contactPhone", title: "取件电话", width: 150 },
      {
        field: "address",
        title: "取件地址",
        minWidth: 260,
        slots: { default: "address" },
        showOverflow: "ellipsis",
      },
      {
        field: "status",
        title: "状态",
        width: 100,
        slots: { default: "status" },
      },
      {
        field: "updatedAt",
        title: "更新时间",
        width: 170,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        width: 140,
        fixed: "right",
        slots: { default: "action" },
      },
    ],
    height: "auto",
    pagerConfig: {},
    rowConfig: { keyField: "id" },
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
    <Grid
      class="l3dp-grid h-[520px]"
      :separator="false"
      grid-class="p-0"
      table-title="工厂资料"
    >
      <template #toolbar-tools
        ><a-button
          v-if="hasAccessByCodes(['l3dp:factories:write'])"
          type="primary"
          data-testid="l3dp-factory-add"
          @click="edit()"
          ><IconifyIcon icon="lucide:plus" class="mr-1" />新增工厂</a-button
        ></template
      >
      <template #factory="{ row }"
        ><div class="py-1">
          <div class="font-medium">{{ row.name }}</div>
          <div class="mt-1 text-xs text-muted-foreground">{{ row.code }}</div>
        </div></template
      >
      <template #address="{ row }">{{
        [row.province, row.city, row.district, row.address]
          .filter(Boolean)
          .join(" ")
      }}</template>
      <template #status="{ row }"
        ><DictTag :dicts="statuses" :value="row.status" :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Space v-if="hasAccessByCodes(['l3dp:factories:write'])" :size="0"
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
