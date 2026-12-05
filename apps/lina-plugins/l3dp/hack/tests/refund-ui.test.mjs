// Mount the actual refund SFC with Vue's renderer; the Card and form substitutes preserve their real loading/mount contract.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";

const clientRequire = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const hostRequire = createRequire(
  new URL("../../../../lina-vben/apps/web-antd/package.json", import.meta.url),
);
const ts = clientRequire("typescript");
const vue = hostRequire("vue");
const compiler = hostRequire("vue/compiler-sfc");
const original = readFileSync(
  new URL("../../frontend/pages/components/order-refund.vue", import.meta.url),
  "utf8",
);
const descriptor = compiler.parse(
  original.replace(
    "</script>",
    "defineExpose({ load, row, loading, failed });\n</script>",
  ),
).descriptor;
const script = compiler.compileScript(descriptor, {
  id: "refund-unit",
  inlineTemplate: true,
});
const compiled = ts.transpileModule(script.content, {
  compilerOptions: {
    module: ts.ModuleKind.CommonJS,
    target: ts.ScriptTarget.ES2022,
  },
}).outputText;

// Each fixture has independent HTTP responses, financial permissions, form state and component lifecycle.
function mountRefund(t, fetchRefund, finance = true) {
  const state = {
    mounted: false,
    setValuesCalls: [],
    prematureCalls: 0,
    values: {},
    waiters: [],
  };
  const allowed = vue.ref(finance);
  const plain = vue.defineComponent({
    setup(_props, { slots }) {
      return () => vue.h("section", slots.default?.());
    },
  });
  const Card = vue.defineComponent({
    props: ["loading"],
    setup(props, { slots }) {
      return () =>
        vue.h("card", props.loading ? [vue.h("skeleton")] : slots.default?.());
    },
  });
  const Form = vue.defineComponent({
    setup() {
      vue.onMounted(() => {
        state.mounted = true;
        for (const resolve of state.waiters.splice(0)) resolve();
      });
      vue.onBeforeUnmount(() => {
        state.mounted = false;
      });
      return () => vue.h("refund-form");
    },
  });
  const form = {
    async setValues(values) {
      state.setValuesCalls.push(values);
      if (!state.mounted) {
        state.prematureCalls++;
        await new Promise((resolve) => state.waiters.push(resolve));
      }
      state.values = values;
    },
    async validate() {
      return { valid: true };
    },
    async getValues() {
      return state.values;
    },
  };
  const exports = {};
  vm.runInNewContext(compiled, {
    exports,
    require(name) {
      if (name === "vue") return vue;
      if (name === "@vben/access")
        return { useAccess: () => ({ hasAccessByCodes: () => allowed.value }) };
      if (name === "#/adapter/form") return { useVbenForm: () => [Form, form] };
      if (name === "ant-design-vue")
        return {
          Alert: plain,
          Button: plain,
          Card,
          Descriptions: Object.assign(plain, { Item: plain }),
          Flex: plain,
          message: { success() {} },
        };
      if (name === "../catalog-client")
        return { fenToYuan: (value) => String(value / 100) };
      if (name === "../order-client")
        return {
          getOrderRefund: fetchRefund,
          reconcileOrderRefund: async () => {},
        };
      throw new Error(`Unexpected SFC dependency: ${name}`);
    },
  });
  const renderer = vue.createRenderer({
    createElement: (type) => ({ type, children: [], parent: null }),
    createText: (text) => ({ type: "text", text, parent: null }),
    createComment: (text) => ({ type: "comment", text, parent: null }),
    setText: (node, text) => {
      node.text = text;
    },
    setElementText: (node, text) => {
      node.text = text;
      node.children = [];
    },
    parentNode: (node) => node.parent,
    nextSibling(node) {
      const list = node.parent?.children || [];
      return list[list.indexOf(node) + 1] || null;
    },
    insert(node, parent, anchor = null) {
      if (node.parent)
        node.parent.children.splice(node.parent.children.indexOf(node), 1);
      node.parent = parent;
      const index = anchor ? parent.children.indexOf(anchor) : -1;
      parent.children.splice(
        index < 0 ? parent.children.length : index,
        0,
        node,
      );
    },
    remove(node) {
      if (node.parent)
        node.parent.children.splice(node.parent.children.indexOf(node), 1);
      node.parent = null;
    },
    patchProp() {},
  });
  const props = vue.reactive({ orderId: 1 });
  const view = vue.ref();
  const app = renderer.createApp({
    render: () => vue.h(exports.default, { orderId: props.orderId, ref: view }),
  });
  app.mount({ type: "root", children: [] });
  t.after(() => app.unmount());
  return { state, props, view, allowed };
}

async function flush() {
  for (let i = 0; i < 8; i++) {
    await Promise.resolve();
    await vue.nextTick();
  }
}
function refund(status = "failed", orderId = 1) {
  return {
    orderId,
    status,
    refundNo: `R${orderId}`,
    resolutionRefundNo: "",
    amountFen: 100,
    version: 2,
    reason: "",
    error: "",
  };
}
function deferred() {
  let resolve;
  const promise = new Promise((accept) => {
    resolve = accept;
  });
  return { promise, resolve };
}

test("failed refund mounts its form before initializing the original refund number", async (t) => {
  const fixture = mountRefund(t, async () => refund());
  await flush();
  assert.equal(fixture.view.value.loading, false);
  assert.equal(fixture.state.mounted, true);
  assert.equal(fixture.state.prematureCalls, 0);
  assert.equal(fixture.state.setValuesCalls.length, 1);
  assert.equal(fixture.state.values.refundNo, "R1");
});

test("processing, success and read-only failed views never call an unmounted form", async (t) => {
  for (const [status, finance] of [
    ["processing", true],
    ["unknown", true],
    ["success", true],
    ["failed", false],
  ]) {
    await t.test(`${status}/${finance}`, async (t) => {
      const fixture = mountRefund(t, async () => refund(status), finance);
      await flush();
      assert.equal(fixture.view.value.loading, false);
      assert.equal(fixture.state.mounted, false);
      assert.equal(fixture.state.setValuesCalls.length, 0);
    });
  }
});

test("a previous order's late failure cannot initialize or replace the current refund form", async (t) => {
  const old = deferred();
  const fixture = mountRefund(t, (id) =>
    id === 1 ? old.promise : Promise.resolve(refund("success", id)),
  );
  fixture.props.orderId = 2;
  await flush();
  old.resolve(refund("failed", 1));
  await flush();
  assert.equal(fixture.view.value.row.orderId, 2);
  assert.equal(fixture.view.value.loading, false);
  assert.equal(fixture.state.setValuesCalls.length, 0);
});
