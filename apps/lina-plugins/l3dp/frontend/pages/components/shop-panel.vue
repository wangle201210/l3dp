<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import type { Shop } from "../catalog-client";

import { computed, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import {
  Dropdown,
  Menu,
  MenuItem,
  message,
  Modal,
  Popconfirm,
  Space,
} from "ant-design-vue";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { deleteShop, generateShopQRCode, listShops } from "../catalog-client";
import ShopModal from "./shop-modal.vue";
import ShopMembers from "./shop-members.vue";

const { hasAccessByCodes } = useAccess();
const generatingQRCode = ref(0);
const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
const [Editor, editorApi] = useVbenModal({ connectedComponent: ShopModal });
const [Members, membersApi] = useVbenModal({ connectedComponent: ShopMembers });
const [Grid, gridApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "keyword",
        label: "商户名称",
        component: "Input",
        componentProps: { placeholder: "搜索商户名称", allowClear: true },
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
    cellConfig: { verticalAlign: "center" },
    showOverflow: "tooltip",
    columns: [
      {
        field: "name",
        title: "商户",
        minWidth: 180,
        slots: { default: "shop" },
      },
      { field: "contactName", title: "联系人", width: 110 },
      { field: "contactPhone", title: "联系电话", width: 150 },
      {
        field: "address",
        title: "门店地址",
        minWidth: 200,
        showOverflow: "ellipsis",
      },
      {
        field: "commissionRateBps",
        align: "right",
        title: "分成比例",
        width: 110,
        formatter: ({ cellValue }: { cellValue: number | string }) =>
          `${Number(cellValue) / 100}%`,
      },
      {
        field: "status",
        align: "center",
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
        align: "center",
        title: "操作",
        width: 180,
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
          listShops({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-shop-grid",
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
function edit(row?: Shop) {
  editorApi.setData({ record: row });
  editorApi.open();
}
function members(row: Shop) {
  membersApi.setData({ shop: row });
  membersApi.open();
}
async function generateQRCode(row: Shop) {
  generatingQRCode.value = row.id;
  try {
    await generateShopQRCode(row.id);
    message.success("H5接单码已生成，商户可在本店页面预览下载");
    await gridApi.query();
  } finally {
    generatingQRCode.value = 0;
  }
}
function confirmQRCode(row: Shop) {
  Modal.confirm({
    title: row.qrcodeFileId ? "更新接单码" : "生成接单码",
    content: "使用已配置的H5站点生成本店接单二维码？",
    okText: "生成",
    cancelText: "取消",
    onOk: () => generateQRCode(row),
  });
}
async function remove(row: Shop) {
  await deleteShop(row.id);
  message.success("商户已删除，历史归属保留");
  await gridApi.query();
}
</script>

<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-shop-panel">
    <Grid class="l3dp-grid" :separator="false" grid-class="p-0" table-title="">
      <template #toolbar-tools>
        <a-button
          v-if="hasAccessByCodes(['l3dp:shops:write'])"
          type="primary"
          data-testid="l3dp-shop-add"
          @click="edit()"
        >
          <template #icon
            ><IconifyIcon :inline="true" icon="lucide:plus" /></template
          >新增商户
        </a-button>
      </template>
      <template #shop="{ row }"
        ><div class="py-1">
          <div class="font-medium">{{ row.name }}</div>
          <div class="mt-1 text-xs text-muted-foreground">{{ row.code }}</div>
        </div></template
      >
      <template #status="{ row }"
        ><DictTag
          :dicts="displayStatuses"
          :value="row.status"
          :fallback="row.status"
      /></template>
      <template #action="{ row }">
        <Space v-if="hasAccessByCodes(['l3dp:shops:write'])" :size="8">
          <ghost-button
            :data-testid="`l3dp-shop-edit-${row.id}`"
            @click="edit(row)"
            >编辑</ghost-button
          >
          <Popconfirm
            title="请先停用全部成员。删除后已有客户归属和历史订单保留，是否继续？"
            @confirm="remove(row)"
            ><ghost-button :data-testid="`l3dp-shop-delete-${row.id}`" danger
              >删除</ghost-button
            ></Popconfirm
          >
          <Dropdown placement="bottomRight" :trigger="['click']">
            <a-button
              type="link"
              size="small"
              :data-testid="`l3dp-shop-more-${row.id}`"
              >更多</a-button
            >
            <template #overlay>
              <Menu>
                <MenuItem
                  key="members"
                  :data-testid="`l3dp-shop-members-${row.id}`"
                  @click="members(row)"
                  >管理账号</MenuItem
                >
                <MenuItem
                  key="qrcode"
                  :disabled="generatingQRCode === row.id"
                  @click="confirmQRCode(row)"
                  >{{
                    row.qrcodeFileId ? "更新接单码" : "生成接单码"
                  }}</MenuItem
                >
              </Menu>
            </template>
          </Dropdown>
        </Space>
        <span v-else class="text-muted-foreground">只读</span>
      </template>
    </Grid>
    <Editor @reload="gridApi.query()" />
    <Members />
  </div>
</template>
