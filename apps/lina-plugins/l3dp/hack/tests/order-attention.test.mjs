// Execute the actual order detail and unread composable with controlled response order, lifecycle and public framework contracts.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import test from "node:test";
import vm from "node:vm";

const requireClient = createRequire(
  new URL("../../frontend/client/package.json", import.meta.url),
);
const ts = requireClient("typescript");
const settle = async () => {
  for (let i = 0; i < 8; i++) await Promise.resolve();
};
function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}
function load(file, mocks, globals = {}, names = []) {
  const raw = readFileSync(
    new URL(`../../frontend/pages/${file}`, import.meta.url),
    "utf8",
  );
  const source = file.endsWith(".vue")
    ? raw.match(/<script setup lang="ts">([\s\S]*?)<\/script>/)[1]
    : raw;
  const compiled = ts.transpileModule(
    source.replaceAll("import.meta.hot", "undefined") +
      `\nglobalThis.bindings={${names.join(",")}}`,
    {
      compilerOptions: {
        target: ts.ScriptTarget.ES2022,
        module: ts.ModuleKind.CommonJS,
        esModuleInterop: true,
      },
    },
  ).outputText;
  const context = {
    exports: {},
    require: (name) => mocks[name] || {},
    AbortController,
    ...globals,
  };
  vm.runInNewContext(compiled, context, { filename: file });
  return { ...context.exports, ...context.bindings };
}
function detailFixture({ getOrder, markOrderRead, nextTick = async () => {} }) {
  const modals = [],
    emitted = [],
    watches = [],
    document = { hidden: false };
  const vue = {
    ref: (value) => ({ value }),
    computed: (fn) => ({
      get value() {
        return fn();
      },
    }),
    nextTick,
    onBeforeUnmount() {},
    onMounted() {},
    onDeactivated() {},
    watch: (_source, cb) => watches.push(cb),
  };
  const bindings = load(
    "components/order-detail.vue",
    {
      vue,
      "@vben/access": { useAccess: () => ({ hasAccessByCodes: () => true }) },
      "@vben/stores": { useAccessStore: () => ({}), useUserStore: () => ({}) },
      "@vben/common-ui": {
        useVbenModal: (options) => {
          const modal = { options, data: {}, state: {} };
          modals.push(modal);
          return [
            {},
            {
              getData: () => modal.data,
              setState: (state) => Object.assign(modal.state, state),
            },
          ];
        },
      },
      "ant-design-vue": { message: { success() {}, error() {} } },
      "#/store/dict": {
        useDictStore: () => ({ getDictOptionsAsync: async () => [] }),
      },
      "#/adapter/vxe-table": {
        useVbenVxeGrid: () => [{}, { setGridOptions() {} }],
      },
      "../order-client": { getOrder, markOrderRead },
    },
    {
      document,
      defineEmits:
        () =>
        (...args) =>
          emitted.push(args),
    },
    [
      "detail",
      "acknowledgeDisplayed",
      "acknowledgementError",
      "refresh",
      "acknowledging",
    ],
  );
  const modal = modals[2];
  return {
    ...bindings,
    emitted,
    watches,
    document,
    modal,
    async open(id) {
      modal.data = { id, merchant: false };
      await modal.options.onOpenChange(true);
    },
    async shown() {
      await modal.options.onOpened();
    },
    async close() {
      await modal.options.onOpenChange(false);
    },
  };
}
const order = (id, version = 7) => ({
  order: { id, hasUnread: true, customerActivityVersion: version },
  items: [],
  events: [],
});

test("same-account token renewal keeps the order open, logout and identity changes clear it", async () => {
  const f = detailFixture({ getOrder: async () => order(7) });
  await f.open(7);
  const changed = f.watches[0];
  changed(["renewed", 5], ["original", 5]);
  assert.equal(f.detail.value?.order.id, 7);
  changed(["other", 6], ["renewed", 5]);
  assert.equal(f.detail.value, null);
  await f.open(7);
  changed([null, 6], ["other", 6]);
  assert.equal(f.detail.value, null);
});

