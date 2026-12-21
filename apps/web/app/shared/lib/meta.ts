import { isRouteErrorResponse, type MetaDescriptor } from "react-router";

export function pageMeta(title: string, description = title, error?: unknown): MetaDescriptor[] {
  if (error) {
    const message = isRouteErrorResponse(error) ? (error.status === 404 ? "404" : "Error") : "Oops!";
    return [{ title: `${message} - Koito` }];
  }

  return [{ title }, { property: "og:title", content: title }, { name: "description", content: description }];
}
