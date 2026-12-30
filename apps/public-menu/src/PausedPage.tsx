import { Notice, useTitle } from "./Notice";
import { strings } from "./strings";

export function PausedPage({ name }: { name: string }) {
  useTitle(name);
  return (
    <Notice title={name}>
      <p>{strings.en.paused}</p>
      <p>{strings.en.askStaff}</p>
    </Notice>
  );
}
