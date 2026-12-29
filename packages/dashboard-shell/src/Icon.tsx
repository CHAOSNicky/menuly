// The sidebar's line pictures, drawn in the text's colour. They say nothing the label does
// not, so they are hidden from screen readers.
const PATHS = {
  home: "M4 11.5 12 5l8 6.5M6 10.5V19h4v-5h4v5h4v-8.5",
  orders: "M4 17h16M5.5 17a6.5 6.5 0 0 1 13 0M12 10.5V8M10 8h4M3 20h18",
  menu: "M6 4h12v16H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zm-2 14a2 2 0 0 1 2-2h12M9 8h6",
  tables: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2v2h-2zM18 18h2v2h-2zM18 14h2M14 20h2",
  restaurants: "M4 10h16l-1.5-5h-13zM6 10v9h12v-9M10 19v-5h4v5",
  reviews: "M5 4h14v16H5zM8.5 12l2.5 2.5 4.5-5",
  words: "M4 6h9M8.5 4v2M6 6c.6 4 3 6.5 6 8M11 6c-.6 4-3 6.5-6 8M12.5 20l4-9 4 9M14 17h5",
  team: "M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zm-5.5 8c0-3 2.5-5 5.5-5s5.5 2 5.5 5M16 5.5a3 3 0 0 1 0 5.5M17 14c2 .5 3.500 2.300 3.500 5",
  bars: "M4 7h16M4 12h16M4 17h16",
} as const;

export type IconName = keyof typeof PATHS;

export function Icon({ name }: { name: IconName }) {
  return (
    <svg
      className="shell-icon"
      viewBox="0 0 24 24"
      width="20"
      height="20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d={PATHS[name]} />
    </svg>
  );
}
