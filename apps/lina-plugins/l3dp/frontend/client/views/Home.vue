<script setup lang="ts">
import { onMounted, ref } from "vue";
import { Alert, Button, Card, Empty, Tag } from "ant-design-vue";
import {
  ArrowRightOutlined,
  CloudUploadOutlined,
  SafetyCertificateOutlined,
  CarOutlined,
  ExperimentOutlined,
} from "@ant-design/icons-vue";
import { api, errorText, go, label, unitPrice, session } from "../client";
import type { Material, Page } from "../types";
defineEmits<{ login: [] }>();
const materials = ref<Material[]>([]),
  error = ref("");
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
  <div data-testid="l3dp-h5-page-home">
    <section class="home-hero">
      <div class="hero-copy">
        <span class="eyebrow">IDEA → OBJECT</span>
        <h1>让想法，<br />立刻成形<span>。</span></h1>
        <p>
          一份图纸，一件作品。<br />在线上传模型，获取清晰报价，坐等作品送达。
        </p>
        <Button
          type="primary"
          size="large"
          data-testid="l3dp-h5-start-print"
          @click="go('quote')"
          ><template #icon><CloudUploadOutlined /></template
          >上传模型，开始打印<ArrowRightOutlined
        /></Button>
        <div class="hero-formats">
          STL / STEP / STP / OBJ / 3MF <span>每单最高 500MiB</span>
        </div>
      </div>
      <div class="hero-art" aria-hidden="true">
        <svg viewBox="0 0 420 350">
          <defs>
            <pattern
              id="grid"
              width="28"
              height="28"
              patternUnits="userSpaceOnUse"
            >
              <path
                d="M28 0H0V28"
                fill="none"
                stroke="#dce8ff"
                stroke-width="1"
              />
            </pattern>
          </defs>
          <rect
            x="12"
            y="10"
            width="396"
            height="330"
            rx="32"
            fill="url(#grid)"
          />
          <ellipse cx="216" cy="282" rx="132" ry="25" fill="#dfeaff" />
          <path d="M105 129 215 67 324 129 215 192Z" fill="#76a6fa" />
          <path d="m105 129 110 63v115l-110-63Z" fill="#1764e8" />
          <path d="m215 192 109-63v115l-109 63Z" fill="#a7c5fc" />
          <path
            d="m105 151 110 63 109-63m-219 22 110 63 109-63m-219 22 110 63 109-63m-219 22 110 63 109-63m-219 22 110 63 109-63"
            stroke="#fff"
            stroke-opacity=".45"
            fill="none"
          />
          <path
            d="M76 110V75h35M301 75h35v35M76 260v35h35m225-35v35h-35"
            stroke="#1764e8"
            stroke-width="2"
            fill="none"
          />
          <circle cx="337" cy="39" r="8" fill="#c9df40" />
        </svg>
        <div class="art-label">
          <span class="live-dot"></span>从数字模型，到真实触感
        </div>
      </div>
    </section>
    <div class="trust-strip">
      <span><SafetyCertificateOutlined />服务端模型测量</span
      ><span><ExperimentOutlined />材料与费用明示</span
      ><span><CarOutlined />顺丰配送到家</span>
    </div>
    <section class="home-section">
      <div class="section-heading">
        <div>
          <span class="eyebrow">MATERIAL & PROCESS</span>
          <h2>为你的作品，选对材料</h2>
        </div>
        <Button
          type="text"
          size="middle"
          @click="session ? go('quote') : $emit('login')"
          >{{ session ? "查看材料与报价" : "登录查看实时报价"
          }}<ArrowRightOutlined
        /></Button>
      </div>
      <Alert v-if="error" :message="error" type="error" show-icon />
      <div v-if="materials.length" class="material-grid">
        <a href="#/quote" v-for="m in materials.slice(0, 6)" :key="m.id"
          ><Card hoverable class="material-tile">
            <span class="material-glyph"><ExperimentOutlined /></span
            ><Tag>{{ label("print_process", m.processCode) }}</Tag>
            <h3>
              {{ m.name }}<small>{{ m.color }}</small>
            </h3>
            <p>{{ m.description || "上传模型后，按实际用料获取报价。" }}</p>
            <strong
              >{{ unitPrice(m.pricePerGramFen) }}<small> / 克</small></strong
            >
          </Card></a
        >
      </div>
      <div v-else-if="!session" class="craft-grid">
        <Card class="craft-tile">
          <span class="material-glyph"><ExperimentOutlined /></span
          ><Tag>FDM</Tag>
          <h3>结构验证，轻松起步</h3>
          <p>
            适用于创意模型、功能结构件、原型与装配验证。登录后查看当前可选材料。
          </p>
        </Card>
        <Card class="craft-tile">
          <span class="material-glyph"><ExperimentOutlined /></span
          ><Tag>SLA</Tag>
          <h3>精细表达，还原细节</h3>
          <p>
            适用于外观手板、展示模型与精细作品。材料和价格以下单时配置为准。
          </p>
        </Card>
      </div>
      <Empty v-else description="暂无可选材料" />
    </section>
    <section class="how-section">
      <div>
        <span class="eyebrow">JUST THREE STEPS</span>
        <h2>打印一件作品，就这么简单</h2>
      </div>
      <ol>
        <li>
          <b>01</b>
          <div>
            <strong>上传模型</strong>
            <p>支持五种格式，保留原始文件</p>
          </div>
        </li>
        <li>
          <b>02</b>
          <div>
            <strong>选择材料，确认报价</strong>
            <p>商品、后处理与配送费用清晰呈现</p>
          </div>
        </li>
        <li>
          <b>03</b>
          <div>
            <strong>支付下单，等待送达</strong>
            <p>平台先审图，再安排生产与顺丰寄送</p>
          </div>
        </li>
      </ol>
    </section>
  </div>
</template>
