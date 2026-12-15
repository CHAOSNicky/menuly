import { ResetCompleteScreen } from "./ResetCompleteScreen";
import { ResetRequestScreen } from "./ResetRequestScreen";
import { useHashToken } from "./useHashToken";

// /reset asks for a link; /reset#token=… (the emailed link) sets the password.
export function ResetRoute() {
  const token = useHashToken();
  return token === "" ? <ResetRequestScreen /> : <ResetCompleteScreen token={token} />;
}
