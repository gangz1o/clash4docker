import { useId } from 'react';

interface BrandLogoProps {
  size?: number;
  className?: string;
  decorative?: boolean;
}

export function BrandLogo({ size = 40, className = '', decorative = false }: BrandLogoProps) {
  const uid = useId().replace(/:/g, '');
  const bgId = `glash-bg-${uid}`;
  const bloomId = `glash-bloom-${uid}`;
  const shadowId = `glash-shadow-${uid}`;

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 64 64"
      width={size}
      height={size}
      fill="none"
      className={className}
      aria-hidden={decorative ? true : undefined}
      role={decorative ? undefined : 'img'}
      aria-label={decorative ? undefined : 'glash'}
    >
      <defs>
        <linearGradient id={bgId} x1="4" y1="2" x2="60" y2="62" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#ff994d" />
          <stop offset="48%" stopColor="#ff5e82" />
          <stop offset="100%" stopColor="#df3979" />
        </linearGradient>
        <radialGradient id={bloomId} cx="15%" cy="10%" r="68%">
          <stop offset="0%" stopColor="#ffffff" stopOpacity="0.42" />
          <stop offset="38%" stopColor="#fff4ef" stopOpacity="0.14" />
          <stop offset="100%" stopColor="#ffffff" stopOpacity="0" />
        </radialGradient>
        <filter id={shadowId} x="-15%" y="-15%" width="130%" height="135%">
          <feDropShadow dx="0" dy="1.2" stdDeviation="1.2" floodColor="#9f1239" floodOpacity="0.22" />
        </filter>
      </defs>

      <path
        d="M18,0 H46 C57.2,0 64,6.8 64,18 V46 C64,57.2 57.2,64 46,64 H18 C6.8,64 0,57.2 0,46 V18 C0,6.8 6.8,0 18,0 Z"
        fill={`url(#${bgId})`}
      />
      <path
        d="M18,0 H46 C57.2,0 64,6.8 64,18 V46 C64,57.2 57.2,64 46,64 H18 C6.8,64 0,57.2 0,46 V18 C0,6.8 6.8,0 18,0 Z"
        fill={`url(#${bloomId})`}
      />
      <path
        d="M18,0.8 H46 C56.7,0.8 63.2,7.3 63.2,18 V46 C63.2,56.7 56.7,63.2 46,63.2 H18 C7.3,63.2 0.8,56.7 0.8,46 V18 C0.8,7.3 7.3,0.8 18,0.8 Z"
        stroke="#ffffff"
        strokeOpacity="0.30"
        strokeWidth="1.2"
      />

      <g filter={`url(#${shadowId})`}>
        <path
          d="M 47.0,22.8 L 45.2,13.8 L 37.6,19.4 Q 32,18.0 26.4,19.4 L 18.8,13.8 L 16.8,23.6 C 14.2,29.6 14.5,38.2 18.5,43.8 C 22.0,48.6 26.8,50.8 32.5,50.8 C 41.6,50.8 48.2,44.8 48.6,36.6 L 35.6,36.6"
          stroke="#ffffff"
          strokeWidth="5.6"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
        <rect x="23.5" y="25.8" width="4.4" height="5.4" rx="2.2" fill="#fff2eb" />
        <rect x="36.1" y="25.8" width="4.4" height="5.4" rx="2.2" fill="#fff2eb" />
      </g>
    </svg>
  );
}
