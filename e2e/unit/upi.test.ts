// @vitest-environment jsdom
// The UPI test page (doc 06 §1.2): a static page on the main site's host. It is
// tested here, outside static/site, which is published whole.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { beforeEach, describe, expect, it, vi } from "vitest";
import qrcode from "../../static/site/upi-test/qrcode.js";
import { STRINGS, buildUpiLink, qrMatrix, start } from "../../static/site/upi-test/upi.js";

const dir = join(import.meta.dirname, "../../static/site/upi-test");
const html = readFileSync(join(dir, "index.html"), "utf8");
const script = readFileSync(join(dir, "upi.js"), "utf8");

const link = "upi://pay?pa=name%40bank&pn=Test%20Caf%C3%A9&am=1.00&cu=INR&tn=Menuly%20test";

/** The element a selector names; the test fails when the page has none. */
function one<T extends Element = HTMLElement>(selector: string, root: ParentNode = document): T {
  const element = root.querySelector<T>(selector);
  if (!element) throw new Error(`no ${selector} on the page`);
  return element;
}

function input(id: string): HTMLInputElement {
  return one<HTMLInputElement>(`#${id}`);
}

function type(id: string, value: string): void {
  input(id).value = value;
  input(id).dispatchEvent(new Event("input", { bubbles: true }));
}

function text(selector: string): string {
  return (one(selector).textContent ?? "").trim();
}

function hidden(selector: string): boolean {
  return one(selector).hidden === true;
}

beforeEach(() => {
  const page = new DOMParser().parseFromString(html, "text/html");
  document.body.replaceChildren(...page.body.children);
  document.documentElement.lang = "en";
});

describe("buildUpiLink", () => {
  it("builds the link with the payee, name, amount, currency and test note", () => {
    expect(buildUpiLink({ id: "name@bank", name: "Test Café", amount: "1" })).toBe(link);
  });

  it("leaves the name out when there is none", () => {
    expect(buildUpiLink({ id: "name@bank", name: "  ", amount: "1" })).toBe(
      "upi://pay?pa=name%40bank&am=1.00&cu=INR&tn=Menuly%20test",
    );
  });

  it.each(["", "namebank", "na me@bank", "name@bank@bank", "@bank", "name@"])(
    "refuses the UPI ID %j",
    (id) => {
      expect(() => buildUpiLink({ id, name: "", amount: "1" })).toThrow("id");
    },
  );

  it.each(["", "0", "0.00", "-1", "100.01", "101", "1.234", "1e1", "abc"])(
    "refuses the amount %j",
    (amount) => {
      expect(() => buildUpiLink({ id: "name@bank", name: "", amount })).toThrow("amount");
    },
  );

  it.each([
    ["0.01", "0.01"],
    ["2.5", "2.50"],
    ["100", "100.00"],
  ])("writes the amount %s with two decimals", (amount, want) => {
    expect(buildUpiLink({ id: "name@bank", name: "", amount })).toContain(`&am=${want}&`);
  });
});

describe("the page", () => {
  it("starts with an empty UPI ID, ₹1 and nothing to pay with", () => {
    start(document);
    expect(input("upi-id").value).toBe("");
    expect(input("upi-amount").value).toBe("1");
    expect(hidden("#output")).toBe(true);
    expect(hidden("#id-error")).toBe(true);
  });

  it("gives the button, the QR code and the copy field the same link", () => {
    start(document);
    type("upi-id", " name@bank ");
    type("upi-name", "Test Café");

    expect(hidden("#output")).toBe(false);
    expect(one("#pay").getAttribute("href")).toBe(link);
    expect(input("upi-link").value).toBe(link);
    const svg = one<SVGElement>("#qr svg");
    const expected = qrcode(0, "M");
    expected.addData(link);
    expected.make();
    const size = expected.getModuleCount();
    expect(svg.getAttribute("viewBox")).toBe(`-4 -4 ${size + 8} ${size + 8}`);
    expect(one("path", svg).getAttribute("d")).toBe(qrMatrix(link).path);
    let dark = 0;
    for (let row = 0; row < size; row++)
      for (let col = 0; col < size; col++) if (expected.isDark(row, col)) dark++;
    expect(qrMatrix(link).path.match(/M/g)).toHaveLength(dark);
  });

  it("takes the link away again when a value is refused, and says why", () => {
    start(document);
    type("upi-id", "name@bank");
    type("upi-amount", "200");

    expect(hidden("#output")).toBe(true);
    expect(hidden("#amount-error")).toBe(false);
    expect(one("#pay").hasAttribute("href")).toBe(false);
    expect(input("upi-link").value).toBe("");

    type("upi-id", "name");
    expect(hidden("#id-error")).toBe(false);
  });

  it("says it is a test page and that a payment made with it is real, in the four languages", () => {
    start(document);
    expect(Object.keys(STRINGS)).toEqual(["en", "kn", "hi", "ta"]);
    const scripts = {
      kn: /\p{Script=Kannada}/u,
      hi: /\p{Script=Devanagari}/u,
      ta: /\p{Script=Tamil}/u,
    };
    for (const [lang, strings] of Object.entries(STRINGS)) {
      const select = one<HTMLSelectElement>("#language");
      select.value = lang;
      select.dispatchEvent(new Event("change"));

      expect(document.documentElement.lang).toBe(lang);
      expect(text("#warning")).toBe(strings.warning);
      expect(Object.keys(strings)).toEqual(Object.keys(STRINGS.en));
      for (const element of document.querySelectorAll<HTMLElement>("[data-text]")) {
        expect(element.textContent).toBe(strings[element.dataset.text as keyof typeof strings]);
      }
      if (lang !== "en") {
        for (const value of Object.values(strings)) {
          expect(value).toMatch(scripts[lang as keyof typeof scripts]);
        }
      }
    }
    expect(STRINGS.en.warning).toMatch(/test page/);
    expect(STRINGS.en.warning).toMatch(/real money/);
  });

  it("sends nothing anywhere", () => {
    const fetch = vi.spyOn(globalThis, "fetch");
    const open = vi.spyOn(XMLHttpRequest.prototype, "open");
    start(document);
    type("upi-id", "name@bank");
    const submit = new Event("submit", { cancelable: true });
    one("form").dispatchEvent(submit);

    expect(submit.defaultPrevented).toBe(true);
    expect(fetch).not.toHaveBeenCalled();
    expect(open).not.toHaveBeenCalled();
    expect(script).not.toMatch(
      /fetch\(|XMLHttpRequest|sendBeacon|WebSocket|localStorage|sessionStorage|cookie/,
    );
    expect(html).not.toMatch(/(src|href|action)\s*=\s*"(https?:)?\/\//);
  });

  it("is not indexed and may load only its own script and style", () => {
    expect(html).toContain('<meta name="robots" content="noindex" />');
    const style = /<style>([\s\S]*?)<\/style>/.exec(html)?.[1] ?? "";
    const hash = createHash("sha256").update(style, "utf8").digest("base64");
    expect(html).toContain(
      `content="default-src 'none'; script-src 'self'; style-src 'sha256-${hash}'; base-uri 'none'; form-action 'none'"`,
    );
  });
});
