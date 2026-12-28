// The blossom branch of the header and the sprig of the wordmark, as drawn in the design.

const PETALS = [0, 72, 144, 216, 288];

function Flower({ place }: { place: string }) {
  return (
    <g transform={place}>
      <g fill="#f0aec6" stroke="#dd84a6" strokeWidth=".7">
        {PETALS.map((turn) => (
          <ellipse key={turn} cx="0" cy="-6" rx="4.6" ry="6.5" transform={`rotate(${turn})`} />
        ))}
      </g>
      <circle r="2.4" fill="#c94f74" />
    </g>
  );
}

const FLOWERS = [
  "translate(128 14) scale(1.15)",
  "translate(108 27) scale(.95) rotate(30)",
  "translate(86 19) scale(.8) rotate(-20)",
  "translate(92 45) scale(1.05) rotate(55)",
  "translate(69 53) scale(.9)",
  "translate(64 33) scale(.7) rotate(40)",
  "translate(51 71) scale(1) rotate(-35)",
  "translate(43 49) scale(.75)",
  "translate(35 89) scale(.85) rotate(25)",
  "translate(24 104) scale(.7)",
];

export function Branch({ className }: { className: string }) {
  return (
    <svg className={className} viewBox="0 0 140 112" aria-hidden="true" focusable="false">
      <path
        d="M142 2C110 18 88 34 62 58 46 73 34 88 26 104"
        fill="none"
        stroke="#74503c"
        strokeWidth="3.5"
        strokeLinecap="round"
      />
      <path
        d="M104 24C92 18 80 16 66 18M82 42C72 34 60 30 48 32M58 64C48 58 38 56 28 58"
        fill="none"
        stroke="#74503c"
        strokeWidth="2.2"
        strokeLinecap="round"
      />
      <ellipse cx="98" cy="34" rx="9" ry="4" fill="#7d9b6e" transform="rotate(-32 98 34)" />
      <ellipse cx="52" cy="58" rx="8" ry="3.6" fill="#7d9b6e" transform="rotate(24 52 58)" />
      {FLOWERS.map((place) => (
        <Flower key={place} place={place} />
      ))}
    </svg>
  );
}

export function Sprig() {
  return (
    <svg className="mr-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path d="M11 22v-9C6 13 3 10 3 6c5 0 8 2 8 6 0-5 3-9 10-9 0 6-3 10-8 10v9Z" />
    </svg>
  );
}
