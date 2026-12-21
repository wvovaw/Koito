import { describe, expect, it } from "vitest";

import { validateAccountUpdate, validateApiKeyLabel, validateLogin } from "./forms";

describe("validateLogin", () => {
  it("allows submitting only when both fields are present", () => {
    expect(validateLogin("admin", "secret")).toEqual({ submit: true });
  });

  it("requires both fields when only one is filled", () => {
    expect(validateLogin("admin", "")).toEqual({ submit: false, error: "username and password are required" });
    expect(validateLogin("", "secret")).toEqual({ submit: false, error: "username and password are required" });
  });

  it("does nothing when both fields are empty", () => {
    expect(validateLogin("", "")).toEqual({ submit: false });
  });
});

describe("validateAccountUpdate", () => {
  it("requires a confirmation only when a new password is entered", () => {
    expect(validateAccountUpdate("newpass", "")).toBe("confirm your new password before submitting");
    expect(validateAccountUpdate("newpass", "newpass")).toBeUndefined();
    expect(validateAccountUpdate("", "")).toBeUndefined();
    expect(validateAccountUpdate("", "ignored")).toBeUndefined();
  });
});

describe("validateApiKeyLabel", () => {
  it("requires a non-empty label", () => {
    expect(validateApiKeyLabel("")).toBe("a label must be provided");
    expect(validateApiKeyLabel("desktop")).toBeUndefined();
  });
});
