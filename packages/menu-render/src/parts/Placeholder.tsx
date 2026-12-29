// A plate outline where a dish has no photo; never a picture of food (D-52).
export function Placeholder() {
  return (
    <svg className="mr-placeholder" viewBox="0 0 100 100" aria-hidden="true" focusable="false">
      <circle cx="50" cy="50" r="34" />
      <circle cx="50" cy="50" r="22" />
    </svg>
  );
}
