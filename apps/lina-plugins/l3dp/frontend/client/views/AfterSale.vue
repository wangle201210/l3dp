<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";
import {
  Alert,
  Button,
  Checkbox,
  Drawer,
  Flex,
  Input,
  InputNumber,
  List,
  Typography,
} from "ant-design-vue";
import { api, date, errorText, go, key, RequestError } from "../client";
import type { OrderDetail } from "../types";

const props = defineProps<{ detail: OrderDetail; disabled: boolean }>();
const open = ref(false);
const saving = ref(false);
const error = ref("");
const expired = ref(false);
const description = ref("");
const quantities = ref<Record<number, number | undefined>>({});
const items = computed(() =>
  props.detail.items.filter((item) => item.availableQuantity > 0),
);
const selected = computed(() =>
  items.value.filter((item) => item.id in quantities.value),
);
const valid = computed(
  () =>
    selected.value.length > 0 &&
    selected.value.every((item) => {
      const count = quantities.value[item.id] ?? 0;
      return (
        Number.isSafeInteger(count) &&
        count >= 1 &&
        count <= item.availableQuantity &&
        item.reprintAvailable
      );
    }),
);
const deadline = computed(() => props.detail.afterSaleDeadline || 0);
watch(
  deadline,
  (end, _, cleanup) => {
    const left = end - Date.now();
    expired.value = left <= 0;
    if (left > 0) {
      const timer = setTimeout(() => (expired.value = true), left);
      cleanup(() => clearTimeout(timer));
    }
  },
  { immediate: true },
);

function toggle(id: number, checked: boolean) {
  if (checked) quantities.value[id] = 1;
  else delete quantities.value[id];
}

let lastDraft = "",
  requestKey = "",
  disposed = false;
onUnmounted(() => {
  disposed = true;
});
async function submit() {
  if (
    !valid.value ||
    saving.value ||
    !description.value.trim() ||
    props.disabled
  )
    return;
  if (deadline.value <= Date.now()) {
    expired.value = true;
    return;
  }
  // The server derives ownership and remaining quantities from the original order.
  const draft = {
    orderId: props.detail.order.id,
    kind: "after_sale",
    title: "受损件补印申请",
    content: description.value.trim(),
    afterSaleType: "reprint",
    afterSaleItems: selected.value.map((item) => ({
      orderItemId: item.id,
      quantity: quantities.value[item.id],
    })),
  };
  const signature = JSON.stringify(draft);
  if (signature !== lastDraft) {
    requestKey = key();
    lastDraft = signature;
  }
  saving.value = true;
  error.value = "";
  try {
    const { id } = await api<{ id: number }>("customer/tickets", {
      method: "POST",
      body: { ...draft, clientMessageKey: requestKey },
    });
    if (!disposed) go(`support?orderId=${draft.orderId}&ticketId=${id}`);
  } catch (e) {
    if (e instanceof RequestError && e.errorCode === "L3DP_CONFLICT")
      error.value =
        "申请期限或可申请件数已变化，请刷新订单核对。如有疑问，请联系客服。";
    else if (e instanceof RequestError && (e.status === 0 || e.status >= 500))
      error.value =
        "暂未确认提交结果。可重试原申请，或前往“在线客服”查看记录。";
    else error.value = errorText(e);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <Button
    v-if="detail.afterSaleTicketId"
    data-testid="l3dp-h5-reprint-progress"
    @click="
      go(
        `support?orderId=${detail.order.id}&ticketId=${detail.afterSaleTicketId}`,
      )
    "
    >查看补印进度</Button
  >
  <Button
    v-else-if="!expired && items.length"
    data-testid="l3dp-h5-reprint"
    :disabled="disabled"
    @click="open = true"
    >申请补印</Button
  >
  <Drawer
    :open="open"
    title="申请免费补印"
    width="min(520px, 100vw)"
    :closable="!saving"
    :keyboard="!saving"
    :mask-closable="!saving"
    @close="open = false"
  >
    <Flex vertical gap="middle">
      <Alert
        type="info"
        message="签收后仅支持补印，不支持退款"
        description="平台审核通过后，按原打印规格免费补印受损件，并免费寄到原收货地址。"
      />
      <Typography.Text type="secondary">
        请在顺丰签收后 72 小时内（{{ date(deadline) }}
        前）提交。已确认完成也能申请，审核不受此期限限制。
      </Typography.Text>
      <Flex vertical>
        <Typography.Text strong>选择受损件和数量</Typography.Text>
        <Typography.Text type="secondary"
          >同一订单同时只能处理一份售后申请，请一次选全需要补印的受损件。</Typography.Text
        >
      </Flex>
      <List size="small" :data-source="items">
        <template #renderItem="{ item }">
          <List.Item>
            <Flex vertical gap="small" class="full-width">
              <Checkbox
                :disabled="saving || !item.reprintAvailable"
                :checked="item.id in quantities"
                :data-testid="`l3dp-h5-reprint-item-${item.id}`"
                @change="(event) => toggle(item.id, !!event.target.checked)"
              >
                <Flex vertical class="model-name">
                  <Typography.Text strong
                    >{{ item.modelFilename || "模型" }} #{{
                      item.modelId
                    }}</Typography.Text
                  >
                  <Typography.Text type="secondary">
                    {{ item.material.name }} ·
                    {{
                      !item.reprintAvailable
                        ? "原件不可用，无法补印"
                        : `可申请 ${item.availableQuantity} 件`
                    }}
                  </Typography.Text>
                </Flex>
              </Checkbox>
              <Flex
                v-if="item.id in quantities"
                align="center"
                wrap="wrap"
                gap="small"
                justify="space-between"
              >
                <Typography.Text type="secondary">补印件数</Typography.Text>
                <InputNumber
                  v-model:value="quantities[item.id]"
                  :data-testid="`l3dp-h5-reprint-quantity-${item.id}`"
                  :min="1"
                  :max="item.availableQuantity"
                  :precision="0"
                  :disabled="saving"
                  aria-label="受损件数"
                  inputmode="numeric"
                />
              </Flex>
            </Flex>
          </List.Item>
        </template>
      </List>
      <label for="damage-description"><strong>问题描述</strong></label>
      <Input.TextArea
        id="damage-description"
        v-model:value="description"
        placeholder="请说明哪些部位受损、损坏程度等"
        :rows="2"
        :maxlength="10000"
        :disabled="saving"
        data-testid="l3dp-h5-reprint-description"
      />
    </Flex>
    <template #footer>
      <Flex vertical gap="small">
        <Alert
          v-if="expired"
          message="已超过 72 小时申请期限，如需帮助请联系客服。"
          type="warning"
        />
        <Alert v-else-if="error" :message="error" type="error" />
        <Flex justify="space-between" align="center" wrap="wrap" gap="small">
          <Typography.Text v-if="!valid" type="secondary">{{
            selected.length ? "请核对受损件数" : "请选择受损件"
          }}</Typography.Text>
          <Typography.Text v-else>补印及寄送免费</Typography.Text>
          <Button
            type="primary"
            :loading="saving"
            :disabled="disabled || expired || !valid || !description.trim()"
            data-testid="l3dp-h5-reprint-submit"
            @click="submit"
            >提交补印申请</Button
          >
        </Flex>
      </Flex>
    </template>
  </Drawer>
</template>

<style scoped>
.model-name {
  overflow-wrap: anywhere;
}
</style>
