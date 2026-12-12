<script setup lang="ts">
import { createPagerConfig, useGridLayout } from "../use-grid-layout";
import { computed, onMounted, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { DictTag } from "#/components/dict";
import { statusTags } from "../../shared/status-colors";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import { useAccess } from "@vben/access";
import type { Review } from "../support-client";
import { listReviews } from "../support-client";
import ReviewModal from "./review-modal.vue";
const { hasAccessByCodes } = useAccess();
const visibility = ref<Array<{ value: string; label: string }>>([]);
const displayStatuses = computed(() => statusTags(visibility.value));
const [ReviewEditor, reviewApi] = useVbenModal({
  connectedComponent: ReviewModal,
});
const [Reviews, reviewsApi] = useVbenVxeGrid({
  formOptions: {
    schema: [
      {
        fieldName: "orderNo",
        label: "订单号",
        component: "Input",
        componentProps: { allowClear: true, maxlength: 40 },
      },
      {
        fieldName: "customerId",
        label: "客户编号",
        component: "InputNumber",
        componentProps: { min: 1, precision: 0 },
      },
      {
        fieldName: "visibility",
        label: "展示状态",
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
      { field: "orderNo", title: "订单号", minWidth: 230, align: "left" },
      { field: "customerId", title: "客户", width: 95, align: "center" },
      {
        field: "score",
        title: "评分",
        align: "right",
        width: 95,
        formatter: ({ cellValue }: { cellValue: number }) => `${cellValue} / 5`,
      },
      {
        field: "content",
        title: "客户评价",
        minWidth: 250,
        showOverflow: "tooltip",
      },
      {
        field: "reply",
        title: "平台回复",
        minWidth: 220,
        showOverflow: "tooltip",
      },
      {
        field: "visibility",
        title: "展示状态",
        align: "center",
        width: 120,
        slots: { default: "visibility" },
      },
      {
        field: "createdAt",
        title: "评价时间",
        width: 180,
        formatter: ({ cellValue }: { cellValue: number }) =>
          formatTimestamp(cellValue),
      },
      {
        field: "action",
        title: "操作",
        align: "center",
        width: 100,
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
          listReviews({
            page: page.currentPage,
            pageSize: page.pageSize,
            ...values,
          }),
      },
    },
    id: "l3dp-order-review-grid",
  },
});
const panel = ref<HTMLElement>();
useGridLayout(panel, () => {
  void reviewsApi.grid.recalculate(true);
});
onMounted(async () => {
  visibility.value = await useDictStore().getDictOptionsAsync(
    "l3dp_review_visibility",
  );
  reviewsApi.formApi.updateSchema([
    {
      fieldName: "visibility",
      componentProps: { options: visibility.value, allowClear: true },
    },
  ]);
});
function editReview(row: Review) {
  reviewApi.setData({ review: row });
  reviewApi.open();
}
</script>
<template>
  <div ref="panel" class="l3dp-panel" data-testid="l3dp-review-panel">
    <Reviews
      class="l3dp-grid"
      :separator="false"
      grid-class="p-0"
      table-title=""
      ><template #visibility="{ row }"
        ><DictTag
          :dicts="displayStatuses"
          :value="row.visibility"
          :fallback="row.visibility" /></template
      ><template #action="{ row }"
        ><ghost-button
          v-if="hasAccessByCodes(['l3dp:support:write'])"
          :data-testid="`l3dp-review-edit-${row.id}`"
          @click="editReview(row)"
          >处理</ghost-button
        ><span v-else class="text-muted-foreground">只读</span></template
      ></Reviews
    >
    <ReviewEditor
      v-if="hasAccessByCodes(['l3dp:support:write'])"
      @reload="reviewsApi.query()"
    />
  </div>
</template>
