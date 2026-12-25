import type { Page } from "@playwright/test";

// Made-up pictures, drawn by the browser: never a real photo or chat screenshot.
export async function drawnJpeg(
  page: Page,
  heading: string,
  size = { width: 800, height: 600 },
): Promise<Buffer> {
  const sheet = await page.context().newPage();
  await sheet.setViewportSize(size);
  await sheet.setContent(
    `<body style="font:48px sans-serif;background:#c96"><h1>${heading}</h1></body>`,
  );
  const picture = await sheet.screenshot({ type: "jpeg" });
  await sheet.close();
  return picture;
}

// The same JPEG, marked as taken with the camera on its side (EXIF orientation 6): to be
// shown turned a quarter clockwise.
export function sideways(jpeg: Buffer): Buffer {
  const exif = Buffer.from([
    // APP1, 34 bytes long: "Exif", a big-endian TIFF header and one entry, Orientation = 6.
    0xff, 0xe1, 0x00, 0x22, 0x45, 0x78, 0x69, 0x66, 0x00, 0x00, 0x4d, 0x4d, 0x00, 0x2a, 0x00, 0x00,
    0x00, 0x08, 0x00, 0x01, 0x01, 0x12, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01, 0x00, 0x06, 0x00, 0x00,
    0x00, 0x00, 0x00, 0x00,
  ]);
  return Buffer.concat([jpeg.subarray(0, 2), exif, jpeg.subarray(2)]);
}

export const jpegFile = (name: string, buffer: Buffer) => ({
  name,
  mimeType: "image/jpeg",
  buffer,
});
