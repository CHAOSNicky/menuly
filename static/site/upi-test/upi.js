// The UPI test page (doc 06 §1.2). It builds a upi:// link from what is typed
// and shows it as a button, a QR code and text. It sends and saves nothing.
import qrcode from "./qrcode.js";

/** The page's text in the four languages (D-139). */
export const STRINGS = {
  en: {
    title: "UPI test",
    warning:
      "This is a test page. A payment made with it is real: real money leaves your account. Pay only ₹1.",
    language: "Language",
    id: "UPI ID",
    name: "Name to show",
    amount: "Amount (₹)",
    idError: "Enter a UPI ID like name@bank, without spaces.",
    amountError: "Enter an amount above ₹0 and at most ₹100.",
    pay: "Pay with UPI",
    qr: "Or scan this code with another phone",
    link: "Or copy this link",
    copy: "Copy",
    copied: "Copied",
  },
  kn: {
    title: "UPI ಪರೀಕ್ಷೆ",
    warning:
      "ಇದು ಪರೀಕ್ಷಾ ಪುಟ. ಇದರಿಂದ ಮಾಡಿದ ಪಾವತಿ ನಿಜವಾದದ್ದು: ನಿಮ್ಮ ಖಾತೆಯಿಂದ ನಿಜವಾದ ಹಣ ಹೋಗುತ್ತದೆ. ₹1 ಮಾತ್ರ ಪಾವತಿಸಿ.",
    language: "ಭಾಷೆ",
    id: "UPI ಐಡಿ",
    name: "ತೋರಿಸಬೇಕಾದ ಹೆಸರು",
    amount: "ಮೊತ್ತ (₹)",
    idError: "name@bank ರೀತಿಯ UPI ಐಡಿಯನ್ನು ಖಾಲಿ ಜಾಗವಿಲ್ಲದೆ ನಮೂದಿಸಿ.",
    amountError: "₹0 ಕ್ಕಿಂತ ಹೆಚ್ಚು ಮತ್ತು ಗರಿಷ್ಠ ₹100 ಮೊತ್ತವನ್ನು ನಮೂದಿಸಿ.",
    pay: "UPI ಮೂಲಕ ಪಾವತಿಸಿ",
    qr: "ಅಥವಾ ಇನ್ನೊಂದು ಫೋನ್‌ನಿಂದ ಈ ಕೋಡ್ ಸ್ಕ್ಯಾನ್ ಮಾಡಿ",
    link: "ಅಥವಾ ಈ ಲಿಂಕ್ ನಕಲಿಸಿ",
    copy: "ನಕಲಿಸಿ",
    copied: "ನಕಲಿಸಲಾಗಿದೆ",
  },
  hi: {
    title: "UPI परीक्षण",
    warning: "यह एक परीक्षण पेज है। इससे किया गया भुगतान असली है: आपके खाते से असली पैसे जाते हैं। सिर्फ़ ₹1 भेजें।",
    language: "भाषा",
    id: "UPI आईडी",
    name: "दिखाने के लिए नाम",
    amount: "राशि (₹)",
    idError: "name@bank जैसी UPI आईडी बिना खाली जगह के लिखें।",
    amountError: "₹0 से अधिक और ज़्यादा से ज़्यादा ₹100 की राशि लिखें।",
    pay: "UPI से भुगतान करें",
    qr: "या दूसरे फ़ोन से यह कोड स्कैन करें",
    link: "या यह लिंक कॉपी करें",
    copy: "कॉपी करें",
    copied: "कॉपी हो गया",
  },
  ta: {
    title: "UPI சோதனை",
    warning:
      "இது ஒரு சோதனைப் பக்கம். இதன் மூலம் செய்யும் பணம் செலுத்தல் உண்மையானது: உங்கள் கணக்கிலிருந்து உண்மையான பணம் செல்லும். ₹1 மட்டும் செலுத்துங்கள்.",
    language: "மொழி",
    id: "UPI ஐடி",
    name: "காட்ட வேண்டிய பெயர்",
    amount: "தொகை (₹)",
    idError: "name@bank போன்ற UPI ஐடியை இடைவெளி இல்லாமல் உள்ளிடுங்கள்.",
    amountError: "₹0-க்கு மேல், அதிகபட்சம் ₹100 தொகையை உள்ளிடுங்கள்.",
    pay: "UPI மூலம் செலுத்துங்கள்",
    qr: "அல்லது வேறொரு தொலைபேசியில் இந்தக் குறியீட்டை ஸ்கேன் செய்யுங்கள்",
    link: "அல்லது இந்த இணைப்பை நகலெடுங்கள்",
    copy: "நகலெடு",
    copied: "நகலெடுக்கப்பட்டது",
  },
};