test("only a successfully displayed open detail acknowledges its exact observed version after nextTick", async () => {
  const calls = [],
    tick = deferred();
  const f = detailFixture({
    getOrder: async () => order(1, 7),
    markOrderRead: async (...args) => calls.push(args),
    nextTick: () => tick.promise,
  });
  const opened = f.open(1);
  await settle();
  assert.equal(calls.length, 0);
  await f.close();
  tick.resolve();
  await opened;
  assert.equal(
    calls.length,
    0,
    "closing before rendering must not mark an unseen response",
  );
  await f.open(1);
  assert.equal(
    calls.length,
    0,
    "a successful request alone is not modal presentation",
  );
  await f.shown();
  assert.equal(calls.length, 1);
  assert.deepEqual(calls[0].slice(0, 3), [false, 1, 7]);
  assert.equal(f.detail.value.order.hasUnread, false);
  assert.equal(f.emitted.filter(([event]) => event === "read").length, 1);
});

test("failed acknowledgement retains the dot and business detail, and retry sends the displayed version", async () => {
  let fail = true;
  const calls = [];
  const f = detailFixture({
    getOrder: async () => order(1, 19),
    markOrderRead: async (...args) => {
      calls.push(args);
      if (fail) throw new Error("network");
    },
  });
  await f.open(1);
  await f.shown();
  assert.equal(f.detail.value.order.hasUnread, true);
  assert.match(f.acknowledgementError.value, /重试.*订单操作不受影响/);
  assert.equal(f.acknowledging.value, false);
  assert.equal(f.emitted.length, 0);
  fail = false;
  await f.acknowledgeDisplayed();
  assert.equal(calls.length, 2);
  assert.equal(calls[1][2], 19);
  assert.equal(f.detail.value.order.hasUnread, false);
});

test("failed, closed, hidden and A-to-B late details never acknowledge a different order", async () => {
  const pending = deferred(),
    calls = [];
  const f = detailFixture({
    getOrder: async (_merchant, id) => (id === 1 ? pending.promise : order(id)),
    markOrderRead: async (...args) => calls.push(args),
  });
  const old = f.open(1);
  await settle();
  await f.close();
  await f.open(2);
  f.document.hidden = true;
  await f.shown();
  pending.resolve(order(1));
  await old;
  assert.equal(f.detail.value.order.id, 2);
  assert.equal(calls.length, 0);
  f.document.hidden = false;
  await f.acknowledgeDisplayed();
  assert.equal(calls[0][1], 2);
  const bad = detailFixture({
    getOrder: async () => {
      throw new Error("unavailable");
    },
    markOrderRead: async (...args) => calls.push(args),
  });
  await bad.open(3);
  await bad.shown();
  assert.equal(calls.length, 1);
});

test("a newer displayed activity cancels the old acknowledgement and retains its own observed version", async () => {
  const first = deferred(),
    calls = [];
  let version = 7;
  const f = detailFixture({
    getOrder: async () => order(1, version),
    markOrderRead: (...args) => {
      calls.push(args);
      return calls.length === 1 ? first.promise : Promise.resolve();
    },
  });
  await f.open(1);
  const showing = f.shown();
  await settle();
  version = 8;
  await f.refresh();
  assert.equal(calls.length, 2);
  assert.equal(calls[0][2], 7);
  assert.equal(calls[0][3].aborted, true);
  assert.equal(calls[1][2], 8);
  first.resolve();
  await showing;
  assert.equal(f.detail.value.order.customerActivityVersion, 8);
  assert.equal(f.emitted.filter(([event]) => event === "read").length, 1);
});

