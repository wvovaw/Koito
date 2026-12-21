// D04: forms stay on local React state with these typed validators; react-hook-form/zod are intentionally not added.
export interface LoginValidation {
  submit: boolean;
  error?: string;
}

export function validateLogin(username: string, password: string): LoginValidation {
  if (username && password) {
    return { submit: true };
  }
  if (username || password) {
    return { submit: false, error: "username and password are required" };
  }
  return { submit: false };
}

export function validateAccountUpdate(password: string, confirmPassword: string): string | undefined {
  if (password !== "" && confirmPassword === "") {
    return "confirm your new password before submitting";
  }
  return undefined;
}

export function validateApiKeyLabel(label: string): string | undefined {
  if (label === "") {
    return "a label must be provided";
  }
  return undefined;
}
