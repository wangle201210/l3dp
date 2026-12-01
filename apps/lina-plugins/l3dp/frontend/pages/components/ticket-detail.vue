<script setup lang="ts">
import "../dialog.css";
import type { ServiceMessage, Ticket } from "../support-client";

import { computed, nextTick, ref } from "vue";
import { useAccess } from "@vben/access";
import { useVbenModal } from "@vben/common-ui";
import { Button, Empty, message, Tag } from "ant-design-vue";
import { useVbenForm } from "#/adapter/form";
import { requestClient } from "#/api/request";
import { userList } from "#/api/system/user";
import { FileUpload } from "#/components/upload";
import { useDictStore } from "#/store/dict";
import { downloadBlob } from "#/utils/download";
import { formatTimestamp } from "#/utils/time";
import {
  getTicket,
  olderMessages,
  sendMessage,
  updateTicket,
} from "../support-client";

const emit = defineEmits<{ reload: [] }>();
const { hasAccessByCodes } = useAccess();
const ticket = ref<Ticket | null>(null);
const messages = ref<ServiceMessage[]>([]);
const nextBeforeId = ref(0);
const loadingOlder = ref(false);
const saving = ref(false);
const sending = ref(false);
const attachment = ref<string | string[]>("");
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
      componentProps: { rows: 3, placeholder: "填写回复内容，或添加附件" },
    },
  ],
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
});
const [Modal, modalApi] = useVbenModal({
  title: "客服工单",
  showConfirmButton: false,
  onOpenChange: async (open: boolean) => {
    if (!open) return;
    const data = modalApi.getData<{ id: number }>();
    ticket.value = null;
    messages.value = [];
    attachment.value = "";
    draftKey = "";
    draftSignature = "";
    modalApi.setState({ loading: true });
    try {
      statuses.value =
        await useDictStore().getDictOptionsAsync("l3dp_ticket_status");
      stateApi.updateSchema([
        { fieldName: "status", componentProps: { options: statuses.value } },
      ]);
      await refresh(data.id);
      if (canWrite.value) await messageApi.resetForm();
      if (canWrite.value && hasAccessByCodes(["system:user:query"]))
        await searchUsers("");
    } finally {
      modalApi.setState({ loading: false });
    }
  },
});
async function refresh(id: number) {
  const result = await getTicket(id);
  ticket.value = result.ticket;
  messages.value = result.messages;
  nextBeforeId.value = result.nextBeforeId;
  if (!canWrite.value) return;
  await nextTick();
  await stateApi.setValues({
    status: result.ticket.status,
    assignedTo: result.ticket.assignedTo || undefined,
    resolution: result.ticket.resolution,
  });
}
async function searchUsers(keyword: string) {
  if (!hasAccessByCodes(["system:user:query"])) return;
  const sequence = ++userSearchSequence;
  const result = await userList({
    pageNum: 1,
    pageSize: 30,
    username: keyword || undefined,
    status: 1,
  });
  if (sequence !== userSearchSequence) return;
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
async function saveState() {
  if (!ticket.value || !canWrite.value) return;
  const { valid } = await stateApi.validate();
  if (!valid) return;
  const values = await stateApi.getValues<{
    status: string;
    assignedTo?: string;
    resolution: string;
  }>();
  if (
    ["resolved", "closed"].includes(values.status) &&
    !values.resolution?.trim()
  ) {
    message.warning("解决或关闭工单前，请填写处理结果");
    return;
  }
  saving.value = true;
  try {
    await updateTicket(ticket.value.id, {
      status: values.status,
      ...(hasAccessByCodes(["system:user:query"])
        ? { assignedTo: values.assignedTo || "" }
        : {}),
      resolution: values.resolution?.trim() || "",
    });
    await refresh(ticket.value.id);
    message.success("工单处理已更新");
    emit("reload");
  } finally {
    saving.value = false;
  }
}
async function send() {
  if (!ticket.value || !canWrite.value) return;
  const values = await messageApi.getValues<{ content?: string }>();
  const content = values.content?.trim() || "";
  const file = Array.isArray(attachment.value)
    ? attachment.value[0]
    : attachment.value;
  if (!content && !file) {
    message.warning("请填写回复内容或添加附件");
    return;
  }
  const signature = JSON.stringify({ content, file });
  if (signature !== draftSignature) {
    draftSignature = signature;
    draftKey = crypto.randomUUID();
  }
  sending.value = true;
  try {
    await sendMessage(ticket.value.id, {
      content,
      attachmentFileId: file || undefined,
      clientMessageKey: draftKey,
    });
    await refresh(ticket.value.id);
    await messageApi.resetForm();
    attachment.value = "";
    draftSignature = "";
    draftKey = "";
    message.success("回复已发送");
    emit("reload");
  } finally {
    sending.value = false;
  }
}
async function more() {
  if (!ticket.value || !nextBeforeId.value) return;
  loadingOlder.value = true;
  try {
    const result = await olderMessages(ticket.value.id, nextBeforeId.value);
    const known = new Set(messages.value.map((item) => item.id));
    messages.value.push(
      ...result.messages.filter((item) => !known.has(item.id)),
    );
    nextBeforeId.value = result.nextBeforeId;
  } finally {
    loadingOlder.value = false;
  }
}
async function download(id: string) {
  const blob = await requestClient.download(
    `/file/${encodeURIComponent(id)}/download`,
  );
  downloadBlob(blob, `客服附件-${id}`);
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
          <span v-if="ticket.orderId">订单 #{{ ticket.orderId }}</span>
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
              >加载更早消息</Button
            >
          </div>
          <div
            class="max-h-[390px] space-y-4 overflow-auto bg-muted/15 p-4 sm:p-5"
          >
            <article
              v-for="item in chronological"
              :key="item.id"
              class="rounded-[10px] border p-4"
              :class="
                item.senderType === 'operator'
                  ? 'border-primary/15 bg-primary/[0.035]'
                  : 'border-border bg-card'
              "
            >
              <div
                class="mb-2 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs"
              >
                <span
                  class="font-medium"
                  :class="
                    item.senderType === 'operator'
                      ? 'text-primary'
                      : 'text-foreground'
                  "
                  >{{
                    item.senderType === "customer"
                      ? `客户 #${item.customerId}`
                      : item.senderType === "operator"
                        ? `客服 #${item.operatorId}`
                        : "系统"
                  }}</span
                >
                <time class="tabular-nums text-muted-foreground">{{
                  formatTimestamp(item.createdAt)
                }}</time>
              </div>
              <div class="whitespace-pre-wrap break-words text-sm leading-7">
                {{ item.content }}
              </div>
              <Button
                v-if="
                  item.attachmentFileId &&
                  hasAccessByCodes(['system:file:download'])
                "
                type="link"
                size="small"
                class="mt-2 !px-0"
                @click="download(item.attachmentFileId)"
                >下载附件</Button
              >
            </article>
            <Empty
              v-if="!messages.length"
              description="暂无沟通记录"
              :image="Empty.PRESENTED_IMAGE_SIMPLE"
            />
          </div>
          <div v-if="canWrite" class="border-t border-border p-4 sm:p-5">
            <MessageForm />
            <div
              v-if="hasAccessByCodes(['system:file:upload'])"
              class="mt-1 rounded-lg border border-dashed border-border bg-muted/15 p-3"
            >
              <FileUpload
                v-model:value="attachment"
                :max-count="1"
                :max-size="10"
                :enable-drag-upload="true"
                scene="other"
              />
            </div>
            <div class="mt-4 flex justify-end">
              <Button type="primary" :loading="sending" @click="send"
                >发送回复</Button
              >
            </div>
          </div>
        </section>
        <section class="l3dp-dialog-section">
          <div class="l3dp-dialog-section-heading"><h3>工单处理</h3></div>
          <div class="p-4 sm:p-5">
            <template v-if="canWrite">
              <StateForm />
              <div class="mt-2 border-t border-border pt-4">
                <Button
                  type="primary"
                  block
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
    </template>
  </Modal>
</template>
