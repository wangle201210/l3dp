<script setup lang="ts">
import { onMounted, ref } from "vue";
import {
  Alert,
  Avatar,
  Button,
  Card,
  Col,
  Empty,
  Flex,
  List,
  ListItem,
  ListItemMeta,
  Row,
  Space,
  Tag,
  TypographyLink,
  TypographyParagraph,
  TypographyText,
} from "ant-design-vue";
import {
  CloudUploadOutlined,
  FileTextOutlined,
  EnvironmentOutlined,
  CustomerServiceOutlined,
} from "@ant-design/icons-vue";
import { api, errorText, go, label, unitPrice, session } from "../client";
import type { Material, Page } from "../types";
defineEmits<{ login: [] }>();
const materials = ref<Material[]>([]),
  error = ref("");
const materialSection = ref<HTMLElement>();
const shortcuts = [
  { route: "quote", label: "报价下单", icon: CloudUploadOutlined },
  { route: "orders", label: "订单追踪", icon: FileTextOutlined },
  { route: "address", label: "收货地址", icon: EnvironmentOutlined },
  { route: "support", label: "在线客服", icon: CustomerServiceOutlined },
];
const flow = [
  {
    title: "上传模型，真实解析",
    description: "支持 STL/STP/STEP 格式",
  },
  {
    title: "选择材料，确认费用",
    description: "商品、后处理、配送与加急费用明示",
  },
  { title: "付款后平台审图", description: "审核通过后安排工厂生产" },
  {
    title: "顺丰寄送，确认完成",
    description: "签收后由客户或平台确认订单完成",
  },
];
onMounted(async () => {
  if (session.value)
    try {
      materials.value =
        (await api<Page<Material>>("materials?page=1&pageSize=100")).items ||
        [];
    } catch (e) {
      error.value = errorText(e);
    }
});
</script>

<template>
  <div class="home-page" data-testid="l3dp-h5-page-home">
    <Flex vertical gap="middle">
      <section class="home-hero">
        <p class="home-hero-kicker">3D 打印 · 在线报价</p>
        <h1>上传模型<br />清晰报价，安心打印</h1>
        <p class="home-hero-description">
          真实模型测量，费用与制作进度在线查看。
        </p>
        <Space wrap size="small">
          <Button
            size="large"
            data-testid="l3dp-h5-start-print"
            @click="go('quote')"
            >立即报价下单</Button
          >
          <Button
            size="large"
            ghost
            @click="materialSection?.scrollIntoView({ block: 'start' })"
            >查看材料</Button
          >
        </Space>
      </section>

      <section class="home-section">
        <div class="home-section-heading">
          <h2>快捷服务</h2>
          <TypographyText type="secondary">全流程在线办理</TypographyText>
        </div>
        <Row :gutter="[8, 8]">
          <Col v-for="item in shortcuts" :key="item.route" :span="6">
            <TypographyLink
              :href="`#/${item.route}`"
              :aria-label="item.label"
              class="home-quick-link"
              :data-testid="`l3dp-h5-home-quick-${item.route}`"
            >
              <Card size="small" hoverable
                ><Flex vertical align="center" gap="small"
                  ><component :is="item.icon" class="home-quick-icon" /><span>{{
                    item.label
                  }}</span></Flex
                ></Card
              >
            </TypographyLink>
          </Col>
        </Row>
      </section>

      <section ref="materialSection" class="home-section">
        <div class="home-section-heading">
          <h2>工艺与材料</h2>
          <Button
            type="link"
            size="small"
            @click="session ? go('quote') : $emit('login')"
            >{{ session ? "查看报价" : "登录查看价格" }}</Button
          >
        </div>
        <Flex vertical gap="middle"
          ><Alert v-if="error" :message="error" type="error" show-icon />
          <Space wrap>
            <TypographyText type="secondary">支持打印工艺</TypographyText>
            <Tag>FDM</Tag><Tag>SLA</Tag><Tag>SLM</Tag>
          </Space>
          <Row v-if="materials.length" :gutter="[12, 12]">
            <Col v-for="m in materials.slice(0, 6)" :key="m.id" :span="12">
              <TypographyLink href="#/quote" class="home-material-link">
                <Card size="small" hoverable class="home-material-card">
                  <Tag>{{ label("print_process", m.processCode) }}</Tag>
                  <h3>
                    {{ m.name }}<small v-if="m.color">{{ m.color }}</small>
                  </h3>
                  <strong class="home-material-price"
                    >{{ unitPrice(m.pricePerGramFen)
                    }}<small> / 克</small></strong
                  >
                  <TypographyParagraph
                    :ellipsis="{ rows: 2 }"
                    :content="
                      m.description || '上传模型后，按实际用料获取报价。'
                    "
                  />
                </Card>
              </TypographyLink>
            </Col>
          </Row>
          <Row v-else-if="!session" :gutter="[12, 12]">
            <Col :span="12"
              ><Card size="small" class="home-material-card"
                ><Tag>FDM</Tag>
                <h3>FDM 熔融沉积</h3>
                <TypographyText type="secondary"
                  >登录查看材料与报价</TypographyText
                >
                <p>结构件 · 原型与装配验证</p></Card
              ></Col
            >
            <Col :span="12"
              ><Card size="small" class="home-material-card"
                ><Tag>SLA</Tag>
                <h3>光固化 SLA</h3>
                <TypographyText type="secondary"
                  >登录查看材料与报价</TypographyText
                >
                <p>外观手板 · 精细展示模型</p></Card
              ></Col
            >
            <Col :span="12"
              ><Card size="small" class="home-material-card"
                ><Tag>SLM</Tag>
                <h3>SLM 金属激光熔融</h3>
                <TypographyText type="secondary"
                  >登录查看材料与报价</TypographyText
                >
                <p>金属零件 · 精密制造</p></Card
              ></Col
            >
          </Row>
          <Empty v-else description="暂无可选材料"
        /></Flex>
      </section>

      <section class="home-section">
        <div class="home-section-heading">
          <h2>服务流程</h2>
          <TypographyText type="secondary">每一步清楚可查</TypographyText>
        </div>
        <Card size="small">
          <List size="small" :data-source="flow"
            ><template #renderItem="{ item, index }"
              ><ListItem
                ><ListItemMeta
                  :title="item.title"
                  :description="item.description"
                  ><template #avatar
                    ><Avatar :size="28">{{ index + 1 }}</Avatar></template
                  ></ListItemMeta
                ></ListItem
              ></template
            ></List
          >
        </Card>
      </section>
    </Flex>
  </div>
</template>
