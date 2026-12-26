import type { ClusterContext, Health, Severity } from "../api/types";

export function cn(...values: Array<string | false | null | undefined>): string {
  return values.filter(Boolean).join(" ");
}

export function readyPercent(context: ClusterContext): number {
  if (context.podsTotal === 0) return 100;
  return (context.podsReady / context.podsTotal) * 100;
}

export function plural(count: number, forms: [string, string, string]): string {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return forms[0];
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return forms[1];
  return forms[2];
}

export function healthLabel(health: Health): string {
  if (health === "healthy") return "в норме";
  if (health === "degraded") return "есть сигналы";
  return "деградация";
}

export function severityLabel(severity: Severity): string {
  return severity === "critical" ? "критично" : "внимание";
}

export function formatBytes(bytes: number): string {
  if (bytes === 0) return "0 B";
  if (bytes < 1024) return bytes + " B";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(bytes < 10240 ? 1 : 0) + " KB";
  return (bytes / (1024 * 1024)).toFixed(1) + " MB";
}

export function formatClock(timestamp: number): string {
  return new Date(timestamp).toLocaleTimeString("ru-RU", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

export function syncLabel(seconds: number): string {
  if (seconds <= 1) return "только что";
  if (seconds < 60) return seconds + " сек назад";
  return Math.floor(seconds / 60) + " мин назад";
}

export function areaLabel(area: string): string {
  switch (area) {
    case "network":
      return "Сеть";
    case "job":
      return "Job";
    case "node":
      return "Узел";
    default:
      return "Workload";
  }
}
