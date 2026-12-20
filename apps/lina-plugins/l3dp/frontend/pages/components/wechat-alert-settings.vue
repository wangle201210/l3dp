<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useVbenModal } from "@vben/common-ui";
import {
  Alert,
  Button,
  Card,
  Col,
  Flex,
  Popconfirm,
  Row,
  Select,
  Skeleton,
  Switch,
  Tag,
  Typography,
  message,
} from "ant-design-vue";
import { useVbenForm, z } from "#/adapter/form";
import {
  categories,
  choices,
  getSettings,
  getTemplates,
  newOrderTemplate,
  newOrderFields,
  saveSettings,
  type Category,
  type Rule,
  type Settings,
  type Staff,
  type Template,
} from "../wechat-alert-client";

const model = ref<Settings>();
const templates = ref<Template[]>([]);
const priorRules = ref<Rule[]>([]);
const reading = ref(false),
  saving = ref(false),
  refreshing = ref(false);
const error = ref(""),
  templateError = ref("");
const controller = new AbortController();
const people = computed(
  () =>
    model.value?.staff.map(({ name, openId }) => ({
      value: openId,
      label: `${name} · ${openId.slice(-4)}`,
    })) || [],
);
const byId = computed(
  () => new Map(templates.value.map((item) => [item.id, item])),
);

// Settings and template requests complete independently. Preserve saved choices and unsaved edits.
const cleared = new Set<Category>();
function applyPreset() {
  const template = byId.value.get(newOrderTemplate);
  if (
    !template ||
    template.fields.length !== Object.keys(newOrderFields).length ||
    !template.fields.every(({ key }) => Object.hasOwn(newOrderFields, key))
  )
    return;
  for (const rule of model.value?.rules || []) {
    if (rule.templateId === newOrderTemplate) {
      for (const [key, value] of Object.entries(newOrderFields))
        rule.fields[key] ??= value;
    } else if (!rule.templateId && !cleared.has(rule.kind))
      chooseTemplate(rule, newOrderTemplate);
  }
}
function accept(input: Settings) {
  // Keep only editable fields. Server-owned activation timestamps never round-trip.
  model.value = {
    version: input.version,
    appId: input.appId,
    staff: input.staff || [],
    rules: (Object.keys(categories) as Category[]).map((kind) => {
      const rule = input.rules?.find((r) => r.kind === kind);
      return {
        kind,
        enabled: rule?.enabled ?? false,
        templateId: rule?.templateId || "",
        recipients: rule?.recipients || [],
        fields: rule?.fields || {},
      };
    }),
  };
  priorRules.value = model.value.rules.map((rule) => ({
    ...rule,
    fields: { ...rule.fields },
    recipients: [...rule.recipients],
  }));
  applyPreset();
}
async function load() {
  if (reading.value || saving.value) return;
  reading.value = true;
  error.value = "";
  try {
    const result = await getSettings(controller.signal);
    if (!controller.signal.aborted) {
      cleared.clear();
      accept(result);
    }
  } catch {
    error.value = "配置读取失败，请重新读取。";
  } finally {
    reading.value = false;
  }
}
async function refreshTemplates() {
  if (refreshing.value || saving.value) return;
  refreshing.value = true;
  try {
    const result = await getTemplates(controller.signal);
    templates.value = result.items || [];
    applyPreset();
    templateError.value = templates.value.length
      ? ""
      : "服务号尚无可用业务模板";
  } catch {
    templateError.value = "未能读取微信模板，当前配置已保留";
  } finally {
    refreshing.value = false;
  }
}
onMounted(() => {
  void load();
  void refreshTemplates();
});
onBeforeUnmount(() => controller.abort());

