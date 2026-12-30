import { Notice, useTitle } from "./Notice";
import { strings } from "./strings";

export function NotFoundPage() {
  useTitle(strings.en.notFound);
  return <Notice title={strings.en.notFound} />;
}
