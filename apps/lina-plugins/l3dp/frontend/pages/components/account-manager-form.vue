<script setup lang="ts">
import type { AccountManager } from "../account-manager-client";
import {
  computed,
  nextTick,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
} from "vue";
import { useAccess } from "@vben/access";
import {
  Alert,
  Button,
  Descriptions,
  DescriptionsItem,
  Empty,
  Flex,
  Image,
  Popconfirm,
  Spin,
  Typography,
  Upload,
  message,
} from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import {
  getAccountManager,
  getManagerQRCode,
  saveAccountManager,
  uploadManagerQRCode,
} from "../account-manager-client";

const { hasAccessByCodes } = useAccess();
const canWrite = computed(() =>
  hasAccessByCodes(["l3dp:account-manager:write"]),
);
const manager = ref<AccountManager | null>(null);
const loading = ref(false),
  saving = ref(false),
  uploading = ref(false),
  imageLoading = ref(false);
const error = ref(""),
  imageError = ref(""),
  imageURL = ref(""),
  qrcodeFileId = ref("");
let generation = 0;
let loadController: AbortController | undefined;
let imageController: AbortController | undefined;
let uploadController: AbortController | undefined;
let previewFile: File | undefined;
const optionalPhone = z
  .string()
  .trim()
  .max(32, "手机最多32个字符")
  .refine(
    (value) =>
      !value ||
      (/^[+0-9 ()-]+$/.test(value) && (value.match(/\d/g)?.length || 0) >= 5),
    "请输入至少5位数字的有效联系电话",
  )
  .optional();
const optionalEmail = z
  .string()
  .trim()
  .max(254, "邮箱最多254个字符")
  .refine(
    (value) => !value || /^[^\s<>@]+@[^\s<>@]+\.[^\s<>@]+$/.test(value),
    "请输入有效邮箱地址",
  )
  .optional();
const [Form, formApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1 gap-x-6 md:grid-cols-2",
  commonConfig: { labelWidth: 88, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "name",
      label: "姓名",
      component: "Input",
      defaultValue: "",
      rules: z.string().trim().min(1, "请输入姓名").max(64, "姓名最多64个字符"),
      componentProps: { maxlength: 64, placeholder: "客户经理姓名" },
    },
    {
      fieldName: "position",
      label: "岗位",
      component: "Input",
      defaultValue: "",
      rules: z.string().trim().max(64, "岗位最多64个字符").optional(),
      componentProps: { maxlength: 64, placeholder: "选填" },
    },
    {
      fieldName: "phone",
      label: "手机",
      component: "Input",
      defaultValue: "",
      rules: optionalPhone,
      componentProps: { maxlength: 32, inputmode: "tel", placeholder: "选填" },
    },
    {
      fieldName: "email",
      label: "邮箱",
      component: "Input",
      defaultValue: "",
      rules: optionalEmail,
      componentProps: {
        maxlength: 254,
        inputmode: "email",
        placeholder: "选填",
      },
    },
  ],
});

