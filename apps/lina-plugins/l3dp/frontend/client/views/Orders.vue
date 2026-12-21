<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Collapse,
  Empty,
  Descriptions,
  Divider,
  Flex,
  Form,
  Input,
  Modal,
  Pagination,
  Popconfirm,
  QRCode,
  Rate,
  Spin,
  Tabs,
  Tag,
  Timeline,
  Typography,
  message,
} from "ant-design-vue";
import {
  CodeSandboxOutlined,
  CarOutlined,
  ClockCircleOutlined,
  ArrowRightOutlined,
  ReloadOutlined,
} from "@ant-design/icons-vue";
import {
  account,
  api,
  date,
  dictionaries,
  errorText,
  go,
  label,
  shippingLabel,
  money,
  paymentNumber,
  query,
  rememberPaymentNumber,
  RequestError,
  wechat,
} from "../client";
import {
  invokeWechat,
  startWechatPayment,
  type takeWechatReturn,
  paymentCredentialURL,
  pendingPaymentChannel,
  validatePayment,
} from "../payment";
import type {
  Order,
  OrderDetail,
  OrderPage,
  Payment,
  PaymentChannel,
  Shipment,
} from "../types";
import CustomerManager from "./CustomerManager.vue";
import AfterSale from "./AfterSale.vue";
import PaintingImages from "./PaintingImages.vue";
import { statusColors } from "../../shared/status-colors";
import { expectedShipmentText } from "../../shared/expected-shipment";
const props = defineProps<{
  orderId: number;
  consumePaymentReturn?: (
    orderId: number,
  ) => ReturnType<typeof takeWechatReturn>;
}>();
const queryStart = location.hash.indexOf("?");
const requestedStatuses = new URLSearchParams(
  queryStart >= 0 ? location.hash.slice(queryStart + 1) : "",
).getAll("status");
const initialStatus =
  requestedStatuses.length === 1 &&
  Object.hasOwn(
    dictionaries.l3dp_order_status || {},
    requestedStatuses[0] || "",
  )
    ? requestedStatuses[0]!
    : "";
const page = ref(1),
  status = ref(initialStatus),
  result = ref<OrderPage | null>(null),
  detail = ref<OrderDetail | null>(null),
  shipment = ref<Shipment | null>(null),
  loading = ref(false),
  acting = ref(false),
  error = ref(""),
  paymentNotice = ref("");
const managerOpen = ref(false);
const paymentOpen = ref(false),
  payment = ref<Payment | null>(null),
  paymentError = ref(""),
  paymentCodeUrl = ref(""),
  paying = ref<PaymentChannel | null>(null),
  serverChannel = ref<PaymentChannel | null>(null);
let disposed = false;
onUnmounted(() => {
  disposed = true;
});
const jsapiAppId = computed(() =>
  wechat ? detail.value?.jsapiAppId : undefined,
);
const lockedChannel = computed(
  () => serverChannel.value || pendingPaymentChannel(payment.value),
);
const channelNotice = computed(() => {
  if (!lockedChannel.value) return "";
  if (lockedChannel.value === "jsapi")
    return jsapiAppId.value
      ? "本订单已发起微信支付，可继续支付或查询付款结果。"
      : "本订单已发起微信支付，请回到微信内继续支付或查询付款结果。";
  return lockedChannel.value === "wx_native"
    ? "本订单已有微信扫码支付正在处理中，请继续扫码或查询付款结果。关闭支付窗口不会关闭支付单。"
    : "本订单已有其他支付正在处理中，请查询付款结果，暂时无法发起微信支付。关闭支付窗口不会关闭支付单。";
});
const reviewOpen = ref(false),
  review = reactive({ score: 5, content: "" }),
  reviewError = ref(""),
  reviewSubmitting = ref(false);
