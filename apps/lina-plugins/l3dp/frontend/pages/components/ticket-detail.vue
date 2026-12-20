<script setup lang="ts">
import "../dialog.css";
import TicketAfterSale from "./ticket-after-sale.vue";
import OrderShipment from "./order-shipment.vue";
import type { ServiceMessage, Ticket } from "../support-client";

import {
  computed,
  nextTick,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
  watch,
} from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { useAccessStore, useUserStore } from "@vben/stores";
import {
  Alert,
  Button,
  List,
  ListItem,
  ListItemMeta,
  message,
  Popconfirm,
  Tag,
} from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { userList } from "#/api/system/user";
import { useDictStore } from "#/store/dict";
import { formatTimestamp } from "#/utils/time";
import {
  getTicket,
  markTicketRead,
  olderMessages,
  sendMessage,
  updateTicket,
} from "../support-client";
import {
  catchUpMessages,
  type MessageGap,
} from "../../shared/conversation-pages";

const emit = defineEmits<{
  reload: [];
  read: [id: number, messageId: number];
}>();
const { hasAccessByCodes } = useAccess();
const access = useAccessStore();
const user = useUserStore();
const ticket = ref<Ticket | null>(null);
const timeline = ref<HTMLElement>();
const messages = ref<ServiceMessage[]>([]);
const nextBeforeId = ref(0);
const loadingOlder = ref(false);
const saving = ref(false);
const sending = ref(false);
const staleDraft = ref(false);
let editToken = "";
const claimToken = ref("");
let missingPages: MessageGap[] = [];
const statuses = ref<Array<{ value: string; label: string }>>([]);
const chronological = computed(() =>
  [...messages.value].sort((a, b) => a.id - b.id),
);
const canWrite = computed(
  () =>
    hasAccessByCodes(["l3dp:support:write"]) &&
    ticket.value?.status !== "closed",
);
let draftKey = "";
let draftSignature = "";
let userSearchSequence = 0;
let activeTicketId = 0;
let viewGeneration = 0;
let pollTimer: number | undefined;
let latestRequest: { generation: number; promise: Promise<void> } | undefined;
let opened = false;
let loaded = false;
let lastRead = 0;
const firstUnread = ref(0);
const unseenHistory = computed(
  () =>
    firstUnread.value > lastRead &&
    nextBeforeId.value > firstUnread.value &&
    firstUnread.value > 0,
);
const displayed = new Set<number>();
let pendingRead = 0;
let readTimer: number | undefined;
let readRequest: AbortController | undefined;
let observer: IntersectionObserver | undefined;