function releaseImage() {
  if (imageURL.value) URL.revokeObjectURL(imageURL.value);
  imageURL.value = "";
}
function stop() {
  generation++;
  loadController?.abort();
  imageController?.abort();
  uploadController?.abort();
  loadController = undefined;
  imageController = undefined;
  uploadController = undefined;
  uploading.value = false;
  imageLoading.value = false;
  loading.value = false;
}
async function loadImage(observed = generation) {
  if (
    !manager.value?.qrcodeFileId ||
    qrcodeFileId.value !== manager.value.qrcodeFileId
  )
    return;
  imageController?.abort();
  const request = new AbortController();
  imageController = request;
  imageError.value = "";
  imageLoading.value = true;
  try {
    const blob = await getManagerQRCode(request.signal);
    if (observed !== generation || request.signal.aborted) return;
    releaseImage();
    imageURL.value = URL.createObjectURL(blob);
  } catch {
    if (observed === generation && !request.signal.aborted)
      imageError.value = "已保存的微信二维码读取失败，请重试";
  } finally {
    if (imageController === request) {
      imageLoading.value = false;
      imageController = undefined;
    }
  }
}
async function load() {
  if (saving.value || uploading.value) return;
  stop();
  releaseImage();
  previewFile = undefined;
  const observed = generation,
    request = new AbortController();
  loadController = request;
  loading.value = true;
  error.value = "";
  imageError.value = "";
  try {
    const result = await getAccountManager(request.signal);
    if (observed !== generation || request.signal.aborted) return;
    manager.value = result;
    qrcodeFileId.value = result.qrcodeFileId;
    loading.value = false;
    await nextTick();
    if (observed !== generation) return;
    if (canWrite.value)
      await formApi.setValues({
        name: result.name,
        position: result.position,
        phone: result.phone,
        email: result.email,
      });
    if (result.qrcodeFileId) void loadImage(observed);
  } catch {
    if (observed === generation && !request.signal.aborted)
      error.value = "客户经理资料读取失败，请重试";
  } finally {
    if (loadController === request) {
      loading.value = false;
      loadController = undefined;
    }
  }
}
async function upload(file: File) {
  if (!canWrite.value || uploading.value || saving.value || loading.value)
    return false;
  if (
    !["image/png", "image/jpeg", "image/webp"].includes(file.type) ||
    file.size < 1 ||
    file.size > 5 * 1024 * 1024
  ) {
    imageError.value = "请选择不超过5MiB的PNG、JPEG或WebP图片";
    return false;
  }
  const observed = generation,
    request = new AbortController();
  uploadController = request;
  imageController?.abort();
  imageController = undefined;
  imageLoading.value = false;
  uploading.value = true;
  imageError.value = "";
  try {
    const result = await uploadManagerQRCode(file, request.signal);
    if (observed !== generation || request.signal.aborted) return false;
    qrcodeFileId.value = result.fileId;
    previewFile = file;
    releaseImage();
    imageURL.value = URL.createObjectURL(file);
  } catch {
    if (observed === generation && !request.signal.aborted)
      imageError.value = "二维码上传失败，原来的选择仍保留，请重试";
  } finally {
    if (uploadController === request) {
      uploading.value = false;
      uploadController = undefined;
    }
  }
  return false;
}
function clearImage() {
  if (!canWrite.value || saving.value || uploading.value) return;
  imageController?.abort();
  imageController = undefined;
  qrcodeFileId.value = "";
  imageError.value = "";
  imageLoading.value = false;
  releaseImage();
  previewFile = undefined;
}
async function save() {
  if (
    !canWrite.value ||
    !manager.value ||
    saving.value ||
    uploading.value ||
    loading.value
  )
    return;
  saving.value = true;
  error.value = "";
  const observed = generation,
    original = manager.value;
  formApi.setState({ commonConfig: { disabled: true } });
  try {
    const { valid } = await formApi.validate();
    if (!valid || observed !== generation) return;
    const values =
      await formApi.getValues<
        Pick<AccountManager, "name" | "position" | "phone" | "email">
      >();
    const result = await saveAccountManager({
      version: original.version,
      name: values.name.trim(),
      position: values.position.trim(),
      phone: values.phone.trim(),
      email: values.email.trim(),
      qrcodeFileId: qrcodeFileId.value,
    });
    if (observed !== generation) return;
    manager.value = result;
    message.success("客户经理联系方式已保存");
  } catch (cause) {
    if (observed !== generation) return;
    const code = (cause as { response?: { data?: { errorCode?: string } } })
      ?.response?.data?.errorCode;
    error.value =
      code === "L3DP_CONFLICT"
        ? "资料已由其他人更新，当前编辑已保留；请核对后重新读取最新资料"
        : "保存未完成，当前编辑已保留，请重试";
  } finally {
    if (observed === generation) {
      saving.value = false;
      formApi.setState({ commonConfig: { disabled: false } });
    }
  }
}
onMounted(load);
onActivated(() => {
  if (!manager.value && !loading.value) {
    void load();
    return;
  }
  if (previewFile && qrcodeFileId.value) {
    releaseImage();
    imageURL.value = URL.createObjectURL(previewFile);
  } else if (manager.value?.qrcodeFileId) void loadImage();
});
onDeactivated(() => {
  stop();
  releaseImage();
  saving.value = false;
  formApi.setState({ commonConfig: { disabled: false } });
});
onBeforeUnmount(() => {
  stop();
  releaseImage();
});
</script>

