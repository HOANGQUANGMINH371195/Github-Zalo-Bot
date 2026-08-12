import http from "node:http";
import { Zalo, ThreadType, LoginQRCallbackEventType } from "zca-js";

const host = "127.0.0.1";
const port = Number(process.env.ZALO_BRIDGE_PORT || 39001);
const zalo = new Zalo({ logging: false, checkUpdate: false });

let api = null;
let state = { status: "idle", qrImage: "", accountName: "", error: "" };
let loginPromise = null;
let abortLogin = null;
let loginGeneration = 0;

function credentials() {
  if (!api) return null;
  const ctx = api.getContext();
  return {
    imei: ctx.imei,
    userAgent: ctx.userAgent,
    cookie: ctx.cookie.toJSON()?.cookies ?? [],
  };
}

async function loginWithCredentials(value) {
  if (!value) return;
  state = { status: "connecting", qrImage: "", accountName: "", error: "" };
  try {
    api = await zalo.login(value);
    state.status = "connected";
  } catch {
    api = null;
    console.error("Zalo credential login failed");
    state = { status: "login_required", qrImage: "", accountName: "", error: "Phiên Zalo không còn hợp lệ" };
  }
}

function startQRLogin() {
  if (abortLogin) abortLogin();
  const generation = ++loginGeneration;
  api = null;
  abortLogin = null;
  state = { status: "generating", qrImage: "", accountName: "", error: "" };
  const currentLogin = zalo.loginQR({}, (event) => {
    if (generation !== loginGeneration) return;
    if (event.type === LoginQRCallbackEventType.QRCodeGenerated) {
      abortLogin = event.actions.abort;
      state = { status: "qr_ready", qrImage: `data:image/png;base64,${event.data.image}`, accountName: "", error: "" };
    } else if (event.type === LoginQRCallbackEventType.QRCodeScanned) {
      state = { status: "scanned", qrImage: "", accountName: event.data.display_name || "", error: "" };
    } else if (event.type === LoginQRCallbackEventType.QRCodeExpired) {
      state = { status: "expired", qrImage: "", accountName: "", error: "Mã QR đã hết hạn" };
      event.actions.abort();
    } else if (event.type === LoginQRCallbackEventType.QRCodeDeclined) {
      state = { status: "declined", qrImage: "", accountName: "", error: "Đăng nhập bị từ chối trên điện thoại" };
      event.actions.abort();
    }
  }).then((loggedInAPI) => {
    if (generation !== loginGeneration) return;
    api = loggedInAPI;
    state = { status: "connected", qrImage: "", accountName: state.accountName, error: "" };
  }).catch(() => {
    if (generation !== loginGeneration) return;
    api = null;
    if (state.status !== "expired" && state.status !== "declined") {
      console.error("Zalo QR login failed");
      state = { status: "error", qrImage: "", accountName: "", error: "Không thể đăng nhập Zalo bằng QR" };
    }
  }).finally(() => {
    if (generation === loginGeneration) {
      loginPromise = null;
      abortLogin = null;
    }
  });
  loginPromise = currentLogin;
}

function sendJSON(res, status, value) {
  const body = JSON.stringify(value);
  res.writeHead(status, { "Content-Type": "application/json; charset=utf-8", "Content-Length": Buffer.byteLength(body) });
  res.end(body);
}

async function readJSON(req) {
  let body = "";
  for await (const chunk of req) {
    body += chunk;
    if (body.length > 1024 * 1024) throw new Error("request too large");
  }
  return body ? JSON.parse(body) : {};
}

const server = http.createServer(async (req, res) => {
  try {
    if (req.method === "GET" && req.url === "/health") return sendJSON(res, 200, { status: "ok" });
    if (req.method === "GET" && req.url === "/status") return sendJSON(res, 200, state);
    if (req.method === "POST" && req.url === "/login/credentials") {
      const body = await readJSON(req);
      await loginWithCredentials(body.credentials);
      return sendJSON(res, api ? 200 : 401, state);
    }
    if (req.method === "POST" && req.url === "/login/qr") {
      startQRLogin();
      return sendJSON(res, 202, state);
    }
    if (!api) return sendJSON(res, 409, { error: "Zalo chưa đăng nhập" });
    if (req.method === "GET" && req.url === "/credentials") return sendJSON(res, 200, credentials());
    if (req.method === "GET" && req.url === "/groups") {
      const all = await api.getAllGroups();
      const ids = Object.keys(all.gridVerMap || {});
      if (ids.length === 0) return sendJSON(res, 200, []);
      const info = await api.getGroupInfo(ids);
      const groups = Object.entries(info.gridInfoMap || {}).map(([id, group]) => ({
        id,
        name: group.name || group.groupName || id,
        memberCount: Array.isArray(group.memVerList) ? group.memVerList.length : 0,
      })).sort((a, b) => a.name.localeCompare(b.name, "vi"));
      return sendJSON(res, 200, groups);
    }
    if (req.method === "POST" && req.url === "/messages") {
      const body = await readJSON(req);
      if (!body.groupId || !body.message) return sendJSON(res, 400, { error: "groupId và message là bắt buộc" });
      const result = await api.sendMessage(body.message, body.groupId, ThreadType.Group);
      return sendJSON(res, 200, { ok: true, result });
    }
    return sendJSON(res, 404, { error: "not found" });
  } catch {
    console.error("Zalo bridge request failed");
    sendJSON(res, 500, { error: "Thao tác với Zalo thất bại" });
  }
});

server.listen(port, host, () => process.stdout.write(`zca-js bridge listening on ${host}:${port}\n`));

for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => server.close(() => process.exit(0)));
}
