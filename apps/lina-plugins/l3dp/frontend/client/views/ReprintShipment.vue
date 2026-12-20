<script setup lang="ts">
import { onUnmounted, ref, watch } from "vue";
import { Alert, Button, Flex, Tag, Timeline } from "ant-design-vue";
import { api, date, errorText, label } from "../client";
import type { Shipment, Ticket } from "../types";

const props = defineProps<{ ticket: Ticket }>();
const detail = ref<Shipment>();
const error = ref("");
const loading = ref(false);
let request: AbortController | undefined;

// The ticket can change state on a conversation poll. Refresh on transition or explicit action only.
async function load() {
  request?.abort();
  const controller = new AbortController();
  request = controller;
  loading.value = true;
  const { id, orderId } = props.ticket;
  try {
    const current = await api<Shipment>(
      `customer/orders/${orderId}/shipment?ticketId=${id}`,
      { signal: controller.signal },
    );
    if (controller.signal.aborted) return;
    detail.value = current;
    error.value = "";
  } catch (e) {
    if (!controller.signal.aborted) error.value = errorText(e);
  } finally {
    if (request === controller) loading.value = false;
  }
}
watch(() => props.ticket.afterSaleState, load, { immediate: true });
onUnmounted(() => request?.abort());
</script>
<template>
  <Flex vertical gap="middle">
    <Flex justify="space-between" align="center" wrap="wrap" gap="small">
      <strong>补印件物流</strong>
      <Button size="small" :loading="loading" @click="load">刷新物流</Button>
    </Flex>
    <Alert v-if="error" :message="error" type="warning" />
    <Alert
      v-if="ticket.afterSaleState === 'stopped'"
      type="warning"
      message="本次补寄已结束，未登记签收"
    />
    <Alert
      v-else-if="detail?.shipment?.status === 'exception'"
      type="info"
      message="补寄物流异常，等待平台重新寄送"
    />
    <template
      v-else-if="
        detail?.shipment?.trackingNo && detail.shipment.status !== 'cancelled'
      "
    >
      <Flex gap="small" align="center" wrap="wrap">
        <span data-testid="l3dp-h5-reprint-shipment"
          >顺丰 {{ detail.shipment.trackingNo }}</span
        >
        <Tag>{{ label("shipment_status", detail.shipment.status) }}</Tag>
      </Flex>
      <Timeline v-if="detail.events?.length">
        <Timeline.Item
          v-for="(event, index) in detail.events"
          :key="`${event.at}-${index}`"
        >
          {{ date(event.at) }}　{{ event.description }}
        </Timeline.Item>
      </Timeline>
    </template>
    <span v-else-if="!error && !loading" class="muted">暂无补寄运单</span>
  </Flex>
</template>