<template>
  <Flex
    vertical
    gap="middle"
    class="p-5 sm:p-6"
    data-testid="l3dp-account-manager-form"
  >
    <Alert v-if="error" type="error" show-icon :message="error" />
    <Flex justify="space-between" align="center" wrap="wrap" gap="small">
      <Typography.Text type="secondary"
        >客户在“我的”中查看此处保存的联系方式</Typography.Text
      >
      <Popconfirm
        v-if="manager && canWrite"
        title="重新读取会替换未保存的修改，继续？"
        @confirm="load"
        ><Button
          :disabled="saving || uploading || loading"
          data-testid="l3dp-account-manager-reload"
          >重新读取</Button
        ></Popconfirm
      >
      <Button v-else :disabled="loading" @click="load">重新读取</Button>
    </Flex>
    <Spin :spinning="loading">
      <Typography.Text v-if="loading" type="secondary"
        >正在读取客户经理资料</Typography.Text
      >
      <Flex v-if="manager" vertical gap="middle">
        <Form v-if="canWrite" />
        <Descriptions v-else :column="{ xs: 1, md: 2 }" size="small">
          <DescriptionsItem label="姓名">{{
            manager.name || "暂未配置"
          }}</DescriptionsItem
          ><DescriptionsItem label="岗位">{{
            manager.position || "暂未填写"
          }}</DescriptionsItem>
          <DescriptionsItem label="手机">{{
            manager.phone || "暂未填写"
          }}</DescriptionsItem
          ><DescriptionsItem label="邮箱">{{
            manager.email || "暂未填写"
          }}</DescriptionsItem>
        </Descriptions>
        <Flex vertical gap="small">
          <Typography.Text>微信二维码</Typography.Text>
          <Spin :spinning="imageLoading"
            ><Image
              v-if="imageURL"
              :src="imageURL"
              :width="200"
              alt="客户经理微信二维码"
              @error="imageError = '微信二维码暂时无法显示，请重新选择或重试'"
          /></Spin>
          <Alert
            v-if="imageError"
            type="warning"
            show-icon
            :message="imageError"
            ><template
              v-if="qrcodeFileId && qrcodeFileId === manager.qrcodeFileId"
              #action
              ><Button size="small" @click="loadImage()">重试</Button></template
            ></Alert
          >
          <Upload.Dragger
            v-if="canWrite"
            accept=".png,.jpg,.jpeg,.webp"
            :multiple="false"
            :show-upload-list="false"
            :disabled="uploading || saving || loading"
            :before-upload="upload"
            data-testid="l3dp-account-manager-upload"
          >
            <p class="ant-upload-text">
              {{ uploading ? "正在上传二维码" : "点击或拖入微信二维码" }}
            </p>
            <p class="ant-upload-hint">
              PNG / JPEG / WebP，不超过5MiB；保存后向客户展示
            </p>
          </Upload.Dragger>
          <Button
            v-if="canWrite && qrcodeFileId"
            danger
            :disabled="uploading || saving || loading"
            data-testid="l3dp-account-manager-clear"
            @click="clearImage"
            >移除二维码（待保存）</Button
          >
          <Empty
            v-if="!canWrite && !manager.qrcodeFileId"
            :image="Empty.PRESENTED_IMAGE_SIMPLE"
            description="暂未配置微信二维码"
          />
        </Flex>
        <Flex v-if="canWrite" justify="end"
          ><Button
            type="primary"
            :loading="saving"
            :disabled="loading || uploading"
            data-testid="l3dp-account-manager-save"
            @click="save"
            >保存联系方式</Button
          ></Flex
        >
      </Flex>
    </Spin>
  </Flex>
</template>
