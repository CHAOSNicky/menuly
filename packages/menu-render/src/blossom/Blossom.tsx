import { say } from "../view";
import type { MenuProps } from "../types";

export default function Blossom({ view, locale }: MenuProps) {
  const name = say(view.name, locale);
  return (
    <div className="mr-blossom">
      <h1 lang={name.lang}>{name.text}</h1>
    </div>
  );
}
