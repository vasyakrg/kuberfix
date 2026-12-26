import { useId } from "react";
import type { CSSProperties } from "react";

interface SparklineProps {
  values: number[];
  secondary?: number[];
  height?: number;
  tone?: "green" | "blue";
  className?: string;
  label: string;
}

type Point = { x: number; y: number };

function smoothPath(points: Point[]): string {
  if (points.length === 0) return "";
  if (points.length === 1) return `M ${points[0].x} ${points[0].y}`;
  let d = `M ${points[0].x.toFixed(2)} ${points[0].y.toFixed(2)}`;
  for (let i = 0; i < points.length - 1; i += 1) {
    const p0 = points[i - 1] ?? points[i];
    const p1 = points[i];
    const p2 = points[i + 1];
    const p3 = points[i + 2] ?? p2;
    const cp1x = p1.x + (p2.x - p0.x) / 6;
    const cp1y = p1.y + (p2.y - p0.y) / 6;
    const cp2x = p2.x - (p3.x - p1.x) / 6;
    const cp2y = p2.y - (p3.y - p1.y) / 6;
    d += ` C ${cp1x.toFixed(2)} ${cp1y.toFixed(2)}, ${cp2x.toFixed(2)} ${cp2y.toFixed(2)}, ${p2.x.toFixed(2)} ${p2.y.toFixed(2)}`;
  }
  return d;
}

export function Sparkline({
  values,
  secondary,
  height = 156,
  tone = "green",
  className,
  label,
}: SparklineProps) {
  const gradientId = useId().replace(/:/g, "");
  const width = 640;
  const top = 16;
  const bottom = 18;
  const left = 6;
  const right = 12;
  const chartBottom = 190 - bottom;
  const chartTop = top;
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = Math.max(max - min, 1);
  const points: Point[] = values.map((value, index) => ({
    x: left + (index / Math.max(values.length - 1, 1)) * (width - left - right),
    y: chartBottom - ((value - min) / range) * (chartBottom - chartTop),
  }));
  const line = smoothPath(points);
  const area = `${line} L ${points[points.length - 1].x.toFixed(2)} ${chartBottom} L ${points[0].x.toFixed(2)} ${chartBottom} Z`;
  const lastPoint = points[points.length - 1];
  const secondaryMax = secondary ? Math.max(...secondary, 1) : 1;
  const secondaryPoints = secondary
    ? secondary.map((value, index) => ({
        x: left + (index / Math.max(secondary.length - 1, 1)) * (width - left - right),
        value,
      }))
    : [];

  const style: CSSProperties = { height };

  return (
    <div className={`spark ${className ?? ""}`}>
      <svg
        viewBox="0 0 640 190"
        preserveAspectRatio="none"
        style={style}
        role="img"
        aria-label={label}
      >
        <defs>
          <linearGradient id={`${gradientId}-area`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={tone === "blue" ? "#5e9dff" : "#64e2b1"} stopOpacity="0.28" />
            <stop offset="48%" stopColor={tone === "blue" ? "#5e9dff" : "#5ed8c8"} stopOpacity="0.09" />
            <stop offset="100%" stopColor={tone === "blue" ? "#5e9dff" : "#5ed8c8"} stopOpacity="0" />
          </linearGradient>
          <linearGradient id={`${gradientId}-line`} x1="0" y1="0" x2="1" y2="0">
            <stop offset="0%" stopColor={tone === "blue" ? "#5a8cff" : "#5bd1ff"} />
            <stop offset="100%" stopColor={tone === "blue" ? "#66d8ff" : "#6bf2b2"} />
          </linearGradient>
        </defs>
        {[0.25, 0.5, 0.75, 1].map((fraction) => (
          <line
            key={fraction}
            x1={left}
            x2={width - right}
            y1={chartTop + (chartBottom - chartTop) * fraction}
            y2={chartTop + (chartBottom - chartTop) * fraction}
            stroke="rgba(123, 197, 208, 0.11)"
            strokeDasharray="2 7"
            vectorEffect="non-scaling-stroke"
          />
        ))}
        <line
          x1={left}
          x2={width - right}
          y1={chartBottom}
          y2={chartBottom}
          stroke="rgba(123, 197, 208, 0.2)"
          vectorEffect="non-scaling-stroke"
        />
        <path d={area} fill={`url(#${gradientId}-area)`} />
        <path
          d={line}
          fill="none"
          stroke={`url(#${gradientId}-line)`}
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
          vectorEffect="non-scaling-stroke"
          className="spark__line"
        />
        {secondaryPoints.map((point) =>
          point.value > 0 ? (
            <line
              key={point.x}
              x1={point.x}
              x2={point.x}
              y1={chartBottom}
              y2={chartBottom - 8 - (point.value / secondaryMax) * 22}
              stroke="#ffb45f"
              strokeWidth="2"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
              opacity="0.8"
            />
          ) : null,
        )}
        <line
          x1={lastPoint.x}
          x2={lastPoint.x}
          y1={chartTop}
          y2={chartBottom}
          stroke="rgba(112, 226, 203, 0.2)"
          strokeDasharray="2 5"
          vectorEffect="non-scaling-stroke"
        />
        <circle
          cx={lastPoint.x}
          cy={lastPoint.y}
          r="4.2"
          fill={tone === "blue" ? "#65b4ff" : "#72edba"}
          className="spark__dot"
        />
      </svg>
    </div>
  );
}
