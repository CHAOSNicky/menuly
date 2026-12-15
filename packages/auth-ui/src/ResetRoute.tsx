import { useState } from "react";
import { ResetCompleteScreen } from "./ResetCompleteScreen";
import { ResetRequestScreen } from "./ResetRequestScreen";
import { useHashToken } from "./useHashToken";

// /reset asks for a link; /reset#token=… (the emailed link) sets the password.
// "Ask for a new link" drops the dead token: the path stays /reset, so the route
// would otherwise keep showing the set-password screen.
export function ResetRoute() {
  const hashToken = useHashToken();
  const [dropped, setDropped] = useState(false);
  return hashToken === "" || dropped ? (
    <ResetRequestScreen />
  ) : (
    <ResetCompleteScreen token={hashToken} onRequestNew={() => setDropped(true)} />
  );
}
