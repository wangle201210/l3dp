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
  ArrowRightOutlined,
  RightOutlined,
} from "@ant-design/icons-vue";
import { api, errorText, go, label, unitPrice, session } from "../client";
import type { Material, Page } from "../types";
defineEmits<{ login: [] }>();
const materials = ref<Material[]>([]),
  error = ref("");
const materialSection = ref<HTMLElement>();
const shortcuts = [
  {
    route: "quote",
    label: "报价下单",
    icon: CloudUploadOutlined,
    color: "avatar-blue",
  },
  {
    route: "orders",
    label: "订单追踪",
    icon: FileTextOutlined,
    color: "avatar-teal",
  },
  {
    route: "address",
    label: "收货地址",
    icon: EnvironmentOutlined,
    color: "avatar-blue",
  },
  {
    route: "support",
    label: "在线客服",
    icon: CustomerServiceOutlined,
    color: "avatar-teal",
  },
];
const technologies = [
  {
    code: "FDM",
    name: "熔融沉积",
    description: "结构件 · 原型与装配验证",
    color: "blue",
  },
  {
    code: "SLA",
    name: "光固化",
    description: "外观手板 · 精细展示模型",
    color: "cyan",
  },
  {
    code: "SLM",
    name: "金属激光熔融",
    description: "金属零件 · 精密制造",
    color: "geekblue",
  },
];
function processColor(code: string) {
  return (
    technologies.find((item) => item.code === code?.toUpperCase())?.color ||
    "blue"
  );
}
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
      <div class="home-intro">
        <section class="home-hero">
          <h1>在线 3D 打印</h1>
          <p class="home-hero-description">上传模型，获取实时报价</p>
          <Button
            size="large"
            data-testid="l3dp-h5-start-print"
            @click="go('quote')"
            >立即报价下单<ArrowRightOutlined
          /></Button>
        </section>

        <section class="home-shortcuts">
          <div class="home-section-heading">
            <h2>快捷服务</h2>
            <Button
              size="small"
              type="link"
              @click="materialSection?.scrollIntoView({ block: 'start' })"
              >查看材料<RightOutlined
            /></Button>
          </div>
          <Row>
            <Col v-for="item in shortcuts" :key="item.route" :span="6">
              <TypographyLink
                :href="`#/${item.route}`"
                :aria-label="item.label"
                class="home-quick-link"
                :data-testid="`l3dp-h5-home-quick-${item.route}`"
              >
                <Flex vertical align="center" gap="small">
                  <Avatar :size="44" shape="square" :class="item.color">
                    <template #icon><component :is="item.icon" /></template>
                  </Avatar>
                  <TypographyText strong>{{ item.label }}</TypographyText>
                </Flex>
              </TypographyLink>
            </Col>
          </Row>
        </section>
      </div>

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
          <Space v-if="session" wrap>
            <TypographyText type="secondary">支持打印工艺</TypographyText>
            <Tag
              v-for="tech in technologies"
              :key="tech.code"
              :color="tech.color"
              >{{ tech.code }}</Tag
            >
          </Space>
          <Row v-if="materials.length" :gutter="[12, 12]">
            <Col
              v-for="m in materials.slice(0, 6)"
              :key="m.id"
              :xs="12"
              :sm="8"
            >
              <TypographyLink href="#/quote" class="home-material-link">
                <Card size="small" hoverable class="home-material-card">
                  <Tag :color="processColor(m.processCode)">{{
                    label("print_process", m.processCode)
                  }}</Tag>
                  <h3>
                    {{ m.name }}<small v-if="m.color">{{ m.color }}</small>
                  </h3>
                  <strong class="home-material-price"
                    >{{ unitPrice(m.pricePerGramFen)
                    }}<small> / 克</small></strong
                  >
                  <TypographyParagraph
                    type="secondary"
                    :ellipsis="{ rows: 2 }"
                    :content="
                      m.description || '上传模型后，按实际用料获取报价。'
                    "
                  />
                </Card>
              </TypographyLink>
            </Col>
          </Row>
          <List
            v-else-if="!session"
            :data-source="technologies"
            size="small"
            class="home-list"
          >
            <template #renderItem="{ item }">
              <ListItem>
                <ListItemMeta
                  :title="item.name"
                  :description="item.description"
                >
                  <template #avatar
                    ><Tag :color="item.color">{{ item.code }}</Tag></template
                  >
                </ListItemMeta>
              </ListItem>
            </template>
          </List>
          <Empty v-else description="暂无可选材料"
        /></Flex>
      </section>

      <section class="home-section">
        <div class="home-section-heading">
          <h2>服务流程</h2>
          <TypographyLink
            href="#/print-guide"
            data-testid="l3dp-h5-home-print-guide"
            >打印须知 <RightOutlined
          /></TypographyLink>
        </div>
        <List size="small" :data-source="flow" class="home-list"
          ><template #renderItem="{ item, index }"
            ><ListItem
              ><ListItemMeta :title="item.title" :description="item.description"
                ><template #avatar
                  ><Avatar :size="28" class="avatar-blue">{{
                    index + 1
                  }}</Avatar></template
                ></ListItemMeta
              ></ListItem
            ></template
          ></List
        >
      </section>
    </Flex>
  </div>
</template>
