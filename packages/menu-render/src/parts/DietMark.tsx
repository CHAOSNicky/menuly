import { say } from "../view";
import type { DishView, Locale, MenuView } from "../types";

// The square mark of a confirmed diet class, with its word for those who cannot see it.
// `silent`: the word is written beside it.
export function DietMark({
  diet,
  words,
  locale,
  silent = false,
}: {
  diet: DishView["diet"];
  words: MenuView["words"];
  locale: Locale;
  silent?: boolean;
}) {
  const word = diet ? words.diet[diet] : undefined;
  if (!diet || !word) return null;
  const { text, lang } = say(word, locale);
  return (
    <span className={`mr-mark mr-mark-${diet}`}>
      <i aria-hidden="true" />
      {silent ? null : (
        <span className="mr-sr" lang={lang}>
          {text}
        </span>
      )}
    </span>
  );
}