function current(id: number, generation: number) {
  return activeTicketId === id && viewGeneration === generation;
}
function clearPoll() {
  window.clearTimeout(pollTimer);
  pollTimer = undefined;
}
function stopView() {
  clearPoll();
  opened = false;
  loaded = false;
  lastRead = 0;
  firstUnread.value = 0;
  displayed.clear();
  pendingRead = 0;
  window.clearTimeout(readTimer);
  observer?.disconnect();
  observer = undefined;
  readRequest?.abort();
  readRequest = undefined;
  activeTicketId = 0;
  viewGeneration++;
  userSearchSequence++;
}
// Opening a different account must never acknowledge the previous operator's conversation.
watch(
  () => [access.accessToken, user.userInfo?.userId] as const,
  ([token, id], [, previousId]) => {
    if (activeTicketId && (!token || !id || id !== previousId)) {
      stopView();
      ticket.value = null;
      void modalApi.close();
    }
  },
  { flush: "sync" },
);
// Wait for the actual customer message to enter the viewport, including when reading older pages.
async function observeUnread(follow = false) {
  const id = activeTicketId,
    generation = viewGeneration;
  await nextTick();
  if (!current(id, generation) || !opened || !loaded || document.hidden) return;
  observer?.disconnect();
  observer = undefined;
  const messageId = ticket.value?.unreadMessageId;
  if (!messageId || messageId <= lastRead || missingPages.length) return;
  // An initial page can contain only the tail of the unread range. Never advance past unseen customers.
  const unread = chronological.value.filter(
    (entry) =>
      entry.senderType === "customer" &&
      entry.ticketId === id &&
      entry.id >= firstUnread.value &&
      entry.id > lastRead &&
      entry.id <= messageId,
  );
  if (unread.at(-1)?.id !== messageId) return;
  const items = new Map<number, HTMLElement>();
  for (const el of timeline.value?.querySelectorAll<HTMLElement>(
    "[data-message-id]",
  ) || []) {
    items.set(Number(el.dataset.messageId), el);
  }
  if (unread.some((entry) => !items.has(entry.id))) return;
  observer = new IntersectionObserver((entries, source) => {
    if (
      source !== observer ||
      document.hidden ||
      !current(id, generation) ||
      ticket.value?.unreadMessageId !== messageId
    )
      return;
    for (const entry of entries) {
      if (entry.isIntersecting)
        displayed.add(Number((entry.target as HTMLElement).dataset.messageId));
    }
    if (unseenHistory.value) return;
    let through = 0;
    for (const entry of unread) {
      if (!displayed.has(entry.id)) break;
      through = entry.id;
    }
    if (through <= lastRead || through <= pendingRead) return;
    pendingRead = through;
    window.clearTimeout(readTimer);
    if (through === messageId) void acknowledge(id, generation);
    else
      readTimer = window.setTimeout(
        () => void acknowledge(id, generation),
        300,
      );
  });
  let scroll = follow;
  for (const entry of unread) {
    const item = items.get(entry.id)!;
    if (scroll && !displayed.has(entry.id)) {
      item.scrollIntoView({ block: "nearest" });
      scroll = false;
    }
    observer.observe(item);
  }
}
async function acknowledge(id: number, generation: number) {
  if (!current(id, generation) || readRequest || pendingRead <= lastRead)
    return;
  if (document.hidden) {
    pendingRead = 0;
    return;
  }
  const messageId = pendingRead;
  const request = new AbortController();
  readRequest = request;
  try {
    await markTicketRead(id, messageId, request.signal);
    if (!current(id, generation)) return;
    lastRead = messageId;
    if (messageId >= (ticket.value?.unreadMessageId || 0))
      emit("read", id, messageId);
  } catch {
    // A failed PUT keeps its dot. Re-evaluate visible messages on the next successful poll.
    if (current(id, generation) && pendingRead === messageId) pendingRead = 0;
  } finally {
    if (readRequest === request) {
      readRequest = undefined;
      if (pendingRead > lastRead) void acknowledge(id, generation);
    }
  }
}
function schedule(id: number, generation: number) {
  clearPoll();
  if (current(id, generation) && !document.hidden)
    pollTimer = window.setTimeout(() => void poll(id, generation), 5000);
}
async function poll(id: number, generation: number) {
  if (!current(id, generation)) return;
  clearPoll();
  if (document.hidden) return;
  try {
    if (
      !saving.value &&
      !sending.value &&
      !loadingOlder.value &&
      latestRequest?.generation !== generation
    )
      await refresh(id, generation);
  } catch {
    // Keep the existing conversation and retry on the next visible poll.
  } finally {
    if (current(id, generation)) schedule(id, generation);
  }
}
function resume() {
  clearPoll();
  if (activeTicketId && !document.hidden)
    void poll(activeTicketId, viewGeneration);
}
onMounted(() => {
  window.addEventListener("focus", resume);
  document.addEventListener("visibilitychange", resume);
});
onBeforeUnmount(() => {
  stopView();
  window.removeEventListener("focus", resume);
  document.removeEventListener("visibilitychange", resume);
});
const [StateForm, stateApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1",
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "status",
      label: "处理状态",
      component: "Select",
      rules: "selectRequired",
      componentProps: { options: [] },
    },
    ...(hasAccessByCodes(["system:user:query"])
      ? [
          {
            fieldName: "assignedTo",
            label: "处理人员",
            component: "Select",
            componentProps: {
              options: [],
              showSearch: true,
              filterOption: false,
              onSearch: searchUsers,
              allowClear: true,
              placeholder: "搜索已有用户，可留空",
            },
          },
        ]
      : []),
    {
      fieldName: "resolution",
      label: "处理结果",
      component: "Textarea",
      componentProps: { rows: 3, placeholder: "解决或关闭前请记录处理结果" },
    },
  ],
});
const [MessageForm, messageApi] = useVbenForm({
  showDefaultActions: false,
  schema: [
    {
      fieldName: "content",
      label: "回复客户",
      component: "Textarea",
      componentProps: { rows: 3, placeholder: "填写回复内容" },
    },
  ],
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
});
const [Modal, modalApi] = useVbenModal({
  title: "客服工单",
  showConfirmButton: false,
  onOpened() {
    opened = true;
    if (loaded) void observeUnread(true);
  },
  onOpenChange: async (open: boolean) => {
    stopView();
    if (!open) return;
    const data = modalApi.getData<{ id: number }>();
    const generation = viewGeneration;
    activeTicketId = data.id;
    ticket.value = null;
    claimToken.value = "";
    messages.value = [];
    nextBeforeId.value = 0;
    missingPages = [];
    editToken = "";
    staleDraft.value = false;
    loadingOlder.value = false;
    saving.value = false;
    sending.value = false;
    draftKey = "";
    draftSignature = "";
    modalApi.setState({ loading: true });
    try {
      statuses.value =
        await useDictStore().getDictOptionsAsync("l3dp_ticket_status");
      if (!current(data.id, generation)) return;
      stateApi.updateSchema([
        { fieldName: "status", componentProps: { options: statuses.value } },
      ]);
      await refresh(data.id, generation, true);
      if (!current(data.id, generation)) return;
      if (canWrite.value) await messageApi.resetForm();
      if (!current(data.id, generation)) return;
      if (
        !claimToken.value &&
        canWrite.value &&
        hasAccessByCodes(["system:user:query"])
      )
        await searchUsers("");
    } finally {
      if (current(data.id, generation)) {
        modalApi.setState({ loading: false });
        loaded = true;
        if (opened) void observeUnread(true);
        schedule(data.id, generation);
      }
    }
  },
});
onDeactivated(() => {
  stopView();
  void modalApi.close();
});
function mergeMessages(items: ServiceMessage[]) {
  const merged = new Map(messages.value.map((item) => [item.id, item]));
  for (const item of items) merged.set(item.id, item);
  messages.value = [...merged.values()];
}
async function refresh(id: number, generation: number, hydrateForm = false) {
  const previous =
    latestRequest?.generation === generation
      ? latestRequest.promise
      : Promise.resolve();
  const pending = previous
    .catch(() => {})
    .then(async () => {
      if (!current(id, generation)) return;
      const result = await getTicket(id);
      if (!current(id, generation) || result.ticket.id !== id) return;
      const updates = await catchUpMessages(
        messages.value,
        result,
        missingPages,
        (before) => olderMessages(id, before),
        () => current(id, generation),
      );
      if (!current(id, generation)) return;
      missingPages = updates.gaps;
      const hadMessages = messages.value.length > 0;
      const list = timeline.value;
      const atEnd =
        !list || list.scrollTop + list.clientHeight >= list.scrollHeight - 1;
      firstUnread.value =
        result.firstUnreadMessageId || result.ticket.unreadMessageId || 0;
      ticket.value = result.ticket;
      mergeMessages(updates.messages);
      if (!hadMessages) nextBeforeId.value = result.nextBeforeId;
      if (loaded) void observeUnread(atEnd);
      if (result.ticket.afterSaleType) {
        if (hydrateForm || !claimToken.value)
          claimToken.value = result.editToken;
        if (result.ticket.afterSaleState !== "pending")
          claimToken.value = result.editToken;
        return;
      }
      // Polls never silently replace the draft or advance its optimistic edit token.
      if (!hydrateForm && editToken) {
        if (editToken !== result.editToken) staleDraft.value = true;
        return;
      }
      staleDraft.value = false;
      if (!canWrite.value) {
        editToken = "";
        return;
      }
      await nextTick();
      if (!current(id, generation)) return;
      await stateApi.setValues({
        status: result.ticket.status,
        resolution: result.ticket.resolution,
      });
      if (current(id, generation) && hasAccessByCodes(["system:user:query"]))
        await stateApi.setFieldValue(
          "assignedTo",
          result.ticket.assignedTo || null,
        );
      if (current(id, generation)) editToken = result.editToken;
    });
  latestRequest = { generation, promise: pending };
  try {
    await pending;
  } finally {
    if (latestRequest?.promise === pending) latestRequest = undefined;
  }
}
async function searchUsers(keyword: string) {
  if (!hasAccessByCodes(["system:user:query"])) return;
  const sequence = ++userSearchSequence;
  const id = activeTicketId,
    generation = viewGeneration;
  const result = await userList({
    pageNum: 1,
    pageSize: 30,
    username: keyword || undefined,
    status: 1,
  });
  if (sequence !== userSearchSequence || !current(id, generation)) return;
  stateApi.updateSchema([
    {
      fieldName: "assignedTo",
      componentProps: {
        options: result.items.map((user) => ({
          label: `${user.nickname || user.username}（${user.username}）`,
          value: String(user.id),
        })),
      },
    },
  ]);
}
async function reloadState() {
  if (!ticket.value || saving.value) return;
  const id = ticket.value.id,
    generation = viewGeneration;
  saving.value = true;
  try {
    await refresh(id, generation, true);
  } finally {
    if (current(id, generation)) saving.value = false;
  }
}
async function claimUpdated(id: number) {
  if (id !== activeTicketId) return;
  emit("reload");
  await reloadState();
}
async function saveState() {
  if (!ticket.value || !canWrite.value || saving.value || !editToken) return;
  const id = ticket.value.id,
    generation = viewGeneration;
  const { valid } = await stateApi.validate();
  if (!valid) return;
  const values = await stateApi.getValues<{
    status: string;
    assignedTo?: string;
    resolution: string;
  }>();
  if (!current(id, generation)) return;
  if (
    ["resolved", "closed"].includes(values.status) &&
    !values.resolution?.trim()
  ) {
    message.warning("解决或关闭工单前，请填写处理结果");
    return;
  }
  saving.value = true;
  try {
    await updateTicket(id, {
      editToken,
      status: values.status,
      ...(hasAccessByCodes(["system:user:query"])
        ? { assignedTo: values.assignedTo || "" }
        : {}),
      resolution: values.resolution?.trim() || "",
    });
    await refresh(id, generation, true);
    if (!current(id, generation)) return;
    message.success("工单处理已更新");
    emit("reload");
  } catch (error) {
    const code = (error as { errorCode?: string })?.errorCode;
    if (current(id, generation) && code === "L3DP_CONFLICT")
      staleDraft.value = true;
    else throw error;
  } finally {
    if (current(id, generation)) saving.value = false;
  }
}
async function send() {
  if (!ticket.value || !canWrite.value || sending.value) return;
  const id = ticket.value.id,
    generation = viewGeneration;
  const values = await messageApi.getValues<{ content?: string }>();
  if (!current(id, generation) || sending.value || !canWrite.value) return;
  const original = values.content;
  const content = original?.trim() || "";
  if (!content) {
    message.warning("请填写回复内容");
    return;
  }
  const signature = content;
  if (signature !== draftSignature) {
    draftSignature = signature;
    draftKey = crypto.randomUUID();
  }
  sending.value = true;
  try {
    await sendMessage(id, {
      content,
      clientMessageKey: draftKey,
    });
    if (!current(id, generation)) return;
    draftSignature = "";
    draftKey = "";
    // The operator can already be composing the next reply during the request.
    if (canWrite.value) {
      const draft = await messageApi.getValues<{ content?: string }>();
      if (!current(id, generation)) return;
      if (draft.content === original)
        await messageApi.setFieldValue("content", "");
    }
    if (!current(id, generation)) return;
    message.success("回复已发送");
    emit("reload");
    await refresh(id, generation);
  } finally {
    if (current(id, generation)) sending.value = false;
  }
}
async function more() {
  if (!ticket.value || !nextBeforeId.value || loadingOlder.value) return;
  const id = ticket.value.id,
    generation = viewGeneration;
  const beforeId = nextBeforeId.value;
  loadingOlder.value = true;
  try {
    const result = await olderMessages(id, beforeId);
    if (!current(id, generation)) return;
    mergeMessages(result.messages);
    nextBeforeId.value = result.nextBeforeId;
    void observeUnread(true);
  } finally {
    if (current(id, generation)) loadingOlder.value = false;
  }
}
</script>

