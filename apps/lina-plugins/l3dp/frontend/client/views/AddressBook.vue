<script setup lang="ts">
import { onMounted, onBeforeUnmount, reactive, ref, watch } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Col,
  List,
  ListItemMeta,
  Checkbox,
  Flex,
  Form,
  Grid,
  Input,
  Modal,
  Popconfirm,
  Row,
  Spin,
  Tag,
  message,
} from "ant-design-vue";
import {
  PlusOutlined,
  EnvironmentOutlined,
  WechatOutlined,
} from "@ant-design/icons-vue";
import { api, errorText, wechat } from "../client";
import { chooseWechatAddress, WechatAddressError } from "../wechat-address";
import type { Address } from "../types";
import { shippingAddressIssue } from "../../shared/shipping-address";
const screens = Grid.useBreakpoint();
const emit = defineEmits<{ changed: [items: Address[]] }>();
const items = ref<Address[]>([]),
  loading = ref(false),
  saving = ref(false),
  open = ref(false),
  error = ref(""),
  formError = ref("");
const form = reactive<Omit<Address, "digest">>({
  id: 0,
  receiverName: "",
  receiverPhone: "",
  province: "",
  city: "",
  district: "",
  address: "",
  isDefault: false,
});
const importing = ref(false);
const imported = ref(false);
let picker: AbortController | undefined;
function stopPicker() {
  picker?.abort();
  picker = undefined;
  importing.value = false;
}
watch(
  open,
  (shown) => {
    if (!shown) stopPicker();
  },
  { flush: "sync" },
);
onBeforeUnmount(stopPicker);

