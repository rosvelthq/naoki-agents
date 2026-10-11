import { describe, expect, it } from "vitest";

import {
  initialNaokifileLabState,
  naokifileLabReducer,
} from "./naokifileLabState";

const snapshot = {
  project_id: "project-1",
  repository_id: "repository-1",
  effective: { authored_content: "RUN: npm test" },
};

describe("naokifileLabReducer", () => {
  it("keeps local edits when a background snapshot arrives", () => {
    const loaded = naokifileLabReducer(initialNaokifileLabState, { type: "loaded", snapshot });
    const dirty = naokifileLabReducer(loaded, { type: "contentChanged", content: "RUN: npm run dev" });
    const refreshed = naokifileLabReducer(dirty, {
      type: "loaded",
      snapshot: { ...snapshot, effective: { authored_content: "RUN: npm ci" } },
    });

    expect(refreshed.localContent).toBe("RUN: npm run dev");
    expect(refreshed.dirty).toBe(true);
  });

  it("clears dirty state after saving a server snapshot", () => {
    const dirty = naokifileLabReducer(initialNaokifileLabState, {
      type: "contentChanged",
      content: "RUN: npm test",
    });
    const saved = naokifileLabReducer(dirty, { type: "saved", snapshot });

    expect(saved.localContent).toBe("RUN: npm test");
    expect(saved.dirty).toBe(false);
    expect(saved.validation).toBeNull();
  });
});
