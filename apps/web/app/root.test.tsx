import type { ReactElement } from "react";

import { describe, expect, it } from "vitest";

import * as Root from "./root";
import { themesCss } from "./shared/styles/vars";

type TestElement = ReactElement<{
  children?: TestElement[];
  dangerouslySetInnerHTML?: { __html: string };
}>;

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

  it("Layout embeds the generated theme CSS in the document head", () => {
    const element = Root.Layout({ children: <main>content</main> });
    const children = element.props.children as TestElement[];
    const head = children.find((child) => child.type === "head");
    const style = head?.props.children?.find((child) => child.type === "style");

    expect(style?.props.dangerouslySetInnerHTML).toEqual({ __html: themesCss });
  });
});
