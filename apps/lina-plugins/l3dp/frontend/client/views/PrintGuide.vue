<script setup lang="ts">
import { ref } from "vue";
import { Button, Drawer } from "ant-design-vue";

const props = defineProps<{ open: boolean; section: string }>();
defineEmits<{ close: [] }>();
const design = ref<HTMLElement>();
const service = ref<HTMLElement>();

// Scroll only after the drawer finishes opening so the shortcut lands at the right paragraph.
function positionSection(open: boolean) {
  if (!open) return;
  const target =
    props.section === "design"
      ? design
      : props.section === "service"
        ? service
        : null;
  target?.value?.scrollIntoView({ block: "start" });
}
</script>

<template>
  <Drawer
    :open="open"
    placement="bottom"
    height="88dvh"
    :content-wrapper-style="{ maxWidth: '760px', marginInline: 'auto' }"
    :drawer-style="{ borderRadius: '16px 16px 0 0' }"
    :body-style="{ padding: '12px 18px' }"
    :footer-style="{
      padding: '12px 16px max(12px, env(safe-area-inset-bottom))',
    }"
    title="打印须知"
    destroy-on-close
    @after-open-change="positionSection"
    @close="$emit('close')"
  >
    <article
      data-testid="l3dp-h5-page-print-guide"
      aria-label="闪立造3D打印平台打印须知"
    >
      <p>
        <strong>尊敬的闪立造用户：</strong
        ><br />感谢您选择闪立造3D打印平台。为避免不必要的纠纷，提高打印成功率与交付时效，强烈建议您在下单前仔细阅读以下须知：
      </p>
      <section>
        <h2>一、文件格式与上传要求</h2>
        <p>
          <strong>推荐格式</strong>：为保证模型解析准确，强烈建议上传 STL
          格式文件。平台同时支持STP、STEP格式。
        </p>
        <p>
          <strong>文件限制</strong>：单次上传文件数量 ≤ 10 个，单个文件大小 ≤
          100M。当前网页请逐个选择文件，每单不同模型文件合计不超过 500 MiB。
        </p>
        <p>
          <strong>模型规范</strong
          >：请确保模型为封闭水密状态，无破面、无翻转法线。禁止在一个文件内放置多个独立模型或成套装配图，每个文件请仅包含一个独立模型。如需打印多个零件，请分别导出为独立文件后上传。
        </p>
      </section>
      <section>
        <h2 ref="design">二、模型设计要求</h2>
        <p>
          <strong>壁厚标准</strong>：常规壁厚建议不低于
          1.2mm，局部薄弱结构不建议低于
          0.8mm。对于尺寸较大、受力较高或需要长期使用的零件，应适当增加壁厚。壁厚过薄极易导致打印失败或成型后断裂。
        </p>
        <p>
          <strong>最小结构尺寸</strong
          >：过细、过小、过薄的结构可能在打印、清洗、支撑拆除或后处理过程中出现断裂、缺失或变形。
        </p>
        <p>
          <strong>悬空与支撑</strong
          >：复杂悬空结构通常需要添加支撑。支撑拆除后可能在表面留下轻微痕迹，属于正常工艺现象。
        </p>
        <p>
          <strong>孔位与配合尺寸</strong
          >：打印件孔位可能存在一定偏差。如涉及装配、螺纹、卡扣、插接等配合结构，建议预留合理公差，或在设计阶段提前说明使用场景。
        </p>
        <p>
          <strong>表面处理空间</strong
          >：如后续需要打磨、上色或涂装，建议模型表面避免过多极细小缝隙，以免影响后处理效果。
        </p>
      </section>
      <section>
        <h2>三、材料与工艺</h2>
        <p>闪立造当前主要提供树脂、线材类打印服务，不同工艺特点如下：</p>
        <p>
          <strong>FDM线材打印</strong
          >：成本相对友好，适合快速验证外观、尺寸和基本结构。表面可能存在层纹，精度和细腻度低于SLA。
        </p>
        <p>
          <strong>SLA树脂打印</strong
          >：表面更细腻，细节表现更好，适合对外观、精度和表面质量要求较高的订单。树脂材料相对较脆，不建议用于高强度受力、长期高温或高冲击场景。毕业设计模型建议选择SLA工艺。
        </p>
        <p>
          <strong>材料使用边界</strong
          >：树脂打印件主要用于外观验证、结构验证、展示模型、手板打样等场景。如客户用于功能测试、装配测试、户外长期使用等场景，请提前说明，平台将根据实际情况判断是否适合生产。
        </p>
      </section>
      <section>
        <h2>四、上色说明</h2>
        <p>
          <strong>色差声明</strong
          >：受材料批次、打印温度、光照及涂装工艺影响，成品颜色与屏幕显示或您提供的色卡可能存在轻微色差，属于正常情况。
        </p>
        <p>
          <strong>后处理痕迹</strong
          >：上色件在打磨、遮蔽、喷涂、干燥等过程中，可能出现轻微工艺痕迹，属于正常情况。
        </p>
        <p>
          <strong>上色效果</strong
          >：上色为手工工艺，同一订单内多个零件之间可能存在细微色差或漆面厚度差异。如对颜色有严格要求，请在下单前联系客服沟通确认。不接受以“颜色与屏幕显示不符”“与个人预期存在差异”等为由的退换货。
        </p>
      </section>
      <section>
        <h2>五、报价、审核与退款说明</h2>
        <p>
          <strong>在线报价</strong
          >：上传模型文件后，系统自动计算价格，您可选择工艺、材料、数量及是否加购上色服务。若勾选上色服务，请添加专属客服微信，平台将与您沟通上色需求，需求确认后约30分钟内完成上色报价，刷新即可支付。
        </p>
        <p>
          <strong>订单审核</strong
          >：订单付款后，平台将在工作时间内进行文件审核，常规审核时长约10–60分钟；复杂模型、上色模型可能需要更长时间。如发现模型存在严重问题，客服将联系您确认处理方案，交期相应顺延。因您未及时确认文件、未及时付款、提供的联系方式或收货信息有误、要求变更模型
          / 颜色 / 数量等导致的延迟，交期相应顺延。
        </p>
        <p>
          <strong>接单时间</strong
          >：09:00—23:00。法定节假日接单安排以平台通知时间为准。
        </p>
        <p ref="service">
          <strong>取消及退款</strong
          >：订单确认并付款后，平台将进行人工审图。审图结果提交前，您可在订单详情申请全额退款，已支付的款项（含运费和服务费）将原路退回。审图不通过，平台会自动发起全额退款。审图通过后安排排版、上机生产，不支持取消、不支持退款。
        </p>
        <p>
          <strong>收货检查</strong
          >：请及时检查外观与尺寸，如有明显打印缺陷、错件或漏件，请在收货后 24
          小时内联系客服并提供照片或视频处理。
        </p>
        <p>
          <strong>运输受损</strong>：顺丰签收后 72
          小时内，可在订单详情申请免费补印，已确认完成也可申请。请一次选全受损件及数量。平台审核通过后，按原规格免费补印并寄回原收货地址，不支持售后退款。
        </p>
      </section>
      <section>
        <h2>六、交期说明</h2>
        <p>
          <strong>普通订单</strong
          >：平台主打快速交付，最快可实现次日交付，仅适用于前一天9：30前审核通过且无需上色的普通模型订单。尺寸较大、数量较多、结构复杂的模型无法次日交付。具体交付时间以订单页面显示的预计交期为准。及时付款可优先安排生产，交期更有保障。
        </p>
        <p>
          <strong>上色订单</strong
          >：如选择上色服务，因可能涉及打磨、底漆、面漆、罩光等多道手工工序，交期将在普通订单基础上延长
          5—7 天。上色订单请预留充足的时间，不建议用于紧急交付场景。
        </p>
        <p>
          <strong>影响因素</strong
          >：模型文件存在错误、破损、比例异常或不可打印结构。客户未及时确认报价、工艺方案等。订单数量较大、结构复杂或需要多次后处理。设备故障、材料缺货、产能紧张、停电、物流或交通管制等不可抗力。
        </p>
        <p>
          <strong>交付方式</strong
          >：成都本地客户：同城配送/顺丰快递配送。具体配送方式以下单页面及客服确认为准。外地客户：顺丰快递配送。
        </p>
      </section>
      <section>
        <h2>七、其他说明</h2>
        <p>
          <strong>知识产权</strong
          >：请确保您上传的模型文件不侵犯任何第三方知识产权。因模型侵权引起的纠纷由客户自行承担。
        </p>
        <p>
          <strong>不可抗力</strong
          >：如遇停电、设备故障、极端天气等不可抗力因素导致交期延误，平台将第一时间通知您并协商处理方案。
        </p>
        <p>
          <strong>安全与合规</strong
          >：不得利用本平台生产管制刀具、枪支弹药、爆炸物、毒品器具、侵权产品或其他违反法律法规、公序良俗的物品。平台有权对涉嫌违法违规、侵权或存在安全风险的订单拒绝生产、暂停服务或依法移交有关部门处理。
        </p>
      </section>
    </article>
    <template #footer>
      <Button
        type="primary"
        shape="round"
        size="large"
        block
        data-testid="l3dp-h5-guide-done"
        @click="$emit('close')"
        >已了解</Button
      >
    </template>
  </Drawer>
</template>

<style scoped>
/* A single compact reading surface, using the H5 palette and normal browser text scaling. */
article {
  font-size: 13px;
  color: var(--ink);
  overflow-wrap: anywhere;
}
h2 {
  color: var(--blue);
  font-size: 15px;
  margin: 12px 0 6px;
}
p {
  margin: 0 0 6px;
  line-height: 1.6;
}
h2,
p {
  scroll-margin-top: 12px;
}
</style>
