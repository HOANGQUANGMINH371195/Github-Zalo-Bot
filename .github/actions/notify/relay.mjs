import { createHmac } from "node:crypto";
import { readFile } from "node:fs/promises";

const url = process.env.GZB_WEBHOOK_URL || "";
const secret = process.env.GZB_WEBHOOK_SECRET || "";
const event = process.env.GITHUB_EVENT_NAME || "unknown";
const delivery = `${process.env.GITHUB_RUN_ID || "run"}-${process.env.GITHUB_RUN_ATTEMPT || "1"}-${event}`;

if (!url.startsWith("https://") || !url.endsWith("/webhooks/github")) {
  throw new Error("webhook_url phải là URL HTTPS kết thúc bằng /webhooks/github");
}
if (secret.length < 32) throw new Error("webhook_secret không hợp lệ");

const payload = await readFile(process.env.GITHUB_EVENT_PATH);
const signature = `sha256=${createHmac("sha256", secret).update(payload).digest("hex")}`;
const wait = (milliseconds) => new Promise((resolve) => setTimeout(resolve, milliseconds));

let lastError;
for (let attempt = 1; attempt <= 12; attempt++) {
  try {
    const response = await fetch(url, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "User-Agent": "github-zalo-bot-action/1",
        "X-GitHub-Event": event,
        "X-GitHub-Delivery": delivery,
        "X-Hub-Signature-256": signature,
      },
      body: payload,
      signal: AbortSignal.timeout(20_000),
    });
    if (response.status === 202) {
      console.log(`Đã chuyển event ${event} tới bot ở lần thử ${attempt}.`);
      process.exit(0);
    }
    const detail = (await response.text()).slice(0, 300).replaceAll(secret, "[redacted]");
    lastError = new Error(`HTTP ${response.status}: ${detail}`);
    if (response.status >= 400 && response.status < 500 && response.status !== 408 && response.status !== 429) break;
  } catch (error) {
    lastError = error;
  }
  if (attempt < 12) {
    console.log(`Render chưa sẵn sàng (lần ${attempt}/12); thử lại sau 10 giây.`);
    await wait(10_000);
  }
}

throw new Error(`Không thể chuyển event tới bot: ${lastError?.message || "unknown error"}`);
