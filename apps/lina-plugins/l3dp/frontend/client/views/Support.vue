<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Flex,
  Form,
  Grid,
  Input,
  List,
  ListItemMeta,
  Modal,
  Pagination,
  Select,
  Spin,
  Tag,
  Typography,
  message,
} from "ant-design-vue";
import {
  PlusOutlined,
  CustomerServiceOutlined,
  MessageOutlined,
  SendOutlined,
  CloseOutlined,
} from "@ant-design/icons-vue";
import {
  api,
  date,
  dictionaries,
  errorText,
  key,
  label,
  loadDictionaries,
  RequestError,
} from "../client";
import type { Page, Ticket, TicketDetail } from "../types";
import ReprintShipment from "./ReprintShipment.vue";
import { statusColors } from "../../shared/status-colors";
import {
  catchUpMessages,
  type MessageGap,
} from "../../shared/conversation-pages";
const screens = Grid.useBreakpoint();
const tickets = ref<Ticket[]>([]),
  total = ref(0),
  page = ref(1),
  selected = ref<TicketDetail | null>(null),
  activeTicket = ref(0),
  conversationError = ref(""),
  reading = ref(false),
  loadingOlder = ref(false),
  creating = ref(false),
  loading = ref(false),
  saving = ref(false),
  error = ref(""),
  text = ref("");
const params = new URLSearchParams(location.hash.split("?")[1] || "");
const orderId = Number(params.get("orderId")) || 0;
const requestedTicket = Number(params.get("ticketId"));
function progress(ticket: Ticket) {
  switch (ticket.afterSaleState) {
    case "approved":
      return "补印中";
    case "stopped":
      return "补寄异常已关闭";
    case "done":
      return "补印件已签收";
    case "pending":
    case "ready":
    case "rejected":
      return (
        dictionaries.l3dp_after_sale_state?.[ticket.afterSaleState] ||
        { pending: "待审核", ready: "补寄中", rejected: "已驳回" }[
          ticket.afterSaleState
        ]
      );
    default:
      return label("ticket_status", ticket.status);
  }
}
const form = reactive({
  title: "",
  content: "",
  kind: orderId ? "after_sale" : "consultation",
  orderId,
});
let createKey = "",
  createDraft = "",
  messageKey = "",
  messageDraft = "";
