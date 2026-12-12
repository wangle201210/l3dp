<script setup lang="ts">
import type { PostProcess, PricingPolicy } from "../pricing-client";
import { computed, nextTick, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import {
  Alert,
  Button,
  Descriptions,
  DescriptionsItem,
  Flex,
  message,
  Popconfirm,
  Space,
  Spin,
  Tag,
} from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import { useVbenVxeGrid } from "#/adapter/vxe-table";
import { fenToYuan } from "../catalog-client";
import { getPricing, updatePricing, yuanToFen } from "../pricing-client";
import PricingPostModal from "./pricing-post-modal.vue";
const { hasAccessByCodes } = useAccess();
const canWrite = computed(() => hasAccessByCodes(["l3dp:pricing:write"]));
const loading = ref(true),
  saving = ref(false),
  failed = ref(false);
const policy = ref<PricingPolicy>();
const posts = ref<PostProcess[]>([]);
const [Editor, editorApi] = useVbenModal({
  connectedComponent: PricingPostModal,
});
const rule = z
  .string()
  .refine(
    (value) => yuanToFen(value) !== null,
    "请输入0至10000000元，最多2位小数",
  );
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-6 xl:grid-cols-3",
  commonConfig: { labelWidth: 144, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "start",
      label: "每件开机费（元）",
      component: "Input",
      rules: rule,
    },
    {
      fieldName: "shipping",
      label: "每单运费（元）",
      component: "Input",
      rules: rule,
    },
    {
      fieldName: "expedited",
      label: "每单加急费（元）",
      component: "Input",
      rules: rule,
    },
  ],
});
const [Grid, gridApi] = useVbenVxeGrid({
  gridOptions: {
    align: "left",
    showOverflow: "tooltip",
    height: "auto",
    pagerConfig: { enabled: false },
    rowConfig: { keyField: "code", height: 48 },
    columns: [
      { field: "name", title: "后处理服务", minWidth: 150 },
      { field: "code", title: "服务代码", minWidth: 140 },
      {
        field: "unitAmountFen",
        title: "每件费用（元）",
        width: 150,
        align: "right",
        formatter: ({ cellValue }: { cellValue: number }) =>
          `¥${fenToYuan(cellValue)}`,
      },
      {
        field: "enabled",
        title: "状态",
        align: "center",
        width: 110,
        slots: { default: "state" },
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
    id: "l3dp-pricing-post-processes",
  },
});
function syncGrid() {
  gridApi.setGridOptions({ data: posts.value });
}
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    policy.value = await getPricing();
    posts.value = policy.value.postProcesses.map((item) => ({ ...item }));
    await nextTick();
    await formApi.setValues({
      start: fenToYuan(policy.value.startFeePerPieceFen),
      shipping: fenToYuan(policy.value.shippingFeeFen),
      expedited: fenToYuan(policy.value.expeditedFeeFen),
    });
    syncGrid();
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
function edit(record?: PostProcess) {
  editorApi.setData({ record, codes: posts.value.map((item) => item.code) });
  editorApi.open();
}
function savePost(item: PostProcess) {
  const index = posts.value.findIndex((row) => row.code === item.code);
  if (index >= 0) posts.value[index] = item;
  else posts.value.push(item);
  syncGrid();
}
function remove(code: string) {
  posts.value = posts.value.filter((item) => item.code !== code);
  syncGrid();
}
async function save() {
  if (!canWrite.value || !policy.value) return;
  const result = await formApi.validate();
  if (!result.valid) return;
  const values = await formApi.getValues<{
    start: string;
    shipping: string;
    expedited: string;
  }>();
  const start = yuanToFen(values.start),
    shipping = yuanToFen(values.shipping),
    expedited = yuanToFen(values.expedited);
  if (start === null || shipping === null || expedited === null) return;
  saving.value = true;
  try {
    policy.value = await updatePricing({
      version: policy.value.version,
      startFeePerPieceFen: start,
      shippingFeeFen: shipping,
      expeditedFeeFen: expedited,
      postProcesses: posts.value,
    });
    message.success("计价规则已保存，仅影响后续报价和新订单");
  } finally {
    saving.value = false;
  }
}
onMounted(load);
</script>
<template>
  <div class="l3dp-panel l3dp-pricing-panel" data-testid="l3dp-pricing-panel">
    <Flex vertical gap="middle" class="min-h-0 flex-1">
      <Alert v-if="failed" type="error" show-icon message="计价规则读取失败"
        ><template #description
          ><Button size="small" @click="load">重新加载</Button></template
        ></Alert
      >
      <Spin wrapper-class-name="l3dp-pricing-content" :spinning="loading">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
          <h2 class="flex items-center gap-2 text-sm font-semibold">
            <IconifyIcon
              icon="lucide:calculator"
              class="text-base text-(color:--l3dp-blue)"
            />
            基础收费
          </h2>
          <Button
            type="primary"
            ghost
            size="small"
            :disabled="saving"
            @click="load"
            ><template #icon
              ><IconifyIcon :inline="true" icon="lucide:refresh-cw" /></template
            >重新读取</Button
          >
        </div>
        <Form v-show="canWrite" />
        <Descriptions
          v-if="!canWrite && policy"
          size="small"
          :column="{ xs: 1, sm: 3 }"
          class="mb-5"
        >
          <DescriptionsItem label="每件开机费"
            >¥{{ fenToYuan(policy.startFeePerPieceFen) }}</DescriptionsItem
          >
          <DescriptionsItem label="每单运费"
            >¥{{ fenToYuan(policy.shippingFeeFen) }}</DescriptionsItem
          >
          <DescriptionsItem label="每单加急费"
            >¥{{ fenToYuan(policy.expeditedFeeFen) }}</DescriptionsItem
          >
        </Descriptions>
        <p class="mb-5 text-xs text-muted-foreground">
          开机与后处理按件计费；运费、加急按单计费且不计佣。0表示不收费。
        </p>
        <Grid
          class="l3dp-pricing-grid"
          table-title="后处理服务"
          :separator="false"
          grid-class="p-0"
          ><template #toolbar-tools
            ><Button
              v-if="canWrite && posts.length < 50"
              data-testid="l3dp-pricing-post-add"
              @click="edit()"
              ><template #icon
                ><IconifyIcon :inline="true" icon="lucide:plus" /></template
              >新增后处理</Button
            ></template
          ><template #state="{ row }"
            ><Tag :color="row.enabled ? 'green' : 'default'">{{
              row.enabled ? "启用" : "停用"
            }}</Tag></template
          ><template #action="{ row }"
            ><Space v-if="canWrite" :size="8"
              ><ghost-button @click="edit(row)">编辑</ghost-button
              ><Popconfirm
                title="移除此后处理选项？已成交订单保持原快照。"
                @confirm="remove(row.code)"
                ><ghost-button danger>移除</ghost-button></Popconfirm
              ></Space
            ><span v-else class="text-xs text-muted-foreground"
              >只读</span
            ></template
          ></Grid
        >
        <div
          class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-border pt-4"
          data-testid="l3dp-pricing-footer"
        >
          <span class="text-xs text-muted-foreground"
            >修改仅影响新报价，已有订单保持原价</span
          ><Button
            v-if="canWrite"
            type="primary"
            :loading="saving"
            :disabled="loading || failed"
            data-testid="l3dp-pricing-save"
            @click="save"
            >保存计价规则</Button
          >
        </div>
      </Spin>
      <Editor @saved="savePost" />
    </Flex>
  </div>
</template>
