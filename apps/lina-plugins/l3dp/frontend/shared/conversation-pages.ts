// Message IDs are global. Compare cursor boundaries, never the distance between IDs.
export interface MessageGap {
  before: number;
  through: number;
}

interface Page<T> {
  messages: T[];
  nextBeforeId: number;
}

// Only publish new cursors together with their messages. A failed read can retry the same gap.
export async function catchUpMessages<T extends { id: number }>(
  previous: T[],
  latest: Page<T>,
  pending: MessageGap[],
  earlier: (before: number) => Promise<Page<T>>,
  current: () => boolean,
) {
  const newest = previous.reduce((id, item) => Math.max(id, item.id), 0);
  const gaps = [...pending];
  const messages = [...latest.messages];
  if (newest && latest.nextBeforeId > newest)
    gaps.push({ before: latest.nextBeforeId, through: newest });
  for (let i = 0; i < 2 && gaps.length && current(); i++) {
    const { before, through } = gaps[0]!;
    const page = await earlier(before);
    if (page.nextBeforeId >= before)
      throw new Error("消息暂未更新，将自动重试。");
    messages.push(...page.messages.filter((item) => item.id > through));
    if (page.nextBeforeId > through)
      gaps[0] = { before: page.nextBeforeId, through };
    else gaps.shift();
  }
  return { messages, gaps };
}