const [StaffForm, staffApi] = useVbenForm({
  showDefaultActions: false,
  wrapperClass: "grid-cols-1",
  commonConfig: { labelWidth: 86, componentProps: { class: "w-full" } },
  schema: [
    {
      fieldName: "name",
      label: "姓名",
      component: "Input",
      rules: z.string().trim().min(1, "请输入姓名").max(32, "最多 32 个字符"),
      componentProps: { maxlength: 32, placeholder: "工作人员姓名" },
    },
    {
      fieldName: "openId",
      label: "OpenID",
      component: "Input",
      rules: z
        .string()
        .trim()
        .regex(/^[A-Za-z0-9_-]{16,64}$/, "请填写 16 至 64 位有效 OpenID"),
      componentProps: {
        maxlength: 64,
        placeholder: "该员工在本服务号下的 OpenID",
      },
    },
  ],
});
const [StaffModal, modalApi] = useVbenModal({
  title: "添加工作人员",
  confirmText: "确认添加",
  onOpenChange: async (open) => {
    if (open) await staffApi.resetForm();
  },
  onConfirm: async () => {
    if (
      !model.value ||
      model.value.staff.length >= 20 ||
      saving.value ||
      reading.value
    )
      return;
    const { valid } = await staffApi.validate();
    if (!valid) return;
    const { name, openId } = await staffApi.getValues<Staff>();
    const person = { name: name.trim(), openId: openId.trim() };
    if (model.value.staff.some((item) => item.openId === person.openId)) {
      message.warning("该 OpenID 已添加");
      return;
    }
    model.value.staff.push(person);
    await modalApi.close();
  },
});
function removePerson(openId: string) {
  if (!model.value || saving.value || reading.value) return;
  model.value.staff = model.value.staff.filter((p) => p.openId !== openId);
  for (const rule of model.value.rules) {
    rule.recipients = rule.recipients.filter((id) => id !== openId);
    if (!rule.recipients.length) rule.enabled = false;
  }
}
function options(rule: Rule) {
  const list = templates.value.map((item) => ({
    value: item.id,
    label: `${item.title} · ${item.id.slice(-6)}`,
    disabled:
      !item.fields.length ||
      item.fields.some((field) => !choices(field.key, rule.kind).length),
  }));
  if (rule.templateId && !byId.value.has(rule.templateId))
    list.unshift({
      value: rule.templateId,
      label: "已保存模板 · " + rule.templateId.slice(-6),
      disabled: true,
    });
  return list;
}
function chooseTemplate(rule: Rule, id?: string) {
  if (rule.templateId === id) return;
  if (id) cleared.delete(rule.kind);
  else cleared.add(rule.kind);
  rule.templateId = id || "";
  rule.fields = {};
  for (const field of byId.value.get(rule.templateId)?.fields || []) {
    if (id === newOrderTemplate && Object.hasOwn(newOrderFields, field.key)) {
      rule.fields[field.key] = newOrderFields[field.key]!;
      continue;
    }
    const allowed = choices(field.key, rule.kind, rule.templateId);
    if (allowed.length === 1 || allowed[0]?.value === "time")
      rule.fields[field.key] = allowed[0]!.value;
  }
}
function validation(rule: Rule) {
  if (!rule.enabled) return "";
  if (!rule.recipients.length) return "请选择接收人";
  if (!rule.templateId) return "请选择模板";
  const template = byId.value.get(rule.templateId);
  if (!template) {
    // Keep removal and disabling possible while the template catalogue is unavailable.
    const old = priorRules.value.find((item) => item.kind === rule.kind);
    if (
      old?.enabled &&
      old.templateId === rule.templateId &&
      rule.recipients.every((id) => old.recipients.includes(id)) &&
      JSON.stringify(old.fields) === JSON.stringify(rule.fields)
    )
      return "";
    return "模板不可用，请刷新模板或停用该提醒";
  }
  if (
    !template.fields.length ||
    template.fields.some(
      (field) =>
        !choices(field.key, rule.kind).some(
          (o) => o.value === rule.fields[field.key],
        ),
    )
  )
    return "请为每个微信字段选择对应内容";
  return "";
}
async function save() {
  if (!model.value || saving.value || reading.value || refreshing.value) return;
  const incomplete = model.value.rules.find(validation);
  if (incomplete) {
    message.warning(
      categories[incomplete.kind] + "，" + validation(incomplete),
    );
    return;
  }
  saving.value = true;
  error.value = "";
  try {
    const result = await saveSettings(model.value);
    if (controller.signal.aborted) return;
    accept(result);
    message.success("微信提醒设置已保存");
  } catch (e) {
    error.value =
      (e as { errorCode?: string })?.errorCode === "L3DP_CONFLICT"
        ? "配置已由其他管理员更新，请核对当前编辑后重新读取。"
        : "保存失败，当前编辑已保留，请核对服务号模板和人员信息。";
  } finally {
    saving.value = false;
  }
}
</script>
<template>
  <Flex vertical gap="middle" class="p-5" data-testid="l3dp-wechat-alerts">
    <Flex wrap="wrap" justify="space-between" align="center" gap="middle">
      <Typography.Text type="secondary"
        >服务号 AppID　{{ model?.appId || "暂未配置" }}</Typography.Text
      >
      <Flex gap="small" wrap="wrap">
        <Button
          :loading="refreshing"
          :disabled="saving"
          @click="refreshTemplates"
          >刷新模板</Button
        >
        <Popconfirm
          v-if="model"
          title="放弃未保存的编辑并重新读取配置？"
          @confirm="load"
          ><Button :disabled="saving || reading">重新读取</Button></Popconfirm
        >
        <Button v-else :loading="reading" @click="load">重新读取</Button>
        <Button
          type="primary"
          :loading="saving"
          :disabled="!model || reading || refreshing"
          @click="save"
          >保存设置</Button
        >
      </Flex>
    </Flex>
    <Alert v-if="error" type="error" show-icon :message="error" />
    <Alert
      v-if="templateError"
      type="warning"
      show-icon
      :message="templateError"
      description="请在微信公众平台为认证服务号开通「模板消息」，从模板库选用对应的业务模板，再点击「刷新模板」。"
    />
    <Skeleton active v-if="reading && !model" />
    <template v-else-if="model">
      <Card size="small" :title="`工作人员（${model.staff.length}/20）`">
        <template #extra
          ><Button
            type="link"
            size="small"
            :disabled="model.staff.length >= 20 || saving || reading"
            @click="modalApi.open()"
            >添加人员</Button
          ></template
        >
        <Flex vertical gap="small">
          <Typography.Text type="secondary"
            >请先确认工作人员已关注本服务号并同意接收业务提醒。移除人员后，如果某类提醒无人接收，将自动关闭该类提醒。</Typography.Text
          >
          <Flex gap="small" wrap="wrap" v-if="model.staff.length">
            <Tag
              v-for="person in model.staff"
              :key="person.openId"
              color="blue"
            >
              {{ person.name }} · {{ person.openId.slice(-4) }}
              <Popconfirm
                title="从所有提醒中移除此人？"
                @confirm="removePerson(person.openId)"
              >
                <Button type="link" size="small" :disabled="saving || reading"
                  >移除</Button
                >
              </Popconfirm>
            </Tag>
          </Flex>
        </Flex>
      </Card>
      <Row :gutter="[16, 16]">
        <Col v-for="rule in model.rules" :key="rule.kind" :xs="24" :lg="12">
          <Card
            size="small"
            class="h-full"
            :title="categories[rule.kind]"
            :data-testid="'l3dp-wechat-' + rule.kind"
          >
            <template #extra
              ><Switch
                :aria-label="'启用' + categories[rule.kind]"
                v-model:checked="rule.enabled"
                :disabled="reading || saving"
            /></template>
            <Flex vertical gap="small">
              <label :for="'wx-recipients-' + rule.kind">接收人</label>
              <Select
                :id="'wx-recipients-' + rule.kind"
                mode="multiple"
                v-model:value="rule.recipients"
                :options="people"
                option-filter-prop="label"
                :disabled="reading || saving"
                :placeholder="
                  people.length
                    ? '请选择工作人员（可多选）'
                    : '请先添加工作人员'
                "
                data-testid="recipients"
              />
              <label :for="'wx-template-' + rule.kind">消息模板</label>
              <Select
                :id="'wx-template-' + rule.kind"
                :value="rule.templateId || undefined"
                :options="options(rule)"
                allow-clear
                :disabled="reading || saving || refreshing"
                placeholder="选择服务号业务模板"
                data-testid="template"
                @change="(id) => chooseTemplate(rule, id as string | undefined)"
              />
              <div
                v-for="field in byId.get(rule.templateId)?.fields"
                :key="field.key"
                class="grid min-w-0 items-center gap-2 sm:grid-cols-2"
              >
                <span class="break-all text-muted-foreground">{{
                  field.label || field.key
                }}</span>
                <Select
                  :aria-label="field.label || field.key"
                  v-model:value="rule.fields[field.key]"
                  :disabled="reading || saving"
                  :options="choices(field.key, rule.kind, rule.templateId)"
                  placeholder="选择字段内容"
                  :data-testid="'field-' + field.key"
                />
              </div>
              <Typography.Text v-if="validation(rule)" type="warning">{{
                validation(rule)
              }}</Typography.Text>
            </Flex>
          </Card>
        </Col>
      </Row>
    </template>
    <StaffModal
      ><Alert
        class="mb-5"
        type="info"
        show-icon
        message="请使用当前服务号下的 OpenID，不能填写微信号或手机号。" /><StaffForm
    /></StaffModal>
  </Flex>
</template>
