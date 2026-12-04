import React from "react";
import { colors } from "../theme";

// Simple line icons for the feature cards. Drawn in SVG, no external icon set.
const base = (size: number) => ({ width: size, height: size, viewBox: "0 0 48 48", fill: "none" as const });

export const RatingIcon: React.FC<{ size?: number }> = ({ size = 96 }) => (
  <svg {...base(size)} aria-hidden>
    {/* five bars, one per rating label, rising in height */}
    {[0, 1, 2, 3, 4].map((i) => (
      <rect
        key={i}
        x={6 + i * 8.4}
        y={40 - (i + 1) * 6}
        width={6}
        height={(i + 1) * 6}
        rx={2}
        fill={i >= 3 ? colors.primary : colors.border}
      />
    ))}
  </svg>
);

export const OfflineIcon: React.FC<{ size?: number }> = ({ size = 96 }) => (
  <svg {...base(size)} aria-hidden>
    {/* tray with a downward arrow: a saved copy kept on the device */}
    <path d="M8 28 L8 38 Q8 40 10 40 L38 40 Q40 40 40 38 L40 28" stroke={colors.primary} strokeWidth={3.5} strokeLinecap="round" strokeLinejoin="round" />
    <path d="M24 6 L24 30" stroke={colors.primary} strokeWidth={3.5} strokeLinecap="round" />
    <path d="M15 22 L24 31 L33 22" stroke={colors.primary} strokeWidth={3.5} strokeLinecap="round" strokeLinejoin="round" />
  </svg>
);

export const BellIcon: React.FC<{ size?: number }> = ({ size = 96 }) => (
  <svg {...base(size)} aria-hidden>
    {/* bell: one alert */}
    <path d="M12 34 L12 22 Q12 10 24 10 Q36 10 36 22 L36 34 L40 37 L8 37 Z" stroke={colors.primary} strokeWidth={3.5} strokeLinejoin="round" fill="none" />
    <path d="M20 41 Q24 45 28 41" stroke={colors.primary} strokeWidth={3.5} strokeLinecap="round" fill="none" />
  </svg>
);

export const PinIcon: React.FC<{ size?: number }> = ({ size = 96 }) => (
  <svg {...base(size)} aria-hidden>
    <path d="M24 44 Q10 28 10 19 A14 14 0 0 1 38 19 Q38 28 24 44 Z" stroke={colors.primary} strokeWidth={3.5} fill="none" strokeLinejoin="round" />
    <circle cx={24} cy={19} r={5} fill={colors.primary} />
  </svg>
);
