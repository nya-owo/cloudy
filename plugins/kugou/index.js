// KuGou's public search and mobile catalog. Track IDs are the standard
// audio hashes, so a saved queue never depends on a previous search or URL.
const player = "https://m.kugou.com/app/i/getSongInfo.php";
const catalog = "https://mobiles.kugou.com/api/v3/";
let loginGeneration = 0;

function fail(code, message) {
  throw Object.assign(new Error(message), { code });
}

async function get(url, params, signal, headers = {}) {
  const response = await fetch(url + "?" + new URLSearchParams(params), {
    signal, headers, redirect: "error"
  });
  if (response.status === 429) fail("rateLimited", "酷狗请求过于频繁，请稍后再试");
  if (!response.ok) throw new Error("酷狗请求失败（HTTP " + response.status + "）");
  return response.json();
}

async function data(url, params, signal) {
  const result = await get(url, params, signal);
  if (Number(result.status) !== 1 || !result.data) {
    fail("unavailable", "酷狗暂时无法提供该内容");
  }
  return result.data;
}

// Keep the existing player cookie in the vault. The account gateway uses
// its ID and ticket, and neither goes to search, lyrics or audio CDNs.
function session() {
  return typeof host === "undefined" ? "" : host.secrets?.get("session") || "";
}

function localAccount() {
  const cookie = session();
  if (!cookie.startsWith("KuGoo=")) return null;
  const values = new URLSearchParams(cookie.slice("KuGoo=".length));
  const id = values.get("KugooID");
  const token = values.get("t");
  if (!numberID(id) || !token) return null;
  const name = (values.get("NickName") || "").replace(/[%\\]u([0-9a-f]{4})/gi,
    (_, hex) => String.fromCharCode(parseInt(hex, 16)));
  return { id, name: name || "酷狗用户 " + id, token, generation: loginGeneration };
}

// QR and gateway clients adapted from dddaniel1/mygo-plugin-kugou, 96e9b76.
// Copyright (c) 2026 dddaniel1, MIT. See THIRD_PARTY_LICENSE.
// Device identifiers are local to this installation. Neither the QR
// ticket nor a pending login is written to storage.
const WEB_SALT = "NVPh5oo715z5DIWAeQlhMDsWXXQV4hwt";
const APPID = 1005;
const CLIENTVER = 20489;
const SRCAPPID = 2919;
const ANDROID_SALT = "OIlwieks28dk2k092lksi2UIkp";
const USER_AGENT = "Android15-1070-11083-46-0-DiscoveryDRADProtocol-wifi";

function hexToDecimal(hex) {
  const digits = [0]; // least significant first
  for (const ch of hex) {
    let carry = parseInt(ch, 16);
    for (let i = 0; i < digits.length; i++) {
      const v = digits[i] * 16 + carry;
      digits[i] = v % 10;
      carry = Math.floor(v / 10);
    }
    while (carry > 0) {
      digits.push(carry % 10);
      carry = Math.floor(carry / 10);
    }
  }
  return digits.reverse().join("");
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// ------------------------------------------------------------ device setup

function randomString(len) {
  const pool = "1234567890ABCDEFGHIJKLMNOPQRSTUVWXYZ";
  let out = "";
  for (let i = 0; i < len; i++) out += pool[Math.floor(Math.random() * pool.length)];
  return out;
}

function deviceId() {
  let guid = host.storage.get("guid");
  if (!guid) {
    guid = "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
      const r = (Math.random() * 16) | 0;
      return (c === "x" ? r : (r & 0x3) | 0x8).toString(16);
    });
    host.storage.set("guid", guid);
  }
  return guid;
}

function deviceBits() {
  const guid = deviceId();
  let dfid = host.storage.get("dfid");
  if (!dfid) {
    dfid = randomString(24);
    host.storage.set("dfid", dfid);
  }
  let dev = host.storage.get("dev");
  if (!dev) {
    dev = randomString(10);
    host.storage.set("dev", dev);
  }
  const mid = host.storage.get("mid") || hexToDecimal(host.crypto.md5(guid));
  host.storage.set("mid", mid);
  return { dfid, mid, dev };
}

function signAndroid(params, data) {
  const s = Object.keys(params)
    .sort()
    .map((k) => `${k}=${typeof params[k] === "object" ? JSON.stringify(params[k]) : params[k]}`)
    .join("");
  return host.crypto.md5(`${ANDROID_SALT}${s}${data || ""}${ANDROID_SALT}`);
}

function signWeb(params) {
  const s = Object.keys(params)
    .sort()
    .map((k) => `${k}=${params[k]}`)
    .join("");
  return host.crypto.md5(`${WEB_SALT}${s}${WEB_SALT}`);
}

async function kgWeb(path, moduleParams, signal) {
  const { dfid, mid } = deviceBits();
  const clienttime = Math.floor(Date.now() / 1000);
  const p = {
    dfid,
    mid,
    uuid: "-",
    appid: APPID,
    clientver: CLIENTVER,
    clienttime,
    ...moduleParams,
  };
  p.signature = signWeb(p);
  const qs = Object.keys(p)
    .map((k) => `${k}=${encodeURIComponent(p[k])}`)
    .join("&");
  const res = await fetch(`https://login-user.kugou.com${path}?${qs}`, {
    redirect: "error", signal,
  });
  if (!res.ok) fail("signIn", "酷狗登录服务暂不可用，请稍后重试");
  const result = await res.json();
  if (Number(result?.status) !== 1 || !result.data) fail("signIn", "酷狗未能完成扫码请求，请刷新重试");
  return result;
}

async function qrCreate(signal) {
  const r = await kgWeb("/v2/qrcode", {
    appid: 1001,
    type: 1,
    plat: 4,
    qrcode_txt: `https://h5.kugou.com/apps/loginQRCode/html/index.html?appid=${APPID}&`,
    srcappid: SRCAPPID,
  }, signal);
  return r?.data?.qrcode || r?.data?.key || "";
}

async function qrCheck(key, signal) {
  const { dev } = deviceBits();
  return kgWeb("/v2/get_userinfo_qrcode", {
    plat: 4,
    appid: APPID,
    srcappid: SRCAPPID,
    qrcode: key,
    dev,
  }, signal);
}

export async function signIn({ signal } = {}) {
  if (!host.secrets || !host.signInPrompt) fail("unsupported", "此版本不支持酷狗扫码登录");
  const generation = ++loginGeneration;
  function checkActive() {
    if (signal?.aborted || generation !== loginGeneration) fail("signIn", "酷狗登录已取消");
  }
  checkActive();
  try {
    const key = await qrCreate(signal);
    checkActive();
    if (typeof key !== "string" || !key || key.length > 512) fail("signIn", "酷狗未返回二维码，请刷新");
    const qr = "https://h5.kugou.com/apps/loginQRCode/html/index.html?qrcode=" + encodeURIComponent(key);
    host.signInPrompt({ qr, text: "请使用酷狗音乐 App 扫码登录" });
    let scanned = false;
    const until = Date.now() + 180000;
    while (Date.now() < until) {
      await sleep(2000);
      checkActive();
      const { data } = await qrCheck(key, signal);
      checkActive();
      switch (Number(data.status)) {
        case 1:
          continue;
        case 2:
          if (!scanned) host.signInPrompt({ scanned: true });
          scanned = true;
          continue;
        case 4: {
          const id = String(data.userid || "");
          const token = data.token;
          if (!/^[1-9]\d*$/.test(id) || typeof token !== "string" || !token || /[;\s&]/.test(token)) {
            fail("signIn", "未获得有效酷狗账号，请重新扫码");
          }
          const name = String(data.nickname || data.username || "酷狗用户 " + id);
          const imageUrl = image(data.pic) || image(data.avatar);
          const user = imageUrl ? { id, name, imageUrl } : await fetchProfile({ id, name, token, generation }, signal);
          checkActive();
          const fields = new URLSearchParams({ KugooID: id, t: token, NickName: name });
          host.secrets.set("session", "KuGoo=" + fields.toString());
          clearLibrary();
          if (user.imageUrl) cachedProfile = user;
          return user;
        }
        case 0:
          fail("signIn", "二维码已过期，请刷新");
        default:
          fail("signIn", "酷狗登录未确认，请重新扫码");
      }
    }
    fail("signIn", "二维码已过期，请刷新");
  } catch (err) {
    checkActive();
    if (err?.code === "signIn") throw err;
    fail("signIn", "酷狗扫码登录失败，请刷新重试");
  }
}

let cachedProfile;
let library = new Map();
const savedIDs = new Map();

function clearLibrary() {
  cachedProfile = undefined;
  dailyHistory = styleOptions = savedStylePage = undefined;
  library.clear();
  savedIDs.clear();
  threadPages.clear();
  commentEntries.clear();
  likedCache = null;
}

// The standard client uses its public key to encrypt the ticket for
// get_my_info. Adapted from bitbyte404/mygo-music-kugou-lite (MIT).
const profilePublicKey = BigInt("0xc8006ed03842d2628209bd314984ca5ed6cfe06e30c95f9d4704d9c49791d7a935ba950ecb0bc8ebf5f5994f0bac927a7eb151b3c1de343303fa539c83136eccfd7d7e511e2dbce18eaa9f784c9b50d443e75865979e0a5e216e46c684066a8d6b998580bbaa22d73f5790286bb14742e83244e44db6d707ffe162c5c7002d45");

function modpow(b, e, m) {
  let r = 1n;
  b %= m;
  while (e > 0n) {
    if (e & 1n) r = (r * b) % m;
    b = (b * b) % m;
    e >>= 1n;
  }
  return r;
}

function profileProof(token, clienttime) {
  const bytes = new TextEncoder().encode(JSON.stringify({ token, clienttime }));
  if (bytes.length > 128) fail("signIn", "酷狗登录凭据无效");
  let block = 0n;
  for (let i = 0; i < 128; i++) block = (block << 8n) | BigInt(bytes[i] || 0);
  return modpow(block, 65537n, profilePublicKey).toString(16).padStart(256, "0").toUpperCase();
}

function checkSession(me, signal) {
  if (signal?.aborted) fail("unavailable", "酷狗请求已取消");
  if (me.generation !== loginGeneration) fail("signIn", "酷狗登录状态已更改");
}

// Only personal requests carry a ticket. Saved public collections use
// their creator's global ID, with no account credentials in the request.
async function gateway(me, signal, path, router, payload, params = {}) {
  checkSession(me, signal);
  const { dfid, mid } = deviceBits();
  const clienttime = params.clienttime ?? Math.floor(Date.now() / 1000);
  const query = { dfid, mid, uuid: "-", appid: APPID, clientver: CLIENTVER, clienttime, ...params };
  const headers = { "User-Agent": USER_AGENT, dfid, mid, clienttime: String(clienttime) };
  const init = { headers, signal, redirect: "error" };
  if (router) headers["x-router"] = router;
  const membership = path === "/v1/get_union_vip";
  if (me.token && (payload || path === "/v5/url" || membership)) {
    query.userid = me.id;
    query.token = me.token;
  }
  if (payload === "") init.method = "POST";
  if (payload) {
    headers["Content-Type"] = "application/json;charset=utf-8";
    init.method = "POST";
    init.body = JSON.stringify(payload);
  }
  query.signature = signAndroid(query, init.body);
  let response, result;
  try {
    const origin = membership ? "https://kugouvip.kugou.com" : "https://gateway.kugou.com";
    response = await fetch(origin + path + "?" + new URLSearchParams(query), init);
    if (response.ok) result = await response.json();
  } catch {
    // A fetch error may contain the request URL. Never pass it to the UI.
    checkSession(me, signal);
    fail("unavailable", "暂时无法连接酷狗音乐");
  }
  checkSession(me, signal);
  if (response.status === 429) fail("rateLimited", "酷狗请求过于频繁，请稍后再试");
  if (response.status === 401 || /登录|token.*(?:invalid|expire|无效|过期)/i.test(result?.error || "")) {
    fail("signIn", "酷狗登录已失效，请重新登录");
  }
  if (Number(result?.status) !== 1) fail("unavailable", "酷狗暂时无法提供该内容");
  if (path === "/v5/url") return (Array.isArray(result.data) ? result.data[0] : result.data) || result;
  if (path === "/mcomment/v1/cmtlist" || path === "/mcomment/v1/weightlist" ||
      path === "/m.comment.service/v1/cmtlist") return result.data ?? result;
  return result.data ?? {};
}

// Existing installations only saved the nickname. The profile endpoint
// can fill in the avatar without changing or renewing the session.
async function profileInfo(me, signal) {
  const now = Math.floor(Date.now() / 1000);
  const info = await gateway(me, signal, "/v3/get_my_info", "usercenter.kugou.com", {
    visit_time: now, usertype: 1, userid: Number(me.id), p: profileProof(me.token, now)
  }, { plat: 1 });
  checkSession(me, signal);
  if (info.userid != null && String(info.userid) !== me.id) fail("unavailable", "酷狗账号信息不匹配");
  return info;
}

