import { useId } from "react";
import type { ClusterContext } from "../api/types";
import { readyPercent } from "../lib/format";

interface PulseGaugeProps {
  context: ClusterContext;
}

export function PulseGauge({ context }: PulseGaugeProps) {
  const gradientId = useId().replace(/:/g, "");
  const pct = readyPercent(context);
  const radius = 126;
  const circumference = 2 * Math.PI * radius;
  const dash = (pct / 100) * circumference;
  const isCritical = context.health === "critical";
  const ticks = Array.from({ length: 72 }, (_, index) => {
    const angle = (index * 5 - 90) * (Math.PI / 180);
    const major = index % 6 === 0;
    const inner = major ? 140 : 144;
    const outer = 151;
    return {
      x1: 160 + Math.cos(angle) * inner,
      y1: 160 + Math.sin(angle) * inner,
      x2: 160 + Math.cos(angle) * outer,
      y2: 160 + Math.sin(angle) * outer,
      major,
    };
  });
  const nodeDots = Array.from({ length: context.nodesTotal }, (_, index) => {
    const angle = (index * (360 / context.nodesTotal) - 90) * (Math.PI / 180);
    return {
      x: 160 + Math.cos(angle) * 96,
      y: 160 + Math.sin(angle) * 96,
      offline: index >= context.nodesReady,
      index,
    };
  });
  const displayPercent = pct >= 99.95 ? "100" : pct.toFixed(1);

  return (
    <div className={`pulse ${isCritical ? "pulse--critical" : ""}`}>
      <div className={`pulse__instrument pulse__instrument--${context.health}`}>
        <div className="pulse__sweep" aria-hidden="true" />
        <div className="pulse__aura" aria-hidden="true" />
        <svg
          className="pulse__svg"
          viewBox="0 0 320 320"
          role="img"
          aria-label={`${context.podsReady} из ${context.podsTotal} подов готовы, ${context.nodesReady} из ${context.nodesTotal} узлов в сети`}
        >
          <defs>
            <linearGradient id={gradientId} x1="0%" y1="0%" x2="100%" y2="100%">
              <stop offset="0%" stopColor="#55d7ff" />
              <stop offset="52%" stopColor="#5fd8cf" />
              <stop offset="100%" stopColor="#69efad" />
            </linearGradient>
            <filter id={`${gradientId}-glow`} x="-40%" y="-40%" width="180%" height="180%">
              <feGaussianBlur stdDeviation="3.2" result="blur" />
              <feMerge>
                <feMergeNode in="blur" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>
          <g className="pulse__ticks">
            {ticks.map((tick, index) => (
              <line
                key={index}
                x1={tick.x1}
                y1={tick.y1}
                x2={tick.x2}
                y2={tick.y2}
                stroke={tick.major ? "rgba(128, 220, 237, 0.38)" : "rgba(128, 220, 237, 0.16)"}
                strokeWidth={tick.major ? 1 : 0.75}
              />
            ))}
          </g>
          <circle cx="160" cy="160" r={radius} fill="none" stroke="rgba(105, 196, 216, 0.11)" strokeWidth="7" />
          <circle
            cx="160"
            cy="160"
            r={radius}
            fill="none"
            stroke={`url(#${gradientId})`}
            strokeWidth="7"
            strokeLinecap="round"
            strokeDasharray={`${dash} ${circumference - dash}`}
            transform="rotate(-90 160 160)"
            filter={`url(#${gradientId}-glow)`}
            className="pulse__progress"
          />
          <circle
            cx="160"
            cy="160"
            r="74"
            fill="none"
            stroke="rgba(121, 224, 215, 0.16)"
            strokeWidth="1"
            strokeDasharray="2 6"
          />
          <circle
            cx="160"
            cy="160"
            r="42"
            fill="none"
            stroke="rgba(121, 224, 215, 0.09)"
            strokeWidth="1"
          />
          <g className="pulse__nodes">
            {nodeDots.map((dot) => (
              <g key={dot.index}>
                <circle
                  cx={dot.x}
                  cy={dot.y}
                  r={dot.offline ? 4 : 3}
                  fill={dot.offline ? "#ffb45f" : "#68e6b5"}
                  opacity={dot.offline ? 0.95 : 0.82}
                  filter={`url(#${gradientId}-glow)`}
                />
                {dot.offline ? (
                  <circle
                    cx={dot.x}
                    cy={dot.y}
                    r="7.5"
                    fill="none"
                    stroke="rgba(255, 180, 95, 0.5)"
                    strokeWidth="1"
                  />
                ) : null}
              </g>
            ))}
          </g>
        </svg>
        <div className="pulse__center">
          <span className="pulse__value">
            {displayPercent}
            <small>%</small>
          </span>
          <span className="pulse__caption">подов готовы</span>
          <span className="pulse__sub">
            {context.podsReady} <i>/</i> {context.podsTotal}
          </span>
        </div>
      </div>
      <div className="pulse__legend">
        <span>
          <i className="legend-dot legend-dot--green" />
          {context.nodesReady} {pluralNodes(context.nodesReady)} в сети
        </span>
        {context.nodesTotal > context.nodesReady ? (
          <span>
            <i className="legend-dot legend-dot--amber" />
            {context.nodesTotal - context.nodesReady} не в сети
          </span>
        ) : (
          <span className="pulse__legend-quiet">узлы без давления</span>
        )}
      </div>
    </div>
  );
}

function pluralNodes(count: number): string {
  const mod10 = count % 10;
  const mod100 = count % 100;
  if (mod10 === 1 && mod100 !== 11) return "узел";
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return "узла";
  return "узлов";
}