async function importAddress() {
  if (!wechat || !open.value || importing.value || saving.value || form.id)
    return;
  const request = new AbortController();
  picker = request;
  const original = JSON.stringify(form);
  importing.value = true;
  formError.value = "";
  try {
    const contact = await chooseWechatAddress(request.signal);
    if (!contact || picker !== request || !open.value) return;
    if (original !== JSON.stringify(form)) {
      formError.value =
        "地址已编辑，已保留当前内容。如需使用微信地址，请重新导入。";
      return;
    }
    Object.assign(form, contact);
    imported.value = true;
  } catch (error) {
    if (picker === request)
      formError.value =
        error instanceof WechatAddressError
          ? error.message
          : "暂时无法导入微信地址，请手动填写或重试。";
  } finally {
    if (picker === request) stopPicker();
  }
}
async function load() {
  loading.value = true;
  try {
    items.value =
      (await api<{ items: Address[] }>("customer/addresses")).items || [];
    emit("changed", items.value);
  } catch (e) {
    error.value = errorText(e);
  } finally {
    loading.value = false;
  }
}
function edit(item?: Address) {
  stopPicker();
  imported.value = false;
  Object.assign(
    form,
    item
      ? {
          id: item.id,
          receiverName: item.receiverName,
          receiverPhone: item.receiverPhone,
          province: item.province,
          city: item.city,
          district: item.district,
          address: item.address,
          isDefault: item.isDefault,
        }
      : {
          id: 0,
          receiverName: "",
          receiverPhone: "",
          province: "",
          city: "",
          district: "",
          address: "",
          isDefault: !items.value.length,
        },
  );
  formError.value = "";
  open.value = true;
}
async function save() {
  if (saving.value || !open.value) return;
  stopPicker();
  formError.value = shippingAddressIssue(
    form.receiverName,
    form.receiverPhone,
    form.province,
    form.city,
    form.address,
  );
  if (formError.value) return;
  saving.value = true;
  try {
    const { id, ...body } = form;
    await api(`customer/addresses${id ? `/${id}` : ""}`, {
      method: id ? "PUT" : "POST",
      body,
    });
    open.value = false;
    await load();
    message.success("地址已保存");
  } catch (e) {
    formError.value = errorText(e);
  } finally {
    saving.value = false;
  }
}
async function remove(id: number) {
  try {
    await api(`customer/addresses/${id}`, { method: "DELETE" });
    await load();
    message.success("地址已删除");
  } catch (e) {
    error.value = errorText(e);
  }
}
onMounted(load);
</script>
<template>
  <Flex vertical gap="middle" data-testid="l3dp-h5-page-address">
    <div class="section-heading">
      <p class="muted">常用收货信息，下单时一键选择</p>
      <Button type="primary" data-testid="l3dp-h5-address-add" @click="edit()"
        ><template #icon><PlusOutlined /></template>新增地址</Button
      >
    </div>
    <Alert v-if="error" :message="error" type="error" show-icon /><Spin
      :spinning="loading"
      ><Card size="small" class="card-section"
        ><List
          class="record-list"
          size="small"
          :item-layout="screens.sm ? 'horizontal' : 'vertical'"
          :data-source="items"
          :locale="{ emptyText: '还没有收货地址' }"
        >
          <template #renderItem="{ item: a }"
            ><List.Item :data-testid="`l3dp-h5-address-${a.id}`">
              <ListItemMeta>
                <template #avatar>
                  <Avatar class="avatar-blue" shape="square">
                    <template #icon><EnvironmentOutlined /></template>
                  </Avatar>
                </template>
                <template #title>
                  <Flex gap="small" align="center" wrap="wrap">
                    <strong>{{ a.receiverName }}</strong>
                    <span>{{ a.receiverPhone }}</span>
                    <Tag v-if="a.isDefault" color="blue">默认</Tag>
                  </Flex>
                </template>
                <template #description
                  >{{ a.province }} {{ a.city }} {{ a.district }}
                  {{ a.address }}</template
                >
              </ListItemMeta>
              <template #actions
                ><Button
                  size="middle"
                  :data-testid="`l3dp-h5-address-edit-${a.id}`"
                  @click="edit(a)"
                  >编辑</Button
                ><Popconfirm
                  title="删除这个收货地址？历史订单地址不会改变。"
                  @confirm="remove(a.id)"
                  ><Button
                    size="middle"
                    danger
                    :data-testid="`l3dp-h5-address-delete-${a.id}`"
                    >删除</Button
                  ></Popconfirm
                ></template
              >
            </List.Item></template
          >
        </List></Card
      ></Spin
    >
    <Modal
      v-model:open="open"
      centered
      :title="
        form.id
          ? '编辑收货地址'
          : imported
            ? '请核对微信收货地址'
            : '新增收货地址'
      "
      :footer="null"
      ><Flex vertical gap="middle">
        <Button
          v-if="wechat && !form.id"
          block
          type="primary"
          ghost
          :loading="importing"
          :disabled="saving"
          data-testid="l3dp-h5-address-wechat"
          @click="importAddress"
        >
          <template #icon><WechatOutlined /></template>从微信导入收货地址
        </Button>
        <Alert
          v-if="formError"
          :message="formError"
          type="error"
          show-icon
        /><Form layout="vertical" :model="form" @finish="save"
          ><Row :gutter="16">
            <Col :xs="24" :sm="12"
              ><Form.Item
                label="收件人"
                name="receiverName"
                :rules="[{ required: true, message: '请输入收件人' }]"
                ><Input
                  v-model:value="form.receiverName"
                  :maxlength="64"
                  autocomplete="name"
                  data-testid="l3dp-h5-address-name" /></Form.Item></Col
            ><Col :xs="24" :sm="12"
              ><Form.Item
                label="手机号"
                name="receiverPhone"
                :rules="[
                  {
                    required: true,
                    pattern: /^1\d{10}$/,
                    message: '请输入11位手机号',
                  },
                ]"
                ><Input
                  v-model:value="form.receiverPhone"
                  inputmode="tel"
                  :maxlength="11"
                  autocomplete="tel"
                  data-testid="l3dp-h5-address-phone" /></Form.Item
            ></Col>
          </Row>
          <Row :gutter="16">
            <Col :xs="12" :sm="8"
              ><Form.Item
                label="省份"
                name="province"
                :rules="[{ required: true, message: '请填写省份' }]"
                ><Input
                  v-model:value="form.province"
                  :maxlength="64"
                  data-testid="l3dp-h5-address-province" /></Form.Item></Col
            ><Col :xs="12" :sm="8"
              ><Form.Item
                label="城市"
                name="city"
                :rules="[{ required: true, message: '请填写城市' }]"
                ><Input
                  v-model:value="form.city"
                  :maxlength="64"
                  data-testid="l3dp-h5-address-city" /></Form.Item></Col
            ><Col :xs="24" :sm="8"
              ><Form.Item label="区县" name="district"
                ><Input
                  v-model:value="form.district"
                  :maxlength="64"
                  data-testid="l3dp-h5-address-district" /></Form.Item
            ></Col>
          </Row>
          <Form.Item
            label="详细地址"
            name="address"
            :rules="[{ required: true, message: '请输入详细地址' }]"
            ><Input.TextArea
              v-model:value="form.address"
              :maxlength="200"
              :rows="2"
              placeholder="街道、门牌号及房间号"
              autocomplete="street-address"
              data-testid="l3dp-h5-address-detail" /></Form.Item
          ><Form.Item
            ><Checkbox
              v-model:checked="form.isDefault"
              data-testid="l3dp-h5-address-default"
              >设为默认地址</Checkbox
            ></Form.Item
          ><Button
            block
            type="primary"
            html-type="submit"
            :loading="saving"
            data-testid="l3dp-h5-address-save"
            >保存地址</Button
          ></Form
        ></Flex
      ></Modal
    >
  </Flex>
</template>
