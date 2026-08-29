export function naokifileStatusLabel(status: string | undefined): string {
  switch ((status ?? "UNCONFIGURED").toUpperCase()) {
    case "EVALUATING":
      return "Configuring NAOKIFILE…";
    case "RUNNABLE":
      return "NAOKIFILE ready";
    case "FAILED":
      return "NAOKIFILE failed";
    case "DISABLED":
      return "NAOKIFILE disabled";
    default:
      return "NAOKIFILE pending";
  }
}

export function naokifileStatusPending(status: string | undefined): boolean {
  const normalized = (status ?? "UNCONFIGURED").toUpperCase();
  return normalized === "UNCONFIGURED" || normalized === "EVALUATING";
}
