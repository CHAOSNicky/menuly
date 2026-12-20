import { describe, expect, it } from "vitest";
import { returnPathOf, safeReturnPath } from "./returnPath";

const deep = "/r/00000000-0000-0000-0000-0000000000aa/reviews/42";

describe("safeReturnPath", () => {
  it.each<[string, unknown, string | null]>([
    // Kept: same-app paths, with their search and hash.
    ["a deep path", deep, deep],
    ["a deep path with search and hash", `${deep}?tab=notes#reply`, `${deep}?tab=notes#reply`],
    ["the home page", "/", "/"],
    ["a path that only starts like an auth path", "/login-help", "/login-help"],
    ["an auth path name below another path", "/r/x/login", "/r/x/login"],
    ["a path with dot segments that stays in the app", "/a/./b/../c", "/a/c"],
    ["a doubled slash inside a path", "/a//x", "/a//x"],
    ["a division slash", "/\u2215x", "/%E2%88%95x"],
    // Not an address of this app.
    ["a protocol-relative address", "//evil.example", null],
    ["a backslash address", "/\\evil.example", null],
    ["a backslash inside a path", "/r/a\\b", null],
    ["an absolute address", "https://evil.example", null],
    ["a script address", "javascript:x", null],
    ["a full-width slash", "\uff0fx", null],
    ["leading whitespace", " /x", null],
    ["a leading tab", "\t/x", null],
    ["a control character", "/r/abc\u0000/reviews", null],
    ["a line break", "/r/abc\n/reviews", null],
    ["a C1 control character", "/r/abc\u0085", null],
    ["an empty string", "", null],
    ["a relative path", "r/abc", null],
    ["a non-text value", 42, null],
    ["nothing", undefined, null],
    // Normalisation must not make them one.
    ["a dot segment before a doubled slash", "/.//evil.example", null],
    ["a parent segment before a doubled slash", "/x/..//evil.example", null],
    ["a doubled slash before an auth path", "/.//login", null],
    ["an encoded slash first", "/%2F/x", null],
    ["an encoded backslash first", "/%5Cevil.example", null],
    // The auth paths themselves, however they are written.
    ["the login path", "/login", null],
    ["the login path with a query", "/login?x=1", null],
    ["the login path with a hash", "/login#x", null],
    ["the login path with a slash", "/login/", null],
    ["the login path with slashes", "/login//", null],
    ["the login path after a dot segment", "/./login", null],
    ["the login path after a parent segment", "/x/../login", null],
    ["the login path after an encoded dot", "/%2e/login", null],
    ["the login path after an encoded double dot", "/.%2e/login", null],
    ["the login path after doubled slashes", "/.//login/", null],
    ["the code path", "/totp", null],
    ["the code path with a slash", "/totp/", null],
    ["the enrolment path", "/totp/enrol", null],
    ["the enrolment path with a slash", "/totp/enrol/", null],
    ["the reset path", "/reset", null],
    ["the reset path with a query", "/reset?x=1", null],
    ["the invitation path", "/invite", null],
    ["the invitation path with a hash", "/invite#token", null],
  ])("%s", (_name, value, expected) => {
    expect(safeReturnPath(value)).toBe(expected);
  });

  it("limits the length to 2048 characters", () => {
    expect(safeReturnPath(`/${"a".repeat(2047)}`)).toBe(`/${"a".repeat(2047)}`);
    expect(safeReturnPath(`/${"a".repeat(2048)}`)).toBeNull();
  });
});

describe("returnPathOf", () => {
  it("reads only the returnTo of an object, and checks it", () => {
    expect(returnPathOf({ returnTo: deep })).toBe(deep);
    expect(returnPathOf({ returnTo: "/.//login" })).toBeNull();
    expect(returnPathOf({ other: deep })).toBeNull();
    expect(returnPathOf(null)).toBeNull();
    expect(returnPathOf(deep)).toBeNull();
  });
});
