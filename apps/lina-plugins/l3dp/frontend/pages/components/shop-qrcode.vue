<script setup lang="ts">
// Keep the private QR download and object URL lifecycle within the own-shop page.
import type { Shop } from "../catalog-client";
import { onBeforeUnmount, onMounted, ref } from "vue";
import { IconifyIcon } from "@vben/icons";
import { Button, Flex, Image, Skeleton, TypographyTitle } from "ant-design-vue";
import { downloadBlob } from "#/utils/download";
import { downloadMyShopQRCode } from "../catalog-client";

const props = defineProps<{ shop: Shop }>();
const qrURL = ref("");
const loading = ref(false);
const failed = ref(false);
let qrBlob: Blob | null = null;
let disposed = false;
function clearQRCode() {
  if (qrURL.value) URL.revokeObjectURL(qrURL.value);
  qrURL.value = "";
  qrBlob = null;
}
async function load() {
  clearQRCode();
  failed.value = false;
  if (!props.shop.qrcodeFileId) return;
  loading.value = true;
  try {
    qrBlob = await downloadMyShopQRCode();
    if (!qrBlob.type.startsWith("image/") || !qrBlob.size)
      throw new Error("Invalid QR image");
    if (!disposed) qrURL.value = URL.createObjectURL(qrBlob);
  } catch {
    failed.value = true;
  } finally {
    loading.value = false;
  }
}
function downloadQRCode() {
  if (qrBlob)
    downloadBlob(
      qrBlob,
      `${props.shop.code}-接单码.${qrBlob.type.includes("jpeg") ? "jpg" : "png"}`,
    );
}
onMounted(load);
onBeforeUnmount(() => {
  disposed = true;
  clearQRCode();
});
</script>

<template>
  <div
    class="rounded-lg bg-(--l3dp-blue-soft) p-4"
    data-testid="l3dp-shop-qrcode"
  >
    <Flex vertical align="center" gap="middle">
      <TypographyTitle :level="5" class="flex items-center gap-2">
        <IconifyIcon icon="lucide:qr-code" class="text-(color:--l3dp-blue)" />
        接单码
      </TypographyTitle>
      <Skeleton v-if="loading" active :paragraph="{ rows: 3 }" />
      <template v-else-if="qrURL">
        <Image :src="qrURL" :width="200" alt="本店专属H5接单二维码" />
        <Button type="primary" @click="downloadQRCode"
          ><template #icon
            ><IconifyIcon :inline="true" icon="lucide:download" /></template
          >下载接单码</Button
        >
      </template>
      <template v-else>
        <p class="m-0 text-sm text-muted-foreground">
          {{ failed ? "接单码暂时无法读取" : "接单码尚未生成" }}
        </p>
        <Button v-if="failed" size="small" @click="load">重新加载</Button>
      </template>
      <p class="m-0 text-xs leading-6 text-muted-foreground">
        {{
          !qrURL && !failed && !loading
            ? "请联系平台生成接单码。"
            : "客户首次扫码后永久归属本店。"
        }}
      </p>
    </Flex>
  </div>
</template>
