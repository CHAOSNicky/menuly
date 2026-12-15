import { useState } from "react";
import { ResetCompleteScreen } from "./ResetCompleteScreen";
import { ResetRequestScreen } from "./ResetRequestScreen";
import { useHashToken } from "./useHashToken";

// /reset asks for a link; /reset#token=… (the emailed link) sets the password.
// "Ask for a new link" drops the dead token: the path stays /reset, so the route
// would otherwise keep showing the set-password screen.
export function ResetRoute() {
  const hashToken = useHashToken();
  // The dropped token, so that a new link (another token) shows the form again.
  const [dropped, setDropped] = useState("");
  return hashToken === "" || dropped === hashToken ? (
    <ResetRequestScreen />
  ) : (
    <ResetCompleteScreen token={hashToken} onRequestNew={() => setDropped(hashToken)} />
  );
}
