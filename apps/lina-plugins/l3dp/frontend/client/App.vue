<script setup lang="ts">
import {
  computed,
  nextTick,
  onMounted,
  onUnmounted,
  reactive,
  ref,
  watch,
} from "vue";
import {
  Alert,
  Button,
  Checkbox,
  ConfigProvider,
  Flex,
  Form,
  Input,
  Layout,
  LayoutFooter,
  LayoutHeader,
  Modal,
  Result,
  Space,
  Spin,
  TypographyLink,
  message,
} from "ant-design-vue";
import zhCN from "ant-design-vue/es/locale/zh_CN";
import {
  HomeOutlined,
  CloudUploadOutlined,
  FileTextOutlined,
  UserOutlined,
  ArrowLeftOutlined,
} from "@ant-design/icons-vue";
import {
  account,
  capabilities,
  api,
  errorText,
  go,
  loadAccount,
  loadCapabilities,
  mobilePattern,
  phoneLogin,
  RequestError,
  path,
  profileNickname,
  ready,
  request,
  saveSession,
  session,
  shopBindingPending,
  wechat,
  wechatAuthorizationURL,
  takeWechatDestination,
} from "./client";
import type { Registration, Session } from "./types";
import { takeWechatReturn } from "./payment";
import { prepareWechatShare } from "./wechat-address";
import Home from "./views/Home.vue";
import PrintGuide from "./views/PrintGuide.vue";
import UploadGuide from "./views/UploadGuide.vue";
import Quote from "./views/Quote.vue";
import Orders from "./views/Orders.vue";
import Mine from "./views/Mine.vue";
import Support from "./views/Support.vue";
import logo from "./images/logo.png";
import "./style.css";

let paymentReturn = takeWechatReturn();
function consumePaymentReturn(orderId: number) {
  const back = paymentReturn;
  paymentReturn = undefined;
  return back?.orderId === orderId ? back : undefined;
}
const pendingChoice = location.hash.startsWith("#/wechat?")
  ? new URLSearchParams(location.hash.split("?")[1])
  : null;