const UPI_ID = /^[^\s@]+@[^\s@]+$/;
const AMOUNT = /^\d+(\.\d{1,2})?$/;
const MAX_AMOUNT = 100;

function validAmount(amount) {
  return AMOUNT.test(amount) && Number(amount) > 0 && Number(amount) <= MAX_AMOUNT;
}

/**
 * The link a UPI app opens. Throws Error("id") or Error("amount").
 * @param {{ id: string, name: string, amount: string }} values
 * @returns {string}
 */
export function buildUpiLink({ id, name, amount }) {
  if (!UPI_ID.test(id)) throw new Error("id");
  if (!validAmount(amount)) throw new Error("amount");
  const params = [["pa", id]];
  if (name.trim()) params.push(["pn", name.trim()]);
  params.push(["am", Number(amount).toFixed(2)], ["cu", "INR"], ["tn", "Menuly test"]);
  return `upi://pay?${params.map(([k, v]) => `${k}=${encodeURIComponent(v)}`).join("&")}`;
}

/**
 * The QR code of a text: its width in modules and an SVG path of the dark ones.
 * @param {string} value
 * @returns {{ size: number, path: string }}
 */
export function qrMatrix(value) {
  const code = qrcode(0, "M");
  code.addData(value);
  code.make();
  const size = code.getModuleCount();
  let path = "";
  for (let row = 0; row < size; row++) {
    for (let col = 0; col < size; col++) {
      if (code.isDark(row, col)) path += `M${col} ${row}h1v1h-1z`;
    }
  }
  return { size, path };
}

function qrImage(doc, value) {
  const svgNs = "http://www.w3.org/2000/svg";
  const { size, path } = qrMatrix(value);
  const svg = doc.createElementNS(svgNs, "svg");
  // A quiet zone of four modules around the code, which scanners need.
  svg.setAttribute("viewBox", `-4 -4 ${size + 8} ${size + 8}`);
  svg.setAttribute("shape-rendering", "crispEdges");
  svg.setAttribute("role", "img");
  svg.setAttribute("aria-label", "QR");
  const background = doc.createElementNS(svgNs, "rect");
  for (const [name, v] of [
    ["x", "-4"],
    ["y", "-4"],
    ["width", `${size + 8}`],
    ["height", `${size + 8}`],
    ["fill", "#fff"],
  ]) {
    background.setAttribute(name, v);
  }
  const modules = doc.createElementNS(svgNs, "path");
  modules.setAttribute("d", path);
  modules.setAttribute("fill", "#000");
  svg.append(background, modules);
  return svg;
}

/** Connects the page's form to its output. */
export function start(doc) {
  const el = (id) => doc.getElementById(id);
  const fields = { id: el("upi-id"), name: el("upi-name"), amount: el("upi-amount") };
  let strings = STRINGS.en;

  const showError = (field, error, shown) => {
    el(error).hidden = !shown;
    field.setAttribute("aria-invalid", String(shown));
  };

  const update = () => {
    const values = {
      id: fields.id.value.trim(),
      name: fields.name.value,
      amount: fields.amount.value.trim(),
    };
    showError(fields.id, "id-error", values.id !== "" && !UPI_ID.test(values.id));
    showError(fields.amount, "amount-error", !validAmount(values.amount));
    let link = "";
    if (UPI_ID.test(values.id) && validAmount(values.amount)) link = buildUpiLink(values);

    el("output").hidden = link === "";
    if (link) {
      el("pay").setAttribute("href", link);
      el("qr").replaceChildren(qrImage(doc, link));
    } else {
      el("pay").removeAttribute("href");
      el("qr").replaceChildren();
    }
    el("upi-link").value = link;
    el("copy").textContent = strings.copy;
  };

  const translate = (lang) => {
    strings = STRINGS[lang];
    doc.documentElement.lang = lang;
    doc.title = strings.title;
    for (const element of doc.querySelectorAll("[data-text]")) {
      element.textContent = strings[element.dataset.text];
    }
  };

  const form = doc.querySelector("form");
  form.addEventListener("submit", (event) => event.preventDefault());
  form.addEventListener("input", update);
  el("language").addEventListener("change", (event) => translate(event.target.value));
  el("copy").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(el("upi-link").value);
      el("copy").textContent = strings.copied;
    } catch {
      // No clipboard here: select the text, so it can be copied by hand.
      el("upi-link").select();
    }
  });
  translate(el("language").value);
  update();
}

if (typeof document !== "undefined" && document.getElementById("upi-id")) start(document);
