import { describe, expect, it } from "vitest";
import { parseThreadResultCard } from "./chatCards";

describe("parseThreadResultCard", () => {
  it("returns a plan canvas card from a /v2 tool_result view.card", () => {
    const card = parseThreadResultCard({
      preview: "Plan prepared",
      card: {
        card: "plan_backlog",
        name: "Workbench v2",
        description: "Move the transcript to v2.",
        product_type: "web",
        sections: [{ id: "section-1", title: "Transcript", icon: "chat", children: [] }],
      },
    });
    expect(card).toMatchObject({ kind: "plan_backlog", name: "Workbench v2" });
  });

  it("does not return a card when the tool result has no view.card", () => {
    expect(parseThreadResultCard({ preview: "plain tool output" })).toBeNull();
  });
});
