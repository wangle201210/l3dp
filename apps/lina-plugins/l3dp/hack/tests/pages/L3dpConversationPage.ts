import { expect } from "@playwright/test";
import { L3dpClientPage } from "./l3dp-client";

// Conversation-only interactions keep polling assertions independent of the older H5 cases.
export class L3dpConversationPage extends L3dpClientPage {
  conversation() {
    return this.page.getByRole("dialog").filter({ visible: true });
  }

  async openConversation(id: number) {
    await this.ticket(id);
    await expect(this.item("message-input")).toBeVisible();
  }

  async expectMessage(content: string) {
    await expect(
      this.conversation().getByText(content, { exact: true }),
    ).toBeVisible({ timeout: 8500 });
  }

  async expectUniqueMessages(count: number) {
    const rows = this.conversation().getByTestId(/^l3dp-h5-message-\d+$/);
    await expect(rows).toHaveCount(count);
    const ids = await rows.evaluateAll((elements) =>
      elements.map((element) => element.getAttribute("data-testid")),
    );
    expect(new Set(ids).size).toBe(ids.length);
  }

  // A browser visibility event is isolated to this page and never mutates server state.
  async setVisible(visible: boolean) {
    await this.page.evaluate((hidden) => {
      Object.defineProperty(document, "hidden", {
        configurable: true,
        get: () => hidden,
      });
      document.dispatchEvent(new Event("visibilitychange"));
    }, !visible);
  }
}
