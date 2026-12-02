<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import {
  Alert,
  Button,
  Card,
  Empty,
  Flex,
  Form,
  Input,
  Modal,
  Pagination,
  Popconfirm,
  Rate,
  Select,
  Spin,
  Tag,
  Timeline,
  message,
} from "ant-design-vue";
import {
  FileOutlined,
  CarOutlined,
  ArrowRightOutlined,
  ReloadOutlined,
} from "@ant-design/icons-vue";
import { api, date, errorText, go, key, label, money, wechat } from "../client";
import type { OrderDetail, OrderPage, Payment, Shipment } from "../types";
const props = defineProps<{ orderId: number }>();
const page = ref(1),
  status = ref(""),
  result = ref<OrderPage | null>(null),
  detail = ref<OrderDetail | null>(null),
  shipment = ref<Shipment | null>(null),
  loading = ref(false),
  acting = ref(false),
  error = ref(""),
  paymentNotice = ref("");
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
const canComplete = computed(
  () => order.value?.status === "shipped" && order.value.deliveredAt > 0,
);
const statuses = computed(() => [
  { value: "", label: `全部（${result.value?.filteredTotal || 0}）` },
  ...(result.value?.statusCounts || [])
    .filter((s) => s.count > 0)
    .map((s) => ({
      value: s.status,
      label: `${label("order_status", s.status)}（${s.count}）`,
    })),
]);
async function load() {
  loading.value = true;
  error.value = "";
  try {
    if (props.orderId) {
      detail.value = await api<OrderDetail>(`customer/orders/${props.orderId}`);
      if (["shipped", "completed"].includes(detail.value.order.status))
        shipment.value = await api<Shipment>(
          `customer/orders/${props.orderId}/shipment`,
        );
    } else
      result.value = await api<OrderPage>(
        `customer/orders?page=${page.value}&pageSize=10&status=${status.value}`,
      );
  } catch (e) {
    error.value = errorText(e);
  } finally {
    loading.value = false;
  }
}
async function action(type: "refund" | "complete" | "cancel") {
  if (!order.value) return;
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
    error.value = errorText(e);
  } finally {
    acting.value = false;
  }
}
async function checkPayment() {
  if (!props.orderId) return;
  acting.value = true;
  error.value = "";
  try {
    const number = sessionStorage.getItem(`l3dp.h5.payment.${props.orderId}`);
    if (number)
      await api<Payment>(`customer/payments/${encodeURIComponent(number)}`);
    await load();
    paymentNotice.value = order.value?.paidAt
      ? "服务端已确认收款，请等待人工审图。"
      : "暂未确认付款成功；如已付款，请稍后再次查询，请勿重复支付。";
  } catch (e) {
    error.value = errorText(e);
  } finally {
    acting.value = false;
  }
}
async function pay() {
  if (!order.value || acting.value) return;
  acting.value = true;
  error.value = "";
  paymentNotice.value = "";
  try {
    const payment = await api<Payment>(
      `customer/orders/${order.value.id}/payment`,
      { method: "POST", body: { channel: wechat ? "jsapi" : "h5" } },
    );
    const number = payment.paymentNo || payment.number;
    if (number)
      sessionStorage.setItem(`l3dp.h5.payment.${order.value.id}`, number);
    if (payment.status === "success") {
      await load();
      return;
    }
    if (wechat) {
      const bridge = (
        window as unknown as {
          WeixinJSBridge?: {
            invoke: (
              name: string,
              parameters: Payment["parameters"],
              callback: (response: { err_msg: string }) => void,
            ) => void;
          };
        }
      ).WeixinJSBridge;
      if (!bridge || !payment.parameters?.paySign)
        throw new Error("微信支付尚未就绪，请在微信内重新打开页面后重试。");
      await new Promise<void>((resolve) =>
        bridge.invoke(
          "getBrandWCPayRequest",
          payment.parameters,
          (response) => {
            paymentNotice.value = response.err_msg.includes("cancel")
              ? "已取消支付，订单仍保留。"
              : "正在核实付款结果，请以服务端查询为准。";
            resolve();
          },
        ),
      );
      if (number) await api(`customer/payments/${encodeURIComponent(number)}`);
      await load();
    } else {
      if (!payment.h5Url) throw new Error("微信支付暂不可用，请稍后重试。");
      const url = new URL(payment.h5Url);
      if (url.protocol !== "https:" || url.hostname !== "wx.tenpay.com")
        throw new Error("支付地址校验失败，请联系客服。");
      url.searchParams.set("redirect_url", location.href);
      location.assign(url.href);
    }
  } catch (e) {
    error.value = errorText(e);
  } finally {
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
  await load();
  if (
    props.orderId &&
    sessionStorage.getItem(`l3dp.h5.payment.${props.orderId}`) &&
    order.value?.status === "pending_payment"
  )
    await checkPayment();
});
</script>
<template>
  <div data-testid="l3dp-h5-page-orders">
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      data-testid="l3dp-h5-order-error"
    /><Alert
      v-if="paymentNotice"
      :message="paymentNotice"
      :type="order?.paidAt ? 'success' : 'info'"
      show-icon
      data-testid="l3dp-h5-payment-notice"
    /><Spin :spinning="loading">
      <template v-if="!orderId"
        ><div class="list-controls">
          <Select
            v-model:value="status"
            :options="statuses"
            class="order-filter"
            aria-label="订单状态"
            @change="
              page = 1;
              load();
            "
          /><Button @click="load"
            ><template #icon><ReloadOutlined /></template>刷新</Button
          >
        </div>
        <Card v-if="result && !result.items?.length" class="card-section"
          ><Empty description="还没有该状态的订单"
            ><Button type="primary" @click="go('quote')"
              >开始打印</Button
            ></Empty
          ></Card
        >
        <Card
          :title="o.orderNo"
          v-for="o in result?.items || []"
          :key="o.id"
          class="order-card"
          :data-testid="`l3dp-h5-order-${o.id}`"
        >
          <template #extra
            ><Tag
              :color="
                o.status === 'completed'
                  ? 'success'
                  : o.status === 'pending_payment'
                    ? 'orange'
                    : 'blue'
              "
              :data-testid="`l3dp-h5-order-status-${o.id}`"
              >{{ label("order_status", o.status) }}</Tag
            >
          </template>
          <div class="order-card-body">
            <span class="file-tile"><FileOutlined /></span>
            <div class="model-info">
              <h3>{{ o.materialNames?.join(" / ") || "3D 打印订单" }}</h3>
              <p>
                {{
                  o.processCodes
                    ?.map((v) => label("print_process", v))
                    .join(" / ")
                }}
                · {{ o.quantity }} 件 ·
                {{ Number(o.estimatedWeightG).toFixed(2) }} g
              </p>
              <p>{{ date(o.createdAt) }}</p>
            </div>
            <strong class="order-amount">{{ money(o.totalAmountFen) }}</strong>
          </div>
          <div class="order-card-foot">
            <span class="muted small"
              ><CarOutlined /> 顺丰配送{{
                o.shopName ? ` · ${o.shopName}` : ""
              }}</span
            ><Button @click="go(`orders/${o.id}`)"
              >{{ o.status === "pending_payment" ? "查看并支付" : "查看详情"
              }}<ArrowRightOutlined
            /></Button>
          </div>
        </Card>
        <Pagination
          v-if="result?.total"
          v-model:current="page"
          :total="result.total"
          :page-size="10"
          :show-size-changer="false"
          class="list-pagination"
          @change="load"
      /></template>
      <template v-else-if="order"
        ><Card class="order-state">
          <span class="eyebrow">ORDER PROGRESS</span>
          <h2 data-testid="l3dp-h5-detail-status">
            {{ label("order_status", order.status) }}
          </h2>
          <p v-if="order.status === 'pending_payment'">
            订单已保存，完成支付后进入人工审图。
          </p>
          <p v-else-if="order.status === 'pending_review'">
            已收到付款，平台正在核对模型是否可制作。
          </p>
          <p v-else-if="order.reviewStatus === 'rejected'">
            审图未通过，已申请全额退款。{{ order.reviewNote }}
          </p>
          <p v-else-if="order.status === 'cancelled'">
            订单已取消，可重新发起打印。
          </p>
          <p v-else-if="order.status === 'refunding'">
            退款处理中，最新进度将在这里更新。
          </p>
          <p v-else-if="order.status === 'refunded'">
            退款已完成，可在订单记录中查看处理结果。
          </p>
          <p v-else-if="order.status === 'completed'">
            作品已送达，感谢你的信任。
          </p>
          <p v-else>{{ order.reviewNote || "制作与物流进度将在这里更新。" }}</p>
          <span class="muted small"
            >{{ order.orderNo }} · {{ date(order.createdAt) }}</span
          >
          <div class="order-actions">
            <template v-if="order.status === 'pending_payment'"
              ><Button
                type="primary"
                :loading="acting"
                data-testid="l3dp-h5-detail-payment"
                @click="pay"
                >立即支付 {{ money(order.totalAmountFen) }}</Button
              ><Button :loading="acting" @click="checkPayment"
                >查询付款结果</Button
              ><Popconfirm
                title="取消这个未付款订单？"
                @confirm="action('cancel')"
                ><Button :disabled="acting">取消订单</Button></Popconfirm
              ></template
            ><Popconfirm
              v-if="
                order.status === 'pending_review' &&
                order.reviewStatus === 'pending'
              "
              title="审图前申请全额退款，确认继续？"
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
            ><Button @click="go(`support?orderId=${order.id}`)"
              >联系客服 / 售后</Button
            >
          </div>
        </Card>
        <div class="detail-grid">
          <div>
            <Card class="card-section">
              <h2>打印清单</h2>
              <div
                v-for="item in detail?.items"
                :key="item.id"
                class="summary-line"
              >
                <div>
                  <h3>
                    {{ item.material.name || `模型 #${item.modelId}` }}
                    <small>× {{ item.quantity }}</small>
                  </h3>
                  <p>
                    {{ item.material.color }} ·
                    {{ Number(item.estimatedWeightG).toFixed(2) }} g / 件
                  </p>
                </div>
                <strong>{{ money(item.goodsAmountFen) }}</strong>
              </div>
              <p v-if="order.remark" class="muted">备注：{{ order.remark }}</p>
            </Card>
            <Card class="card-section">
              <h2><CarOutlined /> 配送信息</h2>
              <strong
                >{{ order.receiver.name }} {{ order.receiver.phone }}</strong
              >
              <p>
                {{ order.receiver.province }} {{ order.receiver.city }}
                {{ order.receiver.district }} {{ order.receiver.address }}
              </p>
              <Flex v-if="shipment?.shipment?.trackingNo" vertical gap="middle"
                ><div
                  class="shipping-number"
                  data-testid="l3dp-h5-shipment-summary"
                >
                  顺丰速运 <strong>{{ shipment.shipment.trackingNo }}</strong
                  ><Tag>{{
                    label("shipment_status", shipment.shipment.status)
                  }}</Tag>
                </div>
                <Timeline data-testid="l3dp-h5-shipment-events">
                  <Timeline.Item
                    v-for="(e, index) in shipment.events"
                    :key="`${e.at}-${index}`"
                    >{{ date(e.at) }}　{{ e.description }}</Timeline.Item
                  >
                </Timeline></Flex
              >
              <p v-else class="muted small">发货后在此显示运单与物流轨迹</p>
            </Card>
          </div>
          <div>
            <Card class="card-section">
              <h2>费用明细</h2>
              <div class="fee-row">
                <span>商品金额</span
                ><strong>{{ money(order.goodsAmountFen) }}</strong>
              </div>
              <div class="fee-row">
                <span>运费</span
                ><strong>{{ money(order.shippingAmountFen) }}</strong>
              </div>
              <div class="fee-row">
                <span>加急费</span
                ><strong>{{ money(order.rushAmountFen) }}</strong>
              </div>
              <div class="fee-total">
                <span>订单合计</span
                ><strong data-testid="l3dp-h5-detail-total">{{
                  money(order.totalAmountFen)
                }}</strong>
              </div>
              <div class="fee-row">
                <span>已确认实付</span
                ><strong>{{ money(order.paidAmountFen) }}</strong>
              </div>
              <p v-if="order.reviewStatus === 'approved'" class="muted small">
                已通过人工审图，不再支持退款。
              </p>
            </Card>
            <Card class="card-section" title="订单记录">
              <Timeline data-testid="l3dp-h5-order-events">
                <Timeline.Item
                  v-for="(e, index) in detail?.events || []"
                  :key="`${e.createdAt}-${index}`"
                  >{{ date(e.createdAt) }}　{{ label("order_event", e.type)
                  }}{{ e.note ? `：${e.note}` : "" }}</Timeline.Item
                >
              </Timeline>
            </Card>
          </div>
        </div>
      </template> </Spin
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
  </div>
</template>
