export function reloadPage(location: Pick<Location, "reload"> = window.location): void {
  location.reload();
}
