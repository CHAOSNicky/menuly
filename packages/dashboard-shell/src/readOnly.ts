import { createContext, useContext } from "react";

// True on the screens of a restaurant whose dashboard is read-only (D-04, D-31): they offer
// no change the server would refuse. The server checks every request.
export const ReadOnlyContext = createContext(false);

export function useReadOnly(): boolean {
  return useContext(ReadOnlyContext);
}
