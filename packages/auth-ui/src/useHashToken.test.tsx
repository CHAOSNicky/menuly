import { cleanup, render } from "@testing-library/react";
import { useLayoutEffect } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { useHashToken } from "./useHashToken";

afterEach(() => {
  cleanup();
  window.history.replaceState(null, "", "/");
});

describe("useHashToken", () => {
  it("removes the token from the address before the screen is painted", () => {
    window.history.replaceState(null, "", "/reset#token=CHANGE_ME_reset_token");
    // A parent's layout effect runs in the same commit, after its child's and before paint.
    const atCommit: string[] = [];
    function Screen() {
      return <p>{useHashToken()}</p>;
    }
    function Observer() {
      useLayoutEffect(() => {
        atCommit.push(window.location.hash);
      }, []);
      return <Screen />;
    }
    const { container } = render(<Observer />);
    expect(atCommit).toEqual([""]);
    expect(container.textContent).toBe("CHANGE_ME_reset_token");
  });
});
