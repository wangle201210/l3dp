<script setup lang="ts">
import "../dialog.css";
import type { FactorySuggestions } from "../catalog-client";
import type { Order } from "../order-client";

import { ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { Alert, Button, message, Spin, Tag } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { listFactories, suggestFactories } from "../catalog-client";
import { assignFactory } from "../order-client";

const emit = defineEmits<{ saved: [orderId: number] }>();
const order = ref<Order | null>(null);
let sequence = 0,
  generation = 0;
const suggestions = ref<FactorySuggestions>();
const suggesting = ref(false);
const suggestionFailed = ref(false);
let options: Array<{ label: string; value: number }> = [];
const reasonLabels: Record<string, string> = {
  unknown_process: "订单尚未设置成交工艺，请人工选择能承接整单的工厂。",
  no_match: "暂无工艺匹配且排单未满的工厂，可使用下方搜索人工协调。",
  too_many_factories: "工厂数量较多，请使用下方搜索选择。",
};
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "factoryId",
      label: "承接工厂",
      component: "Select",
      rules: "selectRequired",
      componentProps: {
        showSearch: true,
        filterOption: false,
        options: [],
        onSearch: search,
        placeholder: "搜索能承接整单的工厂",
      },
    },
    {
      fieldName: "note",
      label: "协调说明",
      component: "Textarea",
      componentProps: { rows: 3, maxlength: 1000 },
    },
  ],
});
const [Modal, modalApi] = useVbenModal({
  title: "分配承接工厂",
  onOpenChange: async (open: boolean) => {
    const current = ++generation;
    sequence++;
    options = [];
    if (!open) {
      order.value = null;
      suggesting.value = false;
      return;
    }
    order.value = modalApi.getData<{ order: Order }>()?.order ?? null;
    suggestions.value = undefined;
    suggestionFailed.value = false;
    await formApi.resetForm();
    if (current !== generation || !order.value) return;
    // Hydrate once, before remote suggestions can race a manual reassignment.
    const target = order.value;
    if (target.factoryId)
      await formApi.setValues({ factoryId: target.factoryId });
    if (current !== generation) return;
    suggesting.value = true;
    try {
      const [result] = await Promise.all([
        suggestFactories(target.id),
        search(""),
      ]);
      if (current === generation) suggestions.value = result;
    } catch {
      if (current === generation) suggestionFailed.value = true;
    } finally {
      if (current === generation) suggesting.value = false;
    }
  },
  onConfirm: async () => {
    const target = order.value;
    if (!target) return;
    const { valid } = await formApi.validate();
    if (!valid || order.value !== target) return;
    const values = await formApi.getValues<{
      factoryId: number;
      note?: string;
    }>();
    if (order.value !== target) return;
    modalApi.lock(true);
    try {
      await assignFactory(target, values.factoryId, values.note?.trim() || "");
      emit("saved", target.id);
      if (order.value !== target) return;
      message.success("承接工厂已分配");
      modalApi.close();
    } finally {
      if (order.value === target) modalApi.lock(false);
    }
  },
});
async function search(keyword: string) {
  const ticket = ++sequence;
  const result = await listFactories({
    page: 1,
    pageSize: 30,
    keyword,
    status: "active",
  });
  if (ticket !== sequence) return;
  options = result.items.map((factory) => ({
    label: `${factory.name}（${factory.code}）`,
    value: factory.id,
  }));
  // The assigned factory may be disabled or outside the first page; keep it selectable by name, never as a bare ID.
  const current = order.value;
  if (
    current?.factoryId &&
    !options.some((item) => item.value === current.factoryId)
  )
    options = [
      {
        label: `${current.factoryName || "当前工厂"}（当前分配）`,
        value: current.factoryId,
      },
      ...options,
    ];
  formApi.updateSchema([
    {
      fieldName: "factoryId",
      componentProps: {
        options,
      },
    },
  ]);
}
function useSuggestion(candidate: FactorySuggestions["candidates"][number]) {
  const factory = candidate.factory;
  const merged = options.some((item) => item.value === factory.id)
    ? options
    : [
        { label: `${factory.name}（${factory.code}）`, value: factory.id },
        ...options,
      ];
  formApi.updateSchema([
    { fieldName: "factoryId", componentProps: { options: merged } },
  ]);
  void formApi.setValues({ factoryId: factory.id });
}
</script>

<template>
  <Modal
    class="l3dp-dialog w-[600px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <div v-if="order" class="l3dp-dialog-summary mb-5">
      <div class="l3dp-dialog-kicker">打印订单</div>
      <div class="l3dp-dialog-record mt-1 text-base font-semibold">
        {{ order.orderNo }}
      </div>
      <div class="mt-2 text-xs text-muted-foreground">
        {{ order.factoryName || "尚未分配承接工厂" }}
      </div>
    </div>
    <section
      class="mb-5 rounded-lg border border-border p-4"
      data-testid="l3dp-factory-suggestions"
    >
      <div class="mb-3 text-sm font-semibold">推荐承接工厂</div>
      <Spin :spinning="suggesting">
        <Alert
          v-if="suggestionFailed"
          type="warning"
          show-icon
          message="推荐暂时无法读取，请使用下方工厂搜索。"
        />
        <p
          v-else-if="suggestions?.reason"
          class="mb-0 text-xs leading-6 text-muted-foreground"
        >
          {{ reasonLabels[suggestions.reason] || "暂无推荐，请人工协调。" }}
        </p>
        <div
          v-for="candidate in suggestions?.candidates.slice(0, 3)"
          :key="candidate.factory.id"
          class="flex flex-wrap items-center justify-between gap-3 border-t border-border py-3 first:border-0 first:pt-0"
        >
          <div>
            <div class="text-sm font-medium">
              {{ candidate.factory.name
              }}<Tag v-if="candidate.sameCity" class="ml-2" color="blue"
                >同城</Tag
              >
            </div>
            <div class="mt-1 text-xs text-muted-foreground">
              待生产 {{ candidate.factory.pendingProductionCount }} · 生产中
              {{ candidate.factory.producingCount }} · 工艺已匹配
            </div>
          </div>
          <Button
            size="small"
            :data-testid="`l3dp-use-factory-${candidate.factory.id}`"
            @click="useSuggestion(candidate)"
            >使用推荐</Button
          >
        </div>
        <p class="mb-0 mt-3 text-xs leading-5 text-muted-foreground">
          依据已配置工艺与当前排单负载推荐；选择后仍需确认分配，不自动开始生产。
        </p>
      </Spin>
    </section>
    <Form />
    <p class="l3dp-dialog-note mb-0 mt-4">
      工厂需能承接订单全部模型与材料。开始生产后不能通过改派回退生产状态。
    </p>
  </Modal>
</template>