const choice = ref(pendingChoice?.get("choice") || "");
const profileConsent = pendingChoice?.get("profile");
if (choice.value) {
  const url = new URL(location.href);
  url.hash = "/home";
  history.replaceState(history.state, "", url);
  if (!/^[a-f0-9]{64}$/.test(choice.value)) choice.value = "";
}
// Reading is a separate hash entry. Keep the underlying order draft mounted and scrollable on return.
const currentRoute = () => location.hash.replace(/^#\/?/, "") || "home";
const guideRoute = (value: string) => value.split("?")[0] === "print-guide";
const initialRoute = currentRoute();
const route = ref(guideRoute(initialRoute) ? "home" : initialRoute);
const guideOpen = ref(guideRoute(initialRoute));
const guideSection = ref(
  new URLSearchParams(initialRoute.split("?")[1]).get("section") || "",
);
let guideHasParent = false;
function closeGuide() {
  if (!guideOpen.value) return;
  if (guideHasParent) history.back();
  else {
    history.replaceState(history.state, "", "#/home");
    changed();
  }
}
const scrollArea = ref<HTMLElement>();
const top = computed(() => route.value.split(/[/?]/)[0]);
const title = computed(
  () =>
    ({
      home: "让想法，立刻成形",
      quote: "在线打印",
      orders: "我的订单",
      mine: "我的",
      profile: "个人资料",
      address: "收货地址",
      support: "在线客服",
      notices: "平台公告",
    })[top.value || "home"] || "闪立造",
);
const authOpen = ref(false),
  accountLogin = ref(!wechat),
  busy = ref(false),
  starting = ref(true),
  registering = ref(false),
  authError = ref(""),
  pageError = ref(""),
  agreed = ref(false);
const credentials = reactive({
  phone: "",
  password: "",
  email: "",
  nickname: "",
});
const nav = [
  { key: "home", text: "首页", icon: HomeOutlined },
  { key: "quote", text: "在线打印", icon: CloudUploadOutlined },
  { key: "orders", text: "订单", icon: FileTextOutlined },
  { key: "mine", text: "我的", icon: UserOutlined },
];
const protectedPage = computed(() => top.value !== "home");
let capabilitiesTimer: ReturnType<typeof setInterval> | undefined;
function refreshCapabilities() {
  void loadCapabilities();
}
watch(
  [top, () => capabilities.notices, () => capabilities.loaded],
  ([page, notices, loaded]) => {
    if (page === "notices" && loaded && !notices) go("mine");
  },
);
function changed() {
  const next = currentRoute();
  if (guideRoute(next)) {
    guideHasParent = true;
    guideSection.value =
      new URLSearchParams(next.split("?")[1]).get("section") || "";
    guideOpen.value = true;
    return;
  }
  const returning = guideOpen.value && next === route.value;
  guideOpen.value = false;
  route.value = next;
  if (returning) return;
  void nextTick(() => scrollArea.value?.scrollTo({ top: 0 }));
}
async function exchangeHandoff(handoff: string) {
  const result = await request<Session>(
    "/x/linapro-extlogin-core/api/v1/handoff/exchange",
    { method: "POST", body: { handoff } },
    false,
  );
  if (!result.accessToken) throw new Error("当前登录未完成，请重新授权。");
  return result;
}
function restoreDestination(destination: string) {
  if (destination === "home") return;
  const url = new URL(location.href);
  url.hash = "/" + destination;
  history.replaceState(history.state, "", url);
  changed();
}
function closeLogin() {
  if (choice.value) {
    takeWechatDestination();
    if (session.value)
      void ready().catch((e) => {
        pageError.value = errorText(e);
      });
  }
  choice.value = "";
  switchLoginMode(!wechat);
}
async function login() {
  if (busy.value) return;
  authError.value = "";
  busy.value = true;
  const state = choice.value;
  let pending: Session | undefined;
  try {
    const result = await phoneLogin(
      credentials.phone,
      credentials.password,
      registering.value
        ? { email: credentials.email, nickname: credentials.nickname }
        : undefined,
    );
    if (!result.accessToken)
      throw new Error("当前账号需要选择租户，请使用本平台账号登录。");
    // Never persist the temporary password session before the verified WeChat link succeeds.
    if (state) {
      pending = result;
      await request(
        path("customer/wechat"),
        {
          method: "POST",
          headers: { Authorization: "Bearer " + result.accessToken },
          body: { state },
        },
        false,
      );
      pending = undefined;
      choice.value = "";
    }
    starting.value = true;
    saveSession(result);
    authOpen.value = false;
    if (state) restoreDestination(takeWechatDestination());
    try {
      pageError.value = await ready();
    } catch (error) {
      pageError.value = errorText(error);
    } finally {
      prepareWechatShare();
    }
  } catch (error) {
    if (pending) {
      void request(
        "/api/v1/auth/logout",
        {
          method: "POST",
          headers: { Authorization: "Bearer " + pending.accessToken },
        },
        false,
      ).catch(() => {});
      registering.value = false;
      authError.value =
        "绑定未完成，请重新授权微信。已注册的手机号请用原密码绑定。";
    } else if (
      state &&
      error instanceof RequestError &&
      error.errorCode === "AUTH_REGISTER_USERNAME_EXISTS"
    ) {
      registering.value = false;
      authError.value = "该手机号已注册，请输入原密码绑定微信。";
    } else authError.value = errorText(error);
  } finally {
    credentials.password = "";
    starting.value = false;
    busy.value = false;
  }
}
function toggleRegistration() {
  registering.value = !registering.value;
  credentials.password = "";
  authError.value = "";
}
function locationProfile() {
  location.assign(wechatAuthorizationURL(true));
}
function authorize() {
  location.assign(wechatAuthorizationURL());
}
async function retryShopBinding() {
  if (busy.value || !session.value) return;
  busy.value = true;
  try {
    pageError.value = (await loadAccount()) || "";
  } catch (error) {
    pageError.value = errorText(error);
  } finally {
    busy.value = false;
  }
}
function switchLoginMode(useAccount: boolean) {
  if (busy.value) return;
  accountLogin.value = useAccount;
  registering.value = false;
  authError.value = "";
  credentials.password = "";
}
async function confirmRegistration() {
  busy.value = true;
  pageError.value = "";
  try {
    account.registration = await api<Registration>("customer/registration", {
      method: "POST",
    });
    message.success("注册完成，可以上传模型了");
  } catch (error) {
    pageError.value = errorText(error);
  } finally {
    busy.value = false;
  }
}
async function logout() {
  try {
    await request("/api/v1/auth/logout", { method: "POST" });
  } catch {
    /* Local exit must remain available if the session already expired. */
  }
  saveSession(null);
  agreed.value = false;
  go("home");
}
onMounted(async () => {
  window.addEventListener("hashchange", changed);
  window.addEventListener("focus", refreshCapabilities);
  capabilitiesTimer = setInterval(refreshCapabilities, 30000);
  refreshCapabilities();
  try {
    const url = new URL(location.href),
      handoff = url.searchParams.get("handoff");
    const authFailure = url.searchParams.get("authError");
    const destination =
      handoff || authFailure ? takeWechatDestination() : "home";
    if (authFailure) {
      pageError.value =
        authFailure === "wechat_unavailable"
          ? "微信登录暂未配置，请联系客服。"
          : "微信授权未完成，请重新登录。";
      url.searchParams.delete("authError");
      history.replaceState(null, "", url);
    }
    if (handoff) {
      url.searchParams.delete("handoff");
      history.replaceState(null, "", url);
      saveSession(await exchangeHandoff(handoff));
      restoreDestination(destination);
    }
    if (choice.value) {
      switchLoginMode(true);
      registering.value = true;
      authOpen.value = true;
    }
    const profileResult = url.searchParams.get("wechatProfile");
    if (profileResult) {
      url.searchParams.delete("wechatProfile");
      history.replaceState(history.state, "", url);
      if (profileResult === "ready") message.success("微信资料已同步");
      else message.info("未获取微信资料，原资料已保留");
    }
    if (session.value && !choice.value)
      pageError.value = (await ready()) || pageError.value;
  } catch (error) {
    pageError.value = errorText(error);
  } finally {
    starting.value = false;
    prepareWechatShare();
  }
});
onUnmounted(() => {
  window.removeEventListener("hashchange", changed);
  window.removeEventListener("focus", refreshCapabilities);
  clearInterval(capabilitiesTimer);
});
</script>

<template>
  <ConfigProvider
    :locale="zhCN"
    component-size="large"
    :theme="{
      token: {
        colorPrimary: '#1464e8',
        colorInfo: '#1464e8',
        colorLink: '#125ed6',
        colorSuccess: '#008776',
        colorText: '#112b50',
        colorTextSecondary: '#516987',
        colorTextDescription: '#516987',
        colorBorder: '#bdcee5',
        colorBorderSecondary: '#dce7f6',
        colorBgLayout: '#eff5fe',
        fontFamily:
          '-apple-system, BlinkMacSystemFont, PingFang SC, Microsoft YaHei, sans-serif',
      },
      components: {
        Layout: { colorBgHeader: '#ffffff', colorBgBody: '#eff5fe' },
        Card: { colorTextHeading: '#123b76' },
        Upload: { colorFillAlter: '#e4f0ff', colorBorder: '#649cf1' },
        Statistic: { colorTextHeading: '#125ed6' },
      },
    }"
  >
    <Layout class="client-app">
      <LayoutHeader class="app-header">
        <a class="brand" href="#/home" aria-label="闪立造首页">
          <img
            :src="logo"
            alt="闪立造"
            width="640"
            height="308"
            decoding="async"
            class="brand-logo"
            data-testid="l3dp-h5-brand-logo"
          />
        </a>
        <Button
          v-if="!session"
          type="primary"
          ghost
          class="header-account"
          @click="authOpen = true"
          >登录 / 注册</Button
        ><Button
          v-else
          type="text"
          shape="circle"
          class="header-account avatar-blue"
          aria-label="我的账号"
          :title="profileNickname(account.profile) || '我的账号'"
          @click="go('mine')"
          ><template #icon><UserOutlined /></template
        ></Button>
      </LayoutHeader>
      <main
        ref="scrollArea"
        class="app-main"
        :class="{ 'home-main': top === 'home' }"
      >
        <Flex vertical gap="middle">
          <div
            v-if="
              top !== 'home' &&
              (!['quote', 'orders', 'mine'].includes(top || '') ||
                route.includes('/'))
            "
            class="page-heading"
          >
            <div>
              <Button
                v-if="
                  ['profile', 'address', 'support', 'notices'].includes(
                    top || '',
                  ) || route.includes('/')
                "
                type="text"
                aria-label="返回"
                @click="go(top === 'orders' ? 'orders' : 'mine')"
                ><template #icon><ArrowLeftOutlined /></template
              ></Button>
              <h1 v-if="!['quote', 'orders', 'mine'].includes(top || '')">
                {{ title }}
              </h1>
            </div>
          </div>
          <Alert
            v-if="pageError"
            :message="pageError"
            type="error"
            show-icon
            closable
            @close="pageError = ''"
          />
          <Spin v-if="starting" class="page-loading" tip="正在加载…" />
          <Result
            v-else-if="protectedPage && !session"
            title="登录后，开启你的打印计划"
            sub-title="保存模型，查看报价，随时跟进制作进度。"
          >
            <template #icon><CloudUploadOutlined /></template
            ><template #extra
              ><Button
                type="primary"
                size="large"
                data-testid="l3dp-h5-open-login"
                @click="authOpen = true"
                >{{
                  wechat && !accountLogin ? "微信登录" : "手机号登录 / 注册"
                }}</Button
              ></template
            >
          </Result>
          <Result
            v-else-if="top === 'quote' && shopBindingPending()"
            status="warning"
            title="门店归属待确认"
            sub-title="暂未确认账号或门店信息，请重新确认后继续打印。"
          >
            <template #extra>
              <Button type="primary" :loading="busy" @click="retryShopBinding">
                重新确认门店
              </Button>
            </template>
          </Result>
          <Result
            v-else-if="top === 'quote' && !account.registration?.registeredAt"
            title="欢迎使用闪立造"
            sub-title="确认注册后即可上传模型和下单。昵称可选，联系电话在收货地址填写。"
            data-testid="l3dp-h5-registration-state"
          >
            <template #icon><CloudUploadOutlined /></template
            ><template #extra
              ><Space direction="vertical" size="middle"
                ><Checkbox
                  v-model:checked="agreed"
                  data-testid="l3dp-h5-registration-agreement"
                  >已阅读并知晓<TypographyLink
                    href="#/print-guide"
                    data-testid="l3dp-h5-registration-guide"
                    @click.stop
                    >打印须知</TypographyLink
                  >，<br />确认开通3D打印服务。</Checkbox
                ><Button
                  type="primary"
                  :disabled="!agreed"
                  :loading="busy"
                  data-testid="l3dp-h5-registration-confirm"
                  @click="confirmRegistration"
                  >确认注册，开始打印</Button
                ></Space
              ></template
            >
          </Result>
          <Spin
            v-else-if="top === 'notices' && !capabilities.notices"
            class="page-loading"
            tip="正在加载…"
          />
          <Home
            v-else-if="top === 'home'"
            :key="`home:${account.revision}`"
            @login="authOpen = true"
          />
          <Quote
            v-else-if="top === 'quote'"
            :key="`quote:${account.revision}`"
          />
          <Orders
            v-else-if="top === 'orders'"
            :key="`${route}:${account.revision}`"
            :order-id="Number(route.split('/')[1]) || 0"
            :consume-payment-return="consumePaymentReturn"
          />
          <Mine
            v-else-if="
              ['mine', 'profile', 'address', 'notices'].includes(top || '')
            "
            :key="`${top}:${account.revision}`"
            :view="top || 'mine'"
            @logout="logout"
          />
          <Support
            v-else-if="top === 'support'"
            :key="`${route}:${account.revision}`"
          />
          <Result v-else status="404" title="页面不存在"
            ><template #extra
              ><Button @click="go('home')">回到首页</Button></template
            ></Result
          >
        </Flex>
      </main>
      <UploadGuide
        v-if="guideSection === 'upload'"
        :open="guideOpen"
        @close="closeGuide"
      />
      <PrintGuide
        v-else
        :open="guideOpen"
        :section="guideSection"
        @close="closeGuide"
      />
      <LayoutFooter class="app-bottom">
        <nav class="bottom-nav" aria-label="手机导航">
          <Flex align="center">
            <TypographyLink
              v-for="item in nav"
              :key="item.key"
              class="bottom-nav-link"
              :type="top === item.key ? undefined : 'secondary'"
              :href="`#/${item.key}`"
              :aria-current="top === item.key ? 'page' : undefined"
              :data-testid="`l3dp-h5-nav-${item.key}`"
            >
              <Flex vertical align="center" gap="small">
                <component
                  :is="item.icon"
                  class="nav-icon"
                  aria-hidden="true"
                /><span>{{ item.text }}</span>
              </Flex>
            </TypographyLink>
          </Flex>
        </nav>
      </LayoutFooter>
      <Modal
        v-model:open="authOpen"
        :title="
          choice
            ? '微信登录 · 绑定手机号'
            : registering
              ? '创建账号'
              : '登录闪立造'
        "
        :closable="!busy"
        :keyboard="!busy"
        :mask-closable="!busy && !choice"
        :footer="null"
        :width="420"
        :destroy-on-close="true"
        @after-close="closeLogin"
      >
        <Flex vertical gap="middle"
          ><Alert
            v-if="authError"
            :message="authError"
            type="error"
            show-icon
            data-testid="l3dp-h5-login-error"
          />
          <template v-if="choice">
            <span v-if="!authError">{{
              registering
                ? "首次微信登录，请绑定手机号并设置登录密码。"
                : "请用已有手机号和原密码绑定微信，原订单和门店归属不变。"
            }}</span>
            <Alert
              v-if="profileConsent === 'ready'"
              type="success"
              show-icon
              message="微信昵称和头像已授权"
            />
            <Alert
              v-else-if="profileConsent === 'skipped'"
              type="info"
              show-icon
              message="未获取微信资料，仍可继续登录"
            />
            <Button
              v-else
              type="link"
              block
              :disabled="busy"
              data-testid="l3dp-h5-wechat-profile"
              @click="locationProfile"
              >授权微信昵称和头像（选填）</Button
            >
          </template>
          <template v-else-if="!accountLogin"
            ><p class="muted">
              首次微信登录需绑定手机号，绑定后可直接使用微信登录。
            </p>
            <Button type="primary" block size="large" @click="authorize"
              >微信授权登录</Button
            ><Button
              type="link"
              block
              data-testid="l3dp-h5-login-account-mode"
              @click="switchLoginMode(true)"
              >使用手机号登录</Button
            ></template
          >
          <Form
            v-if="accountLogin"
            layout="vertical"
            :model="credentials"
            @finish="login"
            ><Form.Item
              label="手机号"
              name="phone"
              :rules="[
                { required: true, message: '请输入手机号' },
                { pattern: mobilePattern, message: '请输入正确的11位手机号' },
              ]"
              ><Input
                v-model:value="credentials.phone"
                type="tel"
                inputmode="numeric"
                placeholder="请输入11位手机号"
                autocomplete="username"
                data-testid="l3dp-h5-login-username" /></Form.Item
            ><Form.Item
              :key="registering ? 'new-password' : 'password'"
              :label="registering ? '设置密码' : '密码'"
              name="password"
              :rules="[
                { required: true, message: '请输入密码' },
                ...(registering
                  ? [{ min: 6, max: 32, message: '请设置6至32位密码' }]
                  : []),
              ]"
              ><Input.Password
                v-model:value="credentials.password"
                :placeholder="registering ? '请设置6至32位密码' : '请输入密码'"
                :autocomplete="
                  registering ? 'new-password' : 'current-password'
                "
                data-testid="l3dp-h5-login-password" /></Form.Item
            ><template v-if="registering"
              ><Form.Item
                label="邮箱"
                name="email"
                extra="用于找回密码"
                :rules="[
                  { required: true, type: 'email', message: '请输入有效邮箱' },
                ]"
                ><Input
                  v-model:value="credentials.email"
                  type="email"
                  autocomplete="email" /></Form.Item
              ><Form.Item label="昵称（选填）"
                ><Input
                  v-model:value="credentials.nickname"
                  placeholder="怎么称呼你？"
                  autocomplete="nickname"
                  :maxlength="64" /></Form.Item></template
            ><Button
              type="primary"
              html-type="submit"
              block
              :loading="busy"
              data-testid="l3dp-h5-login-submit"
              >{{
                choice
                  ? registering
                    ? "注册并绑定微信"
                    : "验证并绑定微信"
                  : registering
                    ? "创建账号并登录"
                    : "登录"
              }}</Button
            ><Button
              type="link"
              block
              :disabled="busy"
              data-testid="l3dp-h5-login-toggle-registration"
              @click="toggleRegistration"
              >{{
                choice
                  ? registering
                    ? "已有账号？用原密码绑定"
                    : "新用户？注册并绑定"
                  : registering
                    ? "已有账号，去登录"
                    : "还没有账号？注册"
              }}</Button
            ><Button
              v-if="wechat && !choice"
              type="link"
              block
              :disabled="busy"
              data-testid="l3dp-h5-login-wechat-mode"
              @click="switchLoginMode(false)"
              >使用微信登录</Button
            ></Form
          ></Flex
        >
      </Modal>
    </Layout>
  </ConfigProvider>
</template>
