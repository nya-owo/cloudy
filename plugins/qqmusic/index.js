// QQ Music for Cloudy. Only musicu and the QQ Music web endpoints for
// follows and comments receive the session. Never follow redirects there.
// API reference: github.com/Lorpaves/mygo-music-qqmusic and QQ Music's web client.
const site = "https://y.qq.com/";
const musicu = "https://u.y.qq.com/cgi-bin/musicu.fcg";
const headers = { Referer: site, "User-Agent": "Mozilla/5.0" };
const web = { ct: 24, cv: 4747474, platform: "yqq.json" };
const appClient = { ct: 11, cv: 14090008, v: 14090008, chid: "10003505", tmeAppID: "qqmusic" };
const sessionKey = "qqmusic.session";
let loginGeneration = 0;
let storedSession;

function fail(code, message) {
  const error = new Error(message);
  error.code = code;
  throw error;
}

async function request(url, init) {
  const response = await fetch(url, init);
  if (response.status === 429) fail("rateLimited", "QQ 音乐请求过于频繁");
  if (!response.ok) {
    const err = new Error("QQ 音乐请求失败（HTTP " + response.status + "）");
    err.httpStatus = response.status;
    throw err;
  }
  try {
    return await response.json();
  } catch {
    throw new Error("QQ 音乐返回了无法识别的数据");
  }
}

function musicCookie({ id, key, type }) {
  return "uin=" + id + "; qqmusic_uin=" + id + "; qm_keyst=" + key +
    "; qqmusic_key=" + key + "; tmeLoginType=" + type;
}

async function rpc(module, method, param, signal, session, client = { ct: 24, cv: 0 }) {
  const comm = { ...client, uin: "0", format: "json" };
  const h = { ...headers, "Content-Type": "application/json" };
  if (session) {
    const { id, key, type } = session;
    Object.assign(comm, { uin: id, qq: id, authst: key, tmeLoginType: type });
    h.Cookie = musicCookie(session);
  }
  const payload = { comm, req_0: { module, method, param } };
  const result = await request(musicu, {
    method: "POST", headers: h, body: JSON.stringify(payload), signal, redirect: "error",
  });
  const part = result?.req_0;
  const code = result?.code || part?.code || part?.subcode || part?.data?.code;
  if (session && Number(code) === 1000) fail("signIn", "QQ 音乐登录已过期，请重新登录");
  if (code || result?.code !== 0 || part?.code !== 0 || !part.data) {
    const err = new Error("QQ 音乐暂时无法完成请求（" + method + "）");
    err.serviceCode = Number(code);
    throw err;
  }
  return part.data;
}

async function cgi(path, params, signal) {
  const query = Object.entries({ ...params, format: "json", outCharset: "utf-8" })
    .map(([key, value]) => key + "=" + encodeURIComponent(value)).join("&");
  const result = await request("https://c.y.qq.com/" + path + "?" + query, { headers, signal });
  if (result?.code !== 0 || result.subcode) throw new Error("QQ 音乐暂时无法完成请求");
  return result;
}

function currentSession() {
  if (storedSession === undefined) {
    const raw = host.secrets?.get(sessionKey);
    storedSession = raw ? JSON.parse(raw) : null;
  }
  return storedSession;
}

// A session's identity stays fixed for the entire operation, including
// any confirmation read after a write. Never retry an ambiguous write.
function signed(signal) {
  const session = currentSession();
  if (!session) fail("signIn", "请先登录 QQ 音乐");
  function check() {
    if (signal?.aborted || session !== currentSession()) fail("signIn", "QQ 音乐登录状态已更改");
  }
  async function call(module, method, param, client) {
    check();
    const data = await rpc(module, method, param, signal, session, client);
    check();
    return data;
  }
  check();
  return { session, check, call };
}

// QR sign-in adapted from Lorpaves/mygo-music-qqmusic auth-qq.js
// (478c5c0, AGPL-3.0). Keep the image in Cloudy's native QR view. No
// browser state, refresh tokens or third-party QR services are used.
const QR = "https://xui.ptlogin2.qq.com";
const JUMP = "https://graph.qq.com/oauth2.0/login_jump";
function hash33(text, hash) {
  for (let i = 0; i < text.length; i++) hash = (hash * 33 + text.charCodeAt(i)) >>> 0;
  return hash & 0x7fffffff;
}

function trusted(raw, host, path) {
  let url;
  try { url = new URL(raw); } catch { throw new Error("QQ login: invalid redirect"); }
  if (url.protocol !== "https:" || url.host !== host || url.pathname !== path || url.username || url.password || url.hash) throw new Error("QQ login: invalid redirect");
  return url;
}

function cookie(response, name, domain) {
  const h = response.headers;
  let headers = typeof h.getSetCookie === "function" ? h.getSetCookie() : [];
  if (!headers.length && h.get("set-cookie")) headers = h.get("set-cookie").split(/,(?=\s*[^\s;,=]+=)/);
  let result = "";
  for (const header of headers) {
    const parts = header.split(";"), at = parts[0].indexOf("=");
    if (at < 0 || parts[0].slice(0, at).trim() !== name) continue;
    let foundDomain = "", expired = false;
    for (const attr of parts.slice(1)) {
      const [key, ...rest] = attr.trim().split("="), value = rest.join("=").trim();
      if (key.toLowerCase() === "domain") foundDomain = value.replace(/^\./, "").toLowerCase();
      if (key.toLowerCase() === "max-age" && Number(value) <= 0) expired = true;
    }
    const value = parts[0].slice(at + 1).trim();
    if (foundDomain === domain) result = !expired && /^[\x21\x23-\x2b\x2d-\x3a\x3c-\x5b\x5d-\x7e]+$/.test(value) ? value : "";
  }
  return result;
}