function attentionModule() {
  const lifecycle = [],
    requests = [],
    timers = new Map(),
    listeners = new Map();
  let now = 0,
    instance,
    detached = false;
  const runtimeWatches = [];
  const access = {
    accessToken: "actor-a",
    accessCodes: ["l3dp:orders:read", "l3dp:shop:view"],
    accessMenus: [{ path: "/l3dp/orders" }, { path: "/l3dp/shop/orders" }],
    getMenuByPath: (path) => access.accessMenus.find((m) => m.path === path),
  };
  const user = { userInfo: { userId: 1 } };
  const tabs = {
    getTabs: [],
    updates: 0,
    setUpdateTime() {
      tabs.updates++;
    },
    addTab(next) {
      const i = tabs.getTabs.findIndex((t) => t.fullPath === next.fullPath);
      if (i >= 0) tabs.getTabs[i] = next;
    },
  };
  const document = {
    hidden: false,
    addEventListener: (name, cb) => listeners.set(cb, name),
    removeEventListener: (_name, cb) => listeners.delete(cb),
  };
  const exports = load(
    "use-order-attention.ts",
    {
      vue: {
        ref: (value) => ({ value }),
        effectScope: () => ({
          run: (fn) => {
            detached = true;
            fn();
            detached = false;
          },
          stop() {},
        }),
        markRaw: (v) => v,
        h: (type, props) => ({ type, props }),
        onMounted: (cb) => instance.mounted.push(cb),
        onActivated: (cb) => instance.activated.push(cb),
        onDeactivated: (cb) => instance.deactivated.push(cb),
        onBeforeUnmount: (cb) => instance.unmounted.push(cb),
        watch: (get, cb) =>
          (detached ? runtimeWatches : instance.watches).push({ get, cb }),
      },
      "ant-design-vue": { Badge: "Badge" },
      "@vben/icons": { IconifyIcon: "IconifyIcon" },
      "@vben/stores": {
        useAccessStore: () => access,
        useTabbarStore: () => tabs,
        useUserStore: () => user,
      },
      "@vben/access": {
        useAccess: () => ({
          hasAccessByCodes: (codes) =>
            codes.some((code) => access.accessCodes.includes(code)),
        }),
      },
      "vue-router": {
        useRouter: () => ({
          resolve: () => ({ meta: { icon: "restored-route-icon" } }),
        }),
      },
      "./order-client": {
        getUnreadOrders: (merchant, signal) => {
          const pending = deferred();
          requests.push({ merchant, signal, pending });
          return pending.promise;
        },
      },
    },
    {
      document,
      setTimeout: (cb, delay) => {
        const id = ++now;
        timers.set(id, { cb, delay });
        return id;
      },
      clearTimeout: (id) => timers.delete(id),
    },
  );
  return {
    access,
    user,
    tabs,
    document,
    requests,
    timers,
    attach(merchant = false, shopId = () => 0) {
      instance = {
        mounted: [],
        activated: [],
        deactivated: [],
        unmounted: [],
        watches: [],
      };
      const result = exports.useOrderAttention(merchant, shopId);
      lifecycle.push(instance);
      return { ...instance, ...result };
    },
    async visible(hidden) {
      document.hidden = hidden;
      for (const cb of listeners.keys()) cb();
      await settle();
    },
    authChanged: () => runtimeWatches[0].cb(),
    menusChanged: () => runtimeWatches[1].cb(),
    refresh: exports.refreshOrderAttention,
    observe: exports.observeOrderAttention,
  };
}

test("idle and unmounted pages never poll; page/tab activation and browser-tab return refresh dots, while logout aborts stale results", async () => {
  const m = attentionModule(),
    a = m.attach(),
    b = m.attach();
  m.tabs.getTabs.push({
    path: "/l3dp/orders",
    fullPath: "/l3dp/orders",
    meta: { icon: "original-icon" },
  });
  a.mounted.forEach((cb) => cb());
  b.mounted.forEach((cb) => cb());
  await settle();
  assert.equal(
    m.requests.length,
    1,
    "multiple business entries must share one in-flight summary",
  );
  m.requests[0].pending.resolve({ hasUnread: false });
  await settle();
  assert.equal(
    m.timers.size,
    0,
    "successful requests must not schedule polling",
  );
  a.activated.forEach((cb) => cb());
  assert.equal(
    m.requests.length,
    2,
    "returning to the page refreshes its dots",
  );
  m.requests[1].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(m.tabs.getTabs[0].meta.icon().type, "Badge");
  a.deactivated.forEach((cb) => cb());
  b.deactivated.forEach((cb) => cb());
  a.unmounted.forEach((cb) => cb());
  b.unmounted.forEach((cb) => cb());
  assert.equal(m.timers.size, 0, "unmounted pages leave no polling timer");
  assert.equal(m.requests.length, 2);
  await m.visible(true);
  assert.equal(m.timers.size, 0);
  await m.visible(false);
  assert.equal(m.requests.length, 3);
  m.access.accessToken = null;
  m.authChanged();
  await settle();
  assert.equal(m.requests[2].signal.aborted, true);
  assert.equal(m.timers.size, 0);
  m.requests[2].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(a.hasUnread.value, false);
  assert.equal(m.access.accessMenus[0].badgeType, undefined);
  assert.equal(m.tabs.getTabs[0].meta.icon, "original-icon");
  await m.visible(false);
  assert.equal(
    m.requests.length,
    3,
    "logout removes the visibility listener and cannot restart requests",
  );
});