export async function ownProfile({ user, signal }) {
  const info = await profileInfo(libraryOwner(user), signal);
  const follows = info.follows, followers = info.fans;
  if (![follows, followers].every(n => Number.isSafeInteger(n) && n >= 0)) {
    fail("unavailable", "酷狗未返回本人的关注和粉丝信息");
  }
  const signature = typeof info.descri === "string" ? info.descri.trim() : "";
  return { id: user, follows, followers, signature };
}

async function fetchProfile(me, signal) {
  const { id, name } = me;
  try {
    const info = await profileInfo(me, signal);
    const imageUrl = image(info.pic) || image(info.avatar);
    return imageUrl ? { id, name: info.nickname || name, imageUrl } : { id, name };
  } catch {
    checkSession(me, signal);
    return { id, name };
  }
}

export async function account({ signal } = {}) {
  const me = localAccount();
  if (!me) return null;
  checkSession(me, signal);
  if (cachedProfile?.id === me.id) return cachedProfile;
  const user = await fetchProfile(me, signal);
  checkSession(me, signal);
  if (user.imageUrl) cachedProfile = user;
  return user;
}

export function signOut() {
  loginGeneration++;
  clearLibrary();
  host.secrets?.remove("session");
}

function image(url) {
  if (Array.isArray(url)) url = url[0];
  if (typeof url !== "string") return "";
  url = url.trim().replace(/^\/\//, "https://");
  if (!/^https?:\/\/[\w.-]+\.(?:kugou|kgimg)\.com\//i.test(url)) return "";
  return url.replace(/^http:/i, "https:").replace(/%7Bsize%7D/ig, "{size}");
}

function numberID(value) {
  if (typeof value === "string") return /^[1-9]\d*$/.test(value) ? value : "";
  return Number.isSafeInteger(value) && value > 0 ? String(value) : "";
}

function credits(items) {
  return items.map(a => ({ id: numberID(a.id), name: a.name || "" })).filter(a => a.name);
}

function names(text, ids = []) {
  return (text || "").split("、").map((name, i) => ({
    id: numberID(ids[i]), name: name.trim()
  })).filter(a => a.name);
}

function artistInfo(item) {
  return {
    id: numberID(item.AuthorId || item.singerid),
    name: item.AuthorName || item.singername || "",
    imageUrl: image(item.Avatar || item.imgurl),
    trackCount: Number(item.AudioCount || item.songcount || 0),
    albumCount: Number(item.AlbumCount || item.albumcount || 0),
    brief: item.profile || item.intro || ""
  };
}

function albumInfo(item) {
  const singer = item.singername || item.singer || "";
  return {
    id: numberID(item.albumid),
    name: item.albumname || "",
    imageUrl: image(item.img || item.imgurl),
    artists: item.singers?.length ? credits(item.singers) : names(singer, singer.includes("、") ? [] : [item.singerid]),
    released: (item.publish_time || item.publishtime || "").slice(0, 10),
    trackCount: Number(item.songcount || 0),
    description: item.intro || ""
  };
}

function playlistInfo(item) {
  return {
    id: numberID(item.specialid),
    name: item.specialname || "",
    imageUrl: image(item.img || item.imgurl || item.pic),
    description: item.intro || "",
    owner: item.nickname || item.username || "",
    trackCount: Number(item.song_count || item.songcount || 0),
    playCount: Number(item.total_play_count || item.playcount || item.play_count || 0),
    savedCount: Number(item.collect_count || item.collectcount || 0)
  };
}

// The library includes saved albums (source 2), saved public lists
// (type 1) and the listener's own lists. A listid is local to one account.
// See bitbyte404 and craigary's MIT clients in THIRD_PARTY_LICENSE.
const cloudRouter = "cloudlist.service.kugou.com";

function likedRank(row) {
  if (Number(row.is_def) === 2) return 3;
  if (row.name === "我喜欢" || row.name === "我喜欢的音乐") return 2;
  return Number(row.listid) === 2 || Number(row.is_def) === 1 || row.name === "默认收藏" ? 1 : 0;
}

function cloudEntry(row, me) {
  if (Number(row.source) === 2) return null;
  const slot = numberID(row.listid);
  const creator = numberID(row.list_create_userid);
  const mine = Number(row.type) !== 1 && (!creator || creator === me.id);
  const gid = mine ? "" : String(row.list_create_gid || row.global_collection_id || "");
  if (!slot && !gid) return null;
  const cloudID = "cloud:" + me.id + ":" + (slot || "saved:" + gid);
  const id = savedIDs.get(gid) || cloudID;
  const card = {
    id, name: row.name || "", owner: row.list_create_username || (mine ? me.name : ""),
    imageUrl: image(row.pic) || image(row.cover), description: row.intro || "",
    trackCount: Number(row.count || row.song_count || 0), mine, saved: !mine
  };
  if (mine && Number(row.is_def) === 1) card.managed = true;
  if (mine && Number(row.is_pri) === 1) card.private = true;
  if (gid && collectionID(gid)) card.thread = "playlist:" + gid;
  const system = Number(row.is_def) === 2 || (slot === "2" && !Number(row.is_def));
  return { card, slot, gid, system, cloudID };
}

// A saved list has a private slot and a public catalogue ID. Use the
// same card ID in search and in the sidebar. Keep the private slot for
// updates and old links, and keep the creator's ID for reading the songs.
async function collectionDetails(me, gids, signal) {
  const data = gids.map(global_collection_id => ({ global_collection_id }));
  const result = await gateway(me, signal, "/v3/get_list_info", "pubsongs.kugou.com",
    { data, userid: me.id, token: me.token });
  const rows = Array.isArray(result) ? result : result.info || result.list;
  if (!Array.isArray(rows)) fail("unavailable", "酷狗未返回歌单详情");
  const found = new Map();
  for (const row of rows) {
    const gid = row.global_collection_id || row.list_create_gid;
    if (gids.includes(gid) && numberID(row.specialid)) found.set(gid, row);
  }
  return found;
}

async function matchSavedIDs(rows, me, signal) {
  const saved = new Set(rows.filter(r => Number(r.type) === 1 && Number(r.source) === 1)
    .map(r => r.list_create_gid).filter(collectionID));
  for (const gid of savedIDs.keys()) if (!saved.has(gid)) savedIDs.delete(gid);
  const missing = [...saved].filter(gid => !savedIDs.has(gid));
  for (let i = 0; i < missing.length; i += 30) {
    try {
      const found = await collectionDetails(me, missing.slice(i, i + 30), signal);
      checkSession(me, signal);
      for (const [gid, row] of found) savedIDs.set(gid, numberID(row.specialid));
    } catch (e) {
      checkSession(me, signal);
      if (e.code === "signIn") throw e;
      // A public lookup failure must not hide the listener's own library.
      break;
    }
  }
}

async function directoryRows(me, signal) {
  const all = [];
  const pages = new Set();
  const pagesize = 100;
  for (let page = 1; ; page++) {
    const result = await gateway(me, signal, "/v7/get_all_list", cloudRouter, {
      userid: me.id, token: me.token, total_ver: 979, type: 2, page, pagesize
    }, { plat: 1 });
    const rows = result.info || result.list;
    if (!Array.isArray(rows)) fail("unavailable", "酷狗歌单读取失败");
    const key = rows.map(r => r.listid || r.musiclib_id || r.list_create_gid).join(",");
    if (pages.has(key)) break;
    pages.add(key);
    all.push(...rows);
    if (rows.length < pagesize || page * pagesize >= result.total) break;
  }
  return all;
}

async function readLibrary(me, signal, publicIDs = false) {
  const revision = libraryRevision;
  const rows = await directoryRows(me, signal);
  if (publicIDs) await matchSavedIDs(rows, me, signal);
  const entries = new Map();
  let liked, rank = 0;
  for (const row of rows) {
    const entry = cloudEntry(row, me);
    if (!entry || entries.has(entry.card.id)) continue;
    entries.set(entry.card.id, entry);
    if (entry.card.mine && likedRank(row) > rank) {
      rank = likedRank(row);
      liked = entry.card;
    }
  }
  checkSession(me, signal);
  if (liked) liked.fixed = true;
  if (revision === libraryRevision) library = entries;
  return entries;
}

export async function playlists({ signal } = {}) {
  const me = localAccount();
  if (!me) return [];
  const entries = await readLibrary(me, signal, true);
  return Array.from(entries.values(), entry => entry.card);
}

function cloudTrack(row, listID) {
  const item = { ...row, ...row.base, ...row.audio_info };
  const album = row.album_info || row.albuminfo || {};
  const hash = [item.hash, item.FileHash, item.hash_128, item.audio_hash, row.hash].find(validHash);
  // Some saved collections retain only a fileid for a removed entry.
  // Keep its position without treating a list-local ID as a playable hash.
  const file = numberID(item.fileid);
  if (!hash && !file) return null;
  const artists = item.singerinfo || item.singers || item.authors || item.Singers;
  const duration = Number(item.timelen || item.timelength || item.time_length || item.duration || item.Duration || 0);
  const song = track({
    hash, filename: item.filename || item.FileName || item.name,
    SongName: item.songname || item.SongName || item.song_name || item.audio_name,
    SingerName: item.singername || item.SingerName || item.author_name || item.singer_name,
    Singers: Array.isArray(artists) ? artists.map(a => ({
      id: a.id || a.author_id || a.singerid, name: a.name || a.author_name || a.singername
    })) : [],
    AlbumID: item.album_id || item.AlbumID || item.albumid || album.album_id || album.id,
    AlbumName: item.album_name || item.AlbumName || item.albumname || album.album_name || album.name,
    Image: item.sizable_cover || item.album_sizable_cover || item.cover || item.Image ||
      item.album_img || album.sizable_cover || album.cover || item.trans_param?.union_cover,
    duration: duration >= 10000 ? duration / 1000 : duration,
    privilege: item.privilege ?? item.Privilege ?? item.copyright?.privilege,
    rp_publish: item.rp_publish ?? item.Publish
  }, true);
  song.name = song.name.replace(/\.(mp3|flac|ogg|m4a|wav|ape)$/i, "");
  if (!hash) {
    song.id = listID + ":file:" + file;
    song.name ||= "歌曲暂不可用";
    song.unavailable = true;
    song.downloadable = false;
    delete song.url;
  }
  return song;
}

async function cloudRows(entry, me, signal) {
  const { card, slot, gid } = entry;
  const rows = [];
  let version = 0;
  let total = card.trackCount;
  const pagesize = 300;
  for (let page = 1; ; page++) {
    const result = gid
      ? await gateway(me, signal, "/pubsongs/v2/get_other_list_file_nofilt", null, null, {
        area_code: 1, begin_idx: rows.length, plat: 1, type: 1, mode: 1, personal_switch: 1,
        extend_fields: "abtags,hot_cmt,popularization", pagesize, global_collection_id: gid
      })
      : await gateway(me, signal, "/v4/get_list_all_file_v3", cloudRouter, {
        listid: Number(slot), userid: me.id, token: me.token, type: 0, page, pagesize,
        area_code: 1, allplatform: 1, show_cover: 1
      });
    const songs = result.songs || result.info || result.list;
    if (!Array.isArray(songs)) fail("unavailable", "酷狗歌单曲目读取失败");
    if (page === 1) {
      version = Number(result.list_ver);
      total = Number(result.count ?? result.total ?? total);
    } else if (Number(result.list_ver) !== version || Number(result.count ?? result.total ?? total) !== total) {
      version = 0;
    }
    rows.push(...songs);
    if (songs.length < pagesize || rows.length >= Number(result.count ?? result.total ?? card.trackCount)) break;
  }
  checkSession(me, signal);
  // Cloud files arrive in upload order. The app displays the user's sort order.
  if (!gid) rows.sort((a, b) => Number(a.sort || 0) - Number(b.sort || 0));
  // A partial or changing snapshot can still be played, but sending its
  // order back could discard a concurrent edit.
  if (!Number.isSafeInteger(version) || version <= 0 || total !== rows.length) version = 0;
  return { rows, version };
}

async function cloudPlaylist(id, signal) {
  const me = localAccount();
  if (!me || !id.startsWith("cloud:" + me.id + ":")) fail("signIn", "请先登录对应的酷狗账号");
  const find = entries => entries.get(id) || [...entries.values()].find(e => e.cloudID === id);
  const entry = find(library) || find(await readLibrary(me, signal));
  if (!entry) fail("unavailable", "酷狗歌单已不存在");
  return cloudPage(entry, id, me, signal);
}

async function cloudPage(entry, id, me, signal) {
  const { rows, version } = await cloudRows(entry, me, signal);
  const { card } = entry;
  const tracks = rows.map(row => playlistTrack(row, entry, id)).filter(Boolean);
  const imageUrl = card.imageUrl || tracks.find(t => t.album.imageUrl)?.album.imageUrl || "";
  const reorderable = !card.managed && version > 0 && orderEntries(rows, tracks) !== null;
  return { ...card, id, imageUrl, tracks, trackCount: tracks.length, reorderable };
}

// Two files in a personal playlist may have the same playback hash.
// Give the view a row identity without changing playback, likes or lyrics.
function playlistTrack(row, entry, id) {
  const song = cloudTrack(row, id);
  if (entry.card.mine && !entry.card.fixed && validHash(song?.id) && numberID(row.fileid)) {
    song.entryId = "FILE:" + entry.slot + ":" + row.fileid + ":" + song.id;
  }
  return song;
}

function orderEntries(rows, tracks) {
  if (rows.length < 2 || rows.length !== tracks.length) return null;
  const files = new Set();
  const order = new Map();
  for (let i = 0; i < rows.length; i++) {
    const file = Number(rows[i].fileid);
    const id = tracks[i]?.entryId;
    if (!id || !Number.isSafeInteger(file) || file <= 0 || files.has(file) || !Number.isSafeInteger(rows[i].sort)) return null;
    files.add(file);
    order.set(id, file);
  }
  return order;
}

const categoryIDs = { "华语": 84, "R&B/Soul": 30, "轻音乐": 34, "电子": 33, "学习": 587, "运动": 69 };
const cardLimit = limit => Number.isSafeInteger(limit) && limit > 0 ? Math.min(limit, 60) : 30;

function playlistCards(rows, limit) {
  const cards = new Map();
  for (const row of Array.isArray(rows) ? rows : []) {
    if (!row) continue;
    const p = playlistInfo(row);
    if (p.id && p.name && p.imageUrl) cards.set(p.id, p);
    if (cards.size >= cardLimit(limit)) break;
  }
  return [...cards.values()];
}

// The square can be read anonymously. Only the listener's own picks
// are requested with a session. Category IDs come from get_tags_by_type.
async function square(me, categoryid, limit, signal) {
  const body = {
    appid: APPID, mid: deviceBits().mid, clientver: CLIENTVER, platform: "android",
    clienttime: String(Math.floor(Date.now() / 1000)), userid: me.id || 0,
    module_id: 1, page: 1, pagesize: cardLimit(limit), req_multi: 1, retrun_min: 5, return_special_falg: 1,
    special_recommend: { withtag: 1, withsong: 1, sort: 1, ugc: 1, is_selected: 0,
      withrecommend: 1, area_code: 1, categoryid },
  };
  const result = await gateway(me, signal, "/v2/special_recommend", "specialrec.service.kugou.com", body);
  return playlistCards(result.special_list || result.list, limit);
}

// KuGou's mobile home and playlist directory are separate feeds. Either
// can fill Home while the other is offline. The sample songs in a card
// are only a preview of the list, so fetch the full list on opening it.
export async function home({ signal } = {}) {
  const feeds = await Promise.allSettled([
    get("https://m.kugou.com/", { json: true }, signal),
    get("https://m.kugou.com/plist/index", { json: true }, signal)
  ]);
  if (signal?.aborted) throw signal.reason || new Error("已取消");
  const sections = [];
  const seen = new Set();
  function section(title, rows) {
    const playlists = [];
    if (!Array.isArray(rows)) return;
    for (const item of rows) {
      if (!item) continue;
      const list = playlistInfo(item);
      if (!list.id || !list.name || !list.imageUrl || seen.has(list.id)) continue;
      seen.add(list.id);
      playlists.push(list);
    }
    if (playlists.length) sections.push({ title, playlists });
  }
  section("热门歌单", feeds[0].value?.special?.list?.info);
  section("精选歌单", feeds[1].value?.plist?.list?.info);
  if (!sections.length) {
    const error = feeds.find(feed => feed.status === "rejected");
    if (error) throw error.reason;
    fail("unavailable", "酷狗暂未返回推荐歌单");
  }
  return { sections };
}

function validHash(id) {
  return typeof id === "string" && /^[a-f0-9]{32}$/i.test(id) && !/^0+$/.test(id);
}

function track(item, signedIn) {
  // Album and playlist responses use "artist - title" where search has
  // separate fields. Keep any subsequent " - " inside the title.
  const parts = (item.filename || item.FileName || "").split(" - ");
  const singer = parts.length > 1 ? parts.shift() : "";
  const id = (item.FileHash || item.hash || "").toUpperCase();
  const vip = Number(item.Privilege ?? item.privilege) === 10;
  const takenDown = Number(item.Publish ?? item.rp_publish) === 0;
  return {
    id,
    name: item.SongName || parts.join(" - "),
    artists: item.Singers?.length ? credits(item.Singers) : names(item.SingerName || singer, item.SingerId),
    album: {
      id: numberID(item.AlbumID || item.album_id),
      name: item.AlbumName || item.album_name || (item.album_id && item.remark) || "",
      imageUrl: image(item.Image || item.AlbumImage || item.trans_param?.union_cover)
    },
    duration: Math.round(Number(item.Duration || item.duration || 0) * 1000),
    url: "https://www.kugou.com/song/#hash=" + id,
    badges: vip ? ["vip"] : [],
    takenDown,
    unavailable: takenDown || (vip && !signedIn)
  };
}

const searches = {
  tracks: ["song_search_v2", track],
  albums: ["album_search", albumInfo],
  artists: ["author_search", artistInfo],
  playlists: ["special_search", playlistInfo]
};

export async function search({ query, kind = "tracks", limit = 60, offset = 0, signal }) {
  const keyword = query.trim();
  if (kind !== "shows" && !Object.hasOwn(searches, kind)) return {};
  if (!keyword) return { [kind]: [], total: 0, more: false };
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "搜索位置无效");
  const count = Number.isSafeInteger(limit) && limit > 0 ? limit : 60;
  if (kind === "shows") return searchShows(keyword, offset, count, signal);
  const [path, convert] = searches[kind];
  const pagesize = Math.min(count, 60);
  const params = { keyword, pagesize, showtype: 1, page: Math.floor(offset / pagesize) + 1 };
  if (kind === "tracks") params.platform = "WebFilter";
  const signedIn = kind === "tracks" && !!localAccount();
  const items = [];
  let total = 0;
  let skip = offset % pagesize;
  do {
    const result = await data("https://songsearch.kugou.com/" + path, params, signal);
    const rows = result.lists || [];
    total = Number(result.total || 0);
    const page = rows.slice(skip, skip + count - items.length);
    for (const row of page) {
      const item = convert(row, signedIn);
      if (item.id && (kind !== "tracks" || validHash(item.id))) items.push(item);
    }
    skip = 0;
    if (rows.length < pagesize || params.page * pagesize >= total) break;
    params.page++;
  } while (items.length < count);
  return { [kind]: items, total, more: items.length === count && offset + count < total };
}

async function tips(query, signal) {
  if (!query.trim()) return [];
  const groups = await data("https://searchtip.kugou.com/getSearchTip",
    { keyword: query.trim(), MusicTipCount: 8, MVTipCount: 0, albumcount: 0 }, signal);
  return (groups[0]?.RecordDatas || []).filter(row => row?.HintInfo);
}

export async function suggest({ query, signal }) {
  return [...new Set((await tips(query, signal)).map(row => row.HintInfo))];
}

// Only suggestions with an actual singer ID can open an artist page.
async function suggestions({ query, signal }) {
  const artists = new Map(), terms = new Set();
  for (const row of await tips(query, signal)) {
    const name = row.HintInfo.trim(), id = numberID(row.singerid);
    if (id && name) artists.set(id, { id, name });
    else if (name && name !== query.trim()) terms.add(name);
  }
  return { artists: [...artists.values()], terms: [...terms], order: ["artists", "terms"] };
}

function detail(kind, id, part, signal, params = {}) {
  if (!numberID(id)) fail("unavailable", "酷狗条目编号无效");
  return data(catalog + kind + "/" + part, { [kind + "id"]: id, ...params }, signal);
}

async function songs(kind, id, signal) {
  const signedIn = !!localAccount();
  const tracks = [];
  const pagesize = kind === "singer" ? 100 : 200;
  for (let page = 1; ; page++) {
    const result = await detail(kind, id, "song", signal, { page, pagesize, ...(kind === "singer" ? { sorttype: 2 } : {}) });
    const rows = result.info || [];
    for (const row of rows) {
      if (validHash(row.hash)) tracks.push(track(row, signedIn));
    }
    if (kind === "singer" || rows.length < pagesize || !(page * pagesize < result.total)) break;
  }
  return tracks;
}

export async function playlist({ id, signal }) {
  if (id.startsWith("chart:")) return chartPlaylist(id, signal);
  if (String(id).startsWith("cloud:")) return cloudPlaylist(id, signal);
  const me = localAccount();
  const saved = me && library.get(id);
  if (saved?.card.saved) return cloudPage(saved, id, me, signal);
  const [info, tracks] = await Promise.all([
    detail("special", id, "info", signal), songs("special", id, signal)
  ]);
  const list = playlistInfo(info);
  if (list.id === id && me && collectionID(info.global_specialid)) {
    checkSession(me, signal);
    list.thread = "playlist:" + info.global_specialid;
    list.commentCount = Number(info.commentcount) || 0;
    list.mine = numberID(info.suid) === me.id;
    list.saved = [...library.values()].some(e => e.gid === info.global_specialid);
  }
  return { ...list, tracks };
}

export async function album({ id, signal }) {
  const [info, tracks] = await Promise.all([
    detail("album", id, "info", signal), songs("album", id, signal)
  ]);
  const album = { ...albumInfo(info), trackCount: tracks.length };
  if (album.id === id && localAccount()) album.thread = "album:" + id;
  for (const song of tracks) {
    song.album = { id: album.id, name: album.name, imageUrl: album.imageUrl || song.album.imageUrl };
    for (const artist of song.artists) {
      artist.id = album.artists.find(a => a.name === artist.name)?.id || artist.id;
    }
  }
  return { album, tracks };
}

export async function artist({ id, signal }) {
  const me = localAccount();
  const [info, tracks, albums, following] = await Promise.all([
    detail("singer", id, "info", signal), songs("singer", id, signal),
    detail("singer", id, "album", signal, { page: 1, pagesize: 50 }),
    me ? followedArtists(signal, me).catch(() => []) : []
  ]);
  if (me) checkSession(me, signal);
  const artist = artistInfo(info);
  if (artist.id !== id) fail("unavailable", "酷狗未返回对应的歌手");
  artist.following = following.some(a => a.id === id);
  for (const song of tracks) {
    for (const a of song.artists) {
      if (a.name === artist.name) a.id = artist.id;
    }
  }
  return { artist, tracks, albums: (albums.info || []).map(albumInfo) };
}

// Cloudy's lists use offsets. KuGou's catalogue numbers pages from one.
async function artistPage(id, part, limit, offset, signal) {
  if (!Number.isSafeInteger(limit) || limit < 1 || !Number.isSafeInteger(offset) || offset < 0) {
    fail("setup", "分页参数无效");
  }
  const pagesize = Math.min(limit, 100);
  const page = Math.floor(offset / pagesize) + 1;
  const data = await detail("singer", id, part, signal,
    { page, pagesize, ...(part === "song" ? { sorttype: 1 } : {}) });
  if (!Array.isArray(data.info)) fail("unavailable", "酷狗未返回歌手作品列表");
  const rows = data.info.slice(offset % pagesize);
  const total = Number(data.total) || 0;
  return { rows, total, more: rows.length > 0 && offset + rows.length < total };
}

async function artistSongs({ id, limit = 100, offset = 0, signal }) {
  const { rows, total, more } = await artistPage(id, "song", limit, offset, signal);
  const signedIn = !!localAccount();
  const tracks = rows.filter(row => validHash(row.hash)).map(row => track(row, signedIn));
  return { tracks, total, more: more && tracks.length > 0 };
}

async function artistAlbums({ id, limit = 30, offset = 0, signal }) {
  const { rows, more } = await artistPage(id, "album", limit, offset, signal);
  const albums = rows.map(albumInfo).filter(album => album.id);
  return { albums, more: more && albums.length > 0 };
}

async function libraryDetails({ ids, signal }) {
  if (!ids.every(validHash)) fail("unavailable", "酷狗歌曲编号无效");
  const tracks = [];
  for (let i = 0; i < ids.length; i += 4) {
    const page = await Promise.all(ids.slice(i, i + 4).map(async id => {
      const row = await songInfo(id, signal);
      return track({
        hash: id, SongName: row.songName, filename: row.fileName, SingerName: row.author_name,
        Singers: (row.authors || []).map(a => ({ id: a.author_id, name: a.author_name })),
        AlbumID: row.albumid, AlbumName: row.album_name, AlbumImage: row.album_img || row.imgUrl,
        duration: row.timeLength, privilege: row.privilege,
      }, !!localAccount());
    }));
    tracks.push(...page);
  }
  return tracks;
}

function libraryOwner(user) {
  const me = requireAccount();
  if (user !== me.id) fail("unsupported", "只能读取本人的酷狗曲库");
  return me;
}

async function userPlaylists({ user, signal }) {
  const me = libraryOwner(user);
  const lists = await playlists({ signal });
  checkSession(me, signal);
  return { made: lists.filter(p => !p.saved || p.mine), saved: lists.filter(p => p.saved && !p.mine) };
}

async function summary({ id, signal }) {
  if (id.startsWith("chart:")) {
    const card = (await charts(signal)).find(row => row.id === id);
    if (!card) fail("unavailable", "未找到该酷狗榜单");
    return card;
  }
  if (id.startsWith("cloud:")) {
    const item = (await readLibrary(requireAccount(), signal)).get(id);
    if (!item) fail("unavailable", "未找到该酷狗歌单");
    return item.card;
  }
  return playlistInfo(await detail("special", id, "info", signal));
}

async function artistIntro({ id, signal }) {
  const info = await detail("singer", id, "info", signal);
  if (numberID(info.singerid) !== id) fail("unavailable", "酷狗未返回该歌手的介绍");
  const brief = (info.mix_intro || info.profile || info.intro || "").trim();
  const sections = [];
  if (info.alias && typeof info.alias === "string" && !brief.includes(info.alias)) {
    sections.push({ title: "别名", text: info.alias });
  }
  return { brief, sections };
}

// The player describes this recording, while its release information comes
// from the matching album. No delivery URL is part of a wiki answer.
async function songWiki({ id, signal }) {
  const info = await songInfo(id, signal);
  const artists = (info.authors || []).map(a => ({
    id: numberID(a.author_id), name: a.author_name, imageUrl: image(a.avatar)
  })).filter(a => a.id && a.name);
  const people = artists.map(({ id, name }) => ({ id, name }));
  const facts = [], credits = people.length ? [{ role: "歌手", people }] : [];
  const wiki = { intro: typeof info.intro === "string" ? info.intro.trim() : "", artists, facts, credits };
  const albumId = numberID(info.albumid);
  if (albumId) {
    try {
      const album = albumInfo(await detail("album", albumId, "info", signal));
      if (album.id === albumId && album.name) {
        wiki.album = { id: albumId, name: album.name, artist: album.artists.map(a => a.name).join("、"),
          imageUrl: album.imageUrl || image(info.album_img) };
        if (/^\d{4}-\d{2}-\d{2}$/.test(album.released)) facts.push({ label: "发行时间", values: [album.released] });
      }
    } catch (e) {
      if (signal?.aborted || e.code === "rateLimited") throw e;
    }
  }
  const seconds = Number(info.timeLength);
  if (Number.isSafeInteger(seconds) && seconds > 0) {
    facts.push({ label: "时长", values: [Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0")] });
  }
  // Many KuGou recordings credit their writers only in the official
  // timed text. Use the proposed edition only if its duration also fits.
  const key = id.toUpperCase();
  if (!lyricCredits.has(key)) {
    try {
      await lyrics({ id, signal });
    } catch (e) {
      if (signal?.aborted) throw e;
    }
  }
  const byline = lyricCredits.get(key);
  if (byline && seconds > 0 && Math.abs(byline.duration - seconds * 1000) <= 2000) {
    credits.push(...byline.groups);
  }
  return wiki;
}

async function choruses({ ids, signal }) {
  const result = {};
  for (const id of new Set(ids)) {
    if (!validHash(id)) continue;
    const info = await songInfo(id, signal);
    const c = info.climax_info;
    if (!c || (c.audio_id && info.audio_id && String(c.audio_id) !== String(info.audio_id))) continue;
    const start = Number(c.start_time), end = Number(c.end_time);
    if (Number.isSafeInteger(start) && Number.isSafeInteger(end) && start >= 0 && end > start &&
        end <= (Number(info.timeLength) + 1) * 1000) result[id] = { start, end };
  }
  return result;
}

async function redCount({ id, signal }) {
  const me = localAccount() || { generation: loginGeneration };
  const info = await songInfo(id, signal);
  const page = await commentList(me, info, 1, signal);
  const count = page.song_like_num;
  return Number.isSafeInteger(count) && count >= 0 ? { count } : null;
}

// A level or an old end date can remain after expiry. The normal
// subscription is independent of offers and business-specific trials.
function planEnd(text) {
  if (!/^\d{4}-\d\d-\d\d(?: \d\d:\d\d:\d\d)?$/.test(text)) return 0;
  const t = Date.parse((text.length === 10 ? text + "T23:59:59" : text.replace(" ", "T")) + "+08:00");
  return Number.isFinite(t) && t > 0 ? t : 0;
}

async function memberships({ signal }) {
  const me = requireAccount();
  const data = await gateway(me, signal, "/v1/get_union_vip", null, null, { busi_type: "concept" });
  if (Number(data.is_vip) !== 1) return [];
  const superEnd = planEnd(data.su_vip_end_time);
  const top = superEnd > Date.now();
  const level = Number(data.svip_level);
  return [{ name: top ? "酷狗 SVIP" : "酷狗 VIP",
    level: top && Number.isSafeInteger(level) && level > 0 ? level : 0,
    expires: top ? superEnd : planEnd(data.vip_end_time) }];
}

export const cloudy = {
  membership: { memberships },
  threads: {
    comments: ({ thread, offset, signal }) => validHash(thread)
      ? comments({ trackId: thread, offset, signal }) : pageComments(thread, offset, signal),
    async counts({ thread, signal }) {
      const page = await pageComments(thread, 0, signal, true);
      return { comments: page.total };
    },
    post: ({ thread, text, signal }) => postComment({ trackId: thread, text, signal }),
    like: ({ thread, id, on, signal }) => likeComment({ trackId: thread, commentId: id, on, signal }),
    delete: deleteComment,
  },
  discover: {
    daily: ({ signal }) => daily(signal),
    historyDates, historyDaily, styles, styleDaily, saveStyleTags,
    charts: ({ signal }) => homeCharts(signal),
    async recommended({ signal }) {
      const me = localAccount();
      return me ? square(me, 0, 30, signal) : [];
    },
    async featured({ limit, signal }) {
      const result = await get("https://m.kugou.com/", { json: true }, signal);
      return playlistCards(result.special?.list?.info, limit);
    },
    async highQuality({ limit, signal }) {
      const result = await get("https://m.kugou.com/plist/index", { json: true }, signal);
      return playlistCards(result.plist?.list?.info, limit);
    },
    async category({ category, limit, signal }) {
      if (!Object.hasOwn(categoryIDs, category)) fail("unsupported", "酷狗没有这个分类");
      return square({ generation: loginGeneration }, categoryIDs[category], limit, signal);
    },
    suggestions,
  },
  songInfo: {
    wiki: songWiki, artistIntro, choruses, redCount,
    tags() { return { genres: [], moods: [] }; },
  },
  library: {
    userPlaylists, summary, artistSongs, artistAlbums, details: libraryDetails,
    async likedIds({ user, signal }) {
      const current = await readLiked(libraryOwner(user), signal, true);
      return [...current.ids].filter(validHash);
    },
    followedArtists: ({ signal }) => followedArtists(signal),
    moveTracks,
  },
};

// The authorized player accepts the same base ID as the mobile catalog.
// Its 'high' means Hi-Res, not 320k. A server may grant a lower level.
const playbackLevels = { standard: "128", high: "320", lossless: "flac", hires: "high" };
const alternateMixes = { atmos: "viper_atmos", clear: "viper_clear" };

// The tracker may give us a different file without indicating a downgrade.
// Only identify a special mix when the rights service lists a distinct
// file for this recording and the tracker actually offers that same file.
async function mixFile(me, id, quality, signal) {
  const hash = id.toLowerCase();
  const rows = await gateway(me, signal, "/v2/get_res_privilege/lite", "media.store.kugou.com", {
    appid: APPID, area_code: 1, behavior: "play", clientver: CLIENTVER, need_hash_offset: 1, relate: 1,
    support_verify: 1, resource: [{ type: "audio", page_id: 0, hash, album_id: 0 }],
    qualities: [...Object.values(playbackLevels), ...Object.values(alternateMixes)],
  });
  const [row] = Array.isArray(rows) ? rows : [];
  if (row?.hash?.toLowerCase() !== hash || !Array.isArray(row.relate_goods)) return null;
  const mix = row.relate_goods.find(x => x.quality === alternateMixes[quality]);
  if (!validHash(mix?.hash) || Number(mix.status) !== 1 || Number(mix.is_publish) === 0 ||
      /^deny/i.test(mix._msg || "") || Number(mix.privilege) === 5) return null;
  const file = mix.hash.toLowerCase();
  if (row.relate_goods.some(x => x !== mix && x.hash?.toLowerCase() === file)) return null;
  return { hash: file, size: Number(mix.info?.filesize) || 0 };
}

async function authorizedStream(me, id, quality, signal, mix = null) {
  const hash = id.toLowerCase();
  const { mid } = deviceBits();
  const info = await gateway(me, signal, "/v5/url", "trackercdn.kugou.com", null, {
    hash, quality: mix ? alternateMixes[quality] : playbackLevels[quality], album_id: 0, album_audio_id: 0,
    area_code: 1, ssa_flag: "is_fromtrack", version: 11430, clientver: 11430,
    page_id: 151369488, ppage_id: "463467626,350369493,788954147",
    behavior: "play", pid: 2, cmd: 26, pidversion: 3001, IsFreePart: 0,
    cdnBackup: 1, module: "",
    key: host.crypto.md5(hash + "57ae12eb6890223e355ccfcb74edf70d" + APPID + mid + me.id)
  });
  checkSession(me, signal);
  const urls = [info.url, info.backupUrl, info.backup_url].flat().filter(u =>
    typeof u === "string" && /^https?:\/\/[\w.-]+\.kugou\.com\//i.test(u));
  const url = urls.find(u => u.startsWith("https://")) || urls[0];
  if (!url) fail("noStream", "酷狗未提供该音质的播放地址");
  const stream = audioStream(info, url.replace(/^http:/i, "https:"));
  if (mix) {
    if (stream.type !== "flac" || info.hash?.toLowerCase() !== mix.hash ||
        (mix.size && stream.size && mix.size !== stream.size)) fail("noStream", "酷狗没有返回所选音质");
    stream.quality = quality;
    return stream;
  }
  // The gateway also returns ordinary 16-bit FLAC for Hi-Res requests.
  // Match its actual file against the catalog's high-resolution variant.
  if (quality === "hires" && stream.quality === "lossless" && validHash(info.hash)) {
    const metadata = await get(player, { cmd: "playInfo", hash: id }, signal).catch(() => null);
    checkSession(me, signal);
    const high = metadata?.extra?.highhash;
    if (validHash(high) && high.toUpperCase() === info.hash.toUpperCase()) stream.quality = "hires";
  }
  return stream;
}

function audioStream(info, url) {
  if (Number(info.is_free_part) || Number(info.isFreePart) || Number(info.IsFreePart) ||
      Number(info.is_try) || Number(info.is_preview)) fail("unavailable", "酷狗仅提供片段试听");
  const type = String(info.extName || info.ext || url.split(/[?#]/)[0].split(".").pop() || "mp3").toLowerCase();
  if (!["mp3", "aac", "m4a", "flac", "wav"].includes(type)) fail("format", type);
  const rate = Number(info.bitRate || info.bitrate || 0);
  const size = Number(info.fileSize || info.filesize || info.size || 0);
  const duration = Number(info.timeLength || info.timelength || 0);
  const seconds = duration >= 10000 ? duration / 1000 : duration;
  const bitRate = rate ? Math.round(rate < 10000 ? rate * 1000 : rate) : seconds ? Math.round(size * 8 / seconds) : 0;
  const quality = type === "flac" || type === "wav"
    ? (Number(info.bitdepth || info.bitDepth) >= 24 || Number(info.sampleRate || info.samplerate) > 48000 ? "hires" : "lossless")
    : bitRate >= 300000 ? "high" : "standard";
  return { url, type, quality, bitRate, size };
}

export async function stream({ id, quality = "standard", signal }) {
  if (!validHash(id)) fail("unavailable", "酷狗歌曲编号无效");
  const me = localAccount();
  if (me && Object.hasOwn(alternateMixes, quality)) {
    try {
      const mix = await mixFile(me, id, quality, signal);
      if (mix) return await authorizedStream(me, id, quality, signal, mix);
    } catch (error) {
      checkSession(me, signal);
      if (!["noStream", "unavailable", "format"].includes(error.code)) throw error;
    }
    // A different mix is not a lower tier of the one the listener chose.
    quality = "hires";
  }
  if (me && Object.hasOwn(playbackLevels, quality)) {
    const levels = Object.keys(playbackLevels);
    let best;
    for (let n = levels.indexOf(quality); n >= 0; n--) {
      try {
        const stream = await authorizedStream(me, id, levels[n], signal);
        if (!best || levels.indexOf(stream.quality) > levels.indexOf(best.quality)) best = stream;
      } catch (error) {
        checkSession(me, signal);
        if (error.code === "signIn" || error.code === "rateLimited") throw error;
        if (!["noStream", "unavailable", "format"].includes(error.code)) throw error;
      }
      if (best && levels.indexOf(best.quality) >= n - 1) return best;
    }
  }
  const generation = loginGeneration;
  const cookie = session();
  const info = await get(player, { cmd: "playInfo", hash: id }, signal, cookie ? { Cookie: cookie } : {});
  if (generation !== loginGeneration) fail("signIn", "酷狗登录状态已更改");
  // Mobile replies can include a preview URL. Compare the reported stream
  // length in seconds to the original track's length in milliseconds too.
  const fullLength = Number(info.extra?.["128timelength"]);
  const seconds = Number(info.timeLength);
  if (Number(info.is_free_part) === 1 || Number(info.isFreePart) === 1 ||
      (seconds > 0 && (seconds + 2) * 1000 < fullLength)) {
    fail("unavailable", "酷狗仅提供片段试听");
  }
  if (Number(info.errcode) === 30001 || /版权|下架/.test(info.error)) {
    fail("noCopyright", "酷狗已下架此歌曲或暂无版权");
  }
  if (Number(info.status) !== 1 || (!info.url && info.error)) {
    fail("unavailable", /付费/.test(info.error) ? "酷狗提示此歌曲需要付费" :
      "酷狗暂未提供整曲播放，可能受账号权益或地区限制");
  }
  if (!/^https:\/\/[\w.-]+\.kugou\.com\//i.test(info.url)) fail("noStream", "酷狗未提供有效的播放地址");
  return audioStream(info, info.url);
}

// Keep just the named credits for the wiki, never a copy of the text.
const lyricCredits = new Map();
function readCredits(lrc) {
  const roles = new Map();
  for (const line of lrc.split(/\r?\n/)) {
    const match = /^\s*(?:\[\d+:\d+(?:[.:]\d+)?\])+\s*(作词|作曲|词曲|词|曲|编曲|制作人|音乐制作人|录音|混音|母带|监制|和声|吉他|钢琴|贝斯|鼓|弦乐)\s*[:：]\s*([^\[\]<>]{1,100})$/.exec(line);
    if (!match) continue;
    const role = match[1] === "词" ? "作词" : match[1] === "曲" ? "作曲" : match[1];
    const names = match[2].split(/\s*[、/／]\s*/).map(s => s.trim()).filter(Boolean);
    if (!names.length || names.some(s => s.length > 45 || /https?:|www\.|@/i.test(s))) continue;
    if (!roles.has(role)) roles.set(role, new Set());
    for (const name of names) roles.get(role).add(name);
  }
  return [...roles].map(([role, names]) => ({ role, people: [...names].map(name => ({ name })) }));
}

export async function lyrics({ id, signal }) {
  if (!validHash(id)) return {};
  const result = await get("https://krcs.kugou.com/search", {
    ver: 1, client: "mobi", man: "yes", keyword: "", duration: "", hash: id
  }, signal);
  const matches = (result.candidates || []).filter(c => numberID(c.id) && c.accesskey);
  const proposed = numberID(result.proposal);
  const match = proposed ? matches.find(c => String(c.id) === proposed) : matches[0];
  if (!match) return {};
  const lyric = await get("https://lyrics.kugou.com/download", {
    ver: 1, client: "mobi", id: match.id, accesskey: match.accesskey, fmt: "lrc", charset: "utf8", cmd: 123
  }, signal);
  if (lyric.id && String(lyric.id) !== String(match.id)) return {};
  const lrc = lyricText(lyric.content);
  if (!lrc) return {};
  const key = id.toUpperCase();
  lyricCredits.delete(key);
  if (proposed && Number.isSafeInteger(Number(match.duration)) && Number(match.duration) > 0) {
    lyricCredits.set(key, { duration: Number(match.duration), groups: readCredits(lrc) });
    if (lyricCredits.size > 48) lyricCredits.delete(lyricCredits.keys().next().value);
  }
  const out = { lrc };
  const translation = lyricText(lyric.translation || lyric.trans);
  if (translation && translation !== lrc) out.translation = translation;
  const roman = lyricText(lyric.roman);
  if (roman && roman !== lrc) out.roman = roman;
  return out;
}

// Only use timed text supplied in the public LRC response.
function lyricText(content) {
  if (typeof content !== "string" || !content) return "";
  try {
    const text = content.trimStart().startsWith("[") ? content :
      new TextDecoder().decode(Uint8Array.from(atob(content), c => c.charCodeAt(0)));
    const lrc = text.replace(/^\ufeff/, "");
    return /^\s*\[\d+:\d+(?:[.:]\d+)?\][^\n]*\S/m.test(lrc) ? lrc : "";
  } catch {
    return "";
  }
}

// The chart catalogue identifies lists by rankid. These numbers can also
// belong to public playlists, so carry the kind in the playlist ID.
async function charts(signal) {
  const result = await data(catalog + "rank/list", { plat: 1, version: 9108, showtype: 2, parentid: 0 }, signal);
  const cards = new Map();
  for (const r of result.info || []) {
    const rank = numberID(r.rankid);
    if (!rank || !r.rankname || cards.has(rank)) continue;
    cards.set(rank, {
      id: "chart:" + rank, name: r.rankname, owner: "酷狗音乐", imageUrl: image(r.imgurl) || image(r.banner_9),
      description: r.intro || "", updates: r.update_frequency || "", trackCount: Number(r.songcount || 0)
    });
  }
  if (!cards.size) fail("unavailable", "酷狗暂未返回榜单");
  return [...cards.values()];
}

// Only the first four cards on Home show song previews. A missing
// preview should not cost the listener the chart itself.
async function homeCharts(signal) {
  const cards = await charts(signal);
  await Promise.allSettled(cards.slice(0, 4).map(async card => {
    const result = await data(catalog + "rank/song", {
      rankid: card.id.slice(6), plat: 1, version: 9108, page: 1, pagesize: 3
    }, signal);
    if (!Array.isArray(result.info)) return;
    const songs = feedTracks(result.info.slice(0, 3), !!localAccount());
    card.preview = songs.map(s => ({ first: s.name, second: s.artists.map(a => a.name).join("、") }));
    if (Number(result.total) > 0) card.trackCount = Number(result.total);
  }));
  if (signal?.aborted) throw signal.reason || new Error("已取消");
  return cards;
}

async function chartPlaylist(id, signal) {
  const rankid = numberID(id.slice(6));
  if (!rankid) fail("unavailable", "酷狗榜单编号无效");
  const card = (await charts(signal)).find(c => c.id === id);
  if (!card) fail("unavailable", "酷狗榜单已不存在");
  const rows = [];
  const pagesize = 100;
  for (let page = 1; ; page++) {
    const result = await data(catalog + "rank/song", { rankid, plat: 1, version: 9108, page, pagesize }, signal);
    if (!Array.isArray(result.info)) fail("unavailable", "酷狗榜单读取失败");
    rows.push(...result.info);
    if (result.info.length < pagesize || !(rows.length < result.total)) break;
    if (page >= 50) fail("unavailable", "酷狗榜单返回的曲目数量异常");
  }
  const tracks = feedTracks(rows, !!localAccount());
  return { ...card, tracks, trackCount: tracks.length };
}

function feedTracks(rows, signedIn) {
  const tracks = [];
  for (const row of rows || []) {
    const song = cloudTrack(row, "");
    if (!song || !validHash(song.id)) continue;
    if (!signedIn && song.badges.includes("vip")) song.unavailable = true;
    tracks.push(song);
  }
  if (!tracks.length) fail("unavailable", "酷狗暂未返回歌曲");
  return tracks;
}

// Recommendations and station requests follow the regular KuGou client.
// A guest request carries no account fields and must stay a guest in flight.
export async function browse({ page, signal }) {
  if (page === "charts") {
    return { title: "排行榜", sections: [{ title: "酷狗榜单", playlists: await charts(signal) }] };
  }
  if (page === "following") {
    return { title: "关注的歌手", sections: [{ title: "关注的歌手", artists: await followedArtists(signal) }] };
  }
  if (page !== "daily") fail("unsupported", "酷狗暂不支持该页面");
  return { title: "每日推荐", sections: [{ title: "每日推荐", tracks: await daily(signal) }] };
}

async function daily(signal) {
  const me = localAccount() || { generation: loginGeneration };
  const params = { platform: "ios" };
  if (me.token) Object.assign(params, { userid: me.id, token: me.token });
  const result = await gateway(me, signal, "/everyday_song_recommend", "everydayrec.service.kugou.com", "", params);
  return feedTracks(result.song_list || result.list || result.songs, !!me.token);
}

// The directory carries two preview songs per day. Request the full list
// with that account's opaque history_name, never a name from the UI.
let dailyHistory, styleOptions, savedStylePage;

function historyRequest(me, signal, entry) {
  const params = { userid: me.id, token: me.token, mode: entry ? "song" : "list", platform: "ios" };
  if (entry) Object.assign(params, entry);
  return gateway(me, signal, "/everyday/api/v1/get_history", "everydayrec.service.kugou.com", "", params);
}

export async function historyDates({ signal }) {
  const me = requireAccount();
  const data = await historyRequest(me, signal);
  if (!Array.isArray(data.lists)) fail("unavailable", "酷狗未返回历史日推日期");
  const entries = new Map();
  for (const item of data.lists) {
    const raw = item?.date;
    if (typeof raw !== "string" || !/^\d{8}$/.test(raw) ||
        typeof item.history_name !== "string" || !item.history_name) continue;
    const date = raw.slice(0, 4) + "-" + raw.slice(4, 6) + "-" + raw.slice(6);
    const stamp = Date.parse(date + "T00:00:00Z");
    if (!Number.isFinite(stamp) || new Date(stamp).toISOString().slice(0, 10) !== date) continue;
    if (!entries.has(date)) entries.set(date, { date: raw, history_name: item.history_name });
  }
  checkSession(me, signal);
  dailyHistory = entries;
  return { dates: [...entries.keys()].sort().reverse() };
}

export async function historyDaily({ date, signal }) {
  const me = requireAccount();
  if (!dailyHistory) await historyDates({ signal });
  checkSession(me, signal);
  const entry = dailyHistory.get(date);
  if (!entry) fail("unavailable", "酷狗没有这一天的推荐");
  const data = await historyRequest(me, signal, entry);
  const row = Array.isArray(data.lists) && data.lists.find(r =>
    r?.date === entry.date && r.history_name === entry.history_name);
  if (!Array.isArray(row?.song_list)) fail("unavailable", "酷狗未返回这一天的歌曲");
  return row.song_list.length ? feedTracks(row.song_list, true) : [];
}

// Tag IDs come from the recommendation itself. A custom selection is
// local to this account in Cloudy and travels only with style requests.
function styleKey(me) {
  return "styles-" + host.crypto.md5(me.id);
}

function styleGroups(groups) {
  const cats = [], seen = new Set();
  for (const group of Array.isArray(groups) ? groups : []) {
    if (!group?.name || !Array.isArray(group.child)) continue;
    const tags = [];
    for (const item of group.child) {
      if (typeof item?.id !== "string" || !/^[a-zA-Z]\d+$/.test(item.id) || !item.name || seen.has(item.id)) continue;
      seen.add(item.id);
      tags.push({ id: item.id, name: item.name });
    }
    if (tags.length) cats.push({ id: group.name, name: group.name, tags });
  }
  return cats;
}

async function styleRequest(me, ids, signal) {
  const data = await gateway(me, signal, "/everydayrec.service/everyday_style_recommend", null, {},
    { tagids: ids.join(",") });
  const cats = styleGroups(data.tag_info);
  const actual = new Set(String(data.tagids || "").split(",").filter(Boolean));
  const cat = cats.find(c => c.tags.some(t => actual.has(t.id)));
  if (!cat || ids.length && (ids.length !== actual.size || ids.some(id => !actual.has(id)))) {
    fail("unavailable", "酷狗没有返回所选风格的推荐");
  }
  const picked = { ...cat, tags: cat.tags.filter(t => actual.has(t.id)) };
  if (picked.tags.length !== actual.size) fail("unavailable", "酷狗返回了不匹配的风格");
  const tracks = feedTracks(data.song_list, true);
  checkSession(me, signal);
  styleOptions = cats;
  return { picked, tracks };
}

export async function styleDaily({ signal }) {
  const me = requireAccount();
  checkSession(me, signal);
  if (savedStylePage) {
    const page = savedStylePage;
    savedStylePage = undefined;
    return page;
  }
  const tags = host.storage.get(styleKey(me));
  if (Array.isArray(tags) && tags.length && tags.every(id => typeof id === "string" && /^[a-zA-Z]\d+$/.test(id))) {
    try {
      return await styleRequest(me, tags, signal);
    } catch (e) {
      checkSession(me, signal);
      if (e.code !== "unavailable") throw e;
      // A retired tag must not permanently hide the style picker.
    }
  }
  return styleRequest(me, [], signal);
}

export async function styles({ signal }) {
  const me = requireAccount();
  if (!styleOptions) await styleDaily({ signal });
  checkSession(me, signal);
  return styleOptions;
}

export async function saveStyleTags({ category, tags, signal }) {
  const me = requireAccount();
  const cats = await styles({ signal });
  const cat = cats.find(c => c.id === category);
  if (!cat || !Array.isArray(tags) || !tags.length || new Set(tags).size !== tags.length ||
      !tags.every(id => cat.tags.some(t => t.id === id))) fail("setup", "请在同一类中选择酷狗风格");
  const page = await styleRequest(me, tags, signal);
  checkSession(me, signal);
  host.storage.set(styleKey(me), tags.slice());
  savedStylePage = page;
}

export function stations() {
  return [{ id: "personal-fm", name: "私人 FM" }, { id: "small", name: "小众 FM", fmMode: "小众" }];
}

export async function stationNext({ id = "personal-fm", signal } = {}) {
  if (id !== "personal-fm" && id !== "small") fail("unsupported", "酷狗电台不存在");
  const me = localAccount() || { generation: loginGeneration };
  const body = {
    appid: APPID, clienttime: Date.now(), mid: deviceBits().mid, action: "play",
    recommend_source_locked: 0, song_pool_id: 0, callerid: 0, m_type: 1, platform: "ios", area_code: 1,
    remain_songcnt: 0, clientver: CLIENTVER, is_overplay: 0, mode: id === "small" ? "small" : "normal"
  };
  if (me.token) Object.assign(body, { userid: Number(me.id), kguid: Number(me.id), token: me.token });
  const result = await gateway(me, signal, "/v2/personal_recommend", "persnfm.service.kugou.com", body);
  return feedTracks(result.song_list || result.songs || result.list, !!me.token);
}

// A hash survives queue restoration. Resolve its album-audio ID only when a
// feature needs it, without sending the private session to the public player.
async function songInfo(id, signal) {
  if (!validHash(id)) fail("unavailable", "酷狗歌曲编号无效");
  const info = await get(player, { cmd: "playInfo", hash: id }, signal);
  const requested = String(info.req_hash || info.hash || "").toUpperCase();
  if (requested !== id.toUpperCase() || !numberID(info.album_audio_id)) {
    fail("unavailable", "酷狗未返回这首歌曲的资料");
  }
  return info;
}

const commentCode = "fc4be23b4e972707f36b8a828a93ba8a";
const commentPageSize = 25;
const threadPages = new Map();
const commentEntries = new Map();

function rememberComment(thread, id, pool, owner) {
  const key = thread + ":" + id;
  commentEntries.delete(key);
  if (!id || !pool) return;
  commentEntries.set(key, { pool, owner });
  if (commentEntries.size > 2000) commentEntries.delete(commentEntries.keys().next().value);
}

function collectionID(id) {
  return typeof id === "string" && /^collection_[a-zA-Z0-9_-]{1,128}$/.test(id);
}

// Album and collection comments use their own IDs and service codes.
// Pages can contain fewer visible replies than requested. Resume at the
// server's next page and keep a separate offset for Cloudy's visible rows.
async function collectionDiscussion(me, thread, p, signal, countOnly) {
  if (typeof thread !== "string") fail("unsupported", "酷狗评论区编号错误");
  const [kind, id, extra] = thread.split(":");
  const list = kind === "playlist";
  if (extra !== undefined || !(list ? collectionID(id) : kind === "album" && numberID(id))) {
    fail("unsupported", "酷狗评论区编号错误");
  }
  const params = {
    p, pagesize: countOnly ? 1 : commentPageSize, need_show_image: 1, show_classify: 1, show_hotword_list: 1,
    childrenid: id, userid: me.id, token: me.token,
    code: list ? "ca53b96fe5a1d9c22d71c8f522ef7c4f" : "94f1792ced1df89aa68a7939eaf2efca",
    ...(list ? { content_type: 0, tag: 5 } : {})
  };
  const result = await gateway(me, signal, "/m.comment.service/v1/cmtlist", null, "", params);
  if (String(result.childrenid) !== id) fail("unavailable", "酷狗返回了其他评论区");
  return { result, pool: id, code: params.code };
}

async function pageComments(thread, offset = 0, signal, countOnly = false) {
  const me = requireAccount();
  const key = me.id + ":" + thread;
  const previous = offset ? threadPages.get(key) : null;
  if (offset && previous?.offset !== offset) fail("unavailable", "请重新打开评论区");
  const p = previous?.p || 1;
  const { result, pool } = await collectionDiscussion(me, thread, p, signal, countOnly);
  const total = Number(result.count || result.combine_count) || 0;
  if (countOnly) return { total };
  checkSession(me, signal);
  return commentPage(key, previous, result, p, offset, total, hotRows(result), { me, thread, pool });
}

// The gateway paginates by page number, but the host advances by visible
// rows. Keep those counters separate even when a page is short or overlaps.
function commentPage(key, previous, result, p, offset, total, featured, target) {
  const seen = new Set(previous?.seen);
  const comments = [];
  for (const row of commentRows(result.list, result.comments)) {
    const item = commentInfo(row, target);
    if (item.id && !seen.has(item.id)) {
      comments.push(item);
      seen.add(item.id);
      if (seen.size > 500) seen.delete(seen.values().next().value);
    }
  }
  const hot = offset ? [] : featured.map(row => commentInfo(row, target));
  const more = !!comments.length && (total ? offset + comments.length < total : comments.length >= commentPageSize);
  threadPages.delete(key);
  if (more) {
    if (threadPages.size >= 16) threadPages.delete(threadPages.keys().next().value);
    threadPages.set(key, { p: p + 1, offset: offset + comments.length, seen });
  }
  return { comments, hot, total, more };
}

async function commentList(me, info, page, signal) {
  const params = {
    ver: 6, mixsongid: info.album_audio_id, p: page, pagesize: commentPageSize,
    need_show_image: 1, show_classify: 1, show_hotword_list: 1, extdata: "0",
    code: commentCode
  };
  if (me.token) Object.assign(params, { userid: me.id, token: me.token });
  return gateway(me, signal, "/mcomment/v1/cmtlist", null, "", params);
}

function commentRows(...values) {
  for (const value of values) {
    const rows = Array.isArray(value) ? value : value?.list;
    if (Array.isArray(rows) && rows.length) return rows;
  }
  return [];
}

function commentInfo(c, { me, thread, pool }) {
  const item = {
    id: String(c.id || c.cmtid || ""), author: c.user_name || c.username || "", avatarUrl: image(c.user_pic),
    text: c.content || "", time: c.addtime ? Date.parse(String(c.addtime).replace(" ", "T") + "+08:00") || 0 : 0,
    likes: Number(c.like?.count || c.like_count || 0), liked: Number(c.like?.haslike) === 1
  };
  if (typeof c.location === "string" && c.location.trim()) item.location = c.location.trim();
  if (me.id && pool && (!c.special_child_id || String(c.special_child_id) === pool)) {
    if (numberID(c.user_id) === me.id) item.authorId = me.id;
    rememberComment(thread, item.id, pool, item.authorId);
  }
  return item;
}

function hotRows(result) {
  return commentRows(result.weightList, result.hot_list, result.hotlist, result.hotList);
}

async function featuredComments(me, info, result, signal) {
  const rows = hotRows(result);
  const pool = numberID(result.childrenid);
  if (rows.length || !pool || !result.weightListFullApi) return rows;
  // A separate hot list is optional. Use the known gateway instead of
  // forwarding a session to a URL from the response.
  const params = { ver: 6, mixsongid: info.album_audio_id, childrenid: pool, p: 1, pagesize: commentPageSize, code: commentCode };
  if (me.token) Object.assign(params, { userid: me.id, token: me.token });
  try {
    const page = await gateway(me, signal, "/mcomment/v1/weightlist", null, "", params);
    if (page.childrenid && String(page.childrenid) !== pool) return [];
    return commentRows(page.list, page.weightList);
  } catch (e) {
    checkSession(me, signal);
    if (e.code === "signIn") throw e;
    return [];
  }
}

export async function comments({ trackId, offset = 0, signal }) {
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "评论位置无效");
  const me = localAccount() || { generation: loginGeneration };
  const info = await songInfo(trackId, signal);
  const key = (me.id || "guest") + ":song:" + trackId;
  const previous = offset ? threadPages.get(key) : null;
  const resume = previous?.offset === offset ? previous : null;
  if (offset % commentPageSize && !resume) fail("unavailable", "请重新打开评论区");
  const p = resume?.p || Math.floor(offset / commentPageSize) + 1;
  const result = await commentList(me, info, p, signal);
  const total = Number(result.count || result.combine_count || 0);
  const hot = offset ? [] : await featuredComments(me, info, result, signal);
  checkSession(me, signal);
  return commentPage(key, resume, result, p, offset, total, hot, {
    me, thread: trackId, pool: numberID(result.childrenid)
  });
}

// A song's comment pool has its own ID. Resolve it afresh for a write
// instead of posting to a guessed song or a previous account's thread.
async function commentTarget(me, trackId, signal) {
  if (!validHash(trackId)) {
    const { result, pool, code } = await collectionDiscussion(me, trackId, 1, signal, false);
    const rows = [...commentRows(result.list, result.comments), ...hotRows(result)];
    const first = rows.find(c => String(c.special_child_id) === pool);
    return { pool, code, name: first?.special_child_name || first?.song_show_text, rows };
  }
  const info = await songInfo(trackId, signal);
  const result = await commentList(me, info, 1, signal);
  const rows = [...commentRows(result.list, result.comments), ...hotRows(result)];
  const first = rows[0];
  const pool = numberID(result.childrenid || first?.special_child_id);
  if (!pool) fail("unavailable", "酷狗未返回这首歌的评论区编号");
  const name = first?.special_child_name || first?.song_show_text || info.fileName || info.songName;
  return { pool, name, rows, mix: info.album_audio_id, code: commentCode };
}

// The comment client passes its ticket in the query. No redirects or raw
// request errors, and no automatic retry when a write might have succeeded.
async function sendCommentRequest(me, signal, params, body) {
  checkSession(me, signal);
  const url = params.r ? "https://gateway.kugou.com/index.php" : "https://mlike.kugou.com/like/handlelike";
  const headers = params.r ? {
    "x-router": "m.comment.service.kugou.com", "Content-Type": "application/json; charset=UTF-8", "User-Agent": USER_AGENT
  } : { "User-Agent": "Mozilla/5.0", Referer: "https://www.kugou.com/" };
  const query = new URLSearchParams({ ...params, kugouid: me.id, clienttoken: me.token, appid: APPID });
  let response, result;
  try {
    response = await fetch(url + "?" + query, {
      method: body ? "POST" : "GET", body, headers, signal, credentials: "omit", redirect: "error"
    });
    if (response.ok) result = await response.json();
  } catch {
    checkSession(me, signal);
    fail("unavailable", "酷狗评论操作结果未知，请刷新评论确认");
  }
  checkSession(me, signal);
  if (response.status === 401) fail("signIn", "请重新登录酷狗音乐");
  if (response.status === 429) fail("rateLimited", "酷狗请求过于频繁，请稍后再试");
  if (Number(result?.status) !== 1 || Number(result.err_code || result.errcode || result.error_code || 0)) {
    fail("unavailable", "酷狗未接受此次评论操作");
  }
  return result;
}

// Follows the standard KuGou clients in bitbyte404 and craigary (MIT).
export async function postComment({ trackId, text, signal }) {
  const me = requireAccount();
  const content = typeof text === "string" ? text.trim() : "";
  if (!content || content.length > 500) fail("setup", "请输入 1 至 500 个字符的评论");
  const { pool, name, mix, code } = await commentTarget(me, trackId, signal);
  const { mid, dfid } = deviceBits();
  const clienttime = Math.floor(Date.now() / 1000);
  const body = JSON.stringify({ data: { content, album_audio_id: mix, images: [] } });
  const params = {
    r: "commentsv3/add", code, childrenid: pool, ver: 6, clientver: CLIENTVER, mid, dfid, clienttime,
    uuid: "-", key: host.crypto.md5(APPID + ANDROID_SALT + CLIENTVER + clienttime + mid + body)
  };
  if (name) params.childrenname = name;
  const reply = await sendCommentRequest(me, signal, params, body);
  const id = reply.addid || reply.id || reply.cmtid || reply.data?.addid || reply.data?.id;
  if (!id || String(id) === "0" || (reply.childrenid && String(reply.childrenid) !== pool)) {
    fail("unavailable", "酷狗未返回评论编号，请刷新评论确认");
  }
  const profile = cachedProfile?.id === me.id ? cachedProfile : me;
  rememberComment(trackId, String(id), pool, me.id);
  return { id: String(id), authorId: me.id, author: profile.name, avatarUrl: profile.imageUrl || "", text: content, time: Date.now() };
}

export async function likeComment({ trackId, commentId, on, signal }) {
  const me = requireAccount();
  const id = String(commentId || "");
  if (!/^[a-z0-9_-]{1,128}$/i.test(id) || id === "0" || typeof on !== "boolean") fail("setup", "酷狗评论参数无效");
  const { pool, rows, code } = await commentTarget(me, trackId, signal);
  const row = rows.find(c => String(c.id || c.cmtid) === id);
  if ((!row && commentEntries.get(trackId + ":" + id)?.pool !== pool) ||
      (row?.special_child_id && String(row.special_child_id) !== pool)) fail("unavailable", "请重新打开酷狗评论区");
  if (row?.like?.haslike != null && Number(row.like.haslike) === Number(on)) return;
  const { mid } = deviceBits();
  // The service toggles, so a stale view may ask for the state it already
  // has. Correct only an explicit, successful reply reporting the opposite.
  for (let attempt = 0; attempt < 2; attempt++) {
    const timestamp = String(Math.floor(Date.now() / 1000));
    const params = {
      childrenid: pool, object: id, mid, timestamp, modulecode: code, format: "jsonp", from: "phone",
      assign: host.crypto.md5(code + timestamp + "949ad1dac503e48ad6e86bb841383485")
    };
    const reply = await sendCommentRequest(me, signal, params);
    if (String(reply.islike) === String(Number(on))) return;
    if (String(reply.islike) !== String(Number(!on))) break;
  }
  fail("unavailable", "请刷新评论确认点赞状态");
}

// A delete must name a comment this account posted or saw as its own
// and still address the same discussion after resolving the song again.
export async function deleteComment({ thread, id, signal }) {
  const me = requireAccount();
  const entry = commentEntries.get(thread + ":" + id);
  if (typeof id !== "string" || !/^[a-z0-9_-]{1,128}$/i.test(id) || id === "0" || entry?.owner !== me.id) {
    fail("refused", "只能删除自己在当前评论区发表的评论");
  }
  const { pool, rows, code } = await commentTarget(me, thread, signal);
  const row = rows.find(c => String(c.id || c.cmtid) === id);
  if (entry.pool !== pool || (row && (numberID(row.user_id) !== me.id ||
      (row.special_child_id && String(row.special_child_id) !== pool)))) fail("refused", "请刷新后再删除评论");
  const { mid, dfid } = deviceBits();
  const clienttime = Math.floor(Date.now() / 1000);
  await sendCommentRequest(me, signal, {
    r: "commentsv2/delcomment", code, childrenid: pool, cid: id, ver: 6, clientver: CLIENTVER,
    mid, dfid, clienttime, uuid: "-", key: host.crypto.md5(APPID + ANDROID_SALT + CLIENTVER + clienttime + mid)
  });
  commentEntries.delete(thread + ":" + id);
}

let likedCache = null;
let libraryRevision = 0;

function requireAccount() {
  const me = localAccount();
  if (!me) fail("signIn", "请先登录酷狗音乐");
  return me;
}

async function likedEntry(me, signal) {
  const entries = library.size ? library : await readLibrary(me, signal);
  const entry = [...entries.values()].find(e => e.card.fixed && e.card.mine);
  if (!entry) fail("unavailable", "未找到酷狗的喜欢歌单");
  return entry;
}

async function readLiked(me, signal, fresh) {
  const revision = libraryRevision;
  if (!fresh && likedCache?.generation === me.generation && Date.now() - likedCache.at < 30000) {
    return likedCache;
  }
  const entry = await likedEntry(me, signal);
  const { rows } = await cloudRows(entry, me, signal);
  checkSession(me, signal);
  const tracks = rows.map(row => cloudTrack(row, entry.card.id)).filter(Boolean);
  const result = { generation: me.generation, at: Date.now(), tracks, ids: new Set(tracks.map(t => t.id)) };
  if (revision === libraryRevision) likedCache = result;
  return result;
}

export async function liked({ offset = 0, signal } = {}) {
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "歌曲位置无效");
  const { tracks } = await readLiked(requireAccount(), signal, offset === 0);
  return { tracks: tracks.slice(offset, offset + 100), total: tracks.length, more: offset + 100 < tracks.length };
}

export async function isLiked({ ids, signal }) {
  const me = localAccount();
  const current = me && ids.length ? await readLiked(me, signal, false) : null;
  return Object.fromEntries(ids.map(id => [id, !!current && validHash(id) && current.ids.has(id.toUpperCase())]));
}

// KuGou uses a global hash when adding a song but the fileid in that
// specific playlist when removing it. Never reuse a different list's ID.
async function changeTracks(me, entry, ids, add, signal) {
  if (!entry?.card.mine || !entry.slot || !Number.isSafeInteger(Number(entry.slot))) {
    fail("unsupported", "只能修改自己的酷狗歌单");
  }
  const isEntry = id => !add && typeof id === "string" && /^FILE:[1-9]\d*:[1-9]\d*:[A-F0-9]{32}$/.test(id);
  if (!Array.isArray(ids) || ids.some(id => !validHash(id) && !isEntry(id))) fail("unavailable", "酷狗歌曲编号无效");
  if (!ids.length) return;
  const wanted = new Set(ids.map(id => id.toUpperCase()));
  const body = { listid: Number(entry.slot), userid: Number(me.id), token: me.token, type: 0, list_ver: 0, data: [] };
  if (add) {
    // Validate the entire batch before making one change to the library.
    for (const id of wanted) {
      const info = await songInfo(id, signal);
      checkSession(me, signal);
      const name = info.fileName || info.songName;
      if (!name) fail("unavailable", "酷狗未返回歌曲名称");
      body.data.push({
        number: 1, name, hash: id.toLowerCase(), album_id: Number(info.albumid || 0),
        mixsongid: Number(info.album_audio_id), size: 0, sort: 0, timelen: 0, bitrate: 0
      });
    }
    body.slow_upload = 1;
    body.scene = "false;null";
    await gateway(me, signal, "/cloudlist.service/v6/add_song", null, body, listParams());
  } else {
    const { rows } = await cloudRows(entry, me, signal);
    const files = new Map();
    for (const row of rows) {
      const song = playlistTrack(row, entry, entry.card.id);
      const id = wanted.has(song?.entryId) ? song.entryId : song?.id;
      if (!wanted.has(id)) continue;
      const fileid = Number(numberID(row.fileid));
      if (!fileid || !Number.isSafeInteger(fileid) || files.has(id)) {
        fail("unavailable", "无法确认要移除的歌曲，请刷新歌单");
      }
      files.set(id, fileid);
    }
    if (files.size !== wanted.size || new Set(files.values()).size !== files.size) {
      fail("unavailable", "歌曲已不在这张歌单中，请刷新歌单");
    }
    body.data = [...files.values()].map(fileid => ({ fileid }));
    await gateway(me, signal, "/v4/delete_songs", cloudRouter, body);
  }
  checkSession(me, signal);
  likedCache = null;
  invalidateLists();
}

function listParams() {
  return { last_time: Math.floor(Date.now() / 1000), last_area: "gztx" };
}

// The mobile client wraps each write separately. Keep the request format
// in the plugin and leave both ciphers and randomness to the host.
function requestKey(size) {
  if (!host.crypto?.aesCbcEncrypt || !host.crypto?.rsaPkcs1Encrypt) {
    fail("unsupported", "请更新 Cloudy 后再使用酷狗曲库管理");
  }
  const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789";
  const buf = new Uint8Array(32);
  let s = "";
  while (s.length < size) {
    crypto.getRandomValues(buf);
    for (const n of buf) {
      if (n < 252) s += alphabet[n % alphabet.length];
      if (s.length === size) break;
    }
  }
  return s;
}

function wrapRequestKey(data) {
  return host.crypto.rsaPkcs1Encrypt(profilePublicKey.toString(16), JSON.stringify(data));
}

function writeID(id) {
  if (!numberID(id) || !Number.isSafeInteger(Number(id))) fail("setup", "酷狗编号无效");
  return Number(id);
}

function checkToggle(on) {
  if (typeof on !== "boolean") fail("setup", "酷狗操作无效");
}

// A timed-out write can still have reached the service. Never replay
// it. Check the actual account state, including on a delayed sync.
async function confirmChange(me, signal, observed) {
  for (const delay of [0, 350]) {
    if (delay) await sleep(delay);
    checkSession(me, signal);
    if (await observed()) {
      checkSession(me, signal);
      return;
    }
  }
  fail("unavailable", "请刷新酷狗曲库确认操作结果");
}

export async function followArtist({ id, on, signal }) {
  const me = requireAccount();
  checkToggle(on);
  if (typeof id !== "string") fail("setup", "酷狗歌手编号无效");
  const singerid = writeID(id);
  const following = async () => (await followedArtists(signal, me)).some(a => a.id === id);
  if (await following() === on) return;
  const clienttime = Math.floor(Date.now() / 1000);
  const key = requestKey(16);
  const k = host.crypto.md5(key);
  const params = host.crypto.aesCbcEncrypt(k, k.slice(16), JSON.stringify({ singerid, token: me.token }));
  const p = wrapRequestKey({ clienttime, key });
  const path = on ? "/followservice/v3/follow_singer" : "/followservice/v3/unfollow_singer";
  await gateway(me, signal, path, null, { plat: 0, userid: writeID(me.id), singerid, source: 7, p, params }, { clienttime });
  await confirmChange(me, signal, async () => await following() === on);
}

// Modify uses binary data. Removal takes a base64 body at the v2 endpoint.
// Neither operation accepts a public playlist ID. Only a fresh, validated
// private directory slot may be passed here. Verify via the directory
// instead of trusting the transport status or assuming an empty reply is OK.
async function changeCloudList(me, signal, path, data) {
  checkSession(me, signal);
  const removing = path === "/v2/delete_list";
  const { dfid, mid } = deviceBits();
  const clienttime = Math.floor(Date.now() / 1000);
  const aes = requestKey(6);
  const key = host.crypto.md5(aes);
  const hex = host.crypto.aesCbcEncrypt(key.slice(0, 16), key.slice(16), JSON.stringify(data));
  const bytes = Uint8Array.from(hex.match(/../g), pair => parseInt(pair, 16));
  const body = removing ? btoa(String.fromCharCode(...bytes)) : bytes;
  const query = {
    dfid, mid, appid: APPID, clientver: CLIENTVER, clienttime,
    key: host.crypto.md5(APPID + ANDROID_SALT + CLIENTVER + clienttime),
    p: wrapRequestKey({ aes, uid: writeID(me.id), token: me.token }).toUpperCase()
  };
  if (removing) {
    Object.assign(query, { uuid: "-", token: me.token, userid: me.id, last_area: "gztx", last_time: clienttime });
    query.signature = signAndroid(query, body);
  }
  const headers = {
    "User-Agent": USER_AGENT, "Content-Type": "application/json;charset=utf-8",
    "x-router": cloudRouter, dfid, mid, clienttime: String(clienttime)
  };
  let res;
  try {
    res = await fetch("https://gateway.kugou.com" + path + "?" + new URLSearchParams(query), {
      signal, headers, redirect: "error", method: "POST", body
    });
    await res.arrayBuffer();
  } catch {
    checkSession(me, signal);
    fail("unavailable", "请刷新酷狗曲库确认操作结果");
  }
  checkSession(me, signal);
  if (res.status === 401) fail("signIn", "酷狗登录已失效，请重新登录");
  if (res.status === 429) fail("rateLimited", "酷狗请求过于频繁，请稍后再试");
  if (!res.ok) fail("unavailable", "请刷新酷狗曲库确认操作结果");
}

function invalidateLists() {
  libraryRevision++;
  library.clear();
}

// The default and heart lists stay in the account. Even a forged ID
// from a saved page cannot rename or delete the creator's original list.
async function ownList(me, id, signal) {
  if (!String(id).startsWith("cloud:" + me.id + ":")) fail("unsupported", "只能修改自己的酷狗歌单");
  const rows = await directoryRows(me, signal);
  const matches = rows.filter(r => "cloud:" + me.id + ":" + numberID(r.listid) === id);
  const row = matches[0];
  if (matches.length !== 1 || numberID(row.list_create_userid) !== me.id ||
      Number(row.type) !== 0 || Number(row.source) !== 1 || Number(row.is_def) > 0 ||
      Number(row.listid) <= 2 || !numberID(row.listid)) {
    fail("unsupported", "不能修改酷狗系统歌单或收藏的歌单");
  }
  return row;
}

// KuGou accepts the complete set of file IDs and the revision they
// belong to. Reject a stale drag before sending anything to the service.
async function moveTracks({ playlist, ids, before = "", signal }) {
  const me = requireAccount();
  if (!Array.isArray(ids) || !ids.length || typeof before !== "string") fail("setup", "请选择要移动的歌曲");
  const entry = cloudEntry(await ownList(me, playlist, signal), me);
  const snapshot = async () => {
    const { rows, version } = await cloudRows(entry, me, signal);
    const files = version && orderEntries(rows, rows.map(r => playlistTrack(r, entry, playlist)));
    if (!files) fail("unavailable", "请刷新后再调整酷狗歌单顺序");
    return { files, version };
  };
  const { files, version } = await snapshot();
  const move = new Set(ids);
  if (move.size !== ids.length || ids.some(id => !files.has(id)) ||
      (before && (!files.has(before) || move.has(before)))) {
    fail("unavailable", "歌曲已不在这张歌单中，请刷新歌单");
  }
  const old = [...files.keys()];
  const next = old.filter(id => !move.has(id));
  next.splice(before ? next.indexOf(before) : next.length, 0, ...ids);
  if (old.every((id, i) => id === next[i])) return old;
  await changeCloudList(me, signal, "/v1/modify_song_sort", {
    listid: writeID(entry.slot), list_ver: version, type: 0,
    data: next.map((id, sort) => ({ fileid: files.get(id), sort }))
  });
  invalidateLists();
  await confirmChange(me, signal, async () => {
    const order = [...(await snapshot()).files.keys()];
    return order.length === next.length && order.every((id, i) => id === next[i]);
  });
  return next;
}

export async function renamePlaylist({ id, name, signal }) {
  const me = requireAccount();
  const clean = String(name || "").trim();
  if (!clean) fail("setup", "请输入歌单名称");
  const row = await ownList(me, id, signal);
  if (row.name === clean) return;
  const listid = writeID(row.listid);
  await changeCloudList(me, signal, "/v1/modify_list", {
    listid, total_ver: Number(row.total_ver ?? row.list_ver ?? 0), type: 0,
    sort: Number(row.sort || 0), tags: row.tags || "", intro: row.intro || "", name: clean
  });
  invalidateLists();
  await confirmChange(me, signal, async () => (await ownList(me, id, signal)).name === clean);
}

export async function deletePlaylist({ id, signal }) {
  const me = requireAccount();
  const row = await ownList(me, id, signal);
  await removeSlot(me, row, 0, signal);
}

async function removeSlot(me, row, type, signal) {
  const listid = writeID(row.listid);
  if (listid <= 2 || Number(row.is_def) > 0 || Number(row.type) !== type) {
    fail("unsupported", "不能移除该酷狗歌单");
  }
  await changeCloudList(me, signal, "/v2/delete_list", { listid, total_ver: 0, type });
  invalidateLists();
  await confirmChange(me, signal, async () => {
    const rows = await directoryRows(me, signal);
    // An empty or malformed reply cannot prove that a deletion succeeded.
    return rows.some(r => Number(r.is_def) > 0 && numberID(r.list_create_userid) === me.id) &&
      !rows.some(r => Number(r.listid) === listid);
  });
}

function savedAlbumID(row) {
  if (Number(row.source) !== 2) return "";
  return numberID(row.musiclib_id) || numberID(row.list_create_listid);
}

// Saving creates a link in the listener's directory. Removing that link
// must always use the listener's slot, never the album or creator's ID.
async function saveLink(me, rows, match, on, source, signal, resolve) {
  const links = rows.filter(match);
  if (links.length > 1) fail("unavailable", "酷狗返回了重复的收藏，请刷新曲库");
  const found = links[0];
  if (found) {
    if (on) return;
    const slot = numberID(found.listid);
    if (!slot || Number(found.type) !== 1 || rows.filter(r => numberID(r.listid) === slot).length !== 1) {
      fail("unsupported", "无法确认该收藏的编号");
    }
    return removeSlot(me, found, 1, signal);
  }
  if (!on) return;
  const link = await resolve();
  const body = {
    userid: writeID(me.id), token: me.token, total_ver: 0, type: 1,
    source, is_pri: 0, from_shupinmv: 0, ...link
  };
  await gateway(me, signal, "/cloudlist.service/v5/add_list", null, body, source === 2 ? listParams() : {});
  invalidateLists();
  await confirmChange(me, signal, async () => (await directoryRows(me, signal)).some(match));
}

export async function savePlaylist({ id, on, signal }) {
  const me = requireAccount();
  checkToggle(on);
  if (typeof id !== "string") fail("setup", "酷狗歌单编号无效");
  const fromLibrary = id.startsWith("cloud:" + me.id + ":");
  if (!fromLibrary && !numberID(id)) fail("unsupported", "只能收藏公开的酷狗歌单");
  const rows = await directoryRows(me, signal);
  let gid;
  if (fromLibrary) {
    const row = rows.find(r => cloudEntry(r, me)?.cloudID === id);
    if (Number(row?.type) !== 1 || Number(row?.source) !== 1) {
      fail("unsupported", "不能把自建歌单当作收藏操作");
    }
    gid = row.list_create_gid;
  } else {
    const info = await detail("special", id, "info", signal);
    checkSession(me, signal);
    if (numberID(info.specialid) !== id || numberID(info.suid) === me.id) {
      fail("unsupported", "不能收藏自己的酷狗歌单");
    }
    gid = info.global_specialid;
  }
  if (!collectionID(gid)) fail("unavailable", "酷狗未返回公开歌单编号");
  const match = r => Number(r.type) === 1 && Number(r.source) === 1 && r.list_create_gid === gid;
  if (fromLibrary && !rows.some(match)) fail("unavailable", "这张歌单已不在收藏中");
  await saveLink(me, rows, match, on, 1, signal, async () => {
    const row = (await collectionDetails(me, [gid], signal)).get(gid);
    if (numberID(row?.specialid) !== id || !row.name || numberID(row.list_create_userid) === me.id) {
      fail("unavailable", "无法确认酷狗歌单的创建者");
    }
    return {
      name: row.name, list_create_gid: gid, list_create_userid: writeID(row.list_create_userid),
      list_create_listid: writeID(row.list_create_listid)
    };
  });
  checkSession(me, signal);
  if (on && !fromLibrary) savedIDs.set(gid, id);
  if (!on) savedIDs.delete(gid);
}

export async function saveAlbum({ id, on, signal }) {
  const me = requireAccount();
  checkToggle(on);
  if (typeof id !== "string") fail("setup", "酷狗专辑编号无效");
  const albumID = writeID(id);
  const rows = await directoryRows(me, signal);
  await saveLink(me, rows, r => savedAlbumID(r) === id, on, 2, signal, async () => {
    const album = albumInfo(await detail("album", id, "info", signal));
    if (album.id !== id || !album.name) fail("unavailable", "无法确认酷狗专辑编号");
    return {
      name: album.name, list_create_listid: albumID, list_create_gid: "",
      list_create_userid: writeID(album.artists[0]?.id)
    };
  });
}

export async function like({ id, on, signal }) {
  if (typeof on !== "boolean" || !validHash(id)) fail("setup", "酷狗喜欢操作无效");
  const me = requireAccount();
  const entry = await likedEntry(me, signal);
  // A user-created list can have the same name as the system list.
  if (!entry.system) fail("unsupported", "未能确认酷狗的系统喜欢歌单");
  await changeTracks(me, entry, [id], on, signal);
}

async function editPlaylist(id, trackIds, add, signal) {
  const me = requireAccount();
  if (!id.startsWith("cloud:" + me.id + ":")) fail("unsupported", "只能修改自己的酷狗歌单");
  const entry = (await readLibrary(me, signal)).get(id);
  if (entry?.card.fixed) fail("unsupported", "请使用红心按钮修改喜欢歌单");
  await changeTracks(me, entry, trackIds, add, signal);
}

export async function addToPlaylist({ id, trackIds, signal }) {
  await editPlaylist(id, trackIds, true, signal);
}

export async function removeFromPlaylist({ id, trackIds, signal }) {
  await editPlaylist(id, trackIds, false, signal);
}

export async function createPlaylist({ name, signal }) {
  const me = requireAccount();
  const clean = String(name || "").trim();
  if (!clean) fail("setup", "请输入歌单名称");
  const reply = await gateway(me, signal, "/cloudlist.service/v5/add_list", null, {
    userid: Number(me.id), token: me.token, total_ver: 0, name: clean, type: 0, source: 1, is_pri: 1,
    list_create_userid: Number(me.id), list_create_listid: 0, list_create_gid: "", from_shupinmv: 0
  }, listParams());
  checkSession(me, signal);
  invalidateLists();
  const entry = cloudEntry({ name: clean, ...(reply.info || reply) }, me);
  if (!entry?.card.mine) fail("unavailable", "酷狗未返回新歌单编号，请刷新歌单确认");
  return { ...entry.card, tracks: [] };
}

// Play history arrives out of order across cursors. A repeated listen should
// keep the newest timestamp, not the first entry encountered on the wire.
export async function recent({ signal } = {}) {
  const me = requireAccount();
  const entries = new Map();
  const cursors = new Set();
  const body = { token: me.token, userid: Number(me.id), source_classify: "app", to_subdivide_sr: 1 };
  for (let page = 0; page < 5; page++) {
    const result = await gateway(me, signal, "/playhistory/v1/get_songs", null, body);
    const rows = result.songs || result.list || result.info;
    if (!Array.isArray(rows)) fail("unavailable", "酷狗播放记录读取失败");
    for (const row of rows) {
      const track = cloudTrack(row.info || row.data || row, "");
      if (!track || !validHash(track.id)) continue;
      const time = Number(row.ot || 0);
      if (!entries.has(track.id) || entries.get(track.id).time < time) entries.set(track.id, { time, track });
    }
    if (!Number(result.has_more) || !result.bp || cursors.has(result.bp)) break;
    cursors.add(result.bp);
    body.bp = result.bp;
  }
  return [...entries.values()].sort((a, b) => b.time - a.time).map(entry => entry.track);
}

// Album saves share KuGou's playlist directory. Offset counts only albums.
export async function savedAlbums({ offset = 0, signal } = {}) {
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "专辑位置无效");
  const me = requireAccount();
  const albums = new Map();
  const pagesize = 100;
  for (const r of await directoryRows(me, signal)) {
    const id = savedAlbumID(r);
    if (!id || albums.has(id)) continue;
    const artist = { id: numberID(r.list_create_userid), name: r.list_create_username || "" };
    albums.set(id, { id, name: r.name || "", imageUrl: image(r.pic) || image(r.cover),
      artists: artist.name ? [artist] : [], saved: true, trackCount: Number(r.count || 0) });
  }
  return { albums: [...albums.values()].slice(offset, offset + pagesize), more: albums.size > offset + pagesize };
}

async function followedArtists(signal, me = requireAccount()) {
  const clienttime = Math.floor(Date.now() / 1000);
  const result = await gateway(me, signal, "/v4/follow_list", "relationuser.kugou.com", {
    merge: 2, need_iden_type: 1, ext_params: "k_pic,jumptype,singerid,score",
    userid: Number(me.id), type: 0, id_type: 0, p: profileProof(me.token, clienttime)
  }, { plat: 1, clienttime });
  const artists = new Map();
  const groups = result.lists || result.list || result.info;
  if (!groups || typeof groups !== "object") fail("unavailable", "酷狗未返回关注列表");
  for (const row of Object.values(groups).flat()) {
    const id = numberID(row?.singerid);
    if (id) artists.set(id, { id, name: row.nickname || row.singername || "", imageUrl: image(row.pic), following: true });
  }
  return [...artists.values()];
}

// Long audio is catalogue category 2. Use its real album IDs and page the
// corresponding episodes, keeping the usual playback and entitlement checks.
function showInfo(r) {
  return {
    id: numberID(r.album_id || r.albumid), name: r.album_name || r.albumname || "",
    imageUrl: image(r.sizable_cover) || image(r.imgurl) || image(r.cover),
    description: r.intro || r.mix_intro || "", publisher: r.author_name || r.singername || "",
    episodeCount: Number(r.audio_total || r.songcount || 0)
  };
}

export async function shows({ signal } = {}) {
  const result = await gateway({ generation: loginGeneration }, signal,
    "/longaudio/v1/home_new/daily_recommend", null, "", { module_id: 1, size: 20, page: 1 });
  return (result.albums || []).map(showInfo).filter(show => show.id && show.name);
}

export async function show({ id, offset = 0, signal }) {
  if (!Number.isSafeInteger(offset) || offset < 0) fail("setup", "节目位置无效");
  const pagesize = 50;
  const page = Math.floor(offset / pagesize) + 1;
  const [album, response] = await Promise.all([
    detail("album", id, "info", signal), detail("album", id, "song", signal, { page, pagesize })
  ]);
  if (Number(album.category) !== 2 || String(album.albumid) !== id) fail("unavailable", "酷狗未找到该节目");
  const show = showInfo(album);
  const signedIn = !!localAccount();
  const rows = response.info || [];
  const episodes = [];
  for (const row of rows.slice(offset % pagesize)) {
    if (!validHash(row.hash)) continue;
    const episode = track(row, signedIn);
    episode.album = { id, imageUrl: show.imageUrl, name: show.name };
    episode.showId = id;
    episode.episodeId = numberID(row.album_audio_id) || episode.id;
    episodes.push(episode);
  }
  const total = Number(response.total || show.episodeCount);
  return { show, episodes, more: !!episodes.length && (total ? page * pagesize < total : rows.length === pagesize) };
}

// Long-audio search returns individual episodes. Collect distinct albums in
// rank order, then verify the category before offering any as a show.
async function searchShows(keyword, offset, limit, signal) {
  const guest = { generation: loginGeneration };
  const ids = new Set();
  const shows = [];
  const pagesize = 50;
  for (let page = 1; page <= 8; page++) {
    const result = await gateway(guest, signal, "/complexsearch/v4/search/song", null, null, {
      area_code: 1, albumhide: 1, com_user_type: 0, privilegefilter: 0, dopicfull: 1, filter: 12,
      platform: "AndroidFilter", tag: "em", recver: 2, iscorrection: 1, search_ability: 223,
      sec_aggre: 1, sec_aggre_bitmap: 0, mode_ability: 1, nocollect: 1, user_type: 0, userid: "0",
      keyword, page, pagesize, clientver: 20789
    });
    const rows = result.lists || result.list || [];
    const data = [];
    for (const row of rows) {
      const id = numberID(row.AlbumID || row.album_id);
      if (!id || ids.has(id)) continue;
      ids.add(id);
      data.push({ album_id: id });
    }
    if (!data.length) break;
    const found = await gateway(guest, signal, "/openapi/v2/broadcast", null, {
      data, show_album_tag: 1, fields: "album_name,album_id,category,sizable_cover,intro,author_name,is_publish"
    });
    const byID = new Map(found.filter(r => Number(r.category) === 2).map(r => [String(r.album_id), r]));
    for (const { album_id } of data) if (byID.has(album_id)) shows.push(showInfo(byID.get(album_id)));
    if (shows.length > offset + limit || rows.length < pagesize || page * pagesize >= result.total) break;
  }
  return { shows: shows.slice(offset, offset + limit), more: shows.length > offset + limit };
}
