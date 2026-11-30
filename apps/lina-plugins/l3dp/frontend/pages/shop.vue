<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/shop", title: "我的打印店" };
</script>

<script setup lang="ts">
import type { Shop } from "./catalog-client";

import { onBeforeUnmount, onMounted, ref } from "vue";
import { Page } from "@vben/common-ui";
import { IconifyIcon } from "@vben/icons";
import {
  Alert,
  Button,
  Empty,
  Skeleton,
  Tag,
  Tabs,
  TabPane,
  Image,
} from "ant-design-vue";
import {
  getPluginStateMap,
  onPluginRegistryChanged,
} from "#/plugins/slot-registry";
import { useDictStore } from "#/store/dict";
import { downloadBlob } from "#/utils/download";
import { downloadMyShopQRCode, getMyShop } from "./catalog-client";
import SettlementPanel from "./components/settlement-panel.vue";
import ShopNotices from "./components/shop-notices.vue";
import OrderPanel from "./components/order-panel.vue";

const shop = ref<Shop | null>(null);
const active = ref("orders");
const noticeEnabled = ref(false);
let disposeRegistry: (() => void) | undefined;
async function updateNoticeState() {
  const state = (await getPluginStateMap()).get("linapro-content-notice");
  const enabledFlag = (value: unknown) =>
    value === true || value === 1 || value === "1";
  noticeEnabled.value =
    !!state &&
    enabledFlag(state.installed) &&
    enabledFlag(state.enabled) &&
    (!state.runtimeState || state.runtimeState === "normal");
  if (!noticeEnabled.value && active.value === "notices")
    active.value = "orders";
}
const loading = ref(true);
const failed = ref(false);
const statusLabel = ref("");
const qrURL = ref("");
const qrLoading = ref(false);
const qrFailed = ref(false);
let qrBlob: Blob | null = null;
function clearQRCode() {
  if (qrURL.value) URL.revokeObjectURL(qrURL.value);
  qrURL.value = "";
  qrBlob = null;
}
async function loadQRCode() {
  clearQRCode();
  qrFailed.value = false;
  if (!shop.value?.qrcodeFileId) return;
  qrLoading.value = true;
  try {
    qrBlob = await downloadMyShopQRCode();
    if (!qrBlob.type.startsWith("image/") || !qrBlob.size)
      throw new Error("Invalid QR image");
    qrURL.value = URL.createObjectURL(qrBlob);
  } catch {
    qrFailed.value = true;
  } finally {
    qrLoading.value = false;
  }
}
function downloadQRCode() {
  if (qrBlob && shop.value)
    downloadBlob(
      qrBlob,
      `${shop.value.code}-接单码.${qrBlob.type.includes("jpeg") ? "jpg" : "png"}`,
    );
}
onBeforeUnmount(() => {
  clearQRCode();
  disposeRegistry?.();
});
async function load() {
  loading.value = true;
  failed.value = false;
  try {
    const [record, statuses] = await Promise.all([
      getMyShop(),
      useDictStore().getDictOptionsAsync("l3dp_record_status"),
    ]);
    shop.value = record;
    statusLabel.value =
      statuses.find((item) => item.value === record.status)?.label ??
      record.status;
    await loadQRCode();
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(() => {
  void load();
  void updateNoticeState();
  disposeRegistry = onPluginRegistryChanged(updateNoticeState);
});
</script>

<template>
  <Page>
    <Skeleton
      v-if="loading"
      active
      class="rounded-xl border border-border bg-card p-6"
    />
    <div
      v-else-if="shop && !failed"
      class="space-y-5"
      data-testid="l3dp-my-shop"
    >
      <section class="rounded-xl border border-border bg-card px-6 py-6">
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="flex items-center gap-4">
            <div
              class="flex h-14 w-14 items-center justify-center rounded-xl bg-primary/10 text-primary"
            >
              <IconifyIcon icon="lucide:store" class="text-3xl" />
            </div>
            <div>
              <div
                class="mb-1 text-xs font-medium tracking-widest text-muted-foreground"
              >
                我的打印店
              </div>
              <h1 class="m-0 text-2xl font-semibold">{{ shop.name }}</h1>
              <div class="mt-1 text-sm text-muted-foreground">
                {{ shop.code }}
              </div>
            </div>
          </div>
          <div class="flex items-center gap-3">
            <Tag :color="shop.status === 'active' ? 'green' : 'default'">{{
              statusLabel
            }}</Tag
            ><Button @click="load"
              ><IconifyIcon icon="lucide:refresh-cw" class="mr-1" />刷新</Button
            >
          </div>
        </div>
        <Alert
          v-if="shop.status !== 'active'"
          class="mt-5"
          type="warning"
          show-icon
          message="门店已停用，已有客户归属与历史收益仍保留。"
        />
      </section>
      <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_340px]">
        <section class="rounded-xl border border-border bg-card p-6">
          <h2 class="mb-5 text-base font-semibold">本店资料</h2>
          <dl class="grid gap-5 sm:grid-cols-2">
            <div>
              <dt class="mb-2 text-sm text-muted-foreground">联系人</dt>
              <dd class="mb-0 font-medium">
                {{ shop.contactName || "未填写" }}
              </dd>
            </div>
            <div>
              <dt class="mb-2 text-sm text-muted-foreground">联系电话</dt>
              <dd class="mb-0 font-medium">
                {{ shop.contactPhone || "未填写" }}
              </dd>
            </div>
            <div class="sm:col-span-2">
              <dt class="mb-2 text-sm text-muted-foreground">门店地址</dt>
              <dd class="mb-0 leading-6">{{ shop.address || "未填写" }}</dd>
            </div>
            <div>
              <dt class="mb-2 text-sm text-muted-foreground">当前分成比例</dt>
              <dd class="mb-0 text-2xl font-semibold tabular-nums text-primary">
                {{ shop.commissionRateBps / 100
                }}<span class="ml-1 text-sm">%</span>
              </dd>
            </div>
            <div>
              <dt class="mb-2 text-sm text-muted-foreground">结算安排</dt>
              <dd class="mb-0 font-medium">每周日 24:00</dd>
            </div>
          </dl>
          <div
            class="mt-6 rounded-lg bg-muted/50 p-4 text-sm leading-6 text-muted-foreground"
          >
            收益以商品实付金额为基数，不含运费和加急费。订单采用下单时的分成比例；已完成且未结算的订单在每周日统一结算。
          </div>
        </section>
        <section class="rounded-xl border border-border bg-card p-6">
          <h2 class="mb-5 text-base font-semibold">商户接单码</h2>
          <div
            class="flex min-h-[210px] flex-col items-center justify-center rounded-xl border border-dashed border-border bg-white px-5 py-4 text-center"
          >
            <Skeleton v-if="qrLoading" active :paragraph="{ rows: 3 }" />
            <template v-else-if="qrURL"
              ><Image
                :src="qrURL"
                :width="190"
                alt="本店专属微信小程序接单码"
              /><Button class="mt-4" type="primary" @click="downloadQRCode"
                ><IconifyIcon
                  icon="lucide:download"
                  class="mr-1"
                />下载接单码</Button
              ></template
            >
            <template v-else
              ><IconifyIcon
                icon="lucide:qr-code"
                class="mb-3 text-4xl text-slate-400"
              />
              <p class="mb-1 font-medium text-slate-700">
                {{ qrFailed ? "接单码暂时无法读取" : "接单码尚未生成" }}
              </p>
              <p class="mb-0 text-sm leading-6 text-slate-500">
                {{
                  qrFailed
                    ? "请重新加载本店专属接单码。"
                    : "请联系平台生成本店专属微信接单码。"
                }}
              </p>
              <Button v-if="qrFailed" class="mt-3" @click="loadQRCode"
                >重新加载</Button
              ></template
            >
          </div>
          <p class="mb-0 mt-4 text-xs leading-6 text-muted-foreground">
            客户首次扫码后永久归属本店，后续订单收益仍归本店。
          </p>
        </section>
      </div>
      <section class="rounded-xl border border-border bg-card p-5">
        <Tabs v-model:active-key="active" :destroy-inactive-tab-pane="true">
          <TabPane key="orders" tab="客户订单"
            ><OrderPanel v-if="active === 'orders'" :merchant="true"
          /></TabPane>
          <TabPane key="settlements" tab="结算与收益"
            ><SettlementPanel v-if="active === 'settlements'" :merchant="true"
          /></TabPane>
          <TabPane v-if="noticeEnabled" key="notices" tab="平台公告"
            ><ShopNotices v-if="active === 'notices'"
          /></TabPane>
        </Tabs>
      </section>
    </div>
    <div v-else class="rounded-xl border border-border bg-card px-6 py-20">
      <Empty description="暂时无法读取本店信息，请确认账号已关联商户"
        ><template #extra
          ><Button type="primary" @click="load">重新加载</Button></template
        ></Empty
      >
    </div>
  </Page>
</template>
