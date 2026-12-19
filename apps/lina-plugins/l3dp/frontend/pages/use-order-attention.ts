// Share order dots across business pages; refresh only on navigation, tab activation and explicit user actions.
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

// Navigation checks announce true-to-true changes too. Explicit list refreshes update dots without querying the table again.
export function observeOrderAttention(merchant: boolean, update: () => void) {
  const observer = { merchant, update };
  observers.add(observer);
  return () => observers.delete(observer);
}

export function refreshOrderAttention(merchant: boolean) {
  runtime?.refreshFor(merchant);
}

// Use Vben menu badges and tab icons for both orders and support. Function icons
// are omitted from JSON persistence, so a restored tab falls back to its route icon.
export function createNavigationDot(label: string) {
  const access = useAccessStore();
  const tabs = useTabbarStore();
  const router = useRouter();
  const originalIcons = new Map<string, Component | string | undefined>();
  const dot = markRaw(() => h(Badge, { status: "error", "aria-label": label }));
  return (path: string, active: boolean) => {
    const menu = access.getMenuByPath(path);
    if (menu) {
      menu.badge = undefined;
      menu.badgeType = active ? "dot" : undefined;
      menu.badgeVariants = active ? "destructive" : undefined;
    }
    const opened = tabs.getTabs;
    const keys = new Set(opened.map((tab) => tab.fullPath));
    for (const key of originalIcons.keys())
      if (!keys.has(key)) originalIcons.delete(key);
    let changed = false;
    for (const tab of [...opened]) {
      if (tab.path !== path) continue;
      if (!originalIcons.has(tab.fullPath))
        originalIcons.set(
          tab.fullPath,
          tab.meta.icon || router.resolve(path).meta.icon,
        );
      const icon = active ? dot : originalIcons.get(tab.fullPath);
      if (tab.meta.icon !== icon) {
        tabs.addTab({ ...tab, meta: { ...tab.meta, icon } });
        changed = true;
      }
    }
    if (changed) tabs.setUpdateTime();
  };
}

function createAttentionRuntime() {
  const access = useAccessStore();
  const user = useUserStore();
  const tabs = useTabbarStore();
  const { hasAccessByCodes } = useAccess();
  const detached = effectScope(true);
  let selected:
    | { merchant: boolean; shopId: number; userId: string }
    | undefined;
  let generation = 0;
  let controller: AbortController | undefined;
  let requestTimeout: ReturnType<typeof setTimeout> | undefined;
  let listening = false;
  const paths = { platform: "/l3dp/orders", shop: "/l3dp/shop/orders" };
  const showDot = createNavigationDot("订单有未读客户动态");
  function project(scope: "platform" | "shop") {
    showDot(paths[scope], unread[scope].value);
  }
  function pause() {
    generation++;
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
  async function refresh(notifyPage = true) {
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
      if (notifyPage)
        for (const observer of observers)
          if (observer.merchant === observed.merchant) observer.update();
    } catch {
      // Preserve the last verified dot on failure; the next user action retries without any background polling.
    } finally {
      if (controller === request) {
        clearTimeout(requestTimeout);
        controller = undefined;
      }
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
        if (!controller) void refresh();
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
    // Token rotation invalidates old responses; the next user action refreshes the authorized account.
    watch(
      () => [
        access.accessToken,
        user.userInfo?.userId,
        access.accessCodes.join("|"),
      ],
      () => {
        pause();
        if (!allowed()) reset();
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
      if (selected?.merchant === merchant) void refresh(false);
    },
    dispose: () => {
      reset();
      detached.stop();
    },
  };
}

// Mounting or returning to a business page refreshes the shared dots; idle pages never schedule refreshes.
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

// Development module replacement must not leave a second detached watcher graph alive.
if (import.meta.hot)
  import.meta.hot.dispose(() => {
    runtime?.dispose();
    runtime = undefined;
  });