// Parse JSONP as data, never as JavaScript.
function status(body) {
  const wrapper = /^\s*ptuiCB\(([\s\S]*)\)\s*;?\s*$/.exec(body);
  if (!wrapper) throw new Error("QQ login: malformed QR status");
  let rest = wrapper[1].trim();
  const values = [];
  while (rest) {
    const m = /^'((?:[^'\\\n]|\\(?:['\\nrt]|x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}))*)'\s*/.exec(rest);
    if (!m) throw new Error("QQ login: malformed QR status");
    values.push(m[1].replace(/\\(x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|['\\nrt])/g, (_, c) => c[0] === "x" || c[0] === "u" ? String.fromCharCode(parseInt(c.slice(1), 16)) : ({ n: "\n", r: "\r", t: "\t" }[c] || c)));
    rest = rest.slice(m[0].length);
    if (!rest) break;
    if (rest[0] !== "," || values.length >= 7 || !rest.slice(1).trim()) throw new Error("QQ login: malformed QR status");
    rest = rest.slice(1).trim();
  }
  if (values.length < 6 || values.length > 7) throw new Error("QQ login: malformed QR status");
  return values;
}


function session(body) {
  const data = body?.req?.data;
  if (body?.code !== 0 || body.req?.code !== 0 || body.req.subcode || !data) {
    fail("signIn", "QQ 音乐没有完成授权，请重新扫码");
  }
  const id = typeof data.musicid === "string" || Number.isSafeInteger(data.musicid) ? String(data.musicid) : "";
  const key = data.musickey;
  if (!/^[1-9]\d*$/.test(id) || typeof key !== "string" || !key || /[;\s]/.test(key) || Number(data.loginType) !== 2) {
    fail("signIn", "QQ 音乐未返回有效账号，请重新扫码");
  }
  const account = { id, key, type: "2" };
  if (typeof data.encryptUin === "string" && data.encryptUin) account.encryptUin = data.encryptUin;
  return account;
}

async function qqSignIn(signal, checkActive) {
  async function send(url, options = {}) {
    checkActive();
    const res = await fetch(url, { ...options, signal, redirect: "manual", headers: { "User-Agent": "Mozilla/5.0", ...options.headers } });
    checkActive();
    if (res.status < 200 || res.status >= 400) throw new Error("QQ login: HTTP " + res.status);
    return res;
  }
  const show = await send(QR + "/ssl/ptqrshow?" + query({ appid: 716027609, e: 2, l: "M", s: 3, d: 72, v: 4, t: Math.random(), daid: 383, pt_3rd_aid: 100497308, u1: JUMP }));
  const sig = cookie(show, "qrsig", "ptlogin2.qq.com");
  if (show.status !== 200 || !sig) throw new Error("QQ login: missing QR signature or Set-Cookie access");
  const image = new Uint8Array(await show.arrayBuffer());
  if (image.length > 65536 || ![137, 80, 78, 71, 13, 10, 26, 10].every((byte, i) => image[i] === byte)) throw new Error("QQ login: invalid QR image");
  let binary = "";
  for (const byte of image) binary += String.fromCharCode(byte);
  checkActive();
  host.signInPrompt({ qrImage: btoa(binary), text: "请使用手机 QQ 扫码登录" });
  let callback, scanned = false;
  for (let i = 0; i < 60; i++) {
    const res = await send(QR + "/ssl/ptqrlogin?" + query({ u1: JUMP, from_ui: 1, aid: 716027609, daid: 383, pt_3rd_aid: 100497308, ptqrtoken: hash33(sig, 0) }), { headers: { Cookie: "qrsig=" + sig } });
    if (res.status !== 200) throw new Error("QQ login: QR status request failed");
    const text = await res.text();
    if (text.length > 16384) throw new Error("QQ login: oversized QR status");
    const args = status(text);
    if (args[0] === "0") { callback = args[2]; break; }
    if (args[0] === "65") fail("signIn", "二维码已过期，请刷新");
    if (args[0] === "67" && !scanned) {
      checkActive();
      scanned = true;
      host.signInPrompt({ scanned: true });
    }
    if (args[0] !== "66" && args[0] !== "67") throw new Error("QQ login: QR status " + args[0]);
    if (i < 59) await new Promise(resolve => setTimeout(resolve, 2000));
  }
  if (!callback) fail("signIn", "二维码已过期，请刷新");
  const check = trusted(callback, "ssl.ptlogin2.graph.qq.com", "/check_sig");
  const response = await send(check.href);
  if (response.status !== 302) throw new Error("QQ login: check_sig did not redirect");
  const jump = trusted(response.headers.get("location"), "graph.qq.com", "/oauth2.0/login_jump");
  const names = ["p_uin", "p_skey", "pt_oauth_token"], cookies = names.map(name => cookie(response, name, "graph.qq.com"));
  if (cookies.some(value => !value)) throw new Error("QQ login: missing authorization cookies or Set-Cookie access");
  const jumped = await send(jump.href);
  if (jumped.status !== 200) throw new Error("QQ login: login_jump failed");
  // Keep the provider's QR ticket out of the OAuth redirect.
  const state = Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, "0")).join("");
  const ui = "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, c => { const n = Math.floor(Math.random() * 16); return (c === "x" ? n : (n & 3) | 8).toString(16); });
  const form = query({ response_type: "code", client_id: 100497308, redirect_uri: "https://y.qq.com/portal/wx_redirect.html?login_type=1&surl=https://y.qq.com/", scope: "get_user_info", state, switch: "", from_ptlogin: 1, src: 1, update_auth: 1, openapi: "1010", g_tk: hash33(cookies[1], 5381), auth_time: Date.now(), ui });
  const authorized = await send("https://graph.qq.com/oauth2.0/authorize", { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded", Cookie: names.map((name, i) => name + "=" + cookies[i]).join("; ") }, body: form });
  if (authorized.status !== 302) throw new Error("QQ login: authorization did not redirect");
  const back = trusted(authorized.headers.get("location"), "y.qq.com", "/portal/wx_redirect.html");
  const codes = back.searchParams.getAll("code"), states = back.searchParams.getAll("state");
  if (codes.length !== 1 || !/^[A-F0-9]{32}$/.test(codes[0]) || states.length !== 1 || states[0] !== state) throw new Error("QQ login: invalid authorization state or code");
  const login = await send(musicu, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: JSON.stringify({ comm: { g_tk: 5381, platform: "yqq", ct: 24, cv: 0 }, req: { module: "QQConnectLogin.LoginServer", method: "QQLogin", param: { code: codes[0] } } }) });
  if (login.status !== 200) throw new Error("QQ login: session request failed");
  return session(await login.json());
}
const query = obj => Object.entries(obj).map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`).join("&");

async function profile(session, signal) {
  const data = await rpc("music.UserInfo.userInfoServer", "GetLoginUserInfo", {}, signal, session);
  const info = data.info;
  // An incomplete profile does not confirm expiry of an existing login.
  if (!info || !(info.nick || info.nickname)) throw new Error("QQ 音乐未返回完整的账号资料，请重试");
  // Older sessions did not keep the public profile ID used for saved playlists.
  const encrypted = info.encryptUin || info.encrypt_uin || data.encryptUin || data.encrypt_uin;
  if (typeof encrypted === "string" && encrypted) session.encryptUin = encrypted;
  return { id: session.id, name: info.nick || info.nickname, imageUrl: https(info.headurl || info.logo || info.avatarUrl || info.avatar) };
}

export async function signIn({ signal } = {}) {
  if (!host.secrets || !host.signInPrompt) fail("unsupported", "当前环境不支持 QQ 音乐扫码登录");
  const generation = ++loginGeneration;
  function checkActive() {
    if (signal?.aborted || generation !== loginGeneration) fail("signIn", "QQ 音乐登录已取消");
  }
  checkActive();
  let session;
  try {
    session = await qqSignIn(signal, checkActive);
  } catch (err) {
    checkActive();
    if (err?.code === "signIn") throw err;
    // A transport error can contain the full login URL. Never relay it.
    fail("signIn", "QQ 音乐扫码登录失败，请刷新重试");
  }
  checkActive();
  const user = await profile(session, signal);
  checkActive();
  host.secrets.set(sessionKey, JSON.stringify(session));
  storedSession = session;
  commentPages.clear();
  commentTracks.clear();
  openThreads.clear();
  return user;
}

export function signOut() {
  loginGeneration++;
  host.secrets?.remove(sessionKey);
  storedSession = null;
  commentPages.clear();
  commentTracks.clear();
  openThreads.clear();
}

export async function account({ signal } = {}) {
  const session = currentSession();
  if (!session) return null;
  const generation = loginGeneration;
  try {
    const user = await profile(session, signal);
    return generation === loginGeneration && session === currentSession() ? user : null;
  } catch (error) {
    if (error.code !== "signIn") throw error;
    if (!signal?.aborted && generation === loginGeneration && session === currentSession()) signOut();
    return null;
  }
}

// The API mixes numeric IDs and MIDs. Only a MID can identify a song,
// singer or album across all endpoints. Playlists instead use their dissid.
function https(value) {
  return typeof value === "string" && /^https?:\/\//i.test(value) ? value.replace(/^http:/i, "https:") : "";
}

function photo(type, mid) {
  return mid ? "https://y.gtimg.cn/music/photo_new/T00" + type + "R500x500M000" + mid + ".jpg" : "";
}

function plain(value) {
  return String(value ?? "").replace(/<\/?em>/gi, "").replace(/&quot;/g, '"')
    .replace(/&apos;/g, "'").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&nbsp;/g, " ")
    .replace(/&#(x[\da-f]+|\d+);/gi, (s, code) => {
      const n = parseInt(code.replace(/^x/i, ""), /^x/i.test(code) ? 16 : 10);
      return n > 0 && n <= 0x10ffff && !(n >= 0xd800 && n <= 0xdfff) ? String.fromCodePoint(n) : s;
    }).replace(/&amp;/g, "&");
}

function singer(s) {
  const id = String(s.mid || s.singerMID || "");
  return {
    id, name: plain(s.name || s.singerName), imageUrl: photo(1, id),
    albumCount: Number(s.albumNum) || 0, trackCount: Number(s.songNum) || 0,
  };
}

function record(a) {
  const id = String(a.mid || a.albumMID || a.albumMid || "");
  return {
    id, name: plain(a.name || a.albumName), imageUrl: photo(2, id),
    artists: (a.singer_list || []).map(singer),
    released: a.publishDate || a.publicTime || a.time_public || "",
    description: plain(a.desc), trackCount: Number(a.song_count || a.totalNum) || 0,
    url: id ? site + "n/ryqq/albumDetail/" + id : "",
  };
}

function song(s) {
  const id = String(s.mid || "");
  const badges = [];
  const paid = Number(s.pay?.pay_play) === 1;
  const restricted = paid && !currentSession() && !s.pay.time_free;
  if (paid) badges.push(s.pay.pay_month ? "vip" : "paid");
  if (restricted && s.file?.size_try > 0) badges.push("preview");
  if (s.file?.size_flac > 0) badges.push("sq");
  return {
    id, name: plain(s.name || s.title), artists: (s.singer || []).map(singer),
    album: record(s.album || {}), duration: (Number(s.interval) || 0) * 1000,
    no: Number(s.index_album) || 0, url: site + "n/ryqq/songDetail/" + id, badges,
    unavailable: restricted, availabilityUnknown: paid && !restricted,
  };
}

function listInfo(p) {
  const id = String(p.dissid || p.tid || p.id || "");
  return {
    id, name: plain(p.dissname || p.title || p.dirName || p.name),
    owner: plain(p.creator?.name || p.creator?.nick || p.host_nick),
    imageUrl: https(p.imgurl || p.picurl || p.bigpicUrl || p.picUrl || p.coverUrl || p.logo || p.albumPicUrl ||
      p.cover?.medium_url || p.cover?.big_url || p.cover?.default_url || p.cover?.small_url),
    description: plain(p.introduction || p.desc),
    trackCount: Number(p.song_count || p.songnum || p.songNum || p.song_cnt || p.total_song_num) || 0,
    playCount: Number(p.listennum || p.play_cnt) || 0,
    url: site + "n/ryqq/playlist/" + id,
  };
}

// QQ takes playlist and chart IDs as JSON integers. Only offer cards whose
// IDs will round-trip through the matching detail request.
function validListID(id) {
  return /^[1-9]\d*$/.test(id) && Number.isSafeInteger(Number(id));
}

async function featured(signal) {
  const data = await rpc("music.playlist.PlaylistSquare", "GetRecommendFeed", { From: 0, Size: 24 }, signal);
  return data.List.map(entry => entry.Playlist?.basic)
    .filter(item => item?.title && validListID(item.tid)).map(listInfo);
}

// The playlist square's tags differ from Cloudy's display names.
const categoryIDs = { "华语": 165, "R&B/Soul": 8, "轻音乐": 15, "电子": 24, "学习": 101, "运动": 99 };
const cardLimit = limit => Number.isSafeInteger(limit) && limit > 0 ? Math.min(limit, 60) : 30;

async function taggedPlaylists(categoryId, limit, signal) {
  const count = cardLimit(limit);
  const { data } = await cgi("splcloud/fcgi-bin/fcg_get_diss_by_tag.fcg", {
    categoryId, sin: 0, ein: count - 1, sortId: 5, platform: "yqq.json", ct: 24, cv: 0, utf8: 1, needie: 0,
  }, signal);
  const items = (data?.list || []).filter(Boolean).map(listInfo)
    .filter(p => validListID(p.id) && p.name && p.imageUrl);
  return [...new Map(items.map(p => [p.id, p])).values()].slice(0, count);
}

const toplists = "musicToplist.ToplistInfoServer";

// Charts have a separate ID space from ordinary playlists. Only 10005
// denotes song rankings, other types include videos and albums.
function chartInfo(chart) {
  return {
    id: "chart:" + chart.topId, name: plain(chart.title), description: plain(chart.intro),
    imageUrl: https(chart.headPicUrl || chart.frontPicUrl || chart.musichallPicUrl),
    trackCount: Number(chart.totalNum) || 0, playCount: Number(chart.listenNum) || 0,
    updates: chart.updateTips || "", url: site + "n/ryqq/toplist/" + chart.topId,
    preview: (chart.song || []).slice(0, 3).map(s => ({ first: plain(s.title), second: plain(s.singerName) })),
  };
}

async function charts(signal) {
  const data = await rpc(toplists, "GetAll", {}, signal);
  return data.group.flatMap(group => group.toplist || [])
    .filter(t => t.title && Number(t.recType) === 10005 && validListID(t.topId)).map(chartInfo);
}

// QQ uses its local calendar for each day's personalized card. A stale
// card returned around midnight must not become today's recommendation.
const localDay = seconds => Math.floor((seconds + 8 * 3600) / 86400);
async function recommendations(auth) {
  const feed = await auth.call("music.recommend.RecommendFeed", "get_recommend_feed",
    { direction: 0, page: 1, s_num: 0, v_cache: [] }, { ct: 20, cv: 13020008 });
  if (Number(feed.retcode) !== 0 || !Array.isArray(feed.v_shelf)) throw new Error("QQ 音乐推荐内容暂时不可用");
  return feed.v_shelf.flatMap(s => s.v_niche || []).flatMap(n => n.v_card || [])
    .filter(c => c.type === 500 && c.jumptype === 10014 && validListID(c.id));
}

async function pickedForYou(signal) {
  if (!currentSession()) return [];
  const picks = new Map();
  for (const c of await recommendations(signed(signal))) {
    if (c.subtype === 0 && c.title) picks.set(c.id, { id: String(c.id), name: plain(c.title), imageUrl: https(c.cover) });
  }
  return [...picks.values()];
}

async function daily(signal) {
  const auth = signed(signal);
  const today = localDay(Date.now() / 1000);
  const cards = (await recommendations(auth)).filter(c => c.subtype === 510 && localDay(Number(c.time)) === today);
  if (cards.length !== 1) fail("unavailable", "QQ 音乐暂未生成今天的推荐");
  const id = Number(cards[0].id);
  const d = await auth.call("music.srfDissInfo.DissInfo", "CgiGetDiss",
    { disstid: id, dirid: 0, tag: 1, song_begin: 0, song_num: 100 });
  if ((d.dirinfo?.id && Number(d.dirinfo.id) !== id) || d.subcode || !Array.isArray(d.songlist) ||
      Number(d.hasmore) === 1 || Number(d.total_song_num) > d.songlist.length ||
      localDay(Date.now() / 1000) !== today) throw new Error("QQ 音乐每日推荐不完整，请重试");
  const tracks = d.songlist.map(song).filter(t => t.id);
  if (!tracks.length) fail("unavailable", "QQ 音乐暂未生成今天的推荐");
  return tracks;
}

export async function browse({ page, signal }) {
  if (page === "daily") return { title: "每日推荐", sections: [{ tracks: await daily(signal) }] };
  if (page === "charts") return { title: "排行榜", sections: [{ playlists: await charts(signal) }] };
  if (page === "podcasts") return { title: "播客", sections: [{ shows: await podcasts(signal) }] };
  if (page === "following") return { title: "关注的歌手", sections: [{ artists: await following(signal) }] };
  if (page === "playlists") return { title: "精选歌单", sections: [{ playlists: await featured(signal) }] };
  fail("unavailable", "QQ 音乐没有这个页面");
}

// Personal playlists live in the sidebar. Charts, FM and daily picks
// use Cloudy's navigation instead of appearing a second time here.
export async function home({ signal } = {}) {
  const session = currentSession();
  const results = await Promise.allSettled([pickedForYou(signal), featured(signal)]);
  if (signal?.aborted || currentSession() !== session) fail("signIn", "QQ 音乐登录状态已更改");
  const sections = [];
  if (results[0].status === "fulfilled" && results[0].value.length) {
    sections.push({ title: "推荐歌单", playlists: results[0].value });
  }
  if (results[1].status === "fulfilled" && results[1].value.length) {
    sections.push({ title: "精选歌单", playlists: results[1].value });
  }
  if (!sections.length) {
    const failure = results.find(result => result.status === "rejected");
    if (failure) throw failure.reason;
    fail("unavailable", "QQ 音乐暂时没有可用的首页内容");
  }
  return { title: "QQ 音乐", sections };
}

export function stations() {
  return [{ id: "personal-fm", name: "私人 FM" }];
}

export async function stationNext({ id, signal }) {
  if (id !== "personal-fm") fail("unavailable", "QQ 音乐没有这个电台");
  const d = await signed(signal).call("music.radioProxy.MbTrackRadioSvr", "get_radio_track",
    { id: 99, firstplay: 1, num: 15 }, appClient);
  const tracks = (d.tracks || []).map(song).filter(t => t.id);
  if (!tracks.length) fail("unavailable", "QQ 音乐私人 FM 还没有推荐歌曲");
  return tracks;
}

export async function recent({ signal } = {}) {
  const d = await signed(signal).call("music.musicasset.PlayRecentlyRead", "GetPlayRecentlyInfo",
    { requestCnt: 2500, type: 2, updateTime: 0 });
  if (Number(d.type) !== 2 || !Array.isArray(d.data?.songList)) throw new Error("QQ 音乐暂时无法读取最近播放");
  return d.data.songList.filter(r => r.track?.mid).map(r => song(r.track));
}

function smartbox(query, signal) {
  return cgi("splcloud/fcgi-bin/smartbox_new.fcg", { key: query, inCharset: "utf-8", platform: "yqq" }, signal);
}

export async function suggest({ query, signal }) {
  if (!query.trim()) return [];
  const { data } = await smartbox(query.trim(), signal);
  const names = ["song", "singer", "album"].flatMap(key =>
    (data[key]?.itemlist || []).map(item => plain(item.name)));
  return [...new Set(names.filter(Boolean))];
}

async function suggestions({ query, signal }) {
  if (!query.trim()) return {};
  const { data } = await smartbox(query.trim(), signal);
  const items = key => (data?.[key]?.itemlist || [])
    .filter(s => typeof s?.mid === "string" && /^[a-zA-Z0-9]{1,64}$/.test(s.mid) && s.name)
    .map(s => ({ id: s.mid, name: plain(s.name), artists: s.singer ? [{ name: plain(s.singer) }] : [] }));
  return { tracks: items("song"), artists: items("singer").map(({ id, name }) => ({ id, name })),
    albums: items("album"), order: ["artists", "tracks", "albums"] };
}

const kinds = {
  tracks: [0, "song", song],
  artists: [1, "singer", singer],
  albums: [2, "album", record],
  playlists: [3, "songlist", listInfo],
};

// Desktop search sometimes responds with 2001 or an explicitly filtered
// empty page. QQ's public web suggestions and combined search still work.
// Do not loop over the first page of a fallback that can't paginate.
async function webSearch(kind, params, signal) {
  const { query, page_num, num_per_page } = params;
  if (kind === "playlists") {
    const { data } = await cgi("soso/fcgi-bin/client_music_search_songlist", {
      query, page_no: page_num - 1, num_per_page, remoteplace: "txt.yqq.playlist",
    }, signal);
    return { items: data?.list, total: Number(data?.sum) || 0 };
  }
  if (page_num !== 1) throw new Error("QQ 音乐暂时无法加载下一页，请稍后重试");
  if (kind !== "tracks") {
    const { data } = await smartbox(query, signal);
    const items = (data?.[kinds[kind][1]]?.itemlist || []).slice(0, num_per_page);
    return { items, total: items.length };
  }
  const data = await rpc("music.adaptor.SearchAdaptor", "do_search_v2", params, signal, null, web);
  const items = (data.body?.item_song?.items || []).slice(0, num_per_page);
  return { items, total: items.length };
}

// QQ may suppress individual entries (e.g. 18 results for a 20-entry page).
// Cloudy counts only visible results, QQ still advances by the full page.
const nextSearch = new Map();
export async function search({ query, kind = "tracks", offset = 0, limit = 20, signal }) {
  query = query.trim();
  if (!query || !Array.isArray(kinds[kind])) return {};
  const [search_type, field, convert] = kinds[kind];
  const size = limit > 0 ? Math.min(limit, 20) : 20;
  const key = kind + "/" + size + "/" + query;
  const previous = nextSearch.get(key);
  const next = previous?.offset === offset ? previous : null;
  const params = {
    query, search_type, page_num: next?.page || Math.floor(offset / size) + 1, num_per_page: size, grp: 1,
  };
  let items, total;
  if (!next?.fallback) {
    try {
      const data = await rpc("music.search.SearchCgiService", "DoSearchForQQMusicDesktop",
        params, signal, null, { ct: 11, cv: 0 });
      items = data.body?.[field]?.list;
      total = Number(data.meta?.sum) || 0;
      if (!items?.length && data.meta?.is_filter < 0) items = null;
    } catch (error) {
      if (error.serviceCode !== 2001 || signal?.aborted) throw error;
    }
  }
  const fallback = !items;
  if (fallback) ({ items, total } = await webSearch(kind, params, signal));
  if (!Array.isArray(items)) throw new Error("QQ 音乐搜索结果不完整");
  const list = items.slice(next ? 0 : offset % size, size).map(convert).filter(item => item.id);
  const more = list.length > 0 && params.page_num * size < total;
  if (!signal?.aborted) {
    nextSearch.delete(key);
    if (more) {
      if (nextSearch.size >= 32) nextSearch.delete(nextSearch.keys().next().value);
      nextSearch.set(key, { page: params.page_num + 1, offset: offset + list.length, fallback });
    }
  }
  return { [kind]: list, total, more };
}

// Keep all pages in QQ's order. Never mix two lists if the service answers
// with a different id, or keep requesting a page with no forward progress.
async function collect(load, read, total) {
  const tracks = [];
  let expected = 0, prior;
  for (;;) {
    const page = await load(tracks.length);
    const items = read(page);
    if (!Array.isArray(items)) throw new Error("QQ 音乐曲目列表不完整");
    if (!tracks.length) expected = Number(total(page)) || 0;
    if (items.length === 0) break;
    const pageId = items.map(item => item.mid).join(",");
    if (prior === pageId) throw new Error("QQ 音乐重复返回了上一页，请稍后再试");
    prior = pageId;
    for (const item of items) tracks.push(song(item));
    if (tracks.length >= expected || tracks.length >= 10000) break;
  }
  return tracks.filter(item => item.id);
}

export async function album({ id, signal }) {
  const [detail, tracks, saved] = await Promise.all([
    rpc("music.musichallAlbum.AlbumInfoServer", "GetAlbumDetail", { albumMid: id }, signal),
    collect(async begin => {
      const data = await rpc("music.musichallAlbum.AlbumSongList", "GetAlbumSongList",
        { albumMid: id, begin, num: 100, order: 2 }, signal);
      if (data.albumMid !== id) fail("unavailable", "QQ 音乐未找到该专辑");
      return data;
    }, page => page.songList?.map(entry => entry.songInfo), page => page.totalNum),
    optionalState(albumSaved, id, signal),
  ]);
  if (detail.basicInfo?.albumMid !== id) fail("unavailable", "QQ 音乐未找到该专辑");
  const album = record(detail.basicInfo);
  if (validListID(detail.basicInfo.albumID)) album.thread = "album:" + detail.basicInfo.albumID;
  album.saved = saved;
  album.artists = (detail.singer?.singerList || []).map(singer);
  album.trackCount = tracks.length;
  return { album, tracks };
}

export async function artist({ id, signal }) {
  checkMID(id);
  const [info, releases, following] = await Promise.all([
    rpc("music.web_singer_info_svr", "get_singer_detail_info",
      { singermid: id, sort: 5, sin: 0, num: 50 }, signal),
    rpc("music.musichallAlbum.AlbumListServer", "GetAlbumList",
      { singermid: id, sort: 5, begin: 0, num: 50 }, signal),
    optionalState(artistFollowed, id, signal),
  ]);
  if (info.singer_info?.mid !== id) fail("unavailable", "QQ 音乐未找到该歌手");
  const artist = singer(info.singer_info);
  artist.following = following;
  artist.brief = plain(info.singer_brief);
  artist.albumCount = Number(info.total_album) || 0;
  artist.trackCount = Number(info.total_song) || 0;
  const tracks = (info.songlist || []).map(song).filter(track => track.id);
  const albums = (releases.albumList || []).map(record).filter(album => album.id);
  for (const album of albums) album.artists = [singer(info.singer_info)];
  return { artist, tracks, albums };
}

function artistPageSize(id, limit, offset) {
  checkMID(id);
  checkOffset(offset);
  if (!Number.isSafeInteger(limit) || limit < 1) fail("setup", "分页大小无效");
  return Math.min(limit, 50);
}

// Sort 2 is release order. The hot songs returned by artist() use sort 5.
async function artistSongs({ id, offset = 0, limit = 50, signal }) {
  const num = artistPageSize(id, limit, offset);
  const page = await rpc("music.web_singer_info_svr", "get_singer_detail_info",
    { singermid: id, sort: 2, sin: offset, num }, signal);
  if (page.singer_info?.mid !== id || !Array.isArray(page.songlist)) fail("unavailable", "QQ 音乐未返回该歌手的歌曲");
  const tracks = page.songlist.map(song).filter(t => t.id);
  const total = Number(page.total_song) || 0;
  return { tracks, total, more: tracks.length > 0 && offset + page.songlist.length < total };
}

async function artistAlbums({ id, offset = 0, limit = 30, signal }) {
  const num = artistPageSize(id, limit, offset);
  const page = await rpc("music.musichallAlbum.AlbumListServer", "GetAlbumList",
    { singermid: id, sort: 5, begin: offset, num }, signal);
  if (page.singerMid !== id || !Array.isArray(page.albumList)) fail("unavailable", "QQ 音乐未返回该歌手的专辑");
  const albums = page.albumList.map(row => {
    const album = record(row);
    if (!album.artists.length && row.singerName) album.artists = [singer({ mid: id, name: row.singerName })];
    return album;
  }).filter(album => album.id);
  return { albums, more: albums.length > 0 && offset + page.albumList.length < Number(page.total) };
}

// Cloudy's library extension uses the same queue IDs and account checks as
// the individual source functions. A track lookup never needs a login.
async function libraryDetails({ ids, signal }) {
  ids.forEach(checkMID);
  const tracks = [];
  for (let i = 0; i < ids.length; i += 4) {
    const part = await Promise.all(ids.slice(i, i + 4).map(id => details(id, signal)));
    tracks.push(...part.map(song));
  }
  return tracks;
}

// Resolve the home page only when the listener opens it. Failure to
// fetch social counts must not hold up sign-in or library restoration.
export async function ownProfile({ user, signal }) {
  const auth = signed(signal);
  if (user !== auth.session.id) fail("unsupported", "只能读取本人的 QQ 音乐主页");
  const uin = await savedListOwner(auth.session, {}, signal);
  const data = await auth.call("music.UnifiedHomepage.UnifiedHomepageSrv", "GetHomepageHeader",
    { uin, IsQueryTabDetail: 0 }, appClient);
  const info = data.Info;
  const base = info?.BaseInfo;
  const follows = info?.FollowNum?.Num, followers = info?.FansNum?.Num;
  if (data.Status !== 0 || base?.IsHost !== 1 || base.EncryptedUin !== uin ||
      ![follows, followers].every(n => Number.isSafeInteger(n) && n >= 0)) {
    fail("unavailable", "QQ 音乐未返回本人的关注和粉丝信息");
  }
  return { id: user, follows, followers };
}

async function userPlaylists({ user, signal }) {
  const auth = signed(signal);
  if (user !== auth.session.id) fail("unsupported", "只能读取自己的 QQ 音乐歌单");
  const lists = await playlists({ signal });
  auth.check();
  return { made: lists.filter(p => !p.saved || p.mine), saved: lists.filter(p => p.saved && !p.mine) };
}

async function likedIds({ user, signal }) {
  const auth = signed(signal);
  if (user !== auth.session.id) fail("unsupported", "只能读取自己的喜欢列表");
  const ids = new Set();
  for (let offset = 0; ; ) {
    const page = await liked({ offset, signal });
    auth.check();
    const n = ids.size;
    for (const tr of page.tracks) ids.add(tr.id);
    if (!page.more) return [...ids];
    if (ids.size === n) fail("unavailable", "QQ 音乐喜欢列表重复");
    offset += page.tracks.length;
  }
}

async function summary({ id, signal }) {
  if (id.startsWith("chart:")) {
    const card = (await charts(signal)).find(list => list.id === id);
    if (!card) fail("unavailable", "QQ 音乐未找到该榜单");
    return card;
  }
  if (!validListID(id)) fail("unavailable", "无效的 QQ 音乐歌单编号");
  const page = await rpc("music.srfDissInfo.aiDissInfo", "uniform_get_Dissinfo",
    { disstid: Number(id), song_begin: 0, song_num: 1 }, signal, currentSession());
  if (String(page.dirinfo?.id) !== id) fail("unavailable", "QQ 音乐未找到该歌单");
  return listInfo(page.dirinfo);
}

// Keep the language and genre names returned by the service. The numeric
// codes on the track aren't display strings and needn't match other sources.
function detailValues(part) {
  return [...new Set((part?.content || []).map(item => plain(item.value).trim()).filter(Boolean))];
}

async function redCount({ id, signal }) {
  const track = await details(id, signal);
  if (!validListID(track.id)) return null;
  const d = await rpc("music.musicasset.SongFavRead", "GetSongFansNumberById",
    { v_songId: [Number(track.id)] }, signal);
  const count = d.m_numbers?.[track.id];
  if (!Number.isSafeInteger(count) || count < 0) return null;
  const label = plain(d.m_show?.[track.id]).trim();
  return { count, description: /^\d+(?:\.\d+)?(?:万|亿|w)?\+?$/i.test(label) ? label.replace(/w/i, "万") : "" };
}

// The five optional sections share a single public musicu request. An
// unavailable section must not hide the basic credits or other sections.
async function wikiSections(mid, id, signal) {
  if (!validListID(id)) return [];
  const songid = Number(id);
  const relation = "music.recommend.TrackRelationServer";
  const calls = [
    ["music.sociality.KolWorksTag", "SongProducer", { songmid: mid }],
    ["music.musichallSong.OtherVersionServer", "GetOtherVersionSongs", { songmid: mid }],
    [relation, "GetSimilarSongs", { songid }],
    [relation, "GetRelatedPlaylist", { songid, vecPlaylist: [] }],
    [relation, "GetSongLabels", { songid }],
  ];
  const payload = { comm: { ct: 24, cv: 0, uin: "0", format: "json" } };
  calls.forEach(([module, method, param], i) => { payload["req_" + i] = { module, method, param }; });
  try {
    const response = await request(musicu, {
      method: "POST", signal, redirect: "error", headers: { ...headers, "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    });
    if (response?.code !== 0) return [];
    return calls.map((_, i) => {
      const r = response["req_" + i];
      return r?.code === 0 && !r.subcode && !r.data?.code ? r.data : null;
    });
  } catch (e) {
    if (signal?.aborted) throw e;
    return [];
  }
}

function wikiSongs(rows, seen) {
  const result = [];
  for (const row of Array.isArray(rows) ? rows : []) {
    const t = row?.track || row;
    if (!t || !/^[a-zA-Z0-9]{1,64}$/.test(t.mid || "") || seen.has(t.mid)) continue;
    const name = plain(t.name || t.title).trim();
    if (!name) continue;
    seen.add(t.mid);
    const artist = (Array.isArray(t.singer) ? t.singer : []).map(a => plain(a?.name)).filter(Boolean).join("、");
    result.push({ id: t.mid, name, artist, imageUrl: photo(2, t.album?.mid || "") });
  }
  return result;
}

function addProducers(credits, groups) {
  for (const group of Array.isArray(groups) ? groups : []) {
    const role = plain(group?.Title).trim();
    if (!role || !Array.isArray(group.Producers)) continue;
    let credit = credits.find(c => c.role === role || role === "演唱" && c.role === "歌手");
    for (const p of group.Producers) {
      const name = plain(p?.Name).trim();
      if (!name) continue;
      if (!credit) {
        credit = { role, people: [] };
        credits.push(credit);
      }
      let person = credit.people.find(v => v.name === name);
      if (!person) {
        person = { name };
        credit.people.push(person);
      }
      if (!person.id && /^[a-zA-Z0-9]{1,64}$/.test(p.SingerMid || "")) person.id = p.SingerMid;
    }
  }
}

async function songWiki({ id, signal }) {
  const { track_info: raw, info = {} } = await detailPage(id, signal);
  const tr = song(raw);
  const artists = tr.artists.filter(a => a.id && a.name);
  const artist = tr.artists.map(a => a.name).filter(Boolean).join("、");
  const genres = detailValues(info.genre), languages = detailValues(info.lan);
  const features = { genres, languages };
  const facts = [];
  for (const [key, label] of [["pub_time", "发行时间"], ["company", "唱片公司"], ["genre", "歌曲流派"], ["lan", "歌曲语种"]]) {
    const values = detailValues(info[key]);
    if (key === "pub_time" && !values.length && raw.time_public) values.push(raw.time_public);
    if (values.length) facts.push({ label, values });
  }
  const bpm = Number(raw.bpm);
  if (bpm > 0 && bpm < 500) {
    features.bpm = bpm;
    facts.push({ label: "速度", values: [bpm + " BPM"] });
  }
  const credits = [];
  if (artists.length) credits.push({ role: "歌手", people: artists.map(({ id, name }) => ({ id, name })) });
  for (const [key, role] of [["lyricist", "作词"], ["composer", "作曲"], ["arranger", "编曲"]]) {
    const people = detailValues(info[key]).map(name => ({ name }));
    if (people.length) credits.push({ role, people });
  }
  const wiki = { intro: detailValues(info.intro).join("\n"), artists, credits, facts, features };
  const album = tr.album;
  if (album.id && album.name) wiki.album = { id: album.id, name: album.name, artist, imageUrl: album.imageUrl };
  const [crew, versions, similar, related, labels] = await wikiSections(id, raw.id, signal);
  addProducers(credits, crew?.Lst);
  const seen = new Set([id]);
  wiki.versions = wikiSongs(versions?.versionList, seen);
  wiki.similar = wikiSongs(similar?.vecSong, seen);
  const lists = new Map();
  for (const row of Array.isArray(related?.vecPlaylist) ? related.vecPlaylist : []) {
    if (!validListID(row?.tid) || !row.title) continue;
    const id = String(row.tid);
    lists.set(id, { id, name: plain(row.title), imageUrl: https(row.cover) });
  }
  wiki.playlists = [...lists.values()];
  // Other tag types include live listener counts and snippets of comments.
  const tags = new Set();
  for (const item of Array.isArray(labels?.labels) ? labels.labels : []) {
    const text = plain(item?.tagTxt).trim();
    if (item?.tagType === 1 && text.startsWith("#") && text.length > 1) tags.add(text.slice(1));
  }
  const extra = [...tags].filter(tag => !genres.includes(tag));
  if (extra.length) facts.push({ label: "歌曲标签", values: extra });
  return wiki;
}

async function artistIntro({ id, signal }) {
  checkMID(id);
  const info = await rpc("music.web_singer_info_svr", "get_singer_detail_info",
    { singermid: id, sort: 5, sin: 0, num: 1 }, signal);
  if (info.singer_info?.mid !== id) fail("unavailable", "QQ 音乐未找到该歌手");
  const brief = plain(info.singer_brief).trim(), sections = [];
  if (info.singer_info.other_name) sections.push({ title: "别名", text: plain(info.singer_info.other_name) });
  return { brief, sections };
}

// Membership dates are given in mainland local time. A stale level
// alone does not establish the listener's current subscription.
function planEnd(text) {
  if (!/^\d{4}-\d\d-\d\d(?: \d\d:\d\d:\d\d)?$/.test(text)) return 0;
  const t = Date.parse((text.length === 10 ? text + "T23:59:59" : text.replace(" ", "T")) + "+08:00");
  return Number.isFinite(t) && t > 0 ? t : 0;
}

async function memberships({ signal }) {
  const result = await signed(signal).call("VipLogin.VipLoginInter", "vip_login_base", {}, appClient);
  const user = result.identity || {};
  let name, expires;
  if (Number(result.svip) === 1) {
    name = "超级会员";
    expires = planEnd(result.send);
  } else if (Number(user.HugeVip) === 1) {
    name = "豪华绿钻";
    expires = planEnd(user.HugeVipEnd);
  } else if (Number(user.vip) === 1) {
    name = "绿钻";
    expires = planEnd(user.overdate);
  } else return [];
  const level = Number(user.level);
  return [{ name, level: Number.isSafeInteger(level) && level > 0 ? level : 0, expires }];
}

export const cloudy = {
  membership: { memberships },
  threads: {
    comments: ({ thread, offset, signal }) => readComments(thread, offset, signal),
    async counts({ thread, signal }) {
      const page = await readComments(thread, 0, signal, true);
      return { comments: page.total };
    },
    post: ({ thread, text, signal }) => postComment({ trackId: thread, text, signal }),
    like: ({ thread, id, on, signal }) => likeComment({ trackId: thread, commentId: id, on, signal }),
    delete: deleteComment,
  },
  discover: {
    daily: ({ signal }) => daily(signal),
    charts: ({ signal }) => charts(signal),
    recommended: ({ signal }) => pickedForYou(signal),
    featured: ({ limit, signal }) => taggedPlaylists(10000000, limit, signal),
    async highQuality({ limit, signal }) { return (await featured(signal)).slice(0, cardLimit(limit)); },
    async category({ category, limit, signal }) {
      if (!Object.hasOwn(categoryIDs, category)) fail("unsupported", "QQ 音乐没有这个分类");
      return taggedPlaylists(categoryIDs[category], limit, signal);
    },
    suggestions,
  },
  songInfo: {
    wiki: songWiki, artistIntro,
    async tags({ id, signal }) {
      const page = await detailPage(id, signal);
      return { genres: detailValues(page.info?.genre), moods: detailValues(page.info?.mood) };
    },
    choruses() { return {}; },
    redCount,
  },
  library: {
    userPlaylists, summary, likedIds, artistSongs, artistAlbums,
    details: libraryDetails, followedArtists: ({ signal }) => following(signal),
    moveTracks,
  },
};

// Public detail pages remain available when the optional account query
// is down. Always recheck the current state before a change.
async function optionalState(read, id, signal) {
  const session = currentSession();
  if (!session) return false;
  try {
    return await read(signed(signal), id);
  } catch (err) {
    if (signal?.aborted || session !== currentSession()) throw err;
    return false;
  }
}

const concern = "Concern.ConcernSystemServer";
async function following(signal) {
  const { session, check } = signed(signal);
  const artists = new Map();
  for (let page = 1; page <= 100; page++) {
    const args = query({ utf8: 1, page, perpage: 50, uin: session.id, g_tk: 5381, format: "json" });
    const r = await request("https://c.y.qq.com/rsc/fcgi-bin/fcg_order_singer_getlist.fcg?" + args,
      { signal, redirect: "error", headers: { ...headers, Cookie: musicCookie(session) } });
    check();
    if (r.code === 1000) fail("signIn", "请登录 QQ 音乐");
    if (r.code !== 0 || r.subcode || !Array.isArray(r.list)) throw new Error("QQ 音乐未返回关注的歌手");
    const before = artists.size;
    for (const v of r.list) {
      const id = v.singer_mid || v.singermid || v.singerMid || v.mid;
      checkMID(id);
      const name = v.singer_name || v.singername || v.singerName || v.name;
      artists.set(id, { ...singer({ mid: id, name }), following: true });
    }
    if (artists.size >= Number(r.num) || (r.num == null && r.list.length < 50)) return [...artists.values()];
    if (artists.size === before) break;
  }
  throw new Error("QQ 音乐关注列表不完整");
}

async function artistFollowed(auth, id) {
  const state = await auth.call(concern, "cgi_qry_concern_status", {
    vec_userinfo: [{ usertype: 1, userid: id }], opertype: 5, encrypt_singerid: 1,
  });
  const value = state.map_singer_status?.[id];
  if (value !== 0 && value !== 1) throw new Error("QQ 音乐未返回歌手关注状态");
  return value === 1;
}

export async function followArtist({ id, on, signal }) {
  checkMID(id);
  if (typeof on !== "boolean") fail("refused", "请指定是否关注");
  const auth = signed(signal);
  if (await artistFollowed(auth, id) === on) return;
  const d = await auth.call(concern, "cgi_concern_user_v2", {
    userinfo: { usertype: 1, userid: id }, opertype: on ? 0 : 1, encrypt_singerid: 1, source: 0,
  });
  if (d.code !== 0 || await artistFollowed(auth, id) !== on) {
    fail("refused", "QQ 音乐未确认歌手关注状态，请刷新后检查");
  }
}

// QQ's dirId is local to a user. Only the playlist ID opens the right
// detail page. Directory 201 identifies liked songs even after a rename.
function personalList(p, session, favorite) {
  if (!p) return null;
  const id = [p.tid, p.dissid, p.id].map(String).find(validListID);
  if (!id) return null;
  const owner = String(p.uin || p.creator?.uin || "").replace(/^o?0*/, "");
  const mine = !favorite && (!owner || owner === session.id);
  const fixed = mine && Number(p.dirId ?? p.dirid ?? p.dir_id) === 201;
  const info = listInfo({ ...p, dissid: id });
  return { ...info, mine, fixed, saved: !mine };
}

// New logins and profile reads may already supply this identifier. For
// older sessions ask only for the listener's own public profile. Never
// forward the authenticated musicu headers to this separate endpoint.
async function savedListOwner(session, data, signal) {
  const supplied = session.encryptUin || data.encryptUin || data.encrypt_uin;
  if (typeof supplied === "string" && supplied) return supplied;
  const params = query({ ct: 20, cv: 4747474, cid: 205360838, userid: session.id, format: "json" });
  const reply = await request("https://c6.y.qq.com/rsc/fcgi-bin/fcg_get_profile_homepage.fcg?" + params,
    { headers, signal, redirect: "error", credentials: "omit" });
  const owner = reply.data?.creator;
  const id = owner?.encrypt_uin;
  if (reply.code !== 0 || reply.subcode || typeof id !== "string" || !id ||
      (owner.uin && String(owner.uin).replace(/^o?0*/, "") !== session.id)) throw new Error("QQ 音乐未返回本人的收藏歌单标识");
  session.encryptUin = id;
  return id;
}

export async function playlists({ signal } = {}) {
  const auth = signed(signal);
  const { session, check: checkActive } = auth;
  const data = await directories(auth);
  const lists = new Map();
  for (const row of data.v_playlist) {
    const list = personalList(row, session, false);
    if (!list) continue;
    const prior = lists.get(list.id);
    if (!prior || list.fixed || (list.mine && !prior.mine)) lists.set(list.id, list);
  }

  // Saved playlists are paginated separately. A failed optional page must
  // not erase the listener's own lists or those already read.
  try {
    const encrypted = await savedListOwner(session, data, signal);
    checkActive();
    const pages = new Set();
    for (let offset = 0; offset < 10000;) {
      const page = await auth.call("music.musicasset.PlaylistFavRead", "CgiGetPlaylistFavInfo",
        { uin: encrypted, offset, size: 100 });
      if (!Array.isArray(page.v_list) || !page.v_list.length) break;
      const items = page.v_list.map(p => personalList(p, session, true)).filter(Boolean);
      const key = items.map(item => item.id).join(",");
      if (pages.has(key)) break;
      pages.add(key);
      for (const list of items) {
        if (!lists.has(list.id)) lists.set(list.id, list);
      }
      if (Number(page.hasmore ?? page.hasMore) !== 1) break;
      offset += page.v_list.length;
    }
  } catch (error) {
    checkActive();
    if (error.code === "signIn" || !lists.size) throw error;
  }
  return [...lists.values()].sort((a, b) => Number(b.fixed) - Number(a.fixed) || Number(b.mine) - Number(a.mine));
}

async function directories(auth) {
  const d = await auth.call("music.musicasset.PlaylistBaseRead", "GetPlaylistByUin", { uin: auth.session.id });
  if (!Array.isArray(d.v_playlist)) throw new Error("QQ 音乐歌单列表不完整");
  return d;
}

function checkMID(id) {
  if (typeof id !== "string" || !/^[A-Za-z0-9]{1,64}$/.test(id)) fail("unavailable", "无效的 QQ 音乐编号");
}

function checkOffset(offset) {
  if (!Number.isSafeInteger(offset) || offset < 0) fail("unavailable", "无效的 QQ 音乐分页位置");
}

export async function liked({ offset = 0, signal } = {}) {
  checkOffset(offset);
  const auth = signed(signal);
  const lists = await directories(auth);
  const liked = lists.v_playlist.map(v => personalList(v, auth.session, false)).find(p => p?.fixed);
  if (!liked) fail("unavailable", "QQ 音乐未返回我喜欢的歌单");
  const d = await auth.call("music.srfDissInfo.aiDissInfo", "uniform_get_Dissinfo",
    { disstid: Number(liked.id), song_begin: offset, song_num: 100 });
  if (String(d.dirinfo?.id) !== liked.id || !Array.isArray(d.songlist)) throw new Error("QQ 音乐喜欢列表不完整");
  const total = Number(d.total_song_num ?? d.dirinfo.songnum ?? liked.trackCount);
  const tracks = d.songlist.map(song).filter(t => t.id);
  return { tracks, total, more: !!tracks.length && offset + d.songlist.length < total };
}

async function likeStates(auth, ids) {
  const states = {};
  for (let i = 0; i < ids.length; i += 100) {
    const part = ids.slice(i, i + 100);
    part.forEach(checkMID);
    const d = await auth.call("music.musicasset.SongFavRead", "IsSongFanByMid", { v_songMid: part });
    for (const id of part) {
      if (typeof d.m_fan?.[id] !== "boolean") throw new Error("QQ 音乐未返回完整的喜欢状态");
      states[id] = d.m_fan[id];
    }
  }
  return states;
}

export async function isLiked({ ids, signal }) {
  if (!currentSession()) return {};
  return likeStates(signed(signal), [...new Set(ids)]);
}

function desired(on) {
  if (typeof on !== "boolean") fail("refused", "请指定是否收藏");
}

// The playlist API groups recording types differently from song details.
function writeSongPair(t) {
  if (!validListID(t.id)) fail("unavailable", "QQ 音乐歌曲编号无效");
  const type = Number(t.type ?? 0);
  if (!Number.isSafeInteger(type) || type < 0) fail("unavailable", "QQ 音乐歌曲类型无效");
  const songType = type <= 1 ? 0 : [5, 111, 112, 113].includes(type) ? type : 1;
  return { songId: Number(t.id), songType };
}

// Resolve the matching numeric ID for every MID before sending a batch.
async function songIDs(auth, trackIds, signal) {
  if (!Array.isArray(trackIds) || !trackIds.length || trackIds.length > 100) fail("refused", "一次请选择 1 到 100 首歌");
  trackIds.forEach(checkMID);
  const unique = [...new Set(trackIds)];
  const rows = [];
  for (let i = 0; i < unique.length; i += 4) {
    auth.check();
    const tracks = await Promise.all(unique.slice(i, i + 4).map(id => details(id, signal)));
    for (const t of tracks) rows.push(writeSongPair(t));
  }
  return rows;
}

async function write(auth, method, params) {
  const group = params.v_songInfo ? "PlaylistDetailWrite" : "PlaylistBaseWrite";
  const d = await auth.call("music.musicasset." + group, method, params);
  if (d.retCode !== 0 || !d.result || typeof d.result !== "object") fail("refused", "QQ 音乐未确认歌单变更，请刷新后检查");
  return d.result;
}

export async function like({ id, on, signal }) {
  desired(on);
  const auth = signed(signal);
  const state = async () => (await likeStates(auth, [id]))[id];
  if (await state() === on) return;
  const v_songInfo = await songIDs(auth, [id], signal);
  await write(auth, on ? "AddSonglist" : "DelSonglist", { dirId: 201, v_songInfo });
  if (await state() !== on) fail("refused", "QQ 音乐还未同步这首歌的喜欢状态，请刷新后检查");
}

function directoryNumber(p) {
  return Number(p.dirId ?? p.dirid ?? p.dir_id);
}

// Directory numbers can be reused. Resolve the global ID immediately
// before the write, and only allow ordinary directories in this account.
async function editable(auth, id) {
  if (!validListID(id)) fail("refused", "只能修改自己创建的普通歌单");
  const data = await directories(auth);
  const matches = data.v_playlist.filter(p => String(p.tid) === id);
  const row = matches[0];
  if (matches.length !== 1 || !personalList(row, auth.session, false)?.mine ||
      Number(row.invalid || 0) || Number(row.dirType || 0) ||
      !Number.isInteger(directoryNumber(row)) || directoryNumber(row) <= 0 || directoryNumber(row) >= 200) {
    fail("refused", "只能修改自己创建的普通歌单");
  }
  return row;
}

function confirmList(result, row) {
  if (String(result.tid) !== String(row.tid) || directoryNumber(result) !== directoryNumber(row)) {
    fail("refused", "QQ 音乐歌单编号不一致，请刷新后检查");
  }
}

function checkName(name) {
  if (typeof name !== "string" || !name.trim() || [...name].length > 20 || /[\x00-\x1f\x7f-\x9f]/.test(name)) {
    fail("refused", "请输入 1 到 20 个字符的歌单名称");
  }
}

export async function createPlaylist({ name, signal }) {
  checkName(name);
  const auth = signed(signal);
  const result = await write(auth, "AddPlaylist", { dirName: name });
  const row = await editable(auth, String(result.tid));
  confirmList(result, row);
  return personalList(row, auth.session, false);
}

export async function renamePlaylist({ id, name, signal }) {
  checkName(name);
  const auth = signed(signal);
  const row = await editable(auth, id);
  // Only change the name. Leave visibility, artwork and tags untouched.
  const result = await write(auth, "EditPlaylist", { dirId: directoryNumber(row), mask: 1, dirNewName: name, bFmtUtf8: true });
  confirmList(result, row);
  const after = await editable(auth, id);
  if (after.dirName !== name) fail("refused", "QQ 音乐尚未确认新的歌单名，请刷新后检查");
}

export async function deletePlaylist({ id, signal }) {
  const auth = signed(signal);
  const row = await editable(auth, id);
  const result = await write(auth, "DelPlaylist", { dirId: directoryNumber(row) });
  confirmList(result, row);
  if ((await directories(auth)).v_playlist.some(p => String(p.tid) === id)) {
    fail("refused", "QQ 音乐尚未确认删除歌单，请刷新后检查");
  }
}

async function editSongs({ id, trackIds, signal }, add) {
  const auth = signed(signal);
  const v_songInfo = await songIDs(auth, trackIds, signal);
  const row = await editable(auth, id);
  const result = await write(auth, add ? "AddSonglist" : "DelSonglist", { dirId: directoryNumber(row), v_songInfo });
  confirmList(result, row);
}
export function addToPlaylist(args) { return editSongs(args, true); }
export function removeFromPlaylist(args) { return editSongs(args, false); }

export async function savePlaylist({ id, on, signal }) {
  desired(on);
  if (!validListID(id)) fail("refused", "只能收藏普通歌单");
  const auth = signed(signal);
  if ((await directories(auth)).v_playlist.some(p => String(p.tid) === id)) fail("refused", "不能收藏自己的歌单");
  const r = await auth.call("music.musicasset.PlaylistFavWrite", on ? "FavPlaylist" : "CancelFavPlaylist",
    { uin: auth.session.id, v_playlistId: [Number(id)] });
  if (r.result !== 0 || !Array.isArray(r.v_failedPlaylistId) || r.v_failedPlaylistId.length) {
    fail("refused", "QQ 音乐没有确认歌单收藏状态");
  }
}

async function favoriteAlbums(auth, offset, signal) {
  const euin = await savedListOwner(auth.session, {}, signal);
  const d = await auth.call("music.musicasset.AlbumFavRead", "GetAlbumFavInfo_v2", { euin, offset, size: 20 });
  if (Number(d.hide) === 1 || !Array.isArray(d.v_list)) fail("unavailable", "QQ 音乐暂时没有返回收藏专辑");
  return { list: d.v_list, more: !!d.v_list.length && Number(d.hasmore) === 1 };
}

export async function savedAlbums({ offset = 0, signal } = {}) {
  checkOffset(offset);
  const { list, more } = await favoriteAlbums(signed(signal), offset, signal);
  const albums = list.map(a => {
    checkMID(a.mid);
    const album = record({ ...a, singer_list: a.v_singer });
    album.saved = true;
    album.imageUrl = https(a.logo) || album.imageUrl;
    if (Number(a.pubtime) > 0) album.released = new Date((Number(a.pubtime) + 28800) * 1000).toISOString().slice(0, 10);
    return album;
  });
  return { albums, more };
}

// QQ publishes spoken programmes in its album catalogue. A search match
// alone proves nothing: only confirmed spoken albums become podcast pages.
function spoken(a) {
  return Number(a.type) === 10025 || Number(a.albumType ?? a.album_type) === 10025 || a.albumType === "人声音频";
}

function showInfo(a, singers, subscribed) {
  const id = a.albumMid || a.mid;
  checkMID(id);
  return {
    id, name: plain(a.albumName || a.name), imageUrl: https(a.logo) || photo(2, id),
    description: plain(a.desc), publisher: (singers || []).map(s => s.singerName || s.name).filter(n => n && n !== "0").join("、"),
    subscribed, url: site + "n/ryqq/albumDetail/" + id,
  };
}

async function spokenAlbum(id, signal) {
  checkMID(id);
  const d = await rpc("music.musichallAlbum.AlbumInfoServer", "GetAlbumDetail", { albumMid: id }, signal);
  if (d.basicInfo?.albumMid !== id || !spoken(d.basicInfo)) fail("unavailable", "QQ 音乐未找到该播客");
  return showInfo(d.basicInfo, d.singer?.singerList, false);
}

async function podcasts(signal) {
  const d = await rpc("music.adaptor.SearchAdaptor", "do_search_v2",
    { query: "播客", search_type: 0, num_per_page: 20, page_num: 1, grp: 1 }, signal, null, web);
  const rows = d.body?.item_song?.items || [];
  const ids = [...new Set(rows.map(t => t.album?.mid).filter(Boolean))].slice(0, 8);
  const pages = await Promise.allSettled(ids.map(id => spokenAlbum(id, signal)));
  const found = pages.filter(p => p.status === "fulfilled").map(p => p.value);
  if (signal?.aborted || !found.length) fail("unavailable", "QQ 音乐暂时没有返回播客节目");
  return found;
}

export async function shows({ signal } = {}) {
  if (!currentSession()) return [];
  const auth = signed(signal), seen = new Set(), result = [];
  for (let offset = 0; offset < 10000;) {
    const { list, more } = await favoriteAlbums(auth, offset, signal);
    const before = seen.size;
    for (const a of list) {
      if (spoken(a) && !seen.has(a.mid)) result.push(showInfo(a, a.v_singer, true));
      seen.add(a.mid);
    }
    if (!more) return result;
    if (seen.size === before) break;
    offset += list.length;
  }
  throw new Error("QQ 音乐收藏列表不完整");
}

export async function show({ id, offset = 0, signal }) {
  checkMID(id);
  checkOffset(offset);
  const [show, page, subscribed] = await Promise.all([
    spokenAlbum(id, signal),
    rpc("music.musichallAlbum.AlbumSongList", "GetAlbumSongList",
      { albumMid: id, begin: offset, num: 50, order: 2 }, signal),
    optionalState(albumSaved, id, signal),
  ]);
  if (page.albumMid !== id || !Array.isArray(page.songList)) throw new Error("QQ 音乐播客分集不完整");
  show.episodeCount = Number(page.totalNum) || 0;
  show.subscribed = subscribed;
  const episodes = page.songList.map(({ songInfo: entry }) => {
    if (!entry?.mid || (entry.album?.mid && entry.album.mid !== id)) throw new Error("QQ 音乐播客分集编号不一致");
    const track = song(entry);
    return { ...track, showId: id, episodeId: track.id, description: plain(entry.desc), published: entry.time_public || "" };
  });
  return { show, episodes, more: !!episodes.length && offset + episodes.length < show.episodeCount };
}

async function albumSaved(auth, id) {
  const uin = auth.session.id;
  const d = await auth.call("music.musicasset.AlbumFavRead", "IsAlbumFan", {
    uin: validListID(uin) ? Number(uin) : uin, v_albumMid: [id],
  });
  if (typeof d.m_fan?.[id] !== "boolean") throw new Error("QQ 音乐未返回专辑收藏状态");
  return d.m_fan[id];
}

export async function saveAlbum({ id, on, signal }) {
  checkMID(id);
  desired(on);
  const auth = signed(signal);
  const uin = auth.session.id;
  if (await albumSaved(auth, id) === on) return;
  const d = await auth.call("music.musicasset.AlbumFavWrite", on ? "FavAlbum" : "CancelFavAlbum",
    { uin, v_albumMid: [id] });
  if (d.result !== 0 || d.v_failedAlbumId?.length || d.v_failedAlbumMid?.length || await albumSaved(auth, id) !== on) {
    fail("refused", "QQ 音乐没有确认专辑收藏状态");
  }
}

async function chart(id, signal) {
  if (!validListID(id)) fail("unavailable", "无效的 QQ 音乐榜单编号");
  let info;
  const tracks = await collect(async offset => {
    const page = await rpc(toplists, "GetDetail", {
      topid: Number(id), offset, num: 100, period: info?.period || "",
    }, signal);
    if (String(page.data?.topId) !== id || Number(page.data.recType) !== 10005 ||
        (info?.period && info.period !== page.data.period)) {
      fail("unavailable", "QQ 音乐榜单已变更，请重新打开");
    }
    if (!offset) info = page.data;
    return page;
  }, page => page.songInfoList, page => page.data.totalNum);
  return { ...chartInfo(info), tracks, trackCount: tracks.length };
}

export async function playlist({ id, signal }) {
  if (id.startsWith("chart:")) return chart(id.slice(6), signal);
  if (!validListID(id)) fail("unavailable", "无效的 QQ 音乐歌单编号");
  const session = currentSession();
  const { info, tracks, complete } = await listSnapshot(id, session, signal);
  return { ...info, thread: "playlist:" + id, tracks, trackCount: tracks.length,
    reorderable: !!session && complete && tracks.length > 1 };
}

// SeqSonglist accepts partial lists but changes the position of missing
// songs too. Only enable it for one complete, unambiguous snapshot.
async function listSnapshot(id, session, signal) {
  let info, total, complete = true;
  const pairs = new Map(), unique = new Set();
  const tracks = await collect(async offset => {
    if (session !== currentSession()) fail("signIn", "QQ 音乐登录状态已更改");
    const data = await rpc("music.srfDissInfo.aiDissInfo", "uniform_get_Dissinfo", {
      disstid: Number(id), song_begin: offset, song_num: 100,
    }, signal, session);
    if (session !== currentSession()) fail("signIn", "QQ 音乐登录状态已更改");
    if (String(data.dirinfo?.id) !== id) fail("unavailable", "QQ 音乐未找到该歌单或歌单未公开");
    const count = Number(data.total_song_num ?? data.dirinfo.songnum);
    if (offset === 0) {
      info = listInfo(data.dirinfo);
      total = count;
    }
    if (count !== total) complete = false;
    if (session) for (const item of data.songlist || []) {
      if (typeof item?.mid !== "string" || !/^[a-zA-Z0-9]{1,64}$/.test(item.mid) ||
          pairs.has(item.mid) || !validListID(item.id) ||
          !Number.isSafeInteger(Number(item.type ?? 0)) || Number(item.type) < 0) {
        complete = false;
        continue;
      }
      const pair = writeSongPair(item);
      const key = pair.songId + "/" + pair.songType;
      if (unique.has(key)) complete = false;
      unique.add(key);
      pairs.set(item.mid, pair);
    }
    return data;
  }, page => page.songlist, page => page.total_song_num || page.dirinfo.songnum);
  complete = complete && pairs.size === total && tracks.length === total;
  return { info, tracks, complete, pairs };
}

async function moveTracks({ playlist, ids, before = "", signal }) {
  const auth = signed(signal);
  if (typeof playlist !== "string" || !validListID(playlist) || typeof before !== "string" ||
      !Array.isArray(ids) || !ids.length) fail("refused", "请先选择自己的歌单和歌曲");
  const snapshot = () => listSnapshot(playlist, auth.session, signal);
  const { pairs, complete } = await snapshot();
  const move = new Set(ids);
  if (!complete || move.size !== ids.length || ids.some(id => !pairs.has(id)) ||
      (before && (!pairs.has(before) || move.has(before)))) {
    fail("unavailable", "请刷新后再调整 QQ 音乐歌单顺序");
  }
  const old = [...pairs.keys()];
  const next = old.filter(id => !move.has(id));
  next.splice(before ? next.indexOf(before) : next.length, 0, ...ids);
  if (old.every((id, i) => id === next[i])) return old;
  const row = await editable(auth, playlist);
  const count = row.songNum ?? row.songnum ?? row.song_cnt;
  if (count != null && Number(count) !== old.length) fail("unavailable", "歌单已改变，请先刷新");
  const reply = await auth.call("music.musicasset.PlaylistDetailWrite", "SeqSonglist", {
    dirId: directoryNumber(row), tid: Number(playlist), v_songPair: next.map(id => pairs.get(id))
  });
  if (reply.retCode !== 0) fail("refused", "QQ 音乐未确认调整结果，请刷新歌单");
  if (reply.result?.tid != null) confirmList(reply.result, row);
  const observed = await snapshot();
  if (!observed.complete || observed.tracks.length !== next.length ||
      observed.tracks.some((t, i) => t.id !== next[i])) {
    fail("unavailable", "请刷新 QQ 音乐歌单确认顺序");
  }
  return next;
}

function lyricText(encoded) {
  // A translation or romanization can be protected even alongside a
  // plain original. Accept only plain text or its UTF-8 base64 transport.
  if (!encoded || /^[a-f0-9]{32,}$/i.test(encoded)) return "";
  if (/^\s*\[/.test(encoded)) return plain(encoded);
  try {
    const binary = atob(encoded);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < bytes.length; i++) bytes[i] = binary.charCodeAt(i);
    const text = new TextDecoder("utf-8").decode(bytes);
    return /[\u0000-\u0008\u000e-\u001f\ufffd]/.test(text) ? "" : plain(text);
  } catch {
    return "";
  }
}

// Only use explicit timestamps in a plain response. QQ marks a line
// [start,duration] and ends each syllable with (start,duration), in ms.
function timedLines(lrc, translation) {
  if (!/^\[\d+,\d+\]/m.test(lrc)) return [];
  const translated = new Map();
  for (const row of translation.split(/\r?\n/)) {
    const m = /^\[(\d+):(\d+)(?:\.(\d+))?\](.*)$/.exec(row);
    if (m) translated.set((Number(m[1]) * 60 + Number(m[2])) * 1000 +
      Number((m[3] || "").padEnd(3, "0").slice(0, 3)), m[4].trim());
  }
  const lines = [];
  for (const row of lrc.split(/\r?\n/)) {
    const m = /^\[(\d{1,8}),(\d{1,8})\](.*)$/.exec(row);
    if (!m) continue;
    const start = Number(m[1]), end = start + Number(m[2]), words = [];
    let offset = 0, stamp;
    const marker = /\((\d{1,8}),(\d{1,8})\)/g;
    while ((stamp = marker.exec(m[3]))) {
      const text = m[3].slice(offset, stamp.index);
      const at = Number(stamp[1]), until = at + Number(stamp[2]);
      if (at < start || until > end || (words.length && at < words[words.length - 1].start)) return [];
      if (text) words.push({ start: at, end: until, text });
      offset = marker.lastIndex;
    }
    if (!words.length || m[3].slice(offset).trim()) return [];
    lines.push({ start, end, words, text: words.map(w => w.text).join(""), translation: translated.get(start) || "" });
  }
  return lines;
}

function lyricResult(lrc, translation, roman = "") {
  const text = lrc.replace(/\[[^\]\n]*\]/g, "").trim();
  if (!text || /^(暂无歌词|此歌曲为没有填词的纯音乐，请您欣赏)$/.test(text)) return { lrc: "" };
  const lines = timedLines(lrc, translation);
  if (lines.length) return { lines, translation, roman };
  return { lrc, translation, roman };
}

export async function lyrics({ id, signal }) {
  try {
    const data = await rpc("music.musichallSong.PlayLyricInfo", "GetPlayLyricInfo", {
      songMID: id, crypt: 0, ct: 19, cv: 2111, qrc: 0, trans: 1, roma: 1,
    }, signal);
    if (data.lyric) {
      const result = lyricResult(lyricText(data.lyric), lyricText(data.trans), lyricText(data.roma));
      if (result.lrc || result.lines?.length) return result;
    }
  } catch (error) {
    if (signal?.aborted || error.code === "rateLimited") throw error;
  }
  const data = await cgi("lyric/fcgi-bin/fcg_query_lyric_new.fcg", {
    songmid: id, nobase64: 1, platform: "yqq.json", g_tk: 5381,
  }, signal);
  return lyricResult(plain(data.lyric), plain(data.trans), plain(data.roma));
}

async function detailPage(id, signal) {
  checkMID(id);
  const result = await rpc("music.pf_song_detail_svr", "get_song_detail_yqq", { song_mid: id }, signal);
  if (result.track_info?.mid !== id) fail("unavailable", "QQ 音乐未找到该歌曲");
  return result;
}

async function details(id, signal) {
  return (await detailPage(id, signal)).track_info;
}

// GetNewCommentList repeats page one unless it receives the previous SeqNo.
// Keep just the next cursor of each recently viewed thread.
const commentPages = new Map();
const openThreads = new Map();
// QQ comment IDs are opaque, frequently punctuated strings, not song
// numbers. A like request only names its comment: bind it to the track
// which supplied the ID so a stale panel cannot act on another thread.
const commentTracks = new Map();
function rememberComment(id, trackId, owner) {
  if (!id || id === "undefined") return;
  commentTracks.delete(id);
  commentTracks.set(id, { thread: trackId, owner });
  if (commentTracks.size > 2000) commentTracks.delete(commentTracks.keys().next().value);
}

function comment(c, session) {
  const item = {
    id: String(c.CmId), author: plain(c.Nick), avatarUrl: https(c.Avatar),
    text: plain(c.Content), time: (Number(c.PubTime) || 0) * 1000, likes: Number(c.PraiseNum) || 0,
    liked: Number(c.IsPraised) === 1, location: plain(c.Location),
  };
  // Only trust a positive ownership flag on an authenticated response.
  // Nicknames are neither unique nor stable.
  if (session && c.IsSelf === 1 && (!session.encryptUin || !c.EncryptUin || c.EncryptUin === session.encryptUin)) {
    item.authorId = session.id;
  }
  if (Array.isArray(c.RepliedComments) && c.RepliedComments.length) {
    item.replied = c.RepliedComments.map(r => ({ author: plain(r.Nick), text: plain(r.Content) }));
  }
  return item;
}

export function comments({ trackId, offset = 0, signal }) {
  return readComments(trackId, offset, signal);
}

// QQ identifies songs, albums and playlists in different business
// domains. Keep the pagination cursor scoped to that complete thread.
async function readComments(trackId, offset = 0, signal, countOnly = false) {
  const generation = loginGeneration;
  const session = countOnly ? null : currentSession();
  const page = /^(album|playlist):([1-9]\d*)$/.exec(trackId);
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "评论位置无效");
  if (page && !validListID(page[2])) fail("unavailable", "QQ 音乐评论编号错误");
  const kind = page ? (page[1] === "album" ? 2 : 3) : 1;
  const previous = offset ? commentPages.get(trackId) : null;
  if (offset && previous?.offset !== offset) throw new Error("请重新打开 QQ 音乐评论");
  const bizId = previous?.bizId || page?.[2] || String((await details(trackId, signal)).id);
  if (!validListID(bizId)) fail("unavailable", "QQ 音乐未返回评论区编号");
  const data = await rpc("music.globalComment.CommentRead", "GetNewCommentList", {
    BizType: kind, BizId: bizId, PageSize: countOnly ? 1 : 25, PageNum: previous?.page || 0,
    LastCommentSeqNo: previous?.seq || "", LastTotal: previous?.total || 0,
    LastTotalVer: previous?.version || "0", FromCommentId: "", PicEnable: 1, WithHot: offset || countOnly ? 0 : 1,
  }, signal, session);
  if (generation !== loginGeneration || (session && session !== currentSession())) fail("signIn", "QQ 音乐登录状态已更改");
  if (data.BizId != null && String(data.BizId) !== bizId || data.BizType != null && Number(data.BizType) !== kind) {
    fail("unavailable", "QQ 音乐评论区不匹配");
  }
  const list = data.CommentList;
  if (countOnly && list) return { total: Number(list.Total) || 0 };
  if (!list || (!Array.isArray(list.Comments) && Number(list.Total) > 0)) throw new Error("QQ 音乐评论数据不完整");
  // Inserting a comment while scrolling can move the last row of one
  // page to the next. Cloudy's offset counts the distinct rows it kept.
  const seen = new Set(previous?.seen);
  const comments = [];
  for (const row of list.Comments || []) {
    if (row.CmId == null || !String(row.CmId) || seen.has(String(row.CmId))) continue;
    const item = comment(row, session);
    comments.push(item);
    seen.add(item.id);
    if (seen.size > 500) seen.delete(seen.values().next().value);
  }
  const hot = offset ? [] : (data.CommentList2?.Comments || []).filter(c => c.CmId).map(c => comment(c, session));
  const total = Number(list?.Total) || 0;
  const seq = list.Comments?.[list.Comments.length - 1]?.SeqNo;
  const more = !!comments.length && !!seq && seq !== previous?.seq && Number(list.HasMore) === 1;
  if (!signal?.aborted && generation === loginGeneration) {
    if (session) {
      for (const item of [...comments, ...hot]) rememberComment(item.id, trackId, item.authorId);
      if (page) {
        openThreads.delete(trackId);
        openThreads.set(trackId, { BizType: kind, BizId: bizId });
        if (openThreads.size > 32) openThreads.delete(openThreads.keys().next().value);
      }
    }
    commentPages.delete(trackId);
    if (more) {
      if (commentPages.size >= 16) commentPages.delete(commentPages.keys().next().value);
      commentPages.set(trackId, {
        bizId, offset: offset + comments.length, seq, total, seen,
        version: data.TotalVer, page: (previous?.page || 0) + 1,
      });
    }
  }
  return { comments, total, more, hot, ...(page && !session ? { readOnly: true } : {}) };
}

// Use the QQ web form's own session token, keeping comment text and
// login details out of URLs. A timed out submission is never replayed.
async function submitComment(auth, signal, fields) {
  const { session, check } = auth;
  const url = fields.commentid
    ? "https://c.y.qq.com/base/fcgi-bin/fcg_global_comment_praise_h5.fcg"
    : "https://c.y.qq.com/base/fcgi-bin/fcg_global_comment_h5.fcg";
  const body = query({
    g_tk: hash33(session.key, 5381), loginUin: session.id, hostUin: 0, format: "json",
    inCharset: "utf8", outCharset: "utf-8", reqtype: 2, ...fields,
  });
  check();
  const result = await request(url, {
    method: "POST", signal, redirect: "error", body,
    headers: { ...headers, Cookie: musicCookie(session), "Content-Type": "application/x-www-form-urlencoded" },
  });
  check();
  if (result?.code === 1000) fail("signIn", "请先登录 QQ 音乐");
  if (result?.code !== 0 || Number(result.subcode || 0) !== 0) fail("refused", "QQ 音乐未确认评论操作，请刷新后检查");
  return result;
}

export async function likeComment({ trackId, commentId, on, signal }) {
  const auth = signed(signal);
  if (typeof on !== "boolean" || !commentId || !trackId || commentTracks.get(commentId)?.thread !== trackId) {
    fail("refused", "请重新打开评论区再操作");
  }
  await submitComment(auth, signal, { cmd: on ? 1 : 2, commentid: commentId });
}

export async function postComment({ trackId, text, signal }) {
  const auth = signed(signal);
  if (typeof text !== "string" || !text.trim() || text.trim().length > 300) fail("refused", "请输入 1 到 300 个字符的评论");
  const page = openThreads.get(trackId);
  if (!page) checkMID(trackId);
  const [track, user] = await Promise.all([page ? null : details(trackId, signal), profile(auth.session, signal)]);
  const content = text.trim();
  let id;
  if (page) {
    const reply = await auth.call("music.globalComment.CommentWriteServer", "AddComment", { ...page, Content: content });
    if (reply.SubCode === 0 && !reply.VerifyUrl && (!reply.BizId || String(reply.BizId) === page.BizId) &&
        (!reply.BizType || Number(reply.BizType) === page.BizType)) id = reply.AddedCmId;
  } else {
    if (!validListID(track.id)) fail("unavailable", "QQ 音乐未返回歌曲编号");
    const result = await submitComment(auth, signal, { cmd: 1, biztype: 1, topid: String(track.id), content });
    if (!result.topid || String(result.topid) === String(track.id)) id = result.newcommentid;
  }
  if (typeof id !== "string" || !id || id === "0") {
    fail("refused", "QQ 音乐未返回新评论编号，请刷新确认后再发送");
  }
  rememberComment(id, trackId, auth.session.id);
  return { id, authorId: auth.session.id, author: user.name, avatarUrl: user.imageUrl, text: content, time: Date.now(), likes: 0, liked: false };
}

export async function deleteComment({ thread, id, signal }) {
  const auth = signed(signal);
  const entry = commentTracks.get(id);
  if (!entry || !thread || entry.thread !== thread || entry.owner !== auth.session.id || id === "0") {
    fail("refused", "只能删除自己在当前评论区发表的评论");
  }
  const reply = await auth.call("music.globalComment.CommentWriteServer", "DelComment", { CommentId: id });
  if (reply.SubCode !== 0 || reply.VerifyUrl) fail("refused", "QQ 音乐未确认删除，请刷新评论区");
  commentTracks.delete(id);
}

const levels = [
  { quality: "standard", prefix: "M500", type: "mp3", bytes: "size_128mp3", bitRate: 128000 },
  { quality: "high", prefix: "M800", type: "mp3", bytes: "size_320mp3", bitRate: 320000 },
  { quality: "lossless", prefix: "F000", type: "flac", bytes: "size_flac", bitRate: 0 },
];

function audioURL(path, servers) {
  // A stream URL goes straight to the host player. Only accept QQ Music
  // delivery endpoints and HTTPS, including for a base supplied as HTTP.
  const cdn = /^https:\/\/(?:aqqmusic\.tc\.qq\.com|[a-z0-9-]+\.stream\.qqmusic\.qq\.com)\//i;
  if (/^https?:\/\//i.test(path)) {
    const url = https(path);
    if (cdn.test(url)) return url;
  } else if (/^[a-z0-9_.-]+\.(?:mp3|flac)(?:\?|$)/i.test(path)) {
    const base = (servers || []).map(https).find(url => cdn.test(url));
    if (base) return base + path;
    if (!servers?.length) return "https://isure.stream.qqmusic.qq.com/" + path;
  }
  fail("noStream", "QQ 音乐返回了无效的播放地址");
}

export async function stream({ id, quality = "standard", signal }) {
  const session = currentSession();
  const track = await details(id, signal);
  if (track.status < 0) fail("noCopyright", "QQ 音乐暂无该歌曲版权");
  const media = track.file?.media_mid || track.strMediaMid || track.media_mid || id;
  const guid = String(1000000000 + Math.floor(Math.random() * 9000000000));
  const max = session ? Math.max(0, levels.findIndex(level => level.quality === quality)) : 0;
  let refused = false;
  for (let i = max; i >= 0; i--) {
    if (session !== currentSession()) fail("signIn", "QQ 音乐登录状态已更改");
    const level = levels[i];
    if (i && track.file?.[level.bytes] === 0) continue;
    const params = {
      guid, songmid: [id], songtype: [track.type || 0], uin: session?.id || "0",
      filename: [level.prefix + id + media + "." + level.type],
    };
    let data;
    try {
      data = session
        ? await rpc("music.vkey.GetVkey", "UrlGetVkey", { ...params, ctx: 0 }, signal, session, appClient)
        : await rpc("vkey.GetVkeyServer", "CgiGetVkey", { ...params, loginflag: 0, platform: "20" }, signal);
    } catch (error) {
      if (!i || signal?.aborted || ![500, 502, 503, 504].includes(error.httpStatus)) throw error;
      continue;
    }
    const row = data.midurlinfo?.[0];
    if (!row && i && Array.isArray(data.midurlinfo)) continue;
    if (!row || (row.songmid && row.songmid !== id)) fail("noStream", "QQ 音乐未返回该曲的播放信息");
    if (session !== currentSession()) fail("signIn", "QQ 音乐登录状态已更改");
    const path = row.wifiurl || row.purl;
    if (Number(row.result) || !path) {
      if (Number(row.result) || row.opi30surl) refused = true;
      continue;
    }
    // Preview URLs (including opi30surl) are never full tracks. Accept only
    // the ordinary MP3 and FLAC files, and report the level actually granted.
    const url = audioURL(path, data.sip);
    const filename = url.split("?")[0].split("/").pop();
    const actual = levels.find(l => filename.startsWith(l.prefix) && filename.endsWith("." + l.type));
    if (!actual || (row.is_try && row.is_try !== "0") || (row.is_preview && row.is_preview !== "0")) fail("unavailable", "QQ 音乐未提供完整曲目");
    const size = Number(track.file?.[actual.bytes]) || 0;
    const bitRate = actual.bitRate || (size && track.interval > 0 ? Math.round(size * 8 / track.interval) : 0);
    return {
      url, type: actual.type, quality: actual.quality,
      size, bitRate,
      gain: Number(track.volume?.gain) || 0, peak: Number(track.volume?.peak) || 0,
    };
  }
  if (!refused) fail("noStream", "QQ 音乐暂未返回播放地址");
  if (!session && track.pay?.pay_play) fail("signIn", "请登录拥有此歌曲播放权益的 QQ 音乐账号");
  fail("unavailable", "QQ 音乐未提供播放权限，请检查账号权益或地区限制");
}
