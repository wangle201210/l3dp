<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/shop", title: "我的打印店" };
</script>

<script setup lang="ts">
import type { Shop } from "./catalog-client";
import "./workspace.css";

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
    <div class="l3dp-workspace">
      <Skeleton v-if="loading" active class="l3dp-surface p-6" />
      <div v-else-if="shop && !failed" data-testid="l3dp-my-shop">
        <header class="l3dp-page-heading">
          <div>
            <div class="l3dp-eyebrow">
              <span class="l3dp-brand-mark"
                ><IconifyIcon icon="lucide:store" /></span
              >速立印<span class="opacity-40">/</span>我的打印店
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <h1>{{ shop.name }}</h1>
              <Tag :color="shop.status === 'active' ? 'green' : 'default'">{{
                statusLabel
              }}</Tag>
              <Button size="small" @click="load"
                ><IconifyIcon
                  icon="lucide:refresh-cw"
                  class="mr-1"
                />刷新</Button
              >
            </div>
            <p class="l3dp-page-description">
              门店编号 <span class="l3dp-record-code">{{ shop.code }}</span> ·
              查看客户订单与每周收益
            </p>
          </div>
          <dl class="l3dp-shop-terms">
            <div>
              <dt>当前分成比例</dt>
              <dd class="text-primary">
                {{ shop.commissionRateBps / 100
                }}<span class="ml-1 text-xs font-normal">%</span>
              </dd>
            </div>
            <div>
              <dt>结算安排</dt>
              <dd>每周日 <span class="text-sm">24:00</span></dd>
            </div>
          </dl>
        </header>
        <Alert
          v-if="shop.status !== 'active'"
          class="mb-4"
          type="warning"
          show-icon
          message="门店已停用，已有客户归属与历史收益仍保留。"
        />
        <div class="l3dp-merchant-layout">
          <section class="l3dp-surface min-w-0">
            <Tabs
              v-model:active-key="active"
              :destroy-inactive-tab-pane="true"
              class="l3dp-main-tabs"
            >
              <TabPane key="orders"
                ><template #tab
                  ><span class="l3dp-nav-label"
                    ><IconifyIcon icon="lucide:clipboard-list" />客户订单</span
                  ></template
                ><OrderPanel v-if="active === 'orders'" :merchant="true"
              /></TabPane>
              <TabPane key="settlements"
                ><template #tab
                  ><span class="l3dp-nav-label"
                    ><IconifyIcon icon="lucide:wallet" />结算与收益</span
                  ></template
                ><SettlementPanel
                  v-if="active === 'settlements'"
                  :merchant="true"
              /></TabPane>
              <TabPane v-if="noticeEnabled" key="notices"
                ><template #tab
                  ><span class="l3dp-nav-label"
                    ><IconifyIcon icon="lucide:megaphone" />平台公告</span
                  ></template
                ><ShopNotices v-if="active === 'notices'"
              /></TabPane>
            </Tabs>
          </section>
          <aside class="l3dp-merchant-aside">
            <section class="l3dp-surface l3dp-side-section">
              <h2 class="l3dp-section-heading">
                <IconifyIcon
                  icon="lucide:qr-code"
                  class="text-muted-foreground"
                />商户接单码
              </h2>
              <div class="l3dp-qr-box">
                <Skeleton v-if="qrLoading" active :paragraph="{ rows: 3 }" />
                <template v-else-if="qrURL">
                  <Image
                    :src="qrURL"
                    :width="160"
                    alt="本店专属微信小程序接单码"
                    class="rounded bg-white p-2"
                  />
                  <Button class="mt-4" type="primary" @click="downloadQRCode"
                    ><IconifyIcon
                      icon="lucide:download"
                      class="mr-1"
                    />下载接单码</Button
                  >
                </template>
                <template v-else>
                  <IconifyIcon
                    icon="lucide:qr-code"
                    class="mb-3 text-4xl text-muted-foreground opacity-50"
                  />
                  <p class="mb-1 text-sm font-medium">
                    {{ qrFailed ? "接单码暂时无法读取" : "接单码尚未生成" }}
                  </p>
                  <p class="mb-0 text-xs leading-6 text-muted-foreground">
                    {{
                      qrFailed
                        ? "请重新加载本店专属接单码。"
                        : "请联系平台生成本店专属微信接单码。"
                    }}
                  </p>
                  <Button
                    v-if="qrFailed"
                    size="small"
                    class="mt-3"
                    @click="loadQRCode"
                    >重新加载</Button
                  >
                </template>
              </div>
              <p class="mb-0 mt-3 text-xs leading-6 text-muted-foreground">
                客户首次扫码后永久归属本店，后续订单收益仍归本店。
              </p>
            </section>
            <section class="l3dp-surface l3dp-side-section">
              <h2 class="l3dp-section-heading">
                <IconifyIcon
                  icon="lucide:map-pin"
                  class="text-muted-foreground"
                />本店资料
              </h2>
              <dl class="l3dp-contact">
                <div>
                  <dt>联系人</dt>
                  <dd>{{ shop.contactName || "未填写" }}</dd>
                </div>
                <div>
                  <dt>联系电话</dt>
                  <dd class="tabular-nums">
                    {{ shop.contactPhone || "未填写" }}
                  </dd>
                </div>
                <div>
                  <dt>门店地址</dt>
                  <dd>{{ shop.address || "未填写" }}</dd>
                </div>
              </dl>
              <p
                class="mb-0 mt-5 border-t border-border pt-4 text-xs leading-6 text-muted-foreground"
              >
                收益以商品实付金额为基数，不含运费和加急费；订单按下单时的分成比例计算。
              </p>
            </section>
          </aside>
        </div>
      </div>
      <div v-else class="l3dp-surface px-6 py-20">
        <Empty description="暂时无法读取本店信息，请确认账号已关联商户"
          ><template #extra
            ><Button type="primary" @click="load">重新加载</Button></template
          ></Empty
        >
      </div>
    </div>
  </Page>
</template>