test("token renewal does not refresh an idle page; account and menu changes discard old responses", async () => {
  const m = attentionModule(),
    a = m.attach();
  a.mounted.forEach((cb) => cb());
  m.requests[0].pending.resolve({ hasUnread: true });
  await settle();
  a.unmounted.forEach((cb) => cb());
  m.access.accessToken = "renewed-token";
  m.authChanged();
  await settle();
  assert.equal(
    m.requests.length,
    1,
    "token rotation must not cause background refreshes",
  );
  a.activated.forEach((cb) => cb());
  assert.equal(m.requests.length, 2);
  m.user.userInfo.userId = 2;
  m.authChanged();
  await settle();
  assert.equal(m.requests[1].signal.aborted, true);
  m.requests[1].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(a.hasUnread.value, false);
  const next = m.attach();
  next.mounted.forEach((cb) => cb());
  m.requests[2].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(next.hasUnread.value, true);
  m.access.accessMenus = [];
  m.menusChanged();
  await settle();
  assert.equal(m.timers.size, 0);
  assert.equal(next.hasUnread.value, false);
  await m.visible(false);
  assert.equal(m.requests.length, 3);
});

test("native menu and tab dots change only when necessary, survive failed manual refreshes and serialize safely", async () => {
  const m = attentionModule();
  m.access.accessMenus.push({ path: "/l3dp/orders" });
  m.tabs.getTabs.push({
    path: "/l3dp/orders",
    fullPath: "/l3dp/orders?status=shipped",
    meta: { title: "打印订单", icon: "original-icon" },
  });
  const a = m.attach();
  a.mounted.forEach((cb) => cb());
  m.requests[0].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(m.access.accessMenus[0].badgeType, "dot");
  const tab = m.tabs.getTabs[0];
  assert.equal(typeof tab.meta.icon, "function");
  assert.equal(tab.meta.icon().type, "Badge");
  assert.equal(JSON.parse(JSON.stringify(tab)).meta.icon, undefined);
  assert.equal(tab.meta.title, "打印订单");
  const updates = m.tabs.updates;
  m.refresh(false);
  m.requests[1].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(
    m.tabs.updates,
    updates,
    "an unchanged dot must not rerender the tabbar",
  );
  m.refresh(false);
  m.requests[2].pending.reject(new Error("unavailable"));
  await settle();
  assert.equal(m.access.accessMenus[0].badgeType, "dot");
  assert.equal(
    m.timers.size,
    0,
    "failed requests wait for the next user action",
  );
  m.refresh(false);
  m.requests[3].pending.resolve({ hasUnread: false });
  await settle();
  assert.equal(m.access.accessMenus[0].badgeType, undefined);
  assert.equal(m.tabs.getTabs[0].meta.icon, "original-icon");
  a.unmounted.forEach((cb) => cb());
});

test("page/tab activation refreshes the current table, while a manual list refresh updates dots without querying the table twice", async () => {
  const m = attentionModule(),
    a = m.attach();
  let platform = 0,
    shop = 0;
  const stop = m.observe(false, () => platform++),
    stopShop = m.observe(true, () => shop++);
  a.mounted.forEach((cb) => cb());
  m.requests[0].pending.resolve({ hasUnread: true });
  await settle();
  m.refresh(false);
  m.requests[1].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(
    platform,
    1,
    "list refresh does not trigger another table query",
  );
  a.activated.forEach((cb) => cb());
  m.requests[2].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(
    platform,
    2,
    "returning to a page refreshes even an unchanged unread boolean",
  );
  assert.equal(shop, 0);
  stop();
  m.refresh(false);
  m.requests[3].pending.resolve({ hasUnread: false });
  await settle();
  assert.equal(platform, 2);
  stopShop();
  a.unmounted.forEach((cb) => cb());
});

test("shop acknowledgement refresh cannot clear a platform dot or accept an old platform response", async () => {
  const m = attentionModule(),
    platform = m.attach();
  platform.mounted.forEach((cb) => cb());
  m.requests[0].pending.resolve({ hasUnread: true });
  await settle();
  m.refresh(false); // An older platform request is still in flight when the shop context becomes active.
  const shop = m.attach(true, () => 21);
  shop.mounted.forEach((cb) => cb());
  assert.equal(m.requests[1].signal.aborted, true);
  m.requests[1].pending.resolve({ hasUnread: false });
  m.requests[2].pending.resolve({ hasUnread: true });
  await settle();
  assert.equal(platform.hasUnread.value, true);
  m.refresh(false);
  assert.equal(
    m.requests.length,
    3,
    "refreshing another scope must not query or clear this one",
  );
  m.refresh(true);
  m.requests[3].pending.resolve({ hasUnread: false });
  await settle();
  assert.equal(shop.hasUnread.value, false);
  assert.equal(platform.hasUnread.value, true);
  platform.unmounted.forEach((cb) => cb());
  shop.unmounted.forEach((cb) => cb());
});

