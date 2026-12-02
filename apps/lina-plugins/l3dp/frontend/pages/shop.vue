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
  Collapse,
  CollapsePanel,
  Descriptions,
  DescriptionsItem,
  Empty,
  Flex,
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
  <Page class="l3dp-fill-workspace" :auto-content-height="true">
    <div class="l3dp-workspace h-full">
      <Skeleton v-if="loading" active class="l3dp-surface p-6" />
      <div
        v-else-if="shop && !failed"
        class="l3dp-merchant-workspace"
        data-testid="l3dp-my-shop"
      >
        <Flex vertical gap="middle" class="min-h-full flex-1">
          <header class="l3dp-page-heading">
            <div>
              <div class="flex flex-wrap items-center gap-3">
                <h1>{{ shop.name }}</h1>
                <Tag :color="shop.status === 'active' ? 'green' : 'default'">{{
                  statusLabel
                }}</Tag>
              </div>
              <p class="l3dp-page-description">
                分佣 {{ shop.commissionRateBps / 100 }}% · 每周日24:00结算
              </p>
            </div>
            <Button size="small" @click="load"
              ><template #icon
                ><IconifyIcon icon="lucide:refresh-cw" /></template
              >刷新</Button
            >
          </header>
          <Alert
            v-if="shop.status !== 'active'"
            type="warning"
            show-icon
            message="门店已停用，已有客户归属与历史收益仍保留。"
          />
          <Collapse :bordered="false" ghost>
            <CollapsePanel key="details" header="门店资料与接单码">
              <div class="grid gap-6 pb-2 md:grid-cols-[minmax(0,1fr)_240px]">
                <div class="min-w-0">
                  <Descriptions
                    size="small"
                    layout="vertical"
                    :column="{ xs: 1, sm: 2 }"
                  >
                    <DescriptionsItem label="门店编号">
                      <span class="l3dp-record-code">{{ shop.code }}</span>
                    </DescriptionsItem>
                    <DescriptionsItem label="联系人">
                      {{ shop.contactName || "未填写" }}
                    </DescriptionsItem>
                    <DescriptionsItem label="联系电话">
                      <span class="tabular-nums">{{
                        shop.contactPhone || "未填写"
                      }}</span>
                    </DescriptionsItem>
                    <DescriptionsItem label="门店地址">
                      <span class="break-words">{{
                        shop.address || "未填写"
                      }}</span>
                    </DescriptionsItem>
                  </Descriptions>
                  <p class="mb-0 mt-4 text-xs leading-6 text-muted-foreground">
                    分佣按下单时比例计算，基数为商品实付金额，不含运费和加急费。
                  </p>
                </div>
                <div class="flex flex-col items-start gap-3">
                  <h2 class="m-0 text-sm font-medium">商户接单码</h2>
                  <Skeleton v-if="qrLoading" active :paragraph="{ rows: 3 }" />
                  <template v-else-if="qrURL">
                    <Image
                      :src="qrURL"
                      :width="160"
                      alt="本店专属H5接单二维码"
                      class="rounded bg-white p-2"
                    />
                    <Button @click="downloadQRCode"
                      ><template #icon
                        ><IconifyIcon icon="lucide:download" /></template
                      >下载接单码</Button
                    >
                  </template>
                  <template v-else>
                    <p class="m-0 text-sm text-muted-foreground">
                      {{ qrFailed ? "接单码暂时无法读取" : "接单码尚未生成" }}
                    </p>
                    <Button v-if="qrFailed" size="small" @click="loadQRCode"
                      >重新加载</Button
                    >
                  </template>
                  <p class="m-0 text-xs leading-6 text-muted-foreground">
                    {{
                      !qrURL && !qrFailed && !qrLoading
                        ? "请联系平台生成接单码。"
                        : "客户首次扫码后永久归属本店。"
                    }}
                  </p>
                </div>
              </div>
            </CollapsePanel>
          </Collapse>
          <section class="l3dp-surface l3dp-merchant-content">
            <Tabs
              v-model:active-key="active"
              :destroy-inactive-tab-pane="true"
              class="l3dp-main-tabs l3dp-fill-tabs"
            >
              <TabPane key="orders" tab="客户订单">
                <OrderPanel v-if="active === 'orders'" :merchant="true" />
              </TabPane>
              <TabPane key="settlements" tab="结算与收益">
                <SettlementPanel
                  v-if="active === 'settlements'"
                  :merchant="true"
                />
              </TabPane>
              <TabPane v-if="noticeEnabled" key="notices" tab="平台公告">
                <ShopNotices v-if="active === 'notices'" />
              </TabPane>
            </Tabs>
          </section>
        </Flex>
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
