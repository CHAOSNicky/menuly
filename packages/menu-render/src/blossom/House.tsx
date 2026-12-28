// The glass lines and the golden outline of the house's gable, drawn over its picture.
const PANES = [9, 20.7, 32.4, 44.1, 55.9, 67.6, 79.3, 91];
// The top of the glass at x: the gable rises from 32 at the walls to 7 in the middle.
const top = (x: number) => 7 + (Math.abs(x - 50) / 41) * 25;

const GABLE = [
  { stroke: "rgba(255, 176, 64, 0.6)", width: 11 },
  { stroke: "#ffc46b", width: 4.5 },
  { stroke: "#fff3d0", width: 2 },
];

export function HouseLines() {
  return (
    <svg
      className="mr-house-lines"
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden="true"
      focusable="false"
    >
      <g stroke="rgba(255, 255, 255, 0.38)" strokeWidth="1.2">
        {PANES.map((x) => (
          <line key={x} x1={x} y1={top(x)} x2={x} y2="100" vectorEffect="non-scaling-stroke" />
        ))}
      </g>
      <line
        x1="9"
        y1="32"
        x2="91"
        y2="32"
        stroke="rgba(255, 255, 255, 0.65)"
        strokeWidth="2.2"
        vectorEffect="non-scaling-stroke"
      />
      {GABLE.map((line) => (
        <polyline
          key={line.width}
          points="9,32 50,7 91,32"
          fill="none"
          stroke={line.stroke}
          strokeWidth={line.width}
          strokeLinejoin="round"
          vectorEffect="non-scaling-stroke"
        />
      ))}
    </svg>
  );
}
