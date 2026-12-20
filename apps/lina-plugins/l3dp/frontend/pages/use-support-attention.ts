// Only the active platform page checks support. Never refresh the dashboard or order grid on a timer.
import {
  computed,
  onActivated,
  onBeforeUnmount,
  onDeactivated,
  onMounted,
  ref,
  watch,
} from "vue";
import { useAccess } from "@vben/access";
import { useAccessStore, useTabbarStore, useUserStore } from "@vben/stores";
import { createNavigationDot } from "./use-order-attention";
import { getUnreadTicket, type TicketAttention } from "./support-client";

const path = "/l3dp/support";
export const latestUnreadTicket = ref<TicketAttention>();
let refresh: (() => void) | undefined;
let owner: string | undefined;
let navigationDot: ReturnType<typeof createNavigationDot> | undefined;
export function refreshSupportAttention() {
  refresh?.();
}

// Only the currently active support grid contributes a page to the existing summary poll.
let page:
  | {
      ids: () => number[];
      apply: (unread: Record<number, number>) => void;
    }
  | undefined;

export function observeSupportPage(
  ids: () => number[],
  apply: (unread: Record<number, number>) => void,
) {
  const target = { ids, apply };
  page = target;
  return () => {
    if (page === target) page = undefined;
  };
}

export function useSupportAttention() {
  const access = useAccessStore();
  const user = useUserStore();
  const tabs = useTabbarStore();
  const { hasAccessByCodes } = useAccess();
  const showDot = (navigationDot ??=
    createNavigationDot("客服工单有未读客户消息"));
  let active = false;
  const account = computed(() =>
    access.accessToken &&
    user.userInfo?.userId &&
    access.getMenuByPath(path) &&
    hasAccessByCodes(["l3dp:support:read"])
      ? String(user.userInfo.userId)
      : undefined,
  );
  let timer: ReturnType<typeof setTimeout> | undefined;
  let pending: AbortController | undefined;

  function project() {
    const unread = !!latestUnreadTicket.value;
    showDot(path, unread);
    const group = access.getMenuByPath("/l3dp");
    if (group) {
      group.badgeType = unread ? "dot" : undefined;
      group.badgeVariants = unread ? "destructive" : undefined;
    }
  }
  function pause() {
    clearTimeout(timer);
    pending?.abort();
    pending = undefined;
  }
  async function check() {
    pause();
    if (!active || !account.value || document.hidden) return;
    const request = new AbortController();
    pending = request;
    const timeout = setTimeout(() => request.abort(), 8000);
    try {
      const target = page;
      const ids = target?.ids() || [];
      const result = await getUnreadTicket(request.signal, ids);
      if (
        request.signal.aborted ||
        pending !== request ||
        account.value !== owner
      )
        return;
      const latest =
        result.messageId > 0 && result.ticketId > 0 ? result : undefined;
      if (latest?.messageId !== latestUnreadTicket.value?.messageId) {
        latestUnreadTicket.value = latest;
        project();
      }
      // A different visible ticket can change even when the global latest ID stays the same.
      if (target && target === page && result.unread && ids.length) {
        const current = target.ids();
        if (
          ids.length === current.length &&
          ids.every((id, i) => id === current[i])
        )
          target.apply(result.unread);
      }
    } catch {
      // Keep the last confirmed result until the next successful summary.
    } finally {
      clearTimeout(timeout);
      if (pending === request) {
        pending = undefined;
        timer = setTimeout(check, 5000);
      }
    }
  }
  function sync() {
    if (owner !== account.value) {
      owner = account.value;
      latestUnreadTicket.value = undefined;
    }
    project();
    if (active) void check();
  }
  function start() {
    if (active) return;
    active = true;
    refresh = check;
    document.addEventListener("visibilitychange", check);
    sync();
  }
  function stop() {
    active = false;
    if (refresh === check) refresh = undefined;
    document.removeEventListener("visibilitychange", check);
    pause();
  }
  watch(account, sync, { flush: "sync" });
  watch(
    () => tabs.getTabs.map((tab) => tab.fullPath).join("|"),
    () => {
      if (active) project();
    },
  );
  onMounted(start);
  onActivated(start);
  onDeactivated(stop);
  onBeforeUnmount(stop);
}
