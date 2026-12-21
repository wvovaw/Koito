import { describe, expect, it } from "vitest";

import * as Root from "./root";

describe("root route module", () => {
  it("exports the React Router special Layout and ErrorBoundary route components", () => {
    expect(typeof Root.Layout).toBe("function");
    expect(typeof Root.ErrorBoundary).toBe("function");
  });

  it("Layout renders the HTML document shell", () => {
    const element = Root.Layout({ children: <main>content</main> });

    expect(element.type).toBe("html");
    expect(element.props.lang).toBe("en");
  });
});
