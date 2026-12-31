// A live menu of many dishes with pictures, written straight into the database and the
// media folder, so that the public page can be weighed (QR-4). Everything in it is made
// up: the words are put together from short lists, and the pictures are drawn by the
// browser with grain in them, so that neither compresses better than a real menu would.
import { randomUUID } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { runScript } from "./db";

type Locale = "en" | "kn" | "hi" | "ta";

function must<T>(value: T | null | undefined): T {
  if (value === null || value === undefined) throw new Error("bigMenu: a value is missing");
  return value;
}
type Words = Record<Locale, string>;

const WORDS: Record<Locale, string[]> = {
  en: "Masala Ghee Paneer Butter Crispy Onion Rava Mysore Special Plain Set Podi Cheese Garlic Pepper Lemon Coconut Tomato Curd Sambar Rice Dosa Idli Vada Upma Pongal Bath Roti Curry Kurma Pulao Coffee Tea Lassi Payasam".split(
    " ",
  ),
  kn: "ಮಸಾಲೆ ತುಪ್ಪ ಪನೀರ್ ಬೆಣ್ಣೆ ಗರಿಗರಿ ಈರುಳ್ಳಿ ರವೆ ಮೈಸೂರು ವಿಶೇಷ ಸಾದಾ ಸೆಟ್ ಪುಡಿ ಚೀಸ್ ಬೆಳ್ಳುಳ್ಳಿ ಮೆಣಸು ನಿಂಬೆ ತೆಂಗಿನ ಟೊಮೆಟೊ ಮೊಸರು ಸಾಂಬಾರ್ ಅನ್ನ ದೋಸೆ ಇಡ್ಲಿ ವಡೆ ಉಪ್ಪಿಟ್ಟು ಪೊಂಗಲ್ ಬಾತ್ ರೊಟ್ಟಿ ಪಲ್ಯ ಕೂರ್ಮ ಪುಲಾವ್ ಕಾಫಿ ಚಹಾ ಲಸ್ಸಿ ಪಾಯಸ".split(
    " ",
  ),
  hi: "मसाला घी पनीर मक्खन कुरकुरा प्याज़ रवा मैसूर खास सादा सेट पोडी चीज़ लहसुन मिर्च नींबू नारियल टमाटर दही सांभर चावल डोसा इडली वड़ा उपमा पोंगल भात रोटी सब्ज़ी कोरमा पुलाव कॉफ़ी चाय लस्सी पायसम".split(
    " ",
  ),
  ta: "மசாலா நெய் பனீர் வெண்ணெய் மொறுமொறு வெங்காயம் ரவை மைசூர் சிறப்பு சாதா செட் பொடி சீஸ் பூண்டு மிளகு எலுமிச்சை தேங்காய் தக்காளி தயிர் சாம்பார் சாதம் தோசை இட்லி வடை உப்புமா பொங்கல் பாத் ரொட்டி கறி குருமா புலாவ் காபி தேநீர் லஸ்ஸி பாயசம்".split(
    " ",
  ),
};

// The same menu on every run: a small generator with a fixed start.
function counter(seed: number) {
  let state = seed;
  return (below: number) => {
    state = (state * 48_271) % 2_147_483_647;
    return state % below;
  };
}

function words(next: (below: number) => number, count: number): Words {
  const picked = Array.from({ length: count }, () => next(WORDS.en.length));
  const say = (locale: Locale) => picked.map((i) => WORDS[locale][i] ?? "").join(" ");
  return { en: say("en"), kn: say("kn"), hi: say("hi"), ta: say("ta") };
}

interface Drawn {
  width: number;
  height: number;
  format: "webp" | "jpeg";
  data: string;
}

// The small pictures of one photo, at the worker's widths and qualities
// (services/api/internal/media/renditions.go).
async function draw(page: Page, hue: number, sizes: [number, number][]): Promise<Drawn[]> {
  return page.evaluate(
    ({ hue, sizes }) => {
      const full = document.createElement("canvas");
      full.width = 1280;
      full.height = 960;
      const pen = full.getContext("2d") as CanvasRenderingContext2D;
      let state = hue + 1;
      const next = (below: number) => (state = (state * 48_271) % 2_147_483_647) % below;
      pen.fillStyle = `hsl(${hue} 45% 35%)`;
      pen.fillRect(0, 0, 1280, 960);
      for (let i = 0; i < 2600; i++) {
        pen.fillStyle = `hsl(${hue + next(80) - 40} ${30 + next(60)}% ${15 + next(70)}% / 0.55)`;
        pen.beginPath();
        pen.ellipse(next(1280), next(960), 4 + next(38), 4 + next(26), next(6), 0, 7);
        pen.fill();
      }
      return sizes.flatMap(([width, height]) => {
        const small = document.createElement("canvas");
        small.width = width;
        small.height = height;
        const to = small.getContext("2d") as CanvasRenderingContext2D;
        to.imageSmoothingQuality = "high";
        to.drawImage(full, 0, 0, width, height);
        return (["webp", "jpeg"] as const).map((format) => ({
          width,
          height,
          format,
          data:
            small.toDataURL(`image/${format}`, format === "webp" ? 0.8 : 0.82).split(",")[1] ?? "",
        }));
      });
    },
    { hue, sizes },
  );
}

