import type { ReactNode } from "react";

export function DeskHeading({
  title,
  description,
  children,
}: {
  title: ReactNode;
  description: string;
  children?: ReactNode;
}) {
  return (
    <div className="desk-welcome desk-heading">
      <Landscape />
      <div>
        <h1>{title}</h1>
        <small>{description}</small>
      </div>
      {children}
    </div>
  );
}

export function Landscape() {
  return (
    <svg
      className="landscape"
      aria-hidden="true"
      viewBox="0 0 760 140"
      preserveAspectRatio="xMaxYMid slice"
    >
      <circle cx="531" cy="50" r="28" fill="#f4b56c" />
      <path
        opacity=".14"
        d="M0 124 145 96 187 100 303 63 344 66 391 52 475 85 568 62 626 74 760 34V140H0Z"
      />
      <path
        opacity=".22"
        d="M0 134 247 107 319 87 342 90 417 71 466 65 529 87 609 57 636 54 701 25 760 48V140H0Z"
      />
      <path
        opacity=".37"
        d="M123 140 284 99 344 102 406 87 440 88 554 110 649 65 678 67 725 51 760 49V140Z"
      />
      <path
        opacity=".57"
        d="M270 140 Q398 86 467 102 T594 104 L685 81 724 74 760 56V140Z"
      />
      <path d="M426 140 Q554 112 601 115 L658 107 711 89 760 83V140Z" />
      <g
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
        fill="none"
        opacity=".7"
      >
        <path d="M387 34q6 -1 10 4 2 -6 9 -7M417 23q5 0 7 3 2 -5 7 -5M434 40q4 0 6 3 2 -4 6 -5" />
      </g>
    </svg>
  );
}
