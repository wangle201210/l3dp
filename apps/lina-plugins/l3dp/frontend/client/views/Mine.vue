<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Col,
  Flex,
  Form,
  Grid,
  Input,
  List,
  ListItemMeta,
  Modal,
  Row,
  Space,
  Spin,
  Statistic,
  Tag,
  message,
} from "ant-design-vue";
import {
  UserOutlined,
  EnvironmentOutlined,
  CustomerServiceOutlined,
  NotificationOutlined,
  RightOutlined,
  CloudUploadOutlined,
  CloseOutlined,
} from "@ant-design/icons-vue";
import {
  account,
  api,
  capabilities,
  date,
  errorText,
  go,
  label,
  request,
} from "../client";
import type { Notice, OrderPage } from "../types";
import AddressBook from "./AddressBook.vue";
const screens = Grid.useBreakpoint();
const props = defineProps<{ view: string }>();
defineEmits<{ logout: [] }>();
const nickname = ref(account.profile?.nickname || ""),
  saving = ref(false),
  error = ref(""),
  loading = ref(false),
  stats = ref<OrderPage | null>(null),
  notices = ref<Notice[]>([]),
  total = ref(0),
  page = ref(1),
  selected = ref<Notice | null>(null);
const tiles = computed(() =>
  ["pending_payment", "pending_review", "producing", "completed"].map(
    (status) => ({
      status,
      count:
        stats.value?.statusCounts?.find((s) => s.status === status)?.count || 0,
    }),
  ),
);
const html = computed(
  () =>
    `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src https: http: data:; style-src 'unsafe-inline'"><style>body{font:15px/1.8 system-ui,sans-serif;color:#334155;padding:8px;overflow-wrap:anywhere}img,table{max-width:100%}td,th{border:1px solid #ddd;padding:6px}a{pointer-events:none}</style></head><body>${selected.value?.content || ""}</body></html>`,
);
async function saveProfile() {
  saving.value = true;
  try {
    await request("/api/v1/user/profile", {
      method: "PUT",
      body: { nickname: nickname.value },
    });
    if (account.profile) account.profile.nickname = nickname.value;
    message.success("昵称已保存");
  } catch (e) {
    error.value = errorText(e);
  } finally {
    saving.value = false;
  }
}
async function loadNotices() {
  loading.value = true;
  try {
    const data = await request<{ list: Notice[]; total: number }>(
      `/x/linapro-content-notice/api/v1/published-notices?pageNum=${page.value}&pageSize=10`,
    );
    notices.value = data.list || [];
    total.value = data.total;
  } catch (e) {
    error.value = errorText(e);
  } finally {
    loading.value = false;
  }
}
onMounted(async () => {
  if (props.view === "notices") await loadNotices();
  else if (props.view === "mine")
    try {
      stats.value = await api<OrderPage>("customer/orders?page=1&pageSize=1");
    } catch (e) {
      error.value = errorText(e);
    }
});
</script>
<template>
  <AddressBook v-if="view === 'address'" />
  <div v-else-if="view === 'notices'" data-testid="l3dp-h5-page-notices">
    <Alert v-if="error" :message="error" type="error" show-icon /><Spin
      :spinning="loading"
      ><Card class="card-section"
        ><List
          class="record-list"
          :item-layout="screens.sm ? 'horizontal' : 'vertical'"
          :data-source="notices"
          :locale="{ emptyText: '暂无公告' }"
          :pagination="
            total > 10
              ? {
                  total,
                  pageSize: 10,
                  current: page,
                  onChange: (p: number) => {
                    page = p;
                    loadNotices();
                  },
                }
              : false
          "
          ><template #renderItem="{ item }"
            ><List.Item
              ><ListItemMeta
                :title="item.title"
                :description="date(item.updatedAt)"
                ><template #avatar
                  ><NotificationOutlined /></template></ListItemMeta
              ><template #actions
                ><Button
                  type="text"
                  :aria-label="item.title"
                  :data-testid="`l3dp-h5-notice-${item.id}`"
                  @click="selected = item"
                  ><template #icon
                    ><RightOutlined /></template></Button></template></List.Item></template></List></Card></Spin
    ><Modal
      :open="!!selected"
      :closable="false"
      :footer="null"
      :width="760"
      @cancel="selected = null"
      ><template #title
        ><Flex align="start" gap="middle"
          ><span class="dialog-title-text">{{ selected?.title }}</span
          ><Button
            type="text"
            shape="circle"
            size="small"
            aria-label="Close"
            @click="selected = null"
            ><template #icon
              ><CloseOutlined /></template></Button></Flex></template
      ><iframe :srcdoc="html" sandbox="" title="公告正文" class="notice-body"
    /></Modal>
  </div>
  <div v-else-if="view === 'profile'" data-testid="l3dp-h5-page-profile">
    <Alert v-if="error" :message="error" type="error" show-icon />
    <Card class="card-section">
      <Form layout="vertical" :model="{ nickname }" @finish="saveProfile"
        ><Form.Item label="昵称（选填）" name="nickname"
          ><Input
            v-model:value="nickname"
            :maxlength="64"
            placeholder="怎么称呼你？"
            data-testid="l3dp-h5-profile-nickname" /></Form.Item
        ><Button
          html-type="submit"
          :loading="saving"
          data-testid="l3dp-h5-profile-save"
          >保存资料</Button
        ></Form
      >
      <p class="muted small">联系电话在收货地址中填写</p>
      <Button
        type="text"
        danger
        data-testid="l3dp-h5-logout"
        @click="$emit('logout')"
        >退出登录</Button
      >
    </Card>
  </div>
  <div v-else data-testid="l3dp-h5-page-mine">
    <Alert v-if="error" :message="error" type="error" show-icon />
    <section class="profile-banner">
      <Avatar :size="{ xs: 48, sm: 60 }"
        ><template #icon><UserOutlined /></template
      ></Avatar>
      <div>
        <span class="eyebrow">MY PRINTING SPACE</span>
        <h2>
          {{
            account.profile?.nickname || account.profile?.username || "打印用户"
          }}
        </h2>
        <Space wrap data-testid="l3dp-h5-registration-state"
          ><span>
            {{
              account.registration?.registeredAt
                ? "已开通打印服务"
                : "尚未确认打印业务注册"
            }}</span
          ><Tag v-if="account.registration?.shopId">{{
            account.shopName || "已绑定合作门店"
          }}</Tag>
        </Space>
      </div>
    </section>
    <Card class="card-section"
      ><Row :gutter="[16, 16]">
        <Col v-for="t in tiles" :key="t.status" :xs="12" :sm="6">
          <a
            :href="`#/orders?status=${encodeURIComponent(t.status)}`"
            :data-testid="`l3dp-h5-order-summary-${t.status}`"
          >
            <Statistic
              :title="label('order_status', t.status)"
              :value="t.count"
            />
          </a>
        </Col> </Row
    ></Card>
    <Card class="card-section">
      <h2>常用服务</h2>
      <List>
        <List.Item
          v-for="item in [
            {
              route: 'profile',
              label: '个人资料',
              icon: UserOutlined,
            },
            {
              route: 'address',
              label: '收货地址',
              icon: EnvironmentOutlined,
            },
            {
              route: 'quote',
              label: '在线打印',
              icon: CloudUploadOutlined,
            },
            {
              route: 'support',
              label: '帮助与客服',
              icon: CustomerServiceOutlined,
            },
            ...(capabilities.notices
              ? [
                  {
                    route: 'notices',
                    label: '平台公告',
                    icon: NotificationOutlined,
                  },
                ]
              : []),
          ]"
          :key="item.route"
          ><ListItemMeta :title="item.label"
            ><template #avatar
              ><component :is="item.icon" /></template></ListItemMeta
          ><template #actions
            ><Button
              type="text"
              :aria-label="item.label"
              :data-testid="`l3dp-h5-nav-${item.route}`"
              @click="go(item.route)"
              ><template #icon><RightOutlined /></template></Button></template
        ></List.Item>
      </List>
    </Card>
  </div>
</template>