test("support polls only the visible authorized page, retains dots on failure and ignores stale summaries after a read", async () => {
  const m = attentionModule();
  const menu = { path: "/l3dp/support" },
    group = { path: "/l3dp" };
  m.access.accessMenus.push(group, menu);
  const hooks = {},
    requests = [],
    timers = new Map();
  const support = load(
    "use-support-attention.ts",
    {
      vue: {
        ref: (value) => ({ value }),
        computed: (get) => ({
          get value() {
            return get();
          },
        }),
        onMounted: (cb) => (hooks.start = cb),
        onActivated: (cb) => (hooks.resume = cb),
        onDeactivated: (cb) => (hooks.stop = cb),
        onBeforeUnmount: () => {},
        watch: (get, cb) => {
          if (typeof get !== "function") hooks.identity = cb;
        },
      },
      "@vben/access": {
        useAccess: () => ({
          hasAccessByCodes: ([permission]) =>
            m.access.accessCodes.includes(permission),
        }),
      },
      "@vben/stores": {
        useAccessStore: () => m.access,
        useTabbarStore: () => m.tabs,
        useUserStore: () => m.user,
      },
      "./use-order-attention": {
        createNavigationDot: () => (path, active) => {
          assert.equal(path, menu.path);
          menu.active = active;
        },
      },
      "./support-client": {
        getUnreadTicket: (signal, query) => {
          const result = deferred();
          requests.push({ ...result, signal, query });
          return result.promise;
        },
      },
    },
    {
      document: m.document,
      setTimeout: (cb, delay) => {
        timers.set(cb, delay);
        return cb;
      },
      clearTimeout: (cb) => timers.delete(cb),
    },
  );
  support.useSupportAttention();
  hooks.start();
  assert.equal(requests.length, 0);
  m.access.accessCodes.push("l3dp:support:read");
  hooks.identity();
  hooks.resume();
  assert.equal(requests.length, 1);
  requests[0].resolve({ ticketId: 1, messageId: 7 });
  await settle();
  assert.equal(group.badgeType, "dot");
  assert.equal(menu.active, true);
  const poll = [...timers.keys()][0];
  assert.equal(timers.get(poll), 5000);
  void poll();
  requests[1].reject(new Error("offline"));
  await settle();
  assert.equal(menu.active, true);
  support.refreshSupportAttention();
  support.refreshSupportAttention();
  assert.equal(requests[2].signal.aborted, true);
  requests[3].resolve({ ticketId: 0, messageId: 0 });
  requests[2].resolve({ ticketId: 1, messageId: 7 });
  await settle();
  assert.equal(menu.active, false);
  assert.equal(group.badgeType, undefined);
  await m.visible(true);
  assert.equal(timers.size, 0);
  await m.visible(false);
  assert.equal(requests.length, 5);
  m.access.accessToken = null;
  hooks.identity();
  assert.equal(requests[4].signal.aborted, true);
  requests[4].resolve({ ticketId: 1, messageId: 8 });
  await settle();
  assert.equal(support.latestUnreadTicket.value, undefined);
  const seen = [];
  const query = { page: 2, pageSize: 10, status: "open" };
  const unsubscribe = support.observeSupportPage({
    query,
    apply: async (snapshot) => seen.push(snapshot.unread),
  });
  m.access.accessToken = "test";
  hooks.identity();
  assert.deepEqual(requests[5].query, query);
  requests[5].resolve({
    ticketId: 99,
    messageId: 50,
    unread: { 17: 40, 18: 41 },
  });
  await settle();
  support.refreshSupportAttention();
  requests[6].resolve({ ticketId: 99, messageId: 50, unread: { 17: 40 } });
  await settle();
  support.refreshSupportAttention();
  unsubscribe();
  const detach = support.observeSupportPage({
    query: { ...query, page: 1 },
    apply: async (snapshot) => seen.push(snapshot.unread),
  });
  requests[7].resolve({ ticketId: 99, messageId: 50, unread: { 19: 42 } });
  await settle();
  support.refreshSupportAttention();
  requests[8].resolve({ ticketId: 0, messageId: 0, unread: {} });
  await settle();
  assert.deepEqual(seen, [{ 17: 40, 18: 41 }, { 17: 40 }, {}]);
  detach();
  hooks.stop();
  assert.equal(timers.size, 0);
});
