<script setup lang="ts">
import type { AccountManager, ManagerImage } from "../account-manager-client";
import {
  computed,
  nextTick,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
} from "vue";
import { UserOutlined } from "@ant-design/icons-vue";
import { useAccess } from "@vben/access";
import {
  Alert,
  Avatar,
  Button,
  Col,
  Row,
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
  getManagerImage,
  saveAccountManager,
  uploadManagerImage,
} from "../account-manager-client";

const { hasAccessByCodes } = useAccess();
const canWrite = computed(() =>
  hasAccessByCodes(["l3dp:account-manager:write"]),
);
const manager = ref<AccountManager | null>(null);
const loading = ref(false),
  saving = ref(false),
  error = ref("");
let generation = 0;
let loadController: AbortController | undefined;
const avatar = useManagerImage("avatar", "头像");
const qr = useManagerImage("qrcode", "微信二维码");
const imageFields = [
  { image: avatar, label: "头像", kind: "avatar" },
  { image: qr, label: "微信二维码", kind: "qrcode" },
] as const;
const uploading = computed(() => avatar.uploading.value || qr.uploading.value);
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
    ...[
      { fieldName: "showPhone", label: "展示手机" },
      { fieldName: "showEmail", label: "展示邮箱" },
    ].map(({ fieldName, label }) => ({
      fieldName,
      label,
      component: "Switch" as const,
      componentProps: {
        class: "w-auto",
        checkedChildren: "显示",
        unCheckedChildren: "隐藏",
        "data-testid": `l3dp-manager-${fieldName}`,
      },
      defaultValue: true,
    })),
  ],
});

