<script setup lang="ts">
import type { PostProcess, PricingPolicy } from "../pricing-client";
import { computed, nextTick, onMounted, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import { Alert, Button, message, Popconfirm, Spin, Tag } from "ant-design-vue";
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
    border: false,
    height: 300,
    pagerConfig: { enabled: false },
    rowConfig: { keyField: "code" },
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
        width: 110,
        slots: { default: "state" },
      },
      {
        field: "action",
        title: "操作",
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
  <div class="p-4 sm:p-6" data-testid="l3dp-pricing-panel">
    <Alert
      v-if="failed"
      type="error"
      show-icon
      message="计价规则读取失败"
      class="mb-5"
      ><template #description
        ><Button size="small" @click="load">重新加载</Button></template
      ></Alert
    >
    <Spin :spinning="loading">
      <div class="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 class="text-base font-semibold">基础收费</h2>
          <p class="mb-0 mt-2 text-xs leading-6 text-muted-foreground">
            材料克价在“材料管理”中维护；这里设置附加服务。金额精确到分，0表示该项不收费。
          </p>
        </div>
        <Button size="small" :disabled="saving" @click="load"
          ><IconifyIcon icon="lucide:refresh-cw" class="mr-1" />重新读取</Button
        >
      </div>
      <Form v-show="canWrite" />
      <dl v-if="!canWrite && policy" class="mb-6 grid gap-4 sm:grid-cols-3">
        <div>
          <dt class="text-xs text-muted-foreground">每件开机费</dt>
          <dd class="mt-2 text-xl font-semibold">
            ¥{{ fenToYuan(policy.startFeePerPieceFen) }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">每单运费</dt>
          <dd class="mt-2 text-xl font-semibold">
            ¥{{ fenToYuan(policy.shippingFeeFen) }}
          </dd>
        </div>
        <div>
          <dt class="text-xs text-muted-foreground">每单加急费</dt>
          <dd class="mt-2 text-xl font-semibold">
            ¥{{ fenToYuan(policy.expeditedFeeFen) }}
          </dd>
        </div>
      </dl>
      <div
        class="mb-6 rounded-lg border border-primary/15 bg-primary/5 p-4 text-xs leading-6 text-muted-foreground"
      >
        开机费、所选后处理计入商品金额；运费和加急费单独列示，不进入商户分佣基数。审核通过后不补款或退差价。
      </div>
      <Grid table-title="后处理服务" :separator="false" grid-class="p-0"
        ><template #toolbar-tools
          ><Button
            v-if="canWrite && posts.length < 50"
            data-testid="l3dp-pricing-post-add"
            @click="edit()"
            ><IconifyIcon icon="lucide:plus" class="mr-1" />新增后处理</Button
          ></template
        ><template #state="{ row }"
          ><Tag :color="row.enabled ? 'green' : 'default'">{{
            row.enabled ? "启用" : "停用"
          }}</Tag></template
        ><template #action="{ row }"
          ><template v-if="canWrite"
            ><ghost-button @click="edit(row)">编辑</ghost-button
            ><Popconfirm
              title="移除此后处理选项？已成交订单保持原快照。"
              @confirm="remove(row.code)"
              ><ghost-button danger>移除</ghost-button></Popconfirm
            ></template
          ><span v-else class="text-xs text-muted-foreground"
            >只读</span
          ></template
        ></Grid
      >
      <div
        class="mt-6 flex flex-wrap items-center justify-between gap-4 border-t border-border pt-5"
      >
        <span class="text-xs text-muted-foreground"
          >当前版本 {{ policy?.version ?? "—" }} · 整页设置统一保存</span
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
  </div>
</template>
