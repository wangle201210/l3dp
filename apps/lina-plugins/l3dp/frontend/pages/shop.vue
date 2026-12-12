<script lang="ts">
export const pluginPageMeta = { routePath: "/l3dp/shop", title: "门店资料" };
</script>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { IconifyIcon } from "@vben/icons";
import {
  Alert,
  Button,
  Col,
  Descriptions,
  DescriptionsItem,
  Flex,
  Row,
} from "ant-design-vue";
import { DictTag } from "#/components/dict";
import { statusTags } from "../shared/status-colors";
import { useDictStore } from "#/store/dict";
import ShopPage from "./components/shop-page.vue";
import ShopQRCode from "./components/shop-qrcode.vue";

const statuses = ref<Array<{ label: string; value: string }>>([]);
const displayStatuses = computed(() => statusTags(statuses.value));
onMounted(async () => {
  statuses.value =
    await useDictStore().getDictOptionsAsync("l3dp_record_status");
});
</script>

<template>
  <ShopPage :fill="false" v-slot="{ shop, reload }">
    <div class="p-6" data-testid="l3dp-shop-profile">
      <Flex vertical gap="large">
        <Flex justify="space-between" align="center" wrap="wrap" gap="middle">
          <Flex align="center" wrap="wrap" gap="middle">
            <h1 class="flex items-center gap-2">
              <IconifyIcon
                icon="lucide:store"
                class="shrink-0 text-(color:--l3dp-blue)"
              />
              {{ shop.name }}
            </h1>
            <DictTag :dicts="displayStatuses" :value="shop.status" />
          </Flex>
          <Button size="small" @click="reload">
            <template #icon
              ><IconifyIcon :inline="true" icon="lucide:refresh-cw"
            /></template>
            刷新
          </Button>
        </Flex>
        <Row :gutter="[24, 24]">
          <Col :xs="24" :xl="16">
            <Flex vertical gap="middle">
              <Descriptions
                size="small"
                layout="vertical"
                :column="{ xs: 1, sm: 2 }"
              >
                <DescriptionsItem label="门店编号"
                  ><span class="l3dp-record-code">{{
                    shop.code
                  }}</span></DescriptionsItem
                >
                <DescriptionsItem label="联系人">{{
                  shop.contactName || "未填写"
                }}</DescriptionsItem>
                <DescriptionsItem label="联系电话"
                  ><span class="tabular-nums">{{
                    shop.contactPhone || "未填写"
                  }}</span></DescriptionsItem
                >
                <DescriptionsItem label="门店地址"
                  ><span class="break-words">{{
                    shop.address || "未填写"
                  }}</span></DescriptionsItem
                >
                <DescriptionsItem label="分佣比例">
                  <span
                    class="font-semibold tabular-nums text-(color:--l3dp-teal)"
                  >
                    {{ shop.commissionRateBps / 100 }}%
                  </span>
                </DescriptionsItem>
                <DescriptionsItem label="结算周期"
                  >每周日24:00结算</DescriptionsItem
                >
              </Descriptions>
              <Alert
                type="info"
                show-icon
                message="分佣按下单时比例计算，基数为商品实付金额，不含运费和加急费。"
              />
            </Flex>
          </Col>
          <Col :xs="24" :xl="8"><ShopQRCode :shop="shop" /></Col>
        </Row>
      </Flex>
    </div>
  </ShopPage>
</template>