function useManagerImage(kind: ManagerImage, label: string) {
  const fileId = ref(""),
    url = ref(""),
    error = ref("");
  const uploading = ref(false),
    pending = ref(false);
  let request: AbortController | undefined;
  let preview: File | undefined;
  const savedId = computed(
    () =>
      manager.value?.[kind === "avatar" ? "avatarFileId" : "qrcodeFileId"] ||
      "",
  );
  function release() {
    if (url.value) URL.revokeObjectURL(url.value);
    url.value = "";
  }
  function stop() {
    request?.abort();
    request = undefined;
    release();
    uploading.value = pending.value = false;
  }
  function reset(id = "") {
    stop();
    fileId.value = id;
    preview = undefined;
    error.value = "";
  }
  function clear() {
    if (canWrite.value && !saving.value && !uploading.value && !loading.value)
      reset();
  }
  async function load() {
    if (!fileId.value || pending.value || uploading.value) return;
    if (preview) {
      release();
      url.value = URL.createObjectURL(preview);
      return;
    }
    if (fileId.value !== savedId.value) return;
    const current = new AbortController();
    request = current;
    pending.value = true;
    error.value = "";
    try {
      const blob = await getManagerImage(kind, current.signal);
      if (current.signal.aborted) return;
      release();
      url.value = URL.createObjectURL(blob);
    } catch {
      if (!current.signal.aborted) error.value = `${label}读取失败，请重试`;
    } finally {
      if (request === current) {
        pending.value = false;
        request = undefined;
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
      error.value = "请选择不超过5MiB的PNG、JPEG或WebP图片";
      return false;
    }
    request?.abort();
    pending.value = false;
    const current = new AbortController();
    request = current;
    uploading.value = true;
    error.value = "";
    try {
      const result = await uploadManagerImage(kind, file, current.signal);
      if (current.signal.aborted) return false;
      fileId.value = result.fileId;
      preview = file;
      release();
      url.value = URL.createObjectURL(file);
    } catch {
      if (!current.signal.aborted)
        error.value = `${label}上传失败，原来的选择仍保留，请重试`;
    } finally {
      if (request === current) {
        uploading.value = false;
        request = undefined;
      }
    }
    return false;
  }
  return {
    fileId,
    url,
    error,
    uploading,
    pending,
    stop,
    reset,
    clear,
    load,
    upload,
  };
}
function stop() {
  generation++;
  loadController?.abort();
  loadController = undefined;
  avatar.stop();
  qr.stop();
  loading.value = false;
}
async function load() {
  if (saving.value || uploading.value) return;
  // Keep the draft's previews alive until reset() replaces their IDs after a successful read.
  loadController?.abort();
  const observed = ++generation,
    request = new AbortController();
  loadController = request;
  loading.value = true;
  error.value = "";

  try {
    const result = await getAccountManager(request.signal);
    if (observed !== generation || request.signal.aborted) return;
    manager.value = result;
    avatar.reset(result.avatarFileId);
    qr.reset(result.qrcodeFileId);
    loading.value = false;
    await nextTick();
    if (observed !== generation) return;
    if (canWrite.value)
      await formApi.setValues({
        name: result.name,
        position: result.position,
        phone: result.phone,
        email: result.email,
        showPhone: !result.hidePhone,
        showEmail: !result.hideEmail,
      });
    if (observed !== generation) return;
    void avatar.load();
    void qr.load();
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
    const values = await formApi.getValues<
      Pick<AccountManager, "name" | "position" | "phone" | "email"> & {
        showPhone: boolean;
        showEmail: boolean;
      }
    >();
    const result = await saveAccountManager({
      version: original.version,
      name: values.name.trim(),
      position: values.position.trim(),
      phone: values.phone.trim(),
      email: values.email.trim(),
      hidePhone: !values.showPhone,
      hideEmail: !values.showEmail,
      avatarFileId: avatar.fileId.value,
      qrcodeFileId: qr.fileId.value,
    });
    if (observed !== generation) return;
    manager.value = result;
    message.success("客户经理联系方式已保存");
  } catch (cause) {
    if (observed !== generation) return;
    const code = (cause as { errorCode?: string })?.errorCode;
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
  void avatar.load();
  void qr.load();
});
onDeactivated(() => {
  stop();
  saving.value = false;
  formApi.setState({ commonConfig: { disabled: false } });
});
onBeforeUnmount(() => {
  stop();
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
            (manager.phone || "暂未填写") +
            (manager.hidePhone ? "（已隐藏）" : "")
          }}</DescriptionsItem
          ><DescriptionsItem label="邮箱">{{
            (manager.email || "暂未填写") +
            (manager.hideEmail ? "（已隐藏）" : "")
          }}</DescriptionsItem>
        </Descriptions>
        <Row :gutter="[24, 16]">
          <Col
            v-for="{ image, label, kind } in imageFields"
            :key="kind"
            :xs="24"
            :md="12"
          >
            <Flex vertical gap="small">
              <Typography.Text strong>{{ label }}</Typography.Text>
              <Spin :spinning="image.pending.value">
                <Avatar
                  v-if="kind === 'avatar'"
                  :size="80"
                  :src="image.url.value || undefined"
                  alt="客户经理头像"
                >
                  <template #icon><UserOutlined /></template>
                </Avatar>
                <Image
                  v-else-if="image.url.value"
                  :src="image.url.value"
                  :width="160"
                  alt="客户经理微信二维码"
                  @error="
                    image.error.value =
                      '微信二维码暂时无法显示，请重新选择或重试'
                  "
                />
                <Empty
                  v-else-if="!canWrite"
                  :image="Empty.PRESENTED_IMAGE_SIMPLE"
                  description="暂未配置微信二维码"
                />
              </Spin>
              <Alert
                v-if="image.error.value"
                type="warning"
                show-icon
                :message="image.error.value"
              >
                <template v-if="image.fileId.value && !image.url.value" #action>
                  <Button size="small" @click="image.load()">重试</Button>
                </template>
              </Alert>
              <Upload.Dragger
                v-if="canWrite"
                accept=".png,.jpg,.jpeg,.webp"
                :multiple="false"
                :show-upload-list="false"
                :disabled="image.uploading.value || saving || loading"
                :before-upload="image.upload"
                :data-testid="
                  kind === 'avatar'
                    ? 'l3dp-account-manager-avatar-upload'
                    : 'l3dp-account-manager-upload'
                "
              >
                <p class="ant-upload-text">
                  {{ image.uploading.value ? "正在上传" : "点击或拖入"
                  }}{{ label }}
                </p>
                <p class="ant-upload-hint">
                  PNG / JPEG / WebP，不超过5MiB，保存后向客户展示
                </p>
              </Upload.Dragger>
              <Button
                v-if="canWrite && image.fileId.value"
                danger
                :disabled="image.uploading.value || saving || loading"
                :data-testid="
                  kind === 'avatar'
                    ? 'l3dp-account-manager-avatar-clear'
                    : 'l3dp-account-manager-clear'
                "
                @click="image.clear"
                >移除{{ label }}（待保存）</Button
              >
            </Flex>
          </Col>
        </Row>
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
