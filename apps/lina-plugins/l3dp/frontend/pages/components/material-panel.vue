<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Material } from "../catalog-client";

import { computed, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { message, Popconfirm, Space } from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { deleteMaterial, fenToYuan, listMaterials } from "../catalog-client";
import MaterialModal from "./material-modal.vue";

const { hasAccessByCodes } = useAccess();
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const processes = ref<Array<{ label: string; value: string }>>([]);
const [Editor, editorApi] = useVbenModal({ connectedComponent: MaterialModal });
const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "keyword",
        label: "材料名称",
        component: "Input",
        componentProps: { placeholder: "搜索材料名称", allowClear: true },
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
        title: "材料",
        minWidth: 180,
        slots: { default: "material" },
      },
      {
        field: "processCode",
        title: "工艺",
        width: 120,
        slots: { default: "process" },
      },
      { field: "color", title: "颜色", width: 100 },
      {
        field: "densityGCm3",
        title: "密度（g/cm³）",
        width: 140,
        align: "right",
      },
      {
        field: "pricePerGramFen",
        title: "克价（元/克）",
        align: "right",
        className: "l3dp-money",
        width: 145,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "pricingParams",
        title: "估重系数",
        align: "right",
        width: 120,
        formatter: ({ row }: { row: Material }) =>
          row.pricingParams?.weightFactor || "—",
      },
      {
        field: "status",
        title: "状态",
        align: "center",
        width: 100,
        slots: { default: "status" },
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
          listMaterials({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-material-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void gridApi.grid.recalculate(true);
});
onMounted(async () => {
  [statuses.value, processes.value] = await Promise.all([
    useDictStore().getDictOptionsAsync("l3dp_record_status"),
    useDictStore().getDictOptionsAsync("l3dp_print_process"),
  ]);
  gridApi.formApi.updateSchema([
    {
      fieldName: "status",
      componentProps: { options: statuses.value, allowClear: true },
    },
  ]);
});
function edit(row?: Material) {
  editorApi.setData({ record: row });
  editorApi.open();
}
async function remove(row: Material) {
  await deleteMaterial(row.id);
  message.success("材料已删除，已成交价格不变");
  await gridApi.query();
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-material-panel">
    <Grid class="l3dp-grid" :separator="false" grid-class="p-0" table-title="">
      <template #toolbar-tools
        ><a-button
          v-if="hasAccessByCodes(['l3dp:materials:write'])"
          type="primary"
          data-testid="l3dp-material-add"
          @click="edit()"
          ><template #icon
            ><IconifyIcon :inline="true" icon="lucide:plus" /></template
          >新增材料</a-button
        ></template
      >
      <template #material="{ row }"
        ><div class="py-1">
          <div class="font-medium">{{ row.name }}</div>
          <div class="mt-1 text-xs text-muted-foreground">{{ row.code }}</div>
        </div></template
      >
      <template #process="{ row }">{{
        processes.find((item) => item.value === row.processCode)?.label ||
        row.processCode ||
        "—"
      }}</template>
      <template #status="{ row }"
        ><DictTag :dicts="displayStatuses" :value="row.status" :fallback="row.status"
      /></template>
      <template #action="{ row }"
        ><Space v-if="hasAccessByCodes(['l3dp:materials:write'])" :size="8"
          ><ghost-button @click="edit(row)">编辑</ghost-button
          ><Popconfirm
            title="删除后客户不能再选择该材料，历史订单保留，是否继续？"
            @confirm="remove(row)"
            ><ghost-button danger>删除</ghost-button></Popconfirm
          ></Space
        ><span v-else class="text-muted-foreground">只读</span></template
      >
    </Grid>
    <Editor @reload="gridApi.query()" />
  </div>
</template>
