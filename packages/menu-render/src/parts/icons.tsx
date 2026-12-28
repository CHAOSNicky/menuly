// Drawn here: symbol fonts and emoji differ from one phone to the next.
const icon = (path: string) =>
  function Icon() {
    return (
      <svg className="mr-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
        <path d={path} />
      </svg>
    );
  };

export const Flame = icon(
  "M12 2c1 4-4 6-4 10a4 4 0 0 0 4 4 2 2 0 0 1-1-3c0-2 2-3 2-3 0 3 4 4 4 8a5 5 0 0 1-5 4 7 7 0 0 1-7-7c0-6 6-8 7-13Z",
);
export const Star = icon("m12 3 2.7 5.6 6.1.8-4.5 4.2 1.1 6-5.4-2.9-5.4 2.9 1.1-6L3.2 9.4l6.1-.8Z");
export const Left = icon("M15 5 8 12l7 7 1.5-1.5L11 12l5.5-5.5Z");
export const Right = icon("m9 5 7 7-7 7-1.5-1.5L13 12 7.5 6.500Z");
export const Pause = icon("M7 5h3.500v14H7Zm6.500 0H17v14h-3.500Z");
export const Play = icon("M8 5v14l11-7Z");

// Menuly's mark: the M in the text's colour, the corners and dot in the brand's.
export function MenulyMark() {
  return (
    <svg className="mr-menuly-mark" viewBox="0 0 64 64" aria-hidden="true" focusable="false">
      <path
        d="M6 20V10a4 4 0 0 1 4-4h10M44 6h10a4 4 0 0 1 4 4v10M58 44v10a4 4 0 0 1-4 4H44M20 58H10a4 4 0 0 1-4-4V44"
        stroke="#12b76a"
        strokeWidth="4.5"
      />
      <path d="M17 46V20l15 13 15-13v26" stroke="currentColor" strokeWidth="7" />
      <circle cx="47" cy="46" r="4.6" fill="#ff7a1a" />
    </svg>
  );
}
