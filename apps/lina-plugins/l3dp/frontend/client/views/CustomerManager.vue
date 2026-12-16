<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Descriptions,
  DescriptionsItem,
  Empty,
  Flex,
  Image,
  Modal,
  Spin,
  Typography,
} from "ant-design-vue";
import { UserOutlined, WechatOutlined } from "@ant-design/icons-vue";
import { account, api, errorText } from "../client";

interface Contact {
  version: number;
  name: string;
  position: string;
  phone: string;
  email: string;
  hasQrcode: boolean;
  configured: boolean;
}
defineProps<{ paintingOrderNo?: string }>();
const open = defineModel<boolean>("open", { required: true });
const loading = ref(false),
  imageLoading = ref(false);
const contact = ref<Contact | null>(null);
const error = ref(""),
  imageError = ref(""),
  imageURL = ref("");
let generation = 0;
let controller: AbortController | undefined;
let imageController: AbortController | undefined;
// Display text as text unless it is a syntactically valid phone/address; never turn arbitrary configured text into a URI.
const phoneHref = computed(() =>
  /^\+?[0-9][0-9 ()-]{4,30}$/.test(contact.value?.phone || "")
    ? `tel:${contact.value!.phone.replace(/[ ()-]/g, "")}`
    : undefined,
);
const emailHref = computed(() =>
  /^[A-Za-z0-9.!#$%&'*+/=?^_`{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}$/.test(
    contact.value?.email || "",
  )
    ? `mailto:${encodeURIComponent(contact.value!.email).replace(/%40/g, "@")}`
    : undefined,
);

function releaseImage() {
  if (imageURL.value) URL.revokeObjectURL(imageURL.value);
  imageURL.value = "";
}
function stop() {
  generation++;
  controller?.abort();
  imageController?.abort();
  controller = undefined;
  imageController = undefined;
  releaseImage();
  loading.value = false;
  imageLoading.value = false;
}
async function loadImage(observed = generation) {
  if (!open.value || !contact.value?.hasQrcode) return;
  imageController?.abort();
  const request = new AbortController();
  imageController = request;
  imageLoading.value = true;
  imageError.value = "";
  releaseImage();
  try {
    const response = await api<Response>("customer/account-manager/qrcode", {
      signal: request.signal,
      responseReturn: "response",
    });
    const blob = await response.blob();
    if (
      !["image/png", "image/jpeg", "image/webp"].includes(
        blob.type.split(";")[0] || "",
      ) ||
      blob.size < 1 ||
      blob.size > 5 * 1024 * 1024
    )
      throw new Error("微信二维码暂时无法显示，请重试");
    if (!open.value || observed !== generation || request.signal.aborted)
      return;
    imageURL.value = URL.createObjectURL(blob);
  } catch (e) {
    if (open.value && observed === generation && !request.signal.aborted)
      imageError.value = errorText(e);
  } finally {
    if (imageController === request) {
      imageLoading.value = false;
      imageController = undefined;
    }
  }
}
async function load() {
  stop();
  if (!open.value) return;
  const observed = generation;
  const request = new AbortController();
  controller = request;
  contact.value = null;
  error.value = "";
  imageError.value = "";
  loading.value = true;
  try {
    const result = await api<Contact>("customer/account-manager", {
      signal: request.signal,
    });
    if (!open.value || observed !== generation || request.signal.aborted)
      return;
    contact.value = result;
    if (result.configured && result.hasQrcode) void loadImage(observed);
  } catch (e) {
    if (open.value && observed === generation && !request.signal.aborted)
      error.value = errorText(e);
  } finally {
    if (controller === request) {
      loading.value = false;
      controller = undefined;
    }
  }
}
watch(
  open,
  (value) => {
    if (value) void load();
    else {
      stop();
      contact.value = null;
    }
  },
  { flush: "sync" },
);
watch(
  () => account.revision,
  () => {
    open.value = false;
    stop();
    contact.value = null;
  },
  { flush: "sync" },
);
onDeactivated(() => {
  open.value = false;
  stop();
});
onBeforeUnmount(stop);
</script>

<template>
  <Modal
    v-model:open="open"
    :title="paintingOrderNo ? '添加专属客服微信' : '专属客户经理'"
    :footer="null"
    :width="480"
    :destroy-on-close="true"
  >
    <Spin :spinning="loading">
      <Flex vertical gap="middle" data-testid="l3dp-h5-account-manager">
        <template v-if="paintingOrderNo">
          <Typography.Text
            >请将订单号发给客服，沟通上色要求。报价后可在本单支付。</Typography.Text
          >
          <Typography.Text
            :copyable="{ text: paintingOrderNo }"
            class="order-copy"
            >{{ paintingOrderNo }}</Typography.Text
          >
        </template>
        <Typography.Text v-if="loading" type="secondary"
          >正在读取联系方式</Typography.Text
        >
        <Alert v-if="error" type="error" show-icon :message="error"
          ><template #action
            ><Button size="small" @click="load">重试</Button></template
          ></Alert
        >
        <Empty
          v-else-if="!loading && !contact?.configured"
          description="客户经理联系方式暂未配置"
        />
        <template v-else-if="contact?.configured">
          <Flex align="center" gap="middle">
            <Avatar class="avatar-teal" size="large"
              ><template #icon><UserOutlined /></template
            ></Avatar>
            <Flex vertical
              ><Typography.Title :level="4">{{ contact.name }}</Typography.Title
              ><Typography.Text v-if="contact.position" type="secondary">{{
                contact.position
              }}</Typography.Text></Flex
            >
          </Flex>
          <Descriptions
            v-if="!paintingOrderNo || !contact.hasQrcode"
            :column="1"
            size="small"
          >
            <DescriptionsItem label="手机"
              ><Typography.Text
                v-if="contact.phone"
                :copyable="{ text: contact.phone }"
                ><Typography.Link v-if="phoneHref" :href="phoneHref">{{
                  contact.phone
                }}</Typography.Link
                ><span v-else>{{ contact.phone }}</span></Typography.Text
              ><span v-else>暂未填写</span></DescriptionsItem
            >
            <DescriptionsItem label="邮箱"
              ><Typography.Text
                v-if="contact.email"
                :copyable="{ text: contact.email }"
                ><Typography.Link v-if="emailHref" :href="emailHref">{{
                  contact.email
                }}</Typography.Link
                ><span v-else>{{ contact.email }}</span></Typography.Text
              ><span v-else>暂未填写</span></DescriptionsItem
            >
          </Descriptions>
          <Alert
            v-if="paintingOrderNo && !contact.hasQrcode"
            type="warning"
            message="微信二维码暂未配置，请通过上方联系方式或订单内客服沟通。"
          />
          <Flex v-if="contact.hasQrcode" vertical align="center" gap="small">
            <Typography.Text strong>
              <WechatOutlined /> 微信二维码
            </Typography.Text>
            <Spin :spinning="imageLoading"
              ><Image
                v-if="imageURL"
                :src="imageURL"
                :width="200"
                :preview-mask="false"
                alt="客户经理微信二维码"
                @error="imageError = '微信二维码暂时无法显示，请重试'"
            /></Spin>
            <Alert
              v-if="imageError"
              type="warning"
              show-icon
              :message="imageError"
              ><template #action
                ><Button size="small" @click="loadImage()"
                  >重试</Button
                ></template
              ></Alert
            >
            <Typography.Text v-else type="secondary"
              >点击查看大图，微信内可长按识别</Typography.Text
            >
          </Flex>
        </template>
      </Flex>
    </Spin>
  </Modal>
</template>