function supportErrorText(e: unknown, sending = false) {
  if (e instanceof RequestError && (e.status === 0 || e.status >= 500))
    return sending
      ? "消息发送结果待确认，可重试本次发送或等待消息刷新。"
      : "消息暂未更新，将自动重试。";
  return errorText(e);
}
let listSequence = 0;
async function load(target = page.value) {
  const sequence = ++listSequence;
  loading.value = true;
  try {
    const result = await api<Page<Ticket>>(
      `customer/tickets?page=${target}&pageSize=10`,
    );
    if (disposed || sequence !== listSequence) return;
    tickets.value = result.items || [];
    total.value = result.total;
    page.value = target;
    error.value = "";
  } catch (e) {
    if (!disposed && sequence === listSequence)
      error.value = supportErrorText(e);
  } finally {
    if (!disposed && sequence === listSequence) loading.value = false;
  }
}
function changePage(target: number) {
  void load(target);
}
// Only the open conversation owns a timer; manual actions cancel in-flight reads.
let pollTimer: ReturnType<typeof setTimeout> | undefined;
let dialogEpoch = 0;
let disposed = false;
let readController: AbortController | undefined;
let pendingRead: Promise<void> | undefined;
let missingPages: MessageGap[] = [];
function current(id: number, epoch: number) {
  return !disposed && activeTicket.value === id && dialogEpoch === epoch;
}
function stopPolling() {
  clearTimeout(pollTimer);
  pollTimer = undefined;
}
function mergeMessages(
  previous: TicketDetail["messages"],
  incoming: TicketDetail["messages"],
) {
  const byID = new Map(previous.map((message) => [message.id, message]));
  for (const message of incoming) byID.set(message.id, message);
  return [...byID.values()];
}
async function readConversation(id: number, epoch: number) {
  if (!current(id, epoch) || document.hidden) return;
  const controller = new AbortController();
  readController = controller;
  reading.value = true;
  try {
    const result = await api<TicketDetail>(`customer/tickets/${id}`, {
      signal: controller.signal,
    });
    if (!current(id, epoch)) return;
    const previous = selected.value;
    const updates = await catchUpMessages(
      previous?.messages || [],
      result,
      missingPages,
      (before) =>
        api<Pick<TicketDetail, "messages" | "nextBeforeId">>(
          `customer/tickets/${id}/messages?beforeId=${before}&limit=50`,
          { signal: controller.signal },
        ),
      () => current(id, epoch) && !controller.signal.aborted,
    );
    if (!current(id, epoch) || controller.signal.aborted) return;
    missingPages = updates.gaps;
    selected.value = {
      ...result,
      messages: mergeMessages(previous?.messages || [], updates.messages),
      nextBeforeId: previous ? previous.nextBeforeId : result.nextBeforeId,
    };
    if (result.ticket?.afterSaleType) {
      const index = tickets.value.findIndex((item) => item.id === id);
      if (index >= 0) tickets.value[index] = result.ticket;
    }
    conversationError.value = "";
  } catch (e) {
    if (current(id, epoch) && !controller.signal.aborted)
      conversationError.value = supportErrorText(e);
  } finally {
    if (current(id, epoch)) reading.value = false;
    if (readController === controller) readController = undefined;
  }
}
function refreshConversation(epoch = dialogEpoch) {
  const id = activeTicket.value;
  if (!current(id, epoch) || reading.value) return Promise.resolve();
  const operation = readConversation(id, epoch);
  pendingRead = operation;
  return operation.finally(() => {
    if (pendingRead === operation) pendingRead = undefined;
  });
}
function schedulePolling(epoch: number) {
  if (epoch !== dialogEpoch) return;
  stopPolling();
  if (
    !activeTicket.value ||
    disposed ||
    document.hidden ||
    epoch !== dialogEpoch
  )
    return;
  pollTimer = setTimeout(async () => {
    if (!saving.value && !loadingOlder.value && !reading.value)
      await refreshConversation(epoch);
    schedulePolling(epoch);
  }, 5000);
}
function closeConversation() {
  dialogEpoch++;
  activeTicket.value = 0;
  missingPages = [];
  selected.value = null;
  reading.value = false;
  loadingOlder.value = false;
  conversationError.value = "";
  readController?.abort();
  stopPolling();
}
async function open(id: number) {
  closeConversation();
  activeTicket.value = id;
  text.value = "";
  messageDraft = "";
  const epoch = dialogEpoch;
  await pendingRead;
  await refreshConversation(epoch);
  schedulePolling(epoch);
}
async function visibilityChanged() {
  stopPolling();
  if (document.hidden) {
    readController?.abort();
    return;
  }
  if (activeTicket.value) {
    const epoch = dialogEpoch;
    if (saving.value || loadingOlder.value) {
      schedulePolling(epoch);
      return;
    }
    await pendingRead;
    if (saving.value || loadingOlder.value) {
      schedulePolling(epoch);
      return;
    }
    await refreshConversation(epoch);
    schedulePolling(epoch);
  }
}
function beginCreate() {
  dialogEpoch++;
  creating.value = true;
}
async function create() {
  if (saving.value) return;
  const epoch = dialogEpoch;
  const draft = JSON.stringify(form);
  if (draft !== createDraft) {
    createDraft = draft;
    createKey = key();
  }
  saving.value = true;
  error.value = "";
  try {
    const result = await api<{ id: number }>("customer/tickets", {
      method: "POST",
      body: { ...form, clientMessageKey: createKey },
    });
    if (disposed) return;
    message.success("问题已提交");
    // Closing, switching tickets or editing the next draft retires this submission's view.
    const currentDraft = () =>
      !disposed &&
      epoch === dialogEpoch &&
      creating.value &&
      JSON.stringify(form) === draft;
    if (!currentDraft()) return;
    await load(1);
    if (!currentDraft()) return;
    createDraft = "";
    creating.value = false;
    form.title = "";
    form.content = "";
    await open(result.id);
  } catch (e) {
    if (!disposed && epoch === dialogEpoch)
      error.value = supportErrorText(e, true);
  } finally {
    saving.value = false;
  }
}
async function send() {
  if (!selected.value || !text.value.trim() || saving.value) return;
  const id = activeTicket.value,
    epoch = dialogEpoch;
  const content = text.value;
  if (content !== messageDraft) {
    messageDraft = content;
    messageKey = key();
  }
  const clientMessageKey = messageKey;
  saving.value = true;
  stopPolling();
  readController?.abort();
  try {
    await pendingRead;
    if (!current(id, epoch)) return;
    await api(`customer/tickets/${id}/messages`, {
      method: "POST",
      body: { content, clientMessageKey },
    });
    if (!current(id, epoch)) return;
    messageDraft = "";
    text.value = "";
    await refreshConversation(epoch);
  } catch (e) {
    if (current(id, epoch)) conversationError.value = supportErrorText(e, true);
  } finally {
    saving.value = false;
    if (current(id, epoch)) schedulePolling(epoch);
  }
}
async function older() {
  if (!selected.value?.nextBeforeId || loadingOlder.value || saving.value)
    return;
  const id = activeTicket.value,
    epoch = dialogEpoch,
    beforeId = selected.value.nextBeforeId;
  loadingOlder.value = true;
  stopPolling();
  readController?.abort();
  await pendingRead;
  if (!current(id, epoch)) return;
  const controller = new AbortController();
  readController = controller;
  reading.value = true;
  const operation = (async () => {
    try {
      const result = await api<{
        messages: TicketDetail["messages"];
        nextBeforeId: number;
      }>(`customer/tickets/${id}/messages?beforeId=${beforeId}&limit=50`, {
        signal: controller.signal,
      });
      if (!current(id, epoch) || !selected.value) return;
      selected.value.messages = mergeMessages(
        selected.value.messages,
        result.messages,
      );
      selected.value.nextBeforeId = result.nextBeforeId;
      conversationError.value = "";
    } catch (e) {
      if (current(id, epoch) && !controller.signal.aborted)
        conversationError.value = supportErrorText(e);
    } finally {
      if (current(id, epoch)) {
        reading.value = false;
        loadingOlder.value = false;
      }
      if (readController === controller) readController = undefined;
    }
  })();
  pendingRead = operation;
  await operation;
  if (pendingRead === operation) pendingRead = undefined;
  if (current(id, epoch)) schedulePolling(epoch);
}
onMounted(() => {
  void load();
  if (Number.isSafeInteger(requestedTicket) && requestedTicket > 0)
    void open(requestedTicket);
  // Keep these dictionaries off the upload, checkout and account startup paths.
  void loadDictionaries([
    "l3dp_after_sale_type",
    "l3dp_after_sale_state",
  ]).catch(() => {
    // The labels below also work when the dictionary service is unavailable.
  });
  document.addEventListener("visibilitychange", visibilityChanged);
});
onUnmounted(() => {
  disposed = true;
  closeConversation();
  document.removeEventListener("visibilitychange", visibilityChanged);
});
</script>
<template>
  <Flex vertical gap="middle">
    <Alert v-if="error" :message="error" type="error" show-icon />
    <Flex :vertical="!screens.sm" gap="middle" justify="space-between">
      <Flex align="center" gap="small">
        <Avatar class="avatar-teal" size="large">
          <template #icon><CustomerServiceOutlined /></template>
        </Avatar>
        <span>材料咨询、订单进度、售后问题，都可以在这里沟通</span>
      </Flex>
      <Button
        type="primary"
        :block="!screens.sm"
        data-testid="l3dp-h5-support-new"
        @click="beginCreate"
        ><template #icon><PlusOutlined /></template>提交问题</Button
      >
    </Flex>
    <Card size="small" data-testid="l3dp-h5-page-support">
      <List
        size="small"
        class="record-list"
        :item-layout="screens.sm ? 'horizontal' : 'vertical'"
        :data-source="tickets"
        :loading="loading"
        :locale="{ emptyText: '暂无咨询或售后记录' }"
      >
        <template #renderItem="{ item: t }">
          <List.Item :data-testid="`l3dp-h5-ticket-${t.id}`">
            <ListItemMeta
              :description="`${t.ticketNo} · ${date(t.createdAt)}${
                t.orderId ? ` · 订单 ${t.orderNo || '—'}` : ''
              }`"
            >
              <template #avatar>
                <Avatar class="avatar-blue" shape="square">
                  <template #icon><MessageOutlined /></template>
                </Avatar>
              </template>
              <template #title>
                <Flex gap="small" align="center" wrap="wrap">
                  <strong>{{ t.title }}</strong>
                  <Tag :color="statusColors[t.status]">
                    {{ progress(t) }}
                  </Tag>
                </Flex>
              </template>
            </ListItemMeta>
            <template #actions
              ><Button @click="open(t.id)">查看沟通</Button></template
            >
          </List.Item>
        </template>
      </List>
      <Pagination
        v-if="total > 10"
        class="list-pagination"
        :current="page"
        :total="total"
        :page-size="10"
        :show-size-changer="false"
        :disabled="loading"
        @change="changePage"
      />
    </Card>
    <Modal v-model:open="creating" title="提交咨询 / 售后" :footer="null"
      ><Form layout="vertical" :model="form" @finish="create"
        ><Form.Item label="问题类型"
          ><Select
            v-model:value="form.kind"
            :options="[
              { value: 'consultation', label: '打印咨询' },
              ...(orderId
                ? [{ value: 'after_sale', label: '本订单售后' }]
                : []),
            ]" /></Form.Item
        ><Form.Item
          label="标题"
          name="title"
          :rules="[{ required: true, message: '请填写问题标题' }]"
          ><Input
            v-model:value="form.title"
            :maxlength="128"
            data-testid="l3dp-h5-support-title" /></Form.Item
        ><Form.Item
          label="问题描述"
          name="content"
          :rules="[{ required: true, message: '请描述遇到的问题' }]"
          ><Input.TextArea
            v-model:value="form.content"
            :maxlength="10000"
            :rows="4"
            data-testid="l3dp-h5-support-content" /></Form.Item
        ><Button
          type="primary"
          html-type="submit"
          block
          :loading="saving"
          data-testid="l3dp-h5-support-create"
          >提交问题</Button
        ></Form
      ></Modal
    >
    <Modal
      :open="!!activeTicket"
      :closable="false"
      :footer="null"
      :width="640"
      @cancel="closeConversation"
      data-testid="l3dp-h5-conversation"
      ><template #title
        ><Flex align="start" gap="middle"
          ><span class="dialog-title-text">{{
            selected?.ticket.title || "客服沟通"
          }}</span
          ><Button
            type="text"
            shape="circle"
            size="small"
            aria-label="Close"
            @click="closeConversation"
            ><template #icon
              ><CloseOutlined /></template></Button></Flex></template
      ><Flex vertical gap="middle"
        ><Alert
          v-if="conversationError"
          :message="conversationError"
          type="error"
          show-icon
          data-testid="l3dp-h5-conversation-error"
        />
        <Spin v-if="!selected && reading" tip="正在加载沟通…" />
        <template v-if="selected">
          <Card
            v-if="selected.ticket.afterSaleType"
            size="small"
            data-testid="l3dp-h5-reprint-status"
          >
            <template #title>
              {{
                dictionaries.l3dp_after_sale_type?.[
                  selected.ticket.afterSaleType
                ] || "免费补印"
              }}
            </template>
            <template #extra
              ><Tag
                :color="
                  ['rejected', 'stopped'].includes(
                    selected.ticket.afterSaleState || '',
                  )
                    ? 'error'
                    : selected.ticket.afterSaleState === 'done'
                    ? 'success'
                    : 'blue'
                "
                >{{ progress(selected.ticket) }}</Tag
              ></template
            >
            <Flex vertical gap="small">
              <Typography.Text type="secondary" class="ticket-line"
                >订单 {{ selected.ticket.orderNo }}</Typography.Text
              >
              <Flex
                v-for="item in selected.ticket.afterSaleItems"
                :key="item.orderItemId"
                vertical
                class="ticket-line"
              >
                <strong
                  >{{ item.modelFilename || "模型" }} #{{
                    item.modelId
                  }}</strong
                >
                <span>{{ item.materialName }} × {{ item.quantity }} 件</span>
              </Flex>
              <ReprintShipment
                v-if="
                  selected.ticket.afterSaleType === 'reprint' &&
                  (selected.ticket.afterSaleState === 'ready' ||
                    selected.ticket.afterSaleState === 'done' ||
                    selected.ticket.afterSaleState === 'stopped')
                "
                :key="selected.ticket.id"
                :ticket="selected.ticket"
              />
            </Flex>
          </Card>
          <Alert
            v-if="selected.ticket.resolution"
            :message="selected.ticket.resolution"
            :type="
              ['rejected', 'stopped'].includes(
                selected.ticket.afterSaleState || '',
              )
                ? 'warning'
                : 'success'
            "
            show-icon
          />
          <div class="messages">
            <article
              v-for="m in [...selected.messages].sort((a, b) => a.id - b.id)"
              :key="m.id"
              :data-testid="`l3dp-h5-message-${m.id}`"
              :class="{ own: m.senderType === 'customer' }"
            >
              <span
                >{{ m.senderType === "customer" ? "我" : "客服" }} ·
                {{ date(m.createdAt) }}</span
              >
              <p>{{ m.content }}</p>
            </article>
          </div>
          <Button
            v-if="selected.nextBeforeId"
            size="small"
            :loading="loadingOlder"
            :disabled="saving"
            data-testid="l3dp-h5-messages-older"
            @click="older"
            >加载更早记录</Button
          ><Form
            v-if="selected.ticket.status !== 'closed'"
            :model="{ content: text }"
            @finish="send"
            ><Form.Item name="content"
              ><Input.TextArea
                v-model:value="text"
                :disabled="saving"
                :maxlength="10000"
                :rows="3"
                placeholder="补充问题或回复客服"
                data-testid="l3dp-h5-message-input" /></Form.Item
            ><Button
              type="primary"
              html-type="submit"
              :disabled="!text.trim()"
              :loading="saving"
              data-testid="l3dp-h5-message-send"
              ><template #icon><SendOutlined /></template>发送消息</Button
            ></Form
          ></template
        ></Flex
      ></Modal
    >
  </Flex>
</template>

<style scoped>
.ticket-line {
  overflow-wrap: anywhere;
}
</style>
