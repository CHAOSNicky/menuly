import { say } from "../view";
import type { MenuProps } from "../types";

export default function Ember({ view, locale }: MenuProps) {
  const name = say(view.name, locale);
  return (
    <div className="mr-ember">
      <h1 lang={name.lang}>{name.text}</h1>
    </div>
  );
}
