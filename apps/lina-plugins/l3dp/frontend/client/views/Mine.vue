<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  Alert,
  Avatar,
  Badge,
  Button,
  Card,
  Col,
  Flex,
  Form,
  Input,
  List,
  ListItemMeta,
  Modal,
  Row,
  Spin,
  Statistic,
  Tag,
  message,
} from "ant-design-vue";
import {
  UserOutlined,
  ContactsOutlined,
  EnvironmentOutlined,
  CustomerServiceOutlined,
  NotificationOutlined,
  LogoutOutlined,
  RightOutlined,
  ShopOutlined,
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
  profileNickname,
  request,
  wechat,
} from "../client";
import type { Notice, OrderPage } from "../types";
import AddressBook from "./AddressBook.vue";
import CustomerManager from "./CustomerManager.vue";
const props = defineProps<{ view: string }>();
defineEmits<{ logout: [] }>();
const managerOpen = ref(false);
const linked = ref<{ displayName: string; avatarUrl: string }>();
const syncing = ref(false);
async function syncWechat() {
  syncing.value = true;
  try {
    const { url } = await api<{ url: string }>(
      "customer/wechat/profile-authorizations",
      { method: "POST", body: {} },
    );
    const target = new URL(url);
    if (
      target.origin !== "https://open.weixin.qq.com" ||
      target.pathname !== "/connect/oauth2/authorize"
    )
      throw new Error("微信授权地址异常");
    location.assign(target.href);
  } catch (e) {
    error.value = errorText(e);
    syncing.value = false;
  }
}
async function loadWechat() {
  try {
    const { list } = await request<{
      list: { provider: string; displayName: string; avatarUrl: string }[];
    }>("/x/linapro-extlogin-core/api/v1/identities");
    const item = list?.find((v) => v.provider === "l3dp-wechat-mobile");
    if (!item) return;
    linked.value = {
      displayName: item.displayName,
      avatarUrl: /^https:\/\/(?:thirdwx|wx)\.qlogo\.cn\//.test(item.avatarUrl)
        ? item.avatarUrl
        : "",
    };
    if (!nickname.value && !profileNickname(account.profile))
      nickname.value = item.displayName;
  } catch {
    /* Optional profile data must never block access to account controls. */
  }
}
const nickname = ref(profileNickname(account.profile)),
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
let noticeSequence = 0;
async function loadNotices(target = page.value) {
  const sequence = ++noticeSequence;
  loading.value = true;
  error.value = "";
  try {
    const data = await request<{ list: Notice[]; total: number }>(
      `/x/linapro-content-notice/api/v1/published-notices?pageNum=${target}&pageSize=10`,
    );
    if (sequence !== noticeSequence) return;
    page.value = target;
    notices.value = data.list || [];
    total.value = data.total;
  } catch (e) {
    if (sequence === noticeSequence) error.value = errorText(e);
  } finally {
    if (sequence === noticeSequence) loading.value = false;
  }
}
onMounted(async () => {
  if (props.view === "mine" || props.view === "profile") void loadWechat();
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
  <Flex
    v-else-if="view === 'notices'"
    vertical
    gap="middle"
    data-testid="l3dp-h5-page-notices"
  >
    <Alert v-if="error" :message="error" type="error" show-icon /><Spin
      :spinning="loading"
      ><Card size="small" class="card-section"
        ><List
          class="record-list"
          item-layout="horizontal"
          :data-source="notices"
          :locale="{ emptyText: '暂无公告' }"
          :pagination="
            total > 10
              ? {
                  total,
                  pageSize: 10,
                  current: page,
                  onChange: loadNotices,
                }
              : false
          "
          ><template #renderItem="{ item }"
            ><List.Item
              ><ListItemMeta
                :title="item.title"
                :description="date(item.updatedAt)"
                ><template #avatar>
                  <Avatar class="avatar-blue" shape="square">
                    <template #icon><NotificationOutlined /></template>
                  </Avatar> </template></ListItemMeta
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
  </Flex>
  <Flex v-else-if="view === 'profile'" vertical gap="middle">
    <Alert v-if="error" :message="error" type="error" show-icon />
    <Card size="small" class="card-section" data-testid="l3dp-h5-page-profile">
      <Flex vertical gap="middle">
        <Flex v-if="linked" align="center" gap="small" wrap="wrap">
          <Avatar :src="linked.avatarUrl || undefined" size="large"
            ><template #icon><UserOutlined /></template
          ></Avatar>
          <span>{{ linked.displayName || "微信账号" }}</span>
          <Button
            v-if="wechat"
            type="link"
            :loading="syncing"
            @click="syncWechat"
            >同步微信资料</Button
          >
        </Flex>
        <Form layout="vertical" :model="{ nickname }" @finish="saveProfile"
          ><Form.Item
            label="昵称（选填）"
            name="nickname"
            extra="修改昵称不会更改登录手机号"
            ><Input
              v-model:value="nickname"
              :maxlength="64"
              placeholder="怎么称呼你？"
              data-testid="l3dp-h5-profile-nickname" /></Form.Item
          ><Button
            type="primary"
            block
            html-type="submit"
            :loading="saving"
            data-testid="l3dp-h5-profile-save"
            >保存资料</Button
          ></Form
        >
        <Button
          type="text"
          danger
          block
          data-testid="l3dp-h5-logout"
          @click="$emit('logout')"
          >退出登录</Button
        >
      </Flex>
    </Card>
  </Flex>
  <div v-else class="mine-page" data-testid="l3dp-h5-page-mine">
    <Flex vertical gap="middle">
      <Alert v-if="error" :message="error" type="error" show-icon />
      <Flex align="center" gap="middle" class="profile-banner">
        <Avatar
          :src="linked?.avatarUrl || undefined"
          :size="52"
          :style="{ background: 'var(--blue)' }"
        >
          <template #icon><UserOutlined /></template>
        </Avatar>
        <Flex vertical class="mine-identity-copy">
          <h2>
            {{
              profileNickname(account.profile) ||
              linked?.displayName ||
              "打印用户"
            }}
          </h2>
          <Flex
            gap="small"
            align="center"
            wrap="wrap"
            data-testid="l3dp-h5-registration-state"
          >
            <Badge
              :status="
                account.registration?.registeredAt ? 'success' : 'warning'
              "
              :text="
                account.registration?.registeredAt
                  ? '已开通打印服务'
                  : '尚未确认打印业务注册'
              "
            />
            <Tag
              v-if="account.registration?.shopId"
              color="blue"
              class="shop-label"
            >
              <ShopOutlined /> {{ account.shopName || "已绑定合作门店" }}
            </Tag>
          </Flex>
        </Flex>
      </Flex>
      <Card size="small"
        ><Row :gutter="[8, 8]">
          <Col v-for="t in tiles" :key="t.status" :span="6">
            <a
              :href="`#/orders?status=${encodeURIComponent(t.status)}`"
              :data-testid="`l3dp-h5-order-summary-${t.status}`"
              class="mine-order-link"
            >
              <Statistic
                :title="label('order_status', t.status)"
                :value="t.count"
                :value-style="{
                  color: t.count ? 'var(--blue)' : 'var(--muted)',
                }"
              />
            </a>
          </Col> </Row
      ></Card>
      <Card size="small" title="常用服务">
        <List size="small">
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
              {
                route: 'manager',
                label: '专属客户经理',
                icon: ContactsOutlined,
              },
            ]"
            :key="item.route"
          >
            <Button
              type="text"
              block
              class="mine-service"
              :aria-label="item.label"
              :data-testid="
                item.route === 'manager'
                  ? 'l3dp-h5-account-manager-open'
                  : `l3dp-h5-nav-${item.route}`
              "
              @click="
                item.route === 'manager' ? (managerOpen = true) : go(item.route)
              "
            >
              <Avatar
                :class="
                  item.route === 'support' || item.route === 'manager'
                    ? 'avatar-teal'
                    : 'avatar-blue'
                "
                shape="square"
              >
                <template #icon><component :is="item.icon" /></template>
              </Avatar>
              <span class="mine-service-label">{{ item.label }}</span>
              <RightOutlined />
            </Button>
          </List.Item>
        </List>
      </Card>
      <Button
        danger
        block
        data-testid="l3dp-h5-logout"
        @click="$emit('logout')"
      >
        <template #icon><LogoutOutlined /></template>
        退出登录
      </Button>
      <CustomerManager v-model:open="managerOpen" />
    </Flex>
  </div>
</template>
<style scoped>
.profile-banner {
  padding: 16px 12px;
}
.profile-banner h2 {
  margin: 0 0 6px;
  font-size: 20px;
}
.shop-label {
  white-space: normal;
  max-width: 100%;
  overflow-wrap: anywhere;
}

.mine-identity-copy {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

.mine-order-link {
  display: block;
  text-align: center;
  overflow-wrap: anywhere;
}

.mine-service {
  display: flex;
  align-items: center;
  gap: 16px;
}
.mine-service-label {
  margin-inline-end: auto;
}
</style>