const reviewed = computed(() => detail.value?.hasReview === true);
const reviewSubmitButtonProps = {
  htmlType: "button" as const,
  "data-testid": "l3dp-h5-review-submit",
};
const order = computed(() => detail.value?.order);
const orderCards = computed(() =>
  (result.value?.items || []).map((o) => ({
    o,
    estimate: expectedShipmentText(o),
  })),
);
const detailEstimate = computed(
  () => order.value && expectedShipmentText(order.value),
);
const receiptConfirmed = computed(() => payment.value?.status === "success");
const pastDeadline = ref(false);
// A single local timeout retires an open QR code. Only the server confirms expiry or payment.
watch(order, (current, _, onCleanup) => {
  pastDeadline.value = false;
  if (current?.status !== "pending_payment" || !current.paymentExpiresAt)
    return;
  const remaining = current.paymentExpiresAt - Date.now();
  const stopPayment = () => {
    pastDeadline.value = true;
    paymentOpen.value = false;
    paymentCodeUrl.value = "";
    paymentNotice.value = "";
  };
  if (remaining <= 0) return stopPayment();
  const timer = setTimeout(stopPayment, remaining);
  onCleanup(() => clearTimeout(timer));
});
function canPay(item: Order) {
  return (
    item.status === "pending_payment" &&
    (!item.paymentExpiresAt || item.paymentExpiresAt > Date.now())
  );
}
const canComplete = computed(
  () => order.value?.status === "shipped" && order.value.deliveredAt > 0,
);
const statuses = computed(() => [
  { value: "", label: `全部（${result.value?.filteredTotal || 0}）` },
  ...(result.value?.statusCounts || [])
    .filter(
      (s) => s.status === "expired" || s.count > 0 || s.status === status.value,
    )
    .map((s) => ({
      value: s.status,
      label: `${
        s.status === "expired" ? "失效订单" : label("order_status", s.status)
      }（${s.count}）`,
    })),
]);
function selectStatus(key: string | number) {
  const selected = key === "all" ? "" : String(key);
  go(selected ? `orders?status=${encodeURIComponent(selected)}` : "orders");
}
let loadSequence = 0;
async function load(target = page.value) {
  const sequence = ++loadSequence;
  loading.value = true;
  error.value = "";
  try {
    if (props.orderId) {
      const current = await api<OrderDetail>(
        `customer/orders/${props.orderId}`,
      );
      if (sequence !== loadSequence) return;
      detail.value = current;
      if (current.order.status !== "pending_payment") {
        paymentOpen.value = false;
        paymentCodeUrl.value = "";
        paymentNotice.value = "";
      }
      if (["shipped", "completed"].includes(current.order.status)) {
        const latest = await api<Shipment>(
          `customer/orders/${props.orderId}/shipment`,
        );
        if (sequence === loadSequence) shipment.value = latest;
      }
    } else {
      const latest = await api<OrderPage>(
        `customer/orders?${query({
          page: target,
          pageSize: 10,
          status: status.value || undefined,
        })}`,
      );
      if (sequence !== loadSequence) return;
      result.value = latest;
      page.value = target;
    }
  } catch (e) {
    if (sequence === loadSequence) error.value = errorText(e);
  } finally {
    if (sequence === loadSequence) loading.value = false;
  }
}
async function action(type: "refund" | "complete" | "cancel") {
  if (!order.value || acting.value) return;
  if (
    type === "cancel" &&
    (receiptConfirmed.value ||
      (order.value.status !== "pending_painting" && !canPay(order.value)))
  )
    return;
  acting.value = true;
  error.value = "";
  try {
    const endpoint = `customer/orders/${order.value.id}`;
    await api(
      type === "cancel"
        ? endpoint
        : `${endpoint}/${type === "complete" ? "completion" : "refund"}`,
      {
        method:
          type === "cancel" ? "DELETE" : type === "complete" ? "PUT" : "POST",
        body:
          type === "cancel"
            ? undefined
            : type === "complete"
              ? { version: order.value.version }
              : { note: "客户在人工审核前申请全额退款" },
      },
    );
    message.success(
      type === "refund"
        ? "已提交全额退款，请关注处理进度"
        : type === "complete"
          ? "订单已确认完成"
          : "订单已取消",
    );
    await load();
  } catch (e) {
    // Cancellation can discover a receipt. Other actions can race review or completion.
    if (type === "cancel") {
      paymentCodeUrl.value = "";
      paymentNotice.value = "";
    }
    await load();
    error.value = errorText(e);
  } finally {
    acting.value = false;
  }
}
function openPayment() {
  if (!order.value || receiptConfirmed.value || !canPay(order.value)) return;
  paymentError.value = "";
  paymentOpen.value = true;
}
function pendingPaymentNotice(value: Payment) {
  const prefix = value.sandbox
    ? "沙箱／测试支付，仅用于验证，不会调起真实支付应用。"
    : "";
  const notice =
    value.status === "created"
      ? "支付请求已受理，付款信息正在生成，请稍后查询，请勿重复支付。"
      : value.status === "closed"
        ? "本次支付已关闭。若仍需付款，请重新发起支付。"
        : value.status === "failed"
          ? "本次支付未成功，请查询确认后重新发起支付。"
          : value.status === "unknown"
            ? "付款结果暂未确认，请稍后查询，请勿重复支付。"
            : value.status === "success"
              ? "收款结果正在同步，请稍后查询订单，请勿重复支付。"
              : "暂未确认付款成功；如已付款，请稍后再次查询，请勿重复支付。";
  return prefix + notice;
}
function confirmedPaymentNotice() {
  const prefix = payment.value?.sandbox ? "沙箱／测试支付。" : "";
  return (
    prefix +
    (order.value?.status === "pending_review"
      ? "服务端已确认收款，请等待人工审图。"
      : "服务端已确认收款，订单状态已更新。")
  );
}
async function checkPayment() {
  if (!order.value || acting.value) return;
  acting.value = true;
  error.value = "";
  paymentError.value = "";
  try {
    const number = paymentNumber(props.orderId);
    if (number) {
      const latest = await api<Payment>(
        `customer/payments/${encodeURIComponent(number)}`,
      );
      validatePayment(
        latest,
        order.value.id,
        order.value.totalAmountFen,
        serverChannel.value ||
          (payment.value?.paymentNo === number
            ? payment.value.channel
            : undefined),
      );
      if (latest.paymentNo !== number)
        throw new Error("付款信息与当前订单不一致，请刷新后重试。");
      // A query carries facts, not a fresh launch credential. Never turn a test credential into a live one.
      if (
        payment.value?.paymentNo === latest.paymentNo &&
        payment.value.sandbox
      )
        latest.sandbox = true;
      payment.value = latest;
      serverChannel.value = null;
      if (!["created", "waiting"].includes(latest.status) || latest.sandbox)
        paymentCodeUrl.value = "";
    }
    await load();
    if (order.value?.paidAt) {
      paymentNotice.value = confirmedPaymentNotice();
      paymentCodeUrl.value = "";
      paymentOpen.value = false;
    } else if (
      order.value?.status !== "pending_payment" ||
      pastDeadline.value
    ) {
      paymentOpen.value = false;
      paymentCodeUrl.value = "";
      paymentNotice.value = "";
    } else
      paymentNotice.value = payment.value
        ? pendingPaymentNotice(payment.value)
        : "暂未确认付款成功；如已付款，请稍后再次查询，请勿重复支付。";
  } catch (e) {
    if (paymentOpen.value) paymentError.value = errorText(e);
    else error.value = errorText(e);
  } finally {
    acting.value = false;
  }
}
function authorizePayment() {
  const customerId = account.registration?.customerId;
  if (
    !jsapiAppId.value ||
    !order.value ||
    !customerId ||
    acting.value ||
    receiptConfirmed.value ||
    !canPay(order.value)
  )
    return;
  paymentError.value = "";
  try {
    startWechatPayment({
      orderId: order.value.id,
      amountFen: order.value.totalAmountFen,
      appId: jsapiAppId.value,
      customerId,
    });
  } catch (e) {
    paymentError.value = errorText(e);
  }
}
async function payWithWeChat(wechatCode?: string) {
  if (
    !order.value ||
    acting.value ||
    receiptConfirmed.value ||
    !canPay(order.value)
  )
    return;
  const channel = wechatCode ? "jsapi" : "wx_native";
  const revision = account.revision;
  if (lockedChannel.value && lockedChannel.value !== channel) {
    paymentError.value = channelNotice.value;
    return;
  }
  acting.value = true;
  paying.value = channel;
  paymentError.value = "";
  paymentNotice.value = "";
  paymentCodeUrl.value = "";
  try {
    const created = await api<Payment>(
      `customer/orders/${order.value.id}/payment`,
      { method: "POST", body: { channel, wechatCode } },
    );
    if (disposed || revision !== account.revision) return;
    validatePayment(
      created,
      order.value.id,
      order.value.totalAmountFen,
      channel,
    );
    payment.value = created;
    serverChannel.value = null;
    rememberPaymentNumber(order.value.id, created.paymentNo);
    if (created.status === "success") {
      await load();
      if (order.value?.paidAt) {
        paymentOpen.value = false;
        paymentNotice.value = confirmedPaymentNotice();
      } else paymentNotice.value = pendingPaymentNotice(created);
      return;
    }
    if (created.sandbox || created.status !== "waiting") {
      paymentNotice.value = pendingPaymentNotice(created);
      return;
    }
    if (channel === "jsapi") {
      if (!jsapiAppId.value || !canPay(order.value)) return;
      const outcome = await invokeWechat(created, jsapiAppId.value);
      if (disposed || revision !== account.revision) return;
      acting.value = false;
      await checkPayment();
      if (
        !paymentError.value &&
        paymentOpen.value &&
        order.value?.status === "pending_payment" &&
        !receiptConfirmed.value
      ) {
        if (
          outcome === "get_brand_wcpay_request:cancel" &&
          payment.value?.status === "waiting"
        )
          paymentNotice.value = "已取消本次微信支付，可重新发起支付。";
        else if (
          outcome !== "get_brand_wcpay_request:ok" &&
          payment.value?.status === "waiting"
        )
          paymentNotice.value = "微信支付未完成，如已扣款请查询付款结果。";
      }
      return;
    }
    paymentCodeUrl.value = paymentCredentialURL(created);
  } catch (e) {
    if (disposed || revision !== account.revision) return;
    if (
      e instanceof RequestError &&
      e.errorCode === "L3DP_PAYMENT_CHANNEL_CONFLICT"
    ) {
      const current = e.messageParams.channel;
      if (
        current === "jsapi" ||
        current === "wx_native" ||
        current === "ali_wap"
      )
        serverChannel.value = current;
      const number = e.messageParams.paymentNo;
      if (typeof number === "string" && number.trim()) {
        rememberPaymentNumber(order.value.id, number);
        if (payment.value?.paymentNo !== number) payment.value = null;
      }
      paymentError.value =
        channelNotice.value || "本订单已有支付正在处理中，请查询付款结果。";
    } else paymentError.value = errorText(e);
  } finally {
    paying.value = null;
    acting.value = false;
  }
}
async function submitReview() {
  if (!order.value || reviewSubmitting.value) return;
  const id = order.value.id;
  reviewSubmitting.value = true;
  reviewError.value = "";
  try {
    await api(`customer/orders/${id}/review`, {
      method: "POST",
      body: review,
    });
    if (detail.value?.order.id === id) detail.value.hasReview = true;
    reviewOpen.value = false;
    message.success("感谢评价，已保存");
  } catch (e) {
    reviewError.value = errorText(e);
  } finally {
    reviewSubmitting.value = false;
  }
}
function openReview() {
  if (reviewed.value || reviewSubmitting.value) return;
  reviewError.value = "";
  reviewOpen.value = true;
}
onMounted(async () => {
  const back = props.consumePaymentReturn?.(props.orderId);
  await load();
  if (
    !disposed &&
    back?.orderId === props.orderId &&
    order.value &&
    canPay(order.value)
  ) {
    openPayment();
    const intent = back.intent,
      code = back.code;
    if (
      !intent ||
      !code ||
      !jsapiAppId.value ||
      intent.appId !== jsapiAppId.value ||
      intent.customerId !== account.registration?.customerId ||
      intent.amountFen !== order.value.totalAmountFen ||
      intent.orderId !== order.value.id
    ) {
      paymentError.value = "微信支付授权未完成或已失效，请重新发起。";
      return;
    }
    await payWithWeChat(code);
    return;
  }
  if (order.value?.status === "pending_painting") managerOpen.value = true;
  if (
    props.orderId &&
    paymentNumber(props.orderId) &&
    order.value?.status === "pending_payment"
  )
    await checkPayment();
});
</script>
<template>
  <Flex vertical gap="middle" class="orders-page">
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      data-testid="l3dp-h5-order-error"
    /><Alert
      v-if="paymentNotice && !paymentOpen"
      :message="paymentNotice"
      :type="order?.paidAt ? 'success' : 'info'"
      show-icon
      data-testid="l3dp-h5-payment-notice"
    /><Spin :spinning="loading" data-testid="l3dp-h5-page-orders">
      <template v-if="!orderId">
        <Tabs
          :active-key="status || 'all'"
          :tab-bar-gutter="14"
          size="small"
          aria-label="订单状态"
          data-testid="l3dp-h5-order-filter"
          @change="selectStatus"
        >
          <Tabs.TabPane
            v-for="item in statuses"
            :key="item.value || 'all'"
            :tab="item.label"
          />
          <template #rightExtra>
            <Button
              type="text"
              size="small"
              aria-label="刷新订单"
              @click="load()"
            >
              <template #icon><ReloadOutlined /></template>
            </Button>
          </template>
        </Tabs>
        <Flex vertical gap="middle">
          <Card v-if="result && !result.items?.length" size="small"
            ><Empty description="还没有该状态的订单"
              ><Button type="primary" @click="go('quote')"
                >开始打印</Button
              ></Empty
            ></Card
          >
          <Card
            v-for="{ o, estimate } in orderCards"
            :key="o.id"
            size="small"
            :data-testid="`l3dp-h5-order-${o.id}`"
          >
            <template #title>
              <Typography.Text type="secondary" class="order-copy">{{
                o.orderNo
              }}</Typography.Text>
            </template>
            <template #extra>
              <Tag
                :color="statusColors[o.status]"
                :data-testid="`l3dp-h5-order-status-${o.id}`"
                >{{ label("order_status", o.status) }}</Tag
              >
            </template>
            <Flex vertical gap="middle">
              <Flex align="start" gap="middle">
                <Avatar class="avatar-blue" shape="square" size="large"
                  ><template #icon><CodeSandboxOutlined /></template
                ></Avatar>
                <Flex vertical gap="small" class="order-item-copy">
                  <Typography.Text strong>{{
                    o.materialNames?.join(" / ") || "3D 打印订单"
                  }}</Typography.Text>
                  <span class="muted small">
                    {{
                      o.processCodes
                        ?.map((v) => label("print_process", v))
                        .join(" / ")
                    }}
                    · {{ o.quantity }} 件 ·
                    {{ Number(o.estimatedWeightG).toFixed(2) }} g
                  </span>
                  <Flex align="center" gap="small" wrap="wrap">
                    <Tag color="cyan"
                      ><CarOutlined />
                      {{ shippingLabel(o.feesSnapshot?.shippingProduct) }}</Tag
                    >
                    <Tag v-if="o.painting" color="blue"
                      >上色{{
                        o.paintingAmountFen
                          ? " " + money(o.paintingAmountFen)
                          : ""
                      }}</Tag
                    >
                    <span v-if="o.shopName" class="muted small">
                      {{ o.shopName }}
                    </span>
                    <span class="muted small">{{ date(o.createdAt) }}</span>
                  </Flex>
                  <Typography.Text
                    v-if="estimate"
                    strong
                    title="预计发货时间（北京时间）"
                  >
                    <ClockCircleOutlined /> {{ estimate }}
                  </Typography.Text>
                </Flex>
              </Flex>
              <Flex
                justify="space-between"
                align="center"
                gap="small"
                wrap="wrap"
              >
                <Flex align="baseline" gap="small" wrap="wrap">
                  <Typography.Text type="secondary">{{
                    o.status === "pending_painting" ? "未含上色费" : "合计"
                  }}</Typography.Text>
                  <strong class="order-total">{{
                    money(o.totalAmountFen)
                  }}</strong>
                </Flex>
                <Button
                  :type="canPay(o) ? 'primary' : 'default'"
                  @click="go(`orders/${o.id}`)"
                  >{{ canPay(o) ? "查看并支付" : "查看详情"
                  }}<ArrowRightOutlined
                /></Button>
              </Flex>
            </Flex>
          </Card>
          <Pagination
            v-if="result?.total"
            :current="page"
            :total="result.total"
            :page-size="10"
            :show-size-changer="false"
            @change="load" /></Flex
      ></template>
      <template v-else-if="order"
        ><Flex vertical gap="middle"
          ><Card size="small">
            <Flex vertical gap="small">
              <Flex
                justify="space-between"
                align="center"
                gap="small"
                wrap="wrap"
              >
                <Typography.Title
                  :level="4"
                  data-testid="l3dp-h5-detail-status"
                >
                  {{ label("order_status", order.status) }}
                </Typography.Title>
                <strong class="order-total">{{
                  money(order.totalAmountFen)
                }}</strong>
              </Flex>
              <span v-if="order.status === 'pending_painting'"
                >当前小计不含上色费。请添加专属客服微信，确认报价后再支付。付款期限从报价后开始计算，共
                3 天。</span
              >
              <template v-else-if="order.status === 'pending_payment'">
                <span v-if="receiptConfirmed && !paymentNotice">
                  支付成功，正在同步订单状态，请勿重复付款。
                </span>
                <span v-else-if="pastDeadline && !receiptConfirmed">
                  已过付款截止时间，正在核实付款结果，请勿重复支付。
                </span>
                <span v-else-if="!receiptConfirmed">
                  请于
                  {{ date(order.paymentExpiresAt) }}
                  前付款，付款后进入人工审图。
                </span>
              </template>
              <span v-else-if="order.status === 'expired'">
                {{ order.painting ? "上色报价" : "下单" }}后 3
                天内未付款，订单已失效。如需打印，请重新下单。
              </span>
              <span v-else-if="order.status === 'pending_review'">
                已收到付款，平台正在核对模型是否可制作。
              </span>
              <span v-else-if="order.reviewStatus === 'rejected'">
                审图未通过，已申请全额退款。{{ order.reviewNote }}
              </span>
              <span v-else-if="order.status === 'cancelled'">
                订单已取消，可重新发起打印。
              </span>
              <span v-else-if="order.status === 'refunding'">
                退款处理中，最新进度将在这里更新。
              </span>
              <span v-else-if="order.status === 'refunded'">
                退款已完成，可在订单记录中查看处理结果。
              </span>
              <span v-else-if="order.status === 'completed'">
                作品已送达，感谢你的信任。
              </span>
              <span v-else>{{
                order.reviewNote || "制作与物流进度将在这里更新。"
              }}</span>
              <Typography.Text
                v-if="detailEstimate"
                strong
                title="预计发货时间（北京时间）"
              >
                <ClockCircleOutlined /> {{ detailEstimate }}
              </Typography.Text>
              <span class="muted small"
                >{{ order.orderNo }} · {{ date(order.createdAt) }}</span
              >
              <Flex gap="small" wrap="wrap">
                <template v-if="order.status === 'pending_painting'">
                  <Button
                    type="primary"
                    @click="managerOpen = true"
                    data-testid="l3dp-h5-painting-contact"
                    >添加专属客服微信</Button
                  >
                  <Button
                    :loading="loading"
                    :disabled="acting"
                    @click="load()"
                    data-testid="l3dp-h5-painting-refresh"
                    >刷新报价</Button
                  >
                </template>
                <template v-if="order.status === 'pending_payment'"
                  ><Button
                    v-if="!pastDeadline && !receiptConfirmed"
                    type="primary"
                    :loading="acting"
                    data-testid="l3dp-h5-detail-payment"
                    @click="openPayment"
                    >去支付 {{ money(order.totalAmountFen) }}</Button
                  ><Button
                    :loading="acting"
                    data-testid="l3dp-h5-detail-payment-query"
                    @click="checkPayment"
                    >查询付款结果</Button
                  ></template
                ><Popconfirm
                  v-if="
                    order.status === 'pending_painting' ||
                    (order.status === 'pending_payment' &&
                      !pastDeadline &&
                      !receiptConfirmed)
                  "
                  title="取消这个未付款订单？"
                  @confirm="action('cancel')"
                  ><Button :disabled="acting || loading"
                    >取消订单</Button
                  ></Popconfirm
                ><Popconfirm
                  v-if="
                    order.status === 'pending_review' &&
                    order.reviewStatus === 'pending'
                  "
                  title="确认取消订单并申请全额退款？"
                  :description="`整单实付 ${money(order.paidAmountFen)} 将原路退回（含运费和服务费）。`"
                  :overlay-style="{ maxWidth: 'calc(100vw - 24px)' }"
                  @confirm="action('refund')"
                  ><Button :loading="acting" data-testid="l3dp-h5-detail-refund"
                    >申请全额退款</Button
                  ></Popconfirm
                ><Popconfirm
                  v-if="canComplete"
                  title="确认已收到作品并完成订单？"
                  @confirm="action('complete')"
                  ><Button
                    type="primary"
                    :loading="acting"
                    data-testid="l3dp-h5-detail-complete"
                    >确认收货并完成</Button
                  ></Popconfirm
                ><Button
                  v-if="order.status === 'completed'"
                  :disabled="reviewed || reviewSubmitting"
                  data-testid="l3dp-h5-detail-review"
                  @click="openReview"
                  >{{ reviewed ? "已评价" : "评价作品" }}</Button
                ><AfterSale
                  v-if="
                    detail &&
                    order.deliveredAt &&
                    ['shipped', 'completed'].includes(order.status)
                  "
                  :detail="detail"
                  :disabled="loading || acting"
                />
                <Button @click="go(`support?orderId=${order.id}`)"
                  >联系客服</Button
                >
              </Flex>
            </Flex>
          </Card>
          <Card
            v-if="order.painting"
            size="small"
            title="上色服务"
            data-testid="l3dp-h5-painting-detail"
          >
            <template #extra>
              <Typography.Text strong>{{
                order.paintingAmountFen
                  ? "上色费 " + money(order.paintingAmountFen)
                  : order.status === "pending_painting"
                    ? "待报价"
                    : "未报价"
              }}</Typography.Text>
            </template>
            <PaintingImages
              v-if="order.paintingImageCount"
              :order-id="order.id"
              :count="order.paintingImageCount"
            />
            <Typography.Text v-else type="secondary"
              >未上传效果图</Typography.Text
            >
          </Card>
          <Card size="small">
            <template #title><CodeSandboxOutlined /> 打印清单</template>
            <template
              v-if="order.feesSnapshot?.basePrintingFen !== undefined"
              #extra
              >基础打印费</template
            >
            <Flex vertical gap="middle">
              <Flex
                v-for="item in detail?.items"
                :key="item.id"
                align="start"
                justify="space-between"
                gap="small"
              >
                <Flex vertical gap="small" class="order-item-copy">
                  <Typography.Text strong>
                    {{ item.modelFilename || "模型" }} #{{ item.modelId }}
                    <small>× {{ item.quantity }}</small>
                  </Typography.Text>
                  <span class="muted small">
                    {{ item.material.name }} {{ item.material.color }}
                    {{ item.material.processCode }} ·
                    {{ Number(item.estimatedWeightG).toFixed(2) }} g / 件
                  </span>
                  <span v-if="item.postProcesses.length" class="muted small">
                    后处理：{{
                      item.postProcesses.map((p) => p.name).join("、")
                    }}
                  </span>
                </Flex>
                <strong>{{ money(item.goodsAmountFen) }}</strong>
              </Flex>
              <span v-if="order.remark" class="muted order-copy"
                >备注：{{ order.remark }}</span
              >
            </Flex>
          </Card>
          <Card size="small">
            <template #title><CarOutlined /> 配送信息</template>
            <template #extra
              ><Tag color="cyan" data-testid="l3dp-h5-order-shipping">{{
                shippingLabel(order.feesSnapshot?.shippingProduct)
              }}</Tag></template
            >
            <Flex vertical gap="small">
              <strong
                >{{ order.receiver.name }} {{ order.receiver.phone }}</strong
              >
              <span class="order-copy">
                {{ order.receiver.province }} {{ order.receiver.city }}
                {{ order.receiver.district }} {{ order.receiver.address }}
              </span>
              <Typography.Text
                v-if="order.feesSnapshot?.shippingWeightG"
                type="secondary"
              >
                预计寄件 {{ order.feesSnapshot.shippingWeightG }} g（含包装
                {{ order.feesSnapshot.packagingWeightG }} g）
              </Typography.Text>
              <Flex v-if="shipment?.shipment?.trackingNo" vertical gap="middle"
                ><div data-testid="l3dp-h5-shipment-summary">
                  <Flex gap="small" align="center" wrap="wrap">
                    顺丰速运 <strong>{{ shipment.shipment.trackingNo }}</strong
                    ><Tag>{{
                      label("shipment_status", shipment.shipment.status)
                    }}</Tag>
                  </Flex>
                </div>
                <Timeline data-testid="l3dp-h5-shipment-events">
                  <Timeline.Item
                    v-for="(e, index) in shipment.events"
                    :key="`${e.at}-${index}`"
                    >{{ date(e.at) }}　{{ e.description }}</Timeline.Item
                  >
                </Timeline></Flex
              >
              <span v-else-if="order.status !== 'expired'" class="muted small"
                >发货后在此显示运单与物流轨迹</span
              >
            </Flex>
          </Card>
          <Card size="small">
            <Collapse ghost :default-active-key="[]">
              <Collapse.Panel key="fees" header="费用明细">
                <Flex vertical gap="small">
                  <Flex
                    v-if="order.feesSnapshot?.basePrintingFen !== undefined"
                    justify="space-between"
                    gap="small"
                  >
                    <span>基础打印费（含开机费）</span>
                    <strong>{{
                      money(order.feesSnapshot.basePrintingFen)
                    }}</strong>
                  </Flex>
                  <Flex
                    v-for="p in order.feesSnapshot?.postProcesses"
                    :key="p.code"
                    justify="space-between"
                    gap="small"
                  >
                    <span>{{ p.name }}</span>
                    <strong>{{ money(p.amountFen) }}</strong>
                  </Flex>
                  <Flex justify="space-between" gap="small">
                    <span>商品金额</span
                    ><strong>{{ money(order.goodsAmountFen) }}</strong>
                  </Flex>
                  <Flex justify="space-between" gap="small">
                    <span>运费</span
                    ><strong>{{ money(order.shippingAmountFen) }}</strong>
                  </Flex>
                  <Flex justify="space-between" gap="small">
                    <span>制作加急费</span><strong>{{ money(order.rushAmountFen) }}</strong>
                  </Flex>
                  <Flex
                    v-if="order.painting"
                    justify="space-between"
                    gap="small"
                  >
                    <span>上色费</span>
                    <strong>{{
                      order.paintingAmountFen
                        ? money(order.paintingAmountFen)
                        : order.status === "pending_painting"
                          ? "待报价"
                          : "未报价"
                    }}</strong>
                  </Flex>
                </Flex>
              </Collapse.Panel>
            </Collapse>
            <Divider />
            <Flex vertical gap="small">
              <Flex justify="space-between" gap="small">
                <span>{{
                  order.status === "pending_painting"
                    ? "小计（不含上色费）"
                    : "订单合计"
                }}</span
                ><strong
                  class="order-total"
                  data-testid="l3dp-h5-detail-total"
                  >{{ money(order.totalAmountFen) }}</strong
                >
              </Flex>
              <Flex justify="space-between" gap="small">
                <span>已确认实付</span
                ><strong>{{ money(order.paidAmountFen) }}</strong>
              </Flex>
              <span
                v-if="order.reviewStatus === 'approved'"
                class="muted small"
              >
                已通过人工审图，不可自行取消。受损件可在顺丰签收后 72
                小时内申请免费补印。
                <template v-if="detail?.afterSaleDeadline">
                  申请截止时间 {{ date(detail.afterSaleDeadline) }}。
                </template>
              </span>
            </Flex>
          </Card>
          <Card size="small" title="订单记录">
            <Timeline data-testid="l3dp-h5-order-events">
              <Timeline.Item
                v-for="(e, index) in detail?.events || []"
                :key="`${e.createdAt}-${index}`"
                >{{ date(e.createdAt) }}　{{ label("order_event", e.type)
                }}{{ e.note ? `：${e.note}` : "" }}</Timeline.Item
              >
            </Timeline>
          </Card>
        </Flex>
      </template>
    </Spin>
    <CustomerManager
      v-model:open="managerOpen"
      :painting-order-no="order?.orderNo"
    />
    <Modal
      v-model:open="paymentOpen"
      title="支付订单"
      :footer="null"
      :closable="!acting"
      :mask-closable="!acting"
      :keyboard="!acting"
      ><Flex v-if="order" vertical gap="middle">
        <Alert
          v-if="paymentError"
          :message="paymentError"
          type="error"
          show-icon
          data-testid="l3dp-h5-payment-error"
        />
        <Alert
          v-if="paymentNotice"
          :message="paymentNotice"
          :type="payment?.sandbox ? 'warning' : 'info'"
          show-icon
          data-testid="l3dp-h5-payment-notice"
        />
        <Descriptions
          :column="1"
          size="small"
          bordered
          :label-style="{ whiteSpace: 'nowrap' }"
          :content-style="{ overflowWrap: 'anywhere' }"
        >
          <Descriptions.Item label="订单号">{{
            order.orderNo
          }}</Descriptions.Item>
          <Descriptions.Item label="应付金额"
            ><strong class="order-total" data-testid="l3dp-h5-payment-amount">{{
              money(order.totalAmountFen)
            }}</strong></Descriptions.Item
          >
          <Descriptions.Item v-if="payment" label="支付单号">{{
            payment.paymentNo
          }}</Descriptions.Item>
        </Descriptions>
        <Alert
          v-if="
            channelNotice &&
            !paymentError &&
            !(lockedChannel === 'jsapi' && jsapiAppId && paymentNotice)
          "
          :message="channelNotice"
          type="info"
          show-icon
          data-testid="l3dp-h5-payment-channel-notice"
        />
        <Button
          v-if="jsapiAppId && (!lockedChannel || lockedChannel === 'jsapi')"
          type="primary"
          :disabled="acting || receiptConfirmed"
          :loading="paying === 'jsapi'"
          data-testid="l3dp-h5-payment-jsapi"
          @click="authorizePayment"
          >微信支付</Button
        >
        <Button
          v-if="lockedChannel !== 'jsapi'"
          :type="jsapiAppId && !lockedChannel ? 'default' : 'primary'"
          :loading="paying === 'wx_native'"
          :disabled="acting || receiptConfirmed || lockedChannel === 'ali_wap'"
          data-testid="l3dp-h5-payment-wx-native"
          @click="payWithWeChat()"
          >微信扫码支付</Button
        >
        <template v-if="paymentCodeUrl && !payment?.sandbox">
          <Flex justify="center"
            ><QRCode
              type="svg"
              :value="paymentCodeUrl"
              data-testid="l3dp-h5-payment-qrcode"
          /></Flex>
          <Alert
            type="info"
            show-icon
            message="请使用另一台设备上的微信扫描二维码。"
            description="展示二维码或返回网页都不代表付款成功，请查询付款结果。"
          />
        </template>
        <Flex gap="small" wrap="wrap">
          <Button
            :loading="acting"
            data-testid="l3dp-h5-payment-query"
            @click="checkPayment"
            >查询付款结果</Button
          >
          <Button :disabled="acting" @click="paymentOpen = false">关闭</Button>
        </Flex>
      </Flex> </Modal
    ><Modal
      v-model:open="reviewOpen"
      title="评价这次打印"
      :ok-button-props="reviewSubmitButtonProps"
      ok-text="提交评价"
      :confirm-loading="reviewSubmitting"
      @ok="submitReview"
      ><Flex vertical gap="middle">
        <Alert
          v-if="reviewError"
          :message="reviewError"
          type="error"
          show-icon
          data-testid="l3dp-h5-review-error"
        />
        <Form layout="vertical"
          ><Form.Item label="满意度"
            ><Rate
              data-testid="l3dp-h5-review-score"
              v-model:value="review.score"
              :allow-clear="false" /></Form.Item
          ><Form.Item label="说说你的体验"
            ><Input.TextArea
              data-testid="l3dp-h5-review-content"
              v-model:value="review.content"
              :maxlength="2000"
              :rows="4" /></Form.Item
        ></Form> </Flex
    ></Modal>
  </Flex>
</template>
<style scoped>
.order-copy,
.order-item-copy {
  min-width: 0;
  overflow-wrap: anywhere;
}
.order-item-copy {
  flex: 1;
}
.order-total {
  color: var(--blue);
  font-size: 18px;
  font-variant-numeric: tabular-nums;
}
</style>
