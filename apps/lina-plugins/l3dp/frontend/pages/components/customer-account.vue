<script setup lang="ts">
import type { Customer, CustomerAccount } from "../catalog-client";

import { onBeforeUnmount, onDeactivated, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import {
  Alert,
  Button,
  Descriptions,
  DescriptionsItem,
  Flex,
  message,
  Popconfirm,
  Tag,
} from "ant-design-vue";
import { formatTimestamp } from "#/utils/time";
import {
  getCustomerAccount,
  getCustomerOpenId,
  releaseCustomerAccount,
} from "../catalog-client";
import "../dialog.css";

const emit = defineEmits<{ reload: [] }>();
const customer = ref<Customer>();
const account = ref<CustomerAccount>();
const error = ref("");
const busy = ref<"load" | "copy" | "unbind" | "release">();
let active: AbortController | undefined;

// Closing or switching customers invalidates any outstanding reads and clipboard requests.
function reset() {
  active?.abort();
  active = undefined;
  customer.value = undefined;
  account.value = undefined;
  error.value = "";
  busy.value = undefined;
}
const [Modal, modalApi] = useVbenModal({
  title: "账号绑定",
  footer: false,
  onBeforeClose: () => busy.value !== "unbind" && busy.value !== "release",
  onOpenChange(open) {
    reset();
    if (!open) return;
    customer.value = modalApi.getData<{ customer: Customer }>().customer;
    void load();
  },
});
onBeforeUnmount(reset);
onDeactivated(() => {
  reset();
  void modalApi.close();
});

async function load() {
  if (!customer.value || busy.value) return;
  active?.abort();
  const controller = new AbortController();
  active = controller;
  account.value = undefined;
  error.value = "";
  busy.value = "load";
  try {
    const result = await getCustomerAccount(
      customer.value.id,
      controller.signal,
    );
    if (!controller.signal.aborted) account.value = result;
  } catch {
    if (!controller.signal.aborted)
      error.value = "读取账号绑定信息失败，请确认权限后刷新重试。";
  } finally {
    if (!controller.signal.aborted) busy.value = undefined;
  }
}

// Do not keep the unmasked OpenID in component state, tooltips, messages or the DOM.
async function act(action: "copy" | "unbind" | "release") {
  const id = customer.value?.id;
  const current = account.value;
  const signal = active?.signal;
  if (
    !id ||
    !current?.version ||
    current.released ||
    busy.value ||
    !signal ||
    signal.aborted
  )
    return;
  const releaseMobile = action === "release";
  if (releaseMobile ? !current.mobile : !current.wechatBound) return;
  if (action === "copy" && !navigator.clipboard?.writeText) {
    message.warning("浏览器不支持复制，请使用支持剪贴板的安全连接。");
    return;
  }
  busy.value = action;
  try {
    if (action === "copy") {
      const { openId } = await getCustomerOpenId(id, current.version, signal);
      if (signal.aborted) return;
      if (!openId) throw new Error();
      await navigator.clipboard.writeText(openId);
      if (!signal.aborted) message.success("已复制 OpenID");
      return;
    }
    await releaseCustomerAccount(id, current.version, releaseMobile);
    if (signal.aborted) return;
    message.success(
      releaseMobile ? "手机号和邮箱已释放，原账号已停用" : "已解除微信绑定",
    );
    emit("reload");
  } catch (cause) {
    if (signal.aborted) return;
    const code = (cause as { errorCode?: string })?.errorCode;
    if (code === "L3DP_SESSION_REVOKE_PENDING") {
      message.warning(
        "绑定变更已保存，部分登录可能仍然有效，请在在线用户中核查并强制退出。",
        8,
      );
      emit("reload");
    } else if (code === "L3DP_CONFLICT") {
      message.warning("账号绑定状态已变化，请核对最新信息后再操作。");
    } else if (action === "copy") {
      message.error("复制失败，请确认权限和浏览器剪贴板设置后重试。");
      return;
    } else {
      message.error("未能确认操作结果，请核对最新绑定状态。");
    }
  } finally {
    if (!signal.aborted) busy.value = undefined;
  }
  // A lost response may still mean the release committed. Re-read before another confirmation.
  if (!signal.aborted) await load();
}
</script>

<template>
  <Modal
    class="l3dp-dialog w-[560px] max-w-[calc(100vw-32px)]"
    content-class="p-5 sm:p-6"
    header-class="border-b border-border px-5 py-4 sm:px-6"
  >
    <Flex v-if="customer" vertical gap="middle">
      <Flex align="center" justify="space-between" gap="small">
        <div class="min-w-0">
          <div class="truncate font-medium">
            {{ customer.nickname || `客户 #${customer.id}` }}
          </div>
          <div class="l3dp-dialog-kicker">
            账号 {{ customer.hostUserId }} · 客户 #{{ customer.id }}
          </div>
        </div>
        <Button
          type="link"
          :loading="busy === 'load'"
          :disabled="!!busy && busy !== 'load'"
          data-testid="l3dp-customer-account-refresh"
          @click="load"
        >
          <template #icon><IconifyIcon icon="lucide:refresh-cw" /></template>
          刷新
        </Button>
      </Flex>
      <Alert v-if="error" type="error" :message="error" show-icon />
      <template v-if="account">
        <Descriptions :column="1" bordered size="small">
          <DescriptionsItem label="手机号">{{
            account.mobile || (account.released ? "已释放" : "未设置")
          }}</DescriptionsItem>
          <DescriptionsItem label="微信绑定">
            <Tag :color="account.wechatBound ? 'green' : 'default'">
              {{ account.wechatBound ? "已绑定" : "未绑定" }}
            </Tag>
          </DescriptionsItem>
          <DescriptionsItem v-if="account.wechatBound" label="微信绑定时间">
            {{
              account.wechatBoundAt
                ? formatTimestamp(account.wechatBoundAt)
                : "未记录"
            }}
          </DescriptionsItem>
          <DescriptionsItem v-if="account.wechatBound" label="OpenID">
            <Flex align="center" gap="small" wrap="wrap">
              <span class="break-all">{{ account.maskedOpenId || "—" }}</span>
              <Button
                v-if="!account.released"
                type="link"
                size="small"
                :loading="busy === 'copy'"
                :disabled="!!busy"
                data-testid="l3dp-customer-account-copy"
                @click="act('copy')"
              >
                <template #icon><IconifyIcon icon="lucide:copy" /></template>
                复制 OpenID
              </Button>
            </Flex>
          </DescriptionsItem>
        </Descriptions>
        <Alert
          v-if="account.released"
          type="info"
          show-icon
          message="手机号和邮箱已释放，原账号已停用。历史订单和模型仍保留在原账号下。"
        />
        <Flex
          v-else-if="account.mobile || account.wechatBound"
          justify="flex-end"
          wrap="wrap"
          gap="small"
        >
          <Popconfirm
            v-if="account.wechatBound"
            title="确认仅解除微信绑定？"
            placement="topRight"
            ok-text="确认解绑"
            cancel-text="取消"
            :disabled="!!busy"
            @confirm="act('unbind')"
          >
            <template #description>
              <div class="max-w-72">
                客户 #{{ customer.id }} 将退出登录，此微信可重新绑定。
                <template v-if="account.mobile"
                  >手机号、密码和找回密码的邮箱保持不变。</template
                >
              </div>
            </template>
            <Button
              :loading="busy === 'unbind'"
              :disabled="!!busy"
              data-testid="l3dp-customer-account-unbind"
              >仅解绑微信</Button
            >
          </Popconfirm>
          <Popconfirm
            v-if="account.mobile"
            title="确认释放手机号和邮箱并停用原账号？"
            placement="topRight"
            ok-text="确认释放"
            cancel-text="取消"
            :ok-button-props="{ danger: true }"
            :disabled="!!busy"
            @confirm="act('release')"
          >
            <template #description>
              <div class="max-w-72">
                客户 #{{ customer.id }} 的手机号
                {{ account.mobile }}
                和找回密码的邮箱将可重新注册。微信会同时解绑，原账号将退出登录。历史订单和模型保留在原账号。
              </div>
            </template>
            <Button
              danger
              :loading="busy === 'release'"
              :disabled="!!busy"
              data-testid="l3dp-customer-account-release"
              >释放手机号和邮箱</Button
            >
          </Popconfirm>
        </Flex>
      </template>
    </Flex>
  </Modal>
</template>