const name = () => randomUUID().replaceAll("-", "");

function store(dir: string, picture: string, drawn: Drawn[]) {
  for (const d of drawn) {
    const extension = d.format === "jpeg" ? "jpg" : d.format;
    writeFileSync(path.join(dir, `${picture}-${d.width}.${extension}`), d.data, "base64");
  }
}

const literal = (text: string) => `'${text.replaceAll("'", "''")}'`;

// Puts the menu of the restaurant at slug live with `count` dishes, each with a photo.
// The page draws the pictures; it needs nothing loaded in it.
export async function bigMenu(
  page: Page,
  slug: string,
  template: "ember" | "blossom",
  count: number,
): Promise<void> {
  const dir = process.env["E2E_MEDIA_DIR"];
  if (!dir) throw new Error("E2E_MEDIA_DIR is not set: global setup did not run");
  mkdirSync(dir, { recursive: true });
  const next = counter(count);
  const photos: Drawn[][] = [];
  for (const hue of [18, 42, 96, 160, 280, 340]) {
    photos.push(
      await draw(page, hue, [
        [192, 144],
        [320, 240],
        [640, 480],
        [1280, 960],
      ]),
    );
  }
  const logo = name();
  store(
    dir,
    logo,
    await draw(page, 30, [
      [96, 96],
      [192, 192],
      [384, 384],
    ]),
  );

  const perCategory = 15;
  const categories = Array.from({ length: Math.ceil(count / perCategory) }, (_, c) => ({
    id: randomUUID(),
    names: words(next, 2),
    dishes: Array.from({ length: Math.min(perCategory, count - c * perCategory) }, (_, d) => {
      const n = c * perCategory + d;
      const photo = name();
      store(dir, photo, must(photos[n % photos.length]));
      const paise = (40 + next(360)) * 100;
      return {
        id: randomUUID(),
        names: words(next, 2 + next(2)),
        descriptions: words(next, 9 + next(6)),
        portions: null,
        ingredients: [words(next, 1), words(next, 1), words(next, 1)],
        photo: { name: photo, widths: [192, 320, 640, 1280], width: 1280, height: 960 },
        available: next(20) !== 0,
        dietary_class: "veg",
        jain_friendly: false,
        vegan: false,
        allergen_state: "not_provided",
        allergen_codes: [],
        prices: [
          {
            id: randomUUID(),
            label: null,
            amount_paise: paise,
            offer_paise: n % 25 === 3 ? paise - 1000 : null,
          },
        ],
        cook_minutes: 5 + next(20),
        spice_level: 1 + next(5),
        serves_min: null,
        serves_max: null,
        calories_kcal: null,
        highlight: n % 20 === 0 ? "bestseller" : n % 20 === 7 ? "top_pick" : null,
        pairs_with: [],
      };
    }),
  }));
  const document = {
    state: "live",
    template,
    main_colour: "",
    accent_colour: "",
    effects: true,
    logo: { name: logo, widths: [96, 192, 384], width: 384, height: 384 },
    cover: null,
    google_rating: "4.4",
    google_reviews: 318,
    name: words(next, 3),
    slogan: words(next, 4),
    description: words(next, 16),
    languages: ["en", "kn", "hi", "ta"],
    locality: "Jayanagar",
    city: "Bengaluru",
    tax_display: "inclusive",
    categories,
    price_labels: {},
    words: {
      dietary: { veg: { en: "Vegetarian", kn: "ಸಸ್ಯಾಹಾರ", hi: "शाकाहारी", ta: "சைவம்" } },
      dietary_attribute: {},
      allergen: {},
    },
  };
  const restaurant = `(SELECT id FROM restaurants WHERE slug = ${literal(slug)})`;
  const json = literal(JSON.stringify(document));
  const snapshot = randomUUID();
  runScript(`
    BEGIN;
    UPDATE restaurants SET status = 'active', kind = 'pilot' WHERE slug = ${literal(slug)};
    INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
      SELECT ${restaurant}, 1, 'first', (SELECT id FROM users LIMIT 1), '{}';
    INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
      VALUES ('${snapshot}', ${restaurant}, 1, 'publish', 1, ${json}, sha256(convert_to(${json}, 'UTF8')));
    INSERT INTO public_menus (restaurant_id, snapshot_id, version_no, first_published_at)
      VALUES (${restaurant}, '${snapshot}', 1, now());
    COMMIT;
  `);
}
