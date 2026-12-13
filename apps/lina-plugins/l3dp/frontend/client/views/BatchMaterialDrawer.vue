<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Alert,
  Button,
  Checkbox,
  Drawer,
  Flex,
  Input,
  List,
  Pagination,
  Segmented,
  Select,
  Typography,
} from "ant-design-vue";
import { SearchOutlined } from "@ant-design/icons-vue";
import type { Material, MaterialLabel, Model } from "../types";
import {
  planMaterialBatch,
  type MaterialBatch,
  type PrintSelection,
} from "./quote-batch-materials";

const props = defineProps<{
  models: Model[];
  materials: Material[];
  knownMaterials: Map<number, MaterialLabel>;
  page: number;
  total: number;
  loading: boolean;
  names: Record<number, string>;
  selections: Record<number, PrintSelection[]>;
}>();
const emit = defineEmits<{
  apply: [changes: Map<number, PrintSelection[]>];
  page: [page: number, draft: number[]];
  close: [];
}>();
const mode = ref<MaterialBatch["mode"]>("replace");
const replaceId = ref<number>();
const appendIds = ref<number[]>([]);
const menuOpen = ref(false);
const allIds = computed(() => props.models.map((model) => model.id));
const checked = ref([...allIds.value]);
const search = ref("");
const options = computed(() => {
  const visible = new Map<number, MaterialLabel>(
    props.materials.map((item) => [item.id, item]),
  );
  for (const id of selectedMaterials.value) {
    const selected = props.knownMaterials.get(id);
    if (selected) visible.set(id, selected);
  }
  return [...visible.values()].map((item) => ({
    value: item.id,
    disabled:
      mode.value === "append" &&
      appendIds.value.length >= 100 &&
      !appendIds.value.includes(item.id),
    label: [
      item.processCode.toUpperCase(),
      item.name,
      item.name.includes(item.color) ? "" : item.color,
    ]
      .filter(Boolean)
      .join(" · "),
  }));
});
const rows = computed(() =>
  props.models.map((model) => ({
    id: model.id,
    name:
      model.filename ||
      props.names[model.id] ||
      `模型 #${model.id}.${model.extension}`,
    summary: props.selections[model.id]!.map(
      (line) =>
        `${props.knownMaterials.get(line.materialId || 0)?.name || "未选材料"} × ${line.quantity ?? "—"}`,
    ).join("、"),
  })),
);
const filtered = computed(() =>
  rows.value.filter((row) =>
    row.name.toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
);
const selectedIds = computed(() =>
  checked.value.filter((id) => allIds.value.includes(id)),
);
const hiddenCount = computed(
  () =>
    selectedIds.value.length -
    filtered.value.filter((row) => checked.value.includes(row.id)).length,
);
const selectedMaterials = computed(() =>
  mode.value === "append"
    ? appendIds.value
    : replaceId.value
      ? [replaceId.value]
      : [],
);
const plan = computed(() =>
  planMaterialBatch(props.selections, allIds.value, {
    mode: mode.value,
    modelIds: selectedIds.value,
    materialIds: selectedMaterials.value,
  }),
);
const canApply = computed(
  () => !props.loading && !plan.value.issue && plan.value.changes.size > 0,
);
</script>

<template>
  <Drawer
    open
    title="批量选材"
    width="min(520px, 100vw)"
    :keyboard="!menuOpen"
    @close="emit('close')"
  >
    <Flex vertical gap="middle">
      <Segmented
        v-model:value="mode"
        block
        :options="[
          { value: 'replace', label: '统一换料' },
          { value: 'append', label: '追加材料' },
        ]"
      />
      <Flex
        v-if="total > 100 || page > 1"
        align="center"
        justify="space-between"
        wrap="wrap"
      >
        <Typography.Text>可选材料（{{ total }} 种）</Typography.Text>
        <Pagination
          simple
          :total="total"
          :page-size="100"
          :current="page"
          :disabled="loading"
          data-testid="l3dp-h5-batch-material-pages"
          @change="
            (next: number) =>
              emit(
                'page',
                next,
                replaceId ? [...appendIds, replaceId] : appendIds,
              )
          "
        />
      </Flex>
      <Select
        v-if="mode === 'replace'"
        :disabled="loading"
        v-model:value="replaceId"
        :options="options"
        @dropdown-visible-change="(open: boolean) => (menuOpen = open)"
        show-search
        option-filter-prop="label"
        placeholder="选择统一使用的材料"
        data-testid="l3dp-h5-batch-replace"
      />
      <Select
        v-else
        :disabled="loading"
        v-model:value="appendIds"
        mode="multiple"
        :options="options"
        :max-tag-count="2"
        @dropdown-visible-change="(open: boolean) => (menuOpen = open)"
        option-filter-prop="label"
        placeholder="选择要追加的材料（可多选）"
        data-testid="l3dp-h5-batch-append"
      />
      <Input
        v-if="models.length > 5"
        v-model:value="search"
        placeholder="搜索模型文件名"
        allow-clear
      >
        <template #prefix><SearchOutlined /></template>
      </Input>
      <Flex align="center" justify="space-between" wrap="wrap" gap="small">
        <Checkbox
          :checked="selectedIds.length === models.length"
          :indeterminate="
            selectedIds.length > 0 && selectedIds.length < models.length
          "
          @change="
            (event) => (checked = event.target.checked ? [...allIds] : [])
          "
          >全选（{{ selectedIds.length }}/{{ models.length }}）</Checkbox
        >
        <Button
          v-if="search.trim()"
          type="link"
          size="small"
          :disabled="!filtered.length"
          @click="checked = filtered.map((item) => item.id)"
          >仅选匹配项</Button
        >
        <Button
          v-else
          type="link"
          size="small"
          :disabled="!selectedIds.length"
          @click="checked = []"
          >清空选择</Button
        >
      </Flex>
      <List
        size="small"
        :data-source="filtered"
        :locale="{ emptyText: '没有匹配的模型' }"
      >
        <template #renderItem="{ item }">
          <List.Item>
            <Checkbox
              class="full-width"
              :checked="checked.includes(item.id)"
              :data-testid="`l3dp-h5-batch-model-${item.id}`"
              @change="
                (event) =>
                  (checked = event.target.checked
                    ? [...checked, item.id]
                    : checked.filter((id) => id !== item.id))
              "
            >
              <Flex vertical class="batch-file">
                <Typography.Text strong>{{ item.name }}</Typography.Text>
                <Typography.Text type="secondary">{{
                  item.summary
                }}</Typography.Text>
              </Flex>
            </Checkbox>
          </List.Item>
        </template>
      </List>
    </Flex>
    <template #footer>
      <Flex vertical gap="small">
        <Alert
          v-if="plan.issue"
          type="warning"
          show-icon
          :message="plan.issue"
        />
        <Alert
          v-else-if="plan.merged"
          type="warning"
          show-icon
          :message="`${plan.merged} 个模型的多种材料将合并为一种，各模型总件数不变。`"
        />
        <Typography.Text v-else type="secondary">
          <template v-if="!selectedIds.length">请选择模型</template>
          <template v-else-if="selectedMaterials.length && !canApply"
            >所选模型已包含选中的材料</template
          >
          <template v-else-if="mode === 'append' && appendIds.length">
            新增
            {{ selectedIds.length * appendIds.length - plan.skipped }} 项，每项
            1 件<span v-if="plan.skipped"
              >，跳过 {{ plan.skipped }} 个已有项</span
            >
          </template>
          <template v-else-if="mode === 'append'"
            >每种新材料加 1 件，已有材料不变</template
          >
          <template v-else>保留各模型的打印数量</template>
        </Typography.Text>
        <Typography.Text v-if="hiddenCount" type="warning"
          >另有 {{ hiddenCount }} 个已选模型不在搜索结果中</Typography.Text
        >
        <Flex gap="small">
          <Button @click="emit('close')">取消</Button>
          <Button
            type="primary"
            block
            :disabled="!canApply"
            data-testid="l3dp-h5-batch-apply"
            @click="canApply && emit('apply', plan.changes)"
          >
            {{ plan.merged ? "确认合并" : "应用" }}（{{ selectedIds.length }}
            个模型）
          </Button>
        </Flex>
      </Flex>
    </template>
  </Drawer>
</template>

<style scoped>
.batch-file {
  overflow-wrap: anywhere;
}
</style>
