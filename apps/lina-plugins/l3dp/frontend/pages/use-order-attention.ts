// A detached plugin singleton keeps already-open order tabs current outside business pages. Only visible page subscriptions may refresh tables.
import type { Component } from "vue";
import { useRouter } from "vue-router";
import {
  effectScope,
  h,
  markRaw,
  onActivated,
  onMounted,
  ref,
  watch,
} from "vue";
import { Badge } from "ant-design-vue";
import { useAccessStore, useTabbarStore, useUserStore } from "@vben/stores";
import { useAccess } from "@vben/access";
import { getUnreadOrders } from "./order-client";

const unread = { platform: ref(false), shop: ref(false) };
const observers = new Set<{ merchant: boolean; update: () => void }>();
let runtime: ReturnType<typeof createAttentionRuntime> | undefined;

// Successful same-scope checks announce true-to-true changes too. Components own subscription removal and idle-page guards.
export function observeOrderAttention(merchant: boolean, update: () => void) {
  const observer = { merchant, update };
  observers.add(observer);
  return () => observers.delete(observer);
}

export function refreshOrderAttention(merchant: boolean) {
  runtime?.refreshFor(merchant);
}

function createAttentionRuntime() {
  const access = useAccessStore();
  const user = useUserStore();
  const tabs = useTabbarStore();
  const router = useRouter();
  const { hasAccessByCodes } = useAccess();
  const detached = effectScope(true);
  const originalIcons = new Map<string, Component | string | undefined>();
  let selected:
    | { merchant: boolean; shopId: number; userId: string }
    | undefined;
  let generation = 0;
  let controller: AbortController | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let requestTimeout: ReturnType<typeof setTimeout> | undefined;
  let listening = false;
  const paths = { platform: "/l3dp/orders", shop: "/l3dp/shop/orders" };
  // Function icons are omitted from Vben's JSON persistence; reload resolves the original route icon before reinjecting a live badge.
  const icons = {
    platform: markRaw(() =>
      h(Badge, { status: "error", "aria-label": "订单有未读客户动态" }),
    ),
    shop: markRaw(() =>
      h(Badge, { status: "error", "aria-label": "订单有未读客户动态" }),
    ),
  };

  function project(scope: "platform" | "shop") {
    const path = paths[scope];
    const menu = access.getMenuByPath(path);
    if (menu) {
      menu.badge = undefined;
      menu.badgeType = unread[scope].value ? "dot" : undefined;
      menu.badgeVariants = unread[scope].value ? "destructive" : undefined;
    }
    const opened = tabs.getTabs;
    const keys = new Set(opened.map((tab) => tab.fullPath));
    for (const key of originalIcons.keys())
      if (!keys.has(key)) originalIcons.delete(key);
    for (const tab of [...opened]) {
      if (tab.path !== path) continue;
      if (!originalIcons.has(tab.fullPath))
        originalIcons.set(
          tab.fullPath,
          tab.meta.icon || router.resolve(path).meta.icon,
        );
      const icon = unread[scope].value
        ? icons[scope]
        : originalIcons.get(tab.fullPath);
      if (tab.meta.icon !== icon)
        tabs.addTab({ ...tab, meta: { ...tab.meta, icon } });
    }
    tabs.setUpdateTime();
  }
  function pause() {
    generation++;
    clearTimeout(timer);
    clearTimeout(requestTimeout);
    controller?.abort();
    controller = undefined;
  }
  function listen(enabled: boolean) {
    if (enabled === listening) return;
    listening = enabled;
    if (enabled) document.addEventListener("visibilitychange", visibility);
    else document.removeEventListener("visibilitychange", visibility);
  }
  function allowed() {
    if (
      !selected ||
      !access.accessToken ||
      String(user.userInfo?.userId || "") !== selected.userId
    )
      return false;
    const permission = selected.merchant
      ? "l3dp:shop:view"
      : "l3dp:orders:read";
    return (
      hasAccessByCodes([permission]) &&
      !!access.getMenuByPath(selected.merchant ? paths.shop : paths.platform)
    );
  }
  function reset() {
    pause();
    selected = undefined;
    listen(false);
    unread.platform.value = false;
    unread.shop.value = false;
    project("platform");
    project("shop");
  }
  async function refresh() {
    if (!allowed()) {
      reset();
      return;
    }
    if (document.hidden || !selected) return;
    pause();
    const observed = selected;
    const observedGeneration = generation;
    const request = new AbortController();
    controller = request;
    requestTimeout = setTimeout(() => request.abort(), 8000);
    try {
      const result = await getUnreadOrders(observed.merchant, request.signal);
      if (
        observed !== selected ||
        observedGeneration !== generation ||
        request.signal.aborted ||
        !allowed()
      )
        return;
      const scope = observed.merchant ? "shop" : "platform";
      unread[scope].value = result.hasUnread;
      project(scope);
      for (const observer of observers)
        if (observer.merchant === observed.merchant) observer.update();
    } catch {
      // Transient errors cannot declare unread events read; retry only the bounded summary, not an entire table.
    } finally {
      if (controller === request) {
        clearTimeout(requestTimeout);
        controller = undefined;
      }
      if (
        selected === observed &&
        observedGeneration === generation &&
        allowed() &&
        !document.hidden
      )
        timer = setTimeout(() => void refresh(), 15000);
    }
  }
  function visibility() {
    if (document.hidden) pause();
    else void refresh();
  }
  function activate(merchant: boolean, shopId: number) {
    const userId = String(user.userInfo?.userId || "");
    if (!userId || !access.accessToken || (merchant && shopId < 1)) return;
    if (
      selected?.merchant === merchant &&
      selected.userId === userId &&
      selected.shopId === shopId
    ) {
      if (allowed()) {
        project(merchant ? "shop" : "platform");
        return;
      }
      reset();
      return;
    }
    if (selected?.userId === userId) {
      pause();
      listen(false);
      selected = undefined;
    } else reset();
    unread[merchant ? "shop" : "platform"].value = false;
    selected = { merchant, shopId, userId }; // Only primitive context is retained; never a component's shop getter.
    if (!allowed()) {
      reset();
      return;
    }
    listen(true);
    void refresh();
  }
  detached.run(() => {
    // A token rotation invalidates old responses but can continue the same authenticated user's authorized channel.
    watch(
      () => [
        access.accessToken,
        user.userInfo?.userId,
        access.accessCodes.join("|"),
      ],
      () => {
        pause();
        if (!allowed()) reset();
        else void refresh();
      },
      { flush: "sync" },
    );
    watch(
      () => [
        access.accessMenus,
        !!access.getMenuByPath(paths.platform),
        !!access.getMenuByPath(paths.shop),
      ],
      () => {
        if (!allowed()) reset();
        else if (selected) project(selected.merchant ? "shop" : "platform");
      },
      { flush: "sync" },
    );
    watch(
      () => tabs.getTabs.map((tab) => tab.fullPath).join("|"),
      () => {
        if (selected && allowed())
          project(selected.merchant ? "shop" : "platform");
      },
    );
  });
  return {
    activate,
    refreshFor: (merchant: boolean) => {
      if (selected?.merchant === merchant) void refresh();
    },
    dispose: () => {
      reset();
      detached.stop();
    },
  };
}

// First legal business entry starts the singleton. Leaving or unmounting that page never stops open-tab summaries.
export function useOrderAttention(
  merchant: boolean,
  shopId: () => number = () => 0,
) {
  runtime ??= createAttentionRuntime();
  const activate = () => runtime?.activate(merchant, shopId());
  onMounted(activate);
  onActivated(activate);
  watch(shopId, activate);
  return {
    hasUnread: unread[merchant ? "shop" : "platform"],
    refresh: () => refreshOrderAttention(merchant),
  };
}

// Development module replacement must not leave a second detached watcher/timer graph alive.
if (import.meta.hot)
  import.meta.hot.dispose(() => {
    runtime?.dispose();
    runtime = undefined;
  });