<template>
  <Modal
    class="l3dp-dialog w-[1060px] max-w-[calc(100vw-32px)]"
    data-testid="l3dp-ticket-detail"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
    footer-class="border-t border-border px-5 py-3 sm:px-6"
  >
    <template v-if="ticket">
      <div class="mb-6">
        <div class="mb-2 flex flex-wrap items-center gap-3">
          <Tag color="blue">{{
            statuses.find((item) => item.value === ticket?.status)?.label ||
            ticket.status
          }}</Tag>
          <span class="l3dp-dialog-record text-xs text-muted-foreground">{{
            ticket.ticketNo
          }}</span>
        </div>
        <h2 class="m-0 break-words text-lg font-semibold leading-7">
          {{ ticket.title }}
        </h2>
        <div
          class="mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted-foreground"
        >
          <span>客户 #{{ ticket.customerId }}</span>
          <span v-if="ticket.orderId">订单 {{ ticket.orderNo || "—" }}</span>
          <time class="tabular-nums">{{
            formatTimestamp(ticket.createdAt)
          }}</time>
        </div>
      </div>
      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_320px]">
        <section class="l3dp-dialog-section">
          <div class="l3dp-dialog-section-heading">
            <h3>沟通记录</h3>
            <Button
              v-if="nextBeforeId"
              size="small"
              :loading="loadingOlder"
              @click="more"
              >{{
                unseenHistory ? "加载更早消息（有未读）" : "加载更早消息"
              }}</Button
            >
          </div>
          <div
            ref="timeline"
            class="max-h-[390px] overflow-auto"
            data-testid="l3dp-ticket-messages"
          >
            <List
              :data-source="chronological"
              :locale="{ emptyText: '暂无沟通记录' }"
            >
              <template #renderItem="{ item }">
                <ListItem :key="item.id" :data-message-id="item.id">
                  <ListItemMeta>
                    <template #title>
                      {{
                        item.senderType === "customer"
                          ? `客户 #${item.customerId}`
                          : item.senderType === "operator"
                            ? `客服 #${item.operatorId}`
                            : "系统"
                      }}
                    </template>
                    <template #description>
                      <div class="whitespace-pre-wrap break-words">
                        {{ item.content }}
                      </div>
                    </template>
                  </ListItemMeta>
                  <template #extra>
                    <time class="text-xs tabular-nums text-muted-foreground">{{
                      formatTimestamp(item.createdAt)
                    }}</time>
                  </template>
                </ListItem>
              </template>
            </List>
          </div>
          <div v-if="canWrite" class="border-t border-border p-4 sm:p-5">
            <MessageForm />
            <div class="mt-4 flex justify-end">
              <Button type="primary" :loading="sending" @click="send"
                >发送回复</Button
              >
            </div>
          </div>
        </section>
        <TicketAfterSale
          v-if="ticket.afterSaleType"
          :key="ticket.id"
          :ticket="ticket"
          :edit-token="claimToken"
          @updated="claimUpdated"
        />
        <section v-else class="l3dp-dialog-section">
          <div class="l3dp-dialog-section-heading"><h3>工单处理</h3></div>
          <div class="p-4 sm:p-5">
            <template v-if="canWrite || staleDraft">
              <Alert
                v-if="staleDraft"
                class="mb-3"
                type="warning"
                show-icon
                message="工单已由其他人更新，当前草稿已保留。"
              >
                <template #action>
                  <Popconfirm
                    title="重新读取会替换处理草稿，继续？"
                    @confirm="reloadState"
                  >
                    <Button size="small" :loading="saving">重新读取</Button>
                  </Popconfirm>
                </template>
              </Alert>
              <StateForm />
              <div class="mt-2 border-t border-border pt-4">
                <Button
                  type="primary"
                  block
                  :disabled="staleDraft"
                  :loading="saving"
                  @click="saveState"
                  >保存处理结果</Button
                >
              </div>
            </template>
            <template v-else>
              <div class="mb-3 text-xs text-muted-foreground">处理结果</div>
              <p class="mb-0 whitespace-pre-wrap break-words text-sm leading-7">
                {{ ticket.resolution || "尚未记录处理结果" }}
              </p>
              <p
                v-if="ticket.closedAt"
                class="mb-0 mt-4 border-t border-border pt-3 text-xs text-muted-foreground"
              >
                关闭时间 {{ formatTimestamp(ticket.closedAt) }}
              </p>
            </template>
          </div>
        </section>
      </div>
      <div
        v-if="ticket.afterSaleType && hasAccessByCodes(['l3dp:orders:read'])"
        class="mt-5"
      >
        <OrderShipment
          v-if="
            ticket.afterSaleType === 'reprint' &&
            ['ready', 'done', 'stopped'].includes(ticket.afterSaleState || '')
          "
          :key="ticket.id"
          :order-id="ticket.orderId"
          :ticket-id="ticket.id"
          :shipment-revision="ticket.reprintShipmentRevision"
          :order-status="
            ticket.afterSaleState === 'ready' ? 'pending_shipment' : 'completed'
          "
          :merchant="false"
          @reload="claimUpdated(ticket.id)"
        />
      </div>
    </template>
  </Modal>
</template>
