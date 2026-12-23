// A stand-in for the AI provider (MENULY_SARVAM_URL): it reads two made-up menu
// pages, "translates" into placeholder Kannada, and fails when a journey asks.
import { createServer } from "node:http";

const at = (top) => ({
  confidence: 0.98,
  sources: [{ page_num: 1, bbox_norm: [0.05, top, 0.8, top + 0.08] }],
});

function page(section, dishes) {
  return {
    result: {
      categories: [
        {
          name_en: section,
          items: dishes.map((d) => ({ name_en: d.en, name_kn: d.kn ?? null, prices: d.price })),
        },
      ],
    },
    annotations: {
      categories: [
        {
          name_en: at(0.05),
          items: dishes.map((d, i) => ({
            name_en: at(0.2 + i * 0.2),
            ...(d.kn ? { name_kn: at(0.3 + i * 0.2) } : {}),
            prices: at(0.2 + i * 0.2),
          })),
        },
      ],
    },
  };
}

const PAGES = [
  page("Dosas", [
    { en: "Masala Dosa", kn: "ಮಸಾಲೆ ದೋಸೆ", price: "80" },
    { en: "Set Dosa", price: "60" },
  ]),
  page("Drinks", [
    { en: "Filter Coffee", price: "30" },
    { en: "Badam Milk", price: "50" },
  ]),
];

// Extract calls to let through before one is refused, and the pages read so far.
let failAfter = -1;
let read = 0;
const jobs = new Map();

createServer((request, response) => {
  const chunks = [];
  request.on("data", (chunk) => chunks.push(chunk));
  request.on("end", () => {
    const answer = (status, body) => {
      response.writeHead(status, { "Content-Type": "application/json" });
      response.end(JSON.stringify(body));
    };
    const { pathname, searchParams } = new URL(request.url ?? "/", "http://fake");
    const job = /^\/doc-ai\/v1\/job\/([^/]+)\/(status|results)$/.exec(pathname);
    if (pathname === "/control") {
      failAfter = Number(searchParams.get("failAfter") ?? -1);
      read = 0;
      return answer(200, {});
    }
    if (pathname === "/doc-ai/v1/job/extract") {
      if (failAfter === 0) {
        failAfter = -1;
        return answer(400, {});
      }
      if (failAfter > 0) failAfter -= 1;
      const id = `job-${jobs.size + 1}`;
      jobs.set(id, PAGES[read++ % PAGES.length]);
      return answer(200, { job_id: id });
    }
    if (job && jobs.has(job[1])) {
      return answer(200, job[2] === "status" ? { status: "completed" } : jobs.get(job[1]));
    }
    if (pathname === "/translate") {
      const { input } = JSON.parse(Buffer.concat(chunks).toString("utf8"));
      return answer(200, {
        translated_text: input
          .split("\n")
          .map(() => "ಅನುವಾದ")
          .join("\n"),
      });
    }
    return answer(404, {});
  });
}).listen(Number(process.env["FAKE_SARVAM_PORT"] ?? 8090), "127.0.0.1");
