<script setup lang="ts">
import { onMounted, reactive, ref } from "vue";
import {
  Alert,
  Button,
  Empty,
  Form,
  Input,
  Modal,
  Select,
  Spin,
  Tag,
  message,
} from "ant-design-vue";
import {
  PlusOutlined,
  MessageOutlined,
  SendOutlined,
} from "@ant-design/icons-vue";
import { api, date, errorText, key, label } from "../client";
import type { Page, Ticket, TicketDetail } from "../types";
const tickets = ref<Ticket[]>([]),
  total = ref(0),
  page = ref(1),
  selected = ref<TicketDetail | null>(null),
  creating = ref(false),
  loading = ref(false),
  saving = ref(false),
  error = ref(""),
  text = ref("");
const orderId =
  Number(
    new URLSearchParams(location.hash.split("?")[1] || "").get("orderId"),
  ) || 0;
const form = reactive({
  title: "",
  content: "",
  kind: orderId ? "after_sale" : "consultation",
  orderId,
});
let createKey = key(),
  messageKey = key();
async function load() {
  loading.value = true;
  try {
    const result = await api<Page<Ticket>>(
      `customer/tickets?page=${page.value}&pageSize=10`,
    );
    tickets.value = result.items || [];
    total.value = result.total;
  } catch (e) {
    error.value = errorText(e);
  } finally {
    loading.value = false;
  }
}
async function open(id: number) {
  try {
    selected.value = await api<TicketDetail>(`customer/tickets/${id}`);
  } catch (e) {
    error.value = errorText(e);
  }
}
async function create() {
  saving.value = true;
  error.value = "";
  try {
    const result = await api<{ id: number }>("customer/tickets", {
      method: "POST",
      body: { ...form, clientMessageKey: createKey },
    });
    createKey = key();
    creating.value = false;
    form.title = "";
    form.content = "";
    await load();
    await open(result.id);
    message.success("问题已提交");
  } catch (e) {
    error.value = errorText(e);
  } finally {
    saving.value = false;
  }
}
async function send() {
  if (!selected.value || !text.value.trim()) return;
  saving.value = true;
  try {
    await api(`customer/tickets/${selected.value.ticket.id}/messages`, {
      method: "POST",
      body: { content: text.value, clientMessageKey: messageKey },
    });
    messageKey = key();
    text.value = "";
    await open(selected.value.ticket.id);
  } catch (e) {
    error.value = errorText(e);
  } finally {
    saving.value = false;
  }
}
async function older() {
  if (!selected.value?.nextBeforeId) return;
  try {
    const result = await api<{
      messages: TicketDetail["messages"];
      nextBeforeId: number;
    }>(
      `customer/tickets/${selected.value.ticket.id}/messages?beforeId=${selected.value.nextBeforeId}&limit=50`,
    );
    selected.value.messages.push(...result.messages);
    selected.value.nextBeforeId = result.nextBeforeId;
  } catch (e) {
    error.value = errorText(e);
  }
}
onMounted(load);
</script>
<template>
  <div data-testid="l3dp-h5-page-support">
    <Alert v-if="error" :message="error" type="error" show-icon />
    <div class="section-heading">
      <p class="muted">材料咨询、订单进度、售后问题，都可以在这里沟通</p>
      <Button
        type="primary"
        data-testid="l3dp-h5-support-new"
        @click="creating = true"
        ><PlusOutlined />提交问题</Button
      >
    </div>
    <Spin :spinning="loading"
      ><Empty
        v-if="!tickets.length && !loading"
        class="surface empty-pad"
        description="暂无咨询或售后记录"
      />
      <article
        v-for="t in tickets"
        :key="t.id"
        class="surface ticket-card"
        :data-testid="`l3dp-h5-ticket-${t.id}`"
      >
        <div>
          <MessageOutlined />
          <h3>{{ t.title }}</h3>
          <Tag>{{ label("ticket_status", t.status) }}</Tag>
        </div>
        <p>{{ t.ticketNo }} · {{ date(t.createdAt) }}</p>
        <Button @click="open(t.id)">查看沟通</Button>
      </article>
      <div v-if="total > page * 10" class="list-pagination">
        <Button
          @click="
            page++;
            load();
          "
          >下一页</Button
        >
      </div></Spin
    >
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
      :open="!!selected"
      :title="selected?.ticket.title"
      :footer="null"
      :width="640"
      @cancel="selected = null"
      ><template v-if="selected"
        ><Alert
          v-if="selected.ticket.resolution"
          :message="selected.ticket.resolution"
          type="success"
          show-icon
        />
        <div class="messages">
          <article
            v-for="m in [...selected.messages].sort((a, b) => a.id - b.id)"
            :key="m.id"
            :class="{ own: m.senderType === 'customer' }"
          >
            <span
              >{{ m.senderType === "customer" ? "我" : "客服" }} ·
              {{ date(m.createdAt) }}</span
            >
            <p>{{ m.content }}</p>
          </article>
        </div>
        <Button v-if="selected.nextBeforeId" size="small" @click="older"
          >加载更早记录</Button
        ><Form
          v-if="selected.ticket.status !== 'closed'"
          :model="{ content: text }"
          @finish="send"
          ><Form.Item name="content"
            ><Input.TextArea
              v-model:value="text"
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
            ><SendOutlined />发送消息</Button
          ></Form
        ></template
      ></Modal
    >
  </div>
</template>
