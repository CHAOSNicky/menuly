import { MAILPIT_API } from "./env";

interface MailpitMessage {
  ID: string;
}

// Polls Mailpit until a message for the address arrives, or the deadline passes.
export async function waitForMail(
  to: string,
  timeoutMs = 20_000,
): Promise<{ subject: string; text: string }> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const found = await fetch(
      `${MAILPIT_API}/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`,
    );
    const body = (await found.json()) as { messages?: MailpitMessage[] };
    const first = body.messages?.[0];
    if (first) {
      const detail = await fetch(`${MAILPIT_API}/api/v1/message/${first.ID}`);
      const message = (await detail.json()) as { Subject: string; Text: string };
      return { subject: message.Subject, text: message.Text };
    }
    if (Date.now() > deadline) throw new Error(`no email for ${to} within ${timeoutMs} ms`);
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
}

// The one https link with a token fragment (/invite or /reset) in an email.
export function tokenLink(text: string, path: "invite" | "reset"): string {
  // An invitation link also names the language of its email, after the token.
  const match = new RegExp(`https://[^\\s"<>]+/${path}#token=[A-Za-z0-9_-]+(&lang=[a-z]{2})?`).exec(
    text,
  );
  if (!match) throw new Error(`no /${path} link in the email`);
  return match[0];
}

export async function clearMail(): Promise<void> {
  const response = await fetch(`${MAILPIT_API}/api/v1/messages`, { method: "DELETE" });
  if (!response.ok) throw new Error(`Mailpit refused to clear: ${response.status}`);
}

// The subjects of the messages for one address.
export async function subjectsFor(to: string): Promise<string[]> {
  const found = await fetch(`${MAILPIT_API}/api/v1/search?query=${encodeURIComponent(`to:${to}`)}`);
  if (!found.ok) throw new Error(`Mailpit search failed: ${found.status}`);
  const body = (await found.json()) as { messages?: { Subject: string }[] };
  if (!Array.isArray(body.messages)) throw new Error("Mailpit search: no messages list");
  return body.messages.map((m) => m.Subject);
}

// Every message in the mailbox: how many there are.
export async function mailCount(): Promise<number> {
  const found = await fetch(`${MAILPIT_API}/api/v1/messages`);
  if (!found.ok) throw new Error(`Mailpit list failed: ${found.status}`);
  const body = (await found.json()) as { messages_count?: number };
  if (typeof body.messages_count !== "number") throw new Error("Mailpit list: no messages_count");
  return body.messages_count;
}
