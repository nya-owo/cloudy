import test, { afterEach } from "node:test";
import { createHash } from "node:crypto";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

// Load the same single ES module Cloudy installs, independent of the root
// package's module mode. There are no dependencies or live network requests.
const source = await readFile(new URL("../index.js", import.meta.url));
const kg = await import("data:text/javascript;base64," + source.toString("base64"));
const manifest = JSON.parse(await readFile(new URL("../plugin.json", import.meta.url)));
const hash = "A".repeat(32);
const audio = "https://sharefs.kugou.com/example.mp3";
const originalFetch = globalThis.fetch;
afterEach(() => {
  if (globalThis.host) kg.signOut();
  globalThis.fetch = originalFetch;
  delete globalThis.host;
});

function mock(handler) {
  const requests = [];
  globalThis.fetch = async (input, init) => {
    const url = new URL(input);
    assert.equal(url.protocol, "https:");
    assert.ok(manifest.permissions.network.includes(url.hostname));
    requests.push({ url, init });
    const body = handler(url, init);
    return body instanceof Response ? body : Response.json(body);
  };
  return requests;
}

function mockHost() {
  const secrets = new Map();
  const local = new Map();
  globalThis.host = {
    crypto: { md5: input => createHash("md5").update(input).digest("hex") },
    storage: { get: key => local.get(key), set: (key, value) => local.set(key, value) },
    signInPrompt() {},
    secrets: {
      get: key => secrets.get(key),
      set: (key, value) => secrets.set(key, value),
      remove: key => secrets.delete(key)
    }
  };
  return secrets;
}

// The hot list, newest tab and albums each have different page semantics.
test("library advances artist pages and keeps lookup URLs out of tracks", async () => {
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example");
  const lib = kg.cloudy.library;
  const requests = mock((url, init) => {
    assert.equal(init.headers.Cookie, undefined);
    if (url.pathname.endsWith("/getSongInfo.php")) {
      return { req_hash: hash, album_audio_id: 8, fileName: "Art - Track", authors: [{ author_id: 7, author_name: "Art" }],
        songName: "Track", timeLength: 211, url: "https://example.com/private-stream" };
    }
    assert.equal(url.searchParams.get("page"), "2");
    assert.equal(url.searchParams.get("singerid"), "7");
    if (url.pathname.endsWith("/song")) {
      assert.equal(url.searchParams.get("sorttype"), "1");
      return { status: 1, data: { total: 102, info: [{ hash, filename: "Art - Song" }] } };
    }
    assert.equal(url.searchParams.get("pagesize"), "30");
    return { status: 1, data: { total: 31, info: [{ albumid: 9, albumname: "Album" }] } };
  });
  await assert.rejects(lib.userPlaylists({ user: "124" }), { code: "unsupported" });
  await assert.rejects(lib.likedIds({ user: "124" }), { code: "unsupported" });
  await assert.rejects(lib.artistSongs({ id: "7", offset: -1 }), { code: "setup" });
  assert.equal(requests.length, 0);
  const page = await lib.artistSongs({ id: "7", offset: 100 });
  assert.equal(page.more, true);
  assert.equal(page.tracks[0].id, hash);
  const albums = await lib.artistAlbums({ id: "7", offset: 30 });
  assert.equal(albums.albums[0].id, "9");
  assert.equal(albums.more, false);
  const [tr] = await lib.details({ ids: [hash] });
  assert.equal(tr.artists[0].id, "7");
  assert.equal(tr.duration, 211000);
  assert.ok(!JSON.stringify(tr).includes("private-stream"));
});

// A card opens the whole playlist at its original KuGou ID, not the preview.
test("home keeps feed order, deduplicates cards and opens the original playlist", async () => {
  const { signal } = new AbortController();
  const id = "9007199254740993";
  const card = {
    specialid: id, specialname: "歌单", username: "甲", playcount: 2001,
    imgurl: "http://imgessl.kugou.com/collection/{size}/a.jpg", songs: [{ hash }]
  };
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example");
  mock((url, init) => {
    assert.equal(init.signal, signal);
    assert.equal(init.headers.Cookie, undefined);
    if (url.hostname === "m.kugou.com") {
      assert.equal(url.searchParams.get("json"), "true");
      if (url.pathname === "/") return { special: { list: { info: [card] } } };
      assert.equal(url.pathname, "/plist/index");
      const info = [card, { ...card, specialid: 0 }, { ...card, specialid: 2 }, { ...card, specialid: 3, imgurl: "" }];
      return { plist: { list: { info } } };
    }
    assert.equal(url.searchParams.get("specialid"), id);
    const data = url.pathname.endsWith("/info") ? card :
      { total: 1, info: [{ hash, filename: "乙 - 歌", duration: 127 }] };
    return { status: 1, data };
  });
  const { sections } = await kg.home({ signal });
  assert.deepEqual(sections.map(s => s.playlists.map(p => p.id)), [[id], ["2"]]);
  const [first] = sections[0].playlists;
  assert.equal(first.imageUrl, "https://imgessl.kugou.com/collection/{size}/a.jpg");
  assert.equal(first.playCount, 2001);
  assert.equal(first.owner, "甲");
  assert.equal(first.tracks, undefined);
  const detail = await kg.playlist({ id: first.id, signal });
  assert.equal(detail.id, id);
  assert.equal(detail.tracks[0].name, "歌");
});

// A failed feed may still leave a usable home. A cancellation never does.
test("home tolerates one missing feed but propagates cancellation and errors", async () => {
  const info = [{ specialid: 3, specialname: "歌单", imgurl: "https://imgessl.kugou.com/a.jpg" }];
  mock(url => url.pathname === "/" ? new Response("", { status: 429 }) : { plist: { list: { info } } });
  const result = await kg.home();
  assert.equal(result.sections[0].playlists[0].id, "3");
  await assert.rejects(kg.home({ signal: AbortSignal.abort() }), { name: "AbortError" });
  mock(() => new Response("", { status: 429 }));
  await assert.rejects(kg.home(), { code: "rateLimited" });
  mock(() => ({}));
  await assert.rejects(kg.home(), { code: "unavailable" });
});

// An offset need not align with a KuGou page; do not lose or repeat tracks.
test("search spans pages, preserving IDs, duration, rights and cancellation", async () => {
  const query = "中文 + &";
  const { signal } = new AbortController();
  const requests = mock((url, init) => {
    assert.equal(url.searchParams.get("keyword"), query);
    assert.equal(url.searchParams.get("platform"), "WebFilter");
    assert.equal(init.signal, signal);
    const page = Number(url.searchParams.get("page"));
    const lists = [1, 2].map(n => ({
      FileHash: String((page - 1) * 2 + n).repeat(32),
      SongName: "歌", Singers: [{ id: 7, name: "歌手" }], Duration: 187.5,
      AlbumID: "9007199254740993", AlbumName: "专辑", Privilege: n === 2 ? 10 : 0,
      Image: "http://imge.kugou.com/stdmusic/{size}/cover.jpg"
    }));
    return { status: 1, data: { total: 4, lists } };
  });
  const result = await kg.search({ query, offset: 1, limit: 2, signal });
  assert.equal(requests.length, 2);
  assert.deepEqual(result.tracks.map(t => t.id), ["2".repeat(32), "3".repeat(32)]);
  const t = result.tracks[0];
  assert.equal(t.duration, 187500);
  assert.equal(t.artists[0].id, "7");
  assert.equal(t.album.id, "9007199254740993");
  assert.equal(t.album.imageUrl, "https://imge.kugou.com/stdmusic/{size}/cover.jpg");
  assert.deepEqual(t.badges, ["vip"]);
  assert.equal(t.unavailable, true);
  assert.equal(result.tracks[1].unavailable, false);
  assert.equal(result.more, true);
  assert.equal((await kg.search({ query, offset: 2, limit: 2, signal })).more, false);
});

// Unsupported and blank searches should not send any requests.
test("blank and unsupported searches return empty results", async () => {
  mock(() => assert.fail("unexpected request"));
  assert.deepEqual(await kg.search({ query: " " }), { tracks: [], total: 0, more: false });
  assert.deepEqual(await kg.search({ query: "a", kind: "users" }), {});
  assert.deepEqual(await kg.suggest({ query: "" }), []);
});

// Each catalog uses different field names and routes but the IDs must round-trip.
test("search and detail return the same string IDs across catalogs", async () => {
  const info = {
    album: { albumid: 8, albumname: "唱片", singerid: 7, singername: "甲" },
    singer: { singerid: 7, singername: "甲", songcount: 3 },
    special: { specialid: 5, specialname: "歌单", nickname: "小张" }
  };
  mock(url => {
    const path = url.pathname;
    const records = {
      "/album_search": info.album,
      "/author_search": { AuthorId: 7, AuthorName: "甲" },
      "/special_search": info.special
    };
    if (records[path]) return { status: 1, data: { total: 1, lists: [records[path]] } };
    const [kind, part] = path.split("/").slice(-2);
    const data = part === "info" ? info[kind] :
      { total: 1, info: part === "album" ? [info.album] :
        [{ hash, filename: "甲、乙 - 歌名 - Live", duration: 125, album_id: 8 }] };
    return { status: 1, data };
  });
  for (const kind of ["albums", "artists", "playlists"]) {
    const { id } = (await kg.search({ query: "a", kind }))[kind][0];
    const detail = kind.slice(0, -1);
    const page = await kg[detail]({ id });
    assert.equal(typeof id, "string");
    assert.equal((page[detail] || page).id, id);
    assert.equal(page.tracks[0].name, "歌名 - Live");
    assert.equal(page.tracks[0].album.id, "8");
    if (kind !== "playlists") assert.equal(page.tracks[0].artists[0].id, "7");
    if (kind === "artists") assert.equal(page.albums[0].id, "8");
  }
});

// A playlist may have more songs than a single catalog response.
test("playlist includes later pages and preserves order", async () => {
  mock(url => {
    if (url.pathname.endsWith("/info")) return { status: 1, data: { specialid: 5, specialname: "歌单" } };
    const page = Number(url.searchParams.get("page"));
    const size = Number(url.searchParams.get("pagesize"));
    const info = Array.from({ length: page === 1 ? size : 1 }, (_, i) =>
      ({ hash, filename: "甲 - " + ((page - 1) * size + i), duration: 12 }));
    return { status: 1, data: { total: size + 1, info } };
  });
  const { tracks } = await kg.playlist({ id: "5" });
  assert.ok(tracks.length > 1);
  assert.equal(tracks.at(-1).name, String(tracks.length - 1));
});

// Playback only uses an actual complete song offered by the service.
test("playback distinguishes restriction, preview, bad format and transient errors", async () => {
  for (const [info, code] of [
    [{ status: 0, errcode: 30001 }, "noCopyright"],
    [{ status: 0, error: "需要付费" }, "unavailable"],
    [{ status: 1, url: audio, is_free_part: 1 }, "unavailable"],
    [{ status: 1, url: audio, timeLength: 30, extra: { "128timelength": 210000 } }, "unavailable"],
    [{ status: 1, url: audio, extName: "unsupported" }, "format"],
    [{ status: 1, url: "" }, "noStream"],
    [{ status: 1, url: "https://sharefs.kugou.com.example.org/a.mp3" }, "noStream"],
    [new Response("", { status: 429 }), "rateLimited"]
  ]) {
    mock(() => info);
    await assert.rejects(kg.stream({ id: hash }), { code });
  }
  mock(() => ({ status: 1, url: audio, extName: "MP3", bitRate: "128", fileSize: "1234" }));
  assert.deepEqual(await kg.stream({ id: hash, quality: "lossless" }),
    { url: audio, type: "mp3", quality: "standard", bitRate: 128000, size: 1234 });
});

// The suggested lyric may not be the first candidate and its text is UTF-8.
test("lyrics choose the proposed candidate, remove BOM and handle missing content", async () => {
  const lrc = "[00:01.30]中文 🎵";
  const requests = mock(url => {
    if (url.pathname === "/search") {
      return { proposal: "2", candidates: [{ id: "1", accesskey: "a" }, { id: "2", accesskey: "b&c" }] };
    }
    assert.equal(url.searchParams.get("id"), "2");
    assert.equal(url.searchParams.get("accesskey"), "b&c");
    return { content: Buffer.from("\ufeff" + lrc).toString("base64") };
  });
  assert.deepEqual(await kg.lyrics({ id: hash }), { lrc });
  assert.equal(requests.length, 2);
  mock(() => ({ candidates: [] }));
  assert.deepEqual(await kg.lyrics({ id: hash }), {});
});

// Auth is optional, isolated from general requests, and discarded on sign-out.
test("a saved player session is confined to the playback endpoint", async () => {
  const secrets = mockHost();
  const cookie = "KuGoo=KugooID=123&t=example&NickName=%u6797%u5149";
  assert.equal(await kg.account(), null);
  secrets.set("session", cookie);
  mock(() => new Response("", { status: 503 }));
  assert.deepEqual(await kg.account(), { id: "123", name: "林光" });
  const requests = mock(url => url.pathname === "/getSearchTip" ?
    { status: 1, data: [{ RecordDatas: [{ HintInfo: "甲" }, { HintInfo: "甲" }] }] } :
    { status: 1, url: audio });
  assert.deepEqual(await kg.suggest({ query: "甲" }), ["甲"]);
  const stream = await kg.stream({ id: hash });
  assert.equal(requests[0].init.headers.Cookie, undefined);
  assert.equal(requests[1].url.hostname, "gateway.kugou.com");
  assert.equal(requests[1].url.searchParams.get("token"), "example");
  assert.equal(requests[1].init.headers.Cookie, undefined);
  assert.equal(requests[1].init.redirect, "error");
  assert.equal(stream.headers, undefined);
  const pending = kg.stream({ id: hash });
  kg.signOut();
  await assert.rejects(pending, { code: "signIn" });
  assert.equal(await kg.account(), null);
  assert.equal(secrets.size, 0);
});

test("the native quality picker requests full tracks and reports the granted format", async () => {
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example");
  const requests = mock((url, init) => {
    if (url.hostname === "m.kugou.com") {
      assert.equal(init.headers.Cookie, undefined);
      return { extra: { highhash: hash } };
    }
    assert.equal(url.pathname, "/v5/url");
    assert.equal(init.headers["x-router"], "trackercdn.kugou.com");
    assert.equal(url.searchParams.get("IsFreePart"), "0");
    assert.equal(url.searchParams.get("hash"), hash.toLowerCase());
    const q = url.searchParams.get("quality");
    const flac = ["flac", "high"].includes(q);
    return { status: 1, data: [{
      hash: q === "high" ? hash : "B".repeat(32),
      url: ["http://sharefs.kugou.com/audio"], extName: flac ? "flac" : "mp3",
      fileSize: 20000000, timeLength: 200, bitRate: flac ? 0 : q === "320" ? 320000 : 128
    }] };
  });
  for (const quality of ["standard", "high", "lossless", "hires"]) {
    const result = await kg.stream({ id: hash, quality });
    assert.equal(result.quality, quality);
    assert.equal(result.url, "https://sharefs.kugou.com/audio");
    assert.equal(result.bitRate, { standard: 128000, high: 320000, lossless: 800000, hires: 800000 }[quality]);
    assert.equal(result.headers, undefined);
  }
  assert.deepEqual(requests.slice(0, 4).map(r => r.url.searchParams.get("quality")), ["128", "320", "flac", "high"]);
});

// Distinct mixes use their own files; a wrong hash must fall back to the original recording.
test("viper quality requires a playable, matching file and never substitutes another effect", async () => {
  mockHost().set("session", "KuGoo=KugooID=123&t=example");
  const variant = "C".repeat(32);
  let kind = "viper_clear", mismatch = false, denied = false;
  const calls = mock((url, init) => {
    if (url.pathname === "/v2/get_res_privilege/lite") {
      const body = JSON.parse(init.body);
      assert.equal(body.resource[0].hash, hash.toLowerCase());
      assert.equal(body.behavior, "play");
      assert.ok(body.qualities.includes(kind));
      return { status: 1, data: [{ hash, relate_goods: [
        { quality: kind, hash: variant, status: 1, privilege: denied ? 5 : 0, info: { filesize: 21000000 } }
      ] }] };
    }
    const level = url.searchParams.get("quality");
    assert.ok([kind, "high"].includes(level));
    return { status: 1, data: [{ url: audio, hash: mismatch ? hash : variant,
      bitdepth: level === "high" ? 24 : 16, fileSize: 21000000, extName: "flac" }] };
  });
  for (const quality of ["clear", "atmos"]) {
    kind = "viper_" + quality;
    assert.equal((await kg.stream({ id: hash, quality })).quality, quality);
    assert.equal(calls.at(-1).url.searchParams.get("quality"), kind);
  }
  mismatch = true;
  assert.equal((await kg.stream({ id: hash, quality: "atmos" })).quality, "hires");
  denied = true;
  const before = calls.length;
  assert.equal((await kg.stream({ id: hash, quality: "atmos" })).quality, "hires");
  assert.equal(calls.length - before, 2);
});

// Neither an old level nor a separate trial gives the account a normal VIP badge.
test("KuGou membership is read only from the active subscription", async () => {
  mockHost().set("session", "KuGoo=KugooID=123&t=example");
  let active = false;
  mock((url, init) => {
    assert.equal(url.hostname, "kugouvip.kugou.com");
    assert.equal(url.pathname, "/v1/get_union_vip");
    assert.equal(init.redirect, "error");
    assert.equal(url.searchParams.get("userid"), "123");
    return { status: 1, data: { is_vip: Number(active), svip_level: 6,
      su_vip_end_time: "2001-09-09 09:46:40", vip_end_time: "2033-03-03 13:20:00",
      busi_vip: [{ is_vip: 1 }] } };
  });
  const m = kg.cloudy.membership;
  assert.deepEqual(await m.memberships({}), []);
  active = true;
  assert.deepEqual(await m.memberships({}), [{ name: "酷狗 VIP", level: 0, expires: Date.UTC(2033, 2, 3, 5, 20) }]);
  kg.signOut();
  await assert.rejects(m.memberships({}), { code: "signIn" });
});

test("a refused or downgraded quality never claims Hi-Res or plays a preview", async () => {
  mockHost().set("session", "KuGoo=KugooID=123&t=example");
  const requests = mock(url => {
    const level = url.searchParams.get("quality");
    if (level === "high") return { status: 1, url: audio, is_free_part: 1 };
    if (level === "flac") return { status: 1, url: audio, bitRate: 128 };
    if (level === "320") return { status: 1, url: audio, bitRate: 320 };
    assert.fail("a full 320k stream is already available");
  });
  assert.equal((await kg.stream({ id: hash, quality: "hires" })).quality, "high");
  assert.equal(requests.length, 3);
  mock(url => url.hostname==="m.kugou.com" ? { extra: { highhash: "b".repeat(32) } } :
    { status: 1, url: audio, extName: "flac", hash });
  assert.equal((await kg.stream({ id: hash, quality: "hires" })).quality, "lossless");
});

// Some get_my_info replies omit the ID. An explicit mismatch must still be rejected.
test("own profile keeps a real zero count, signature and session boundaries", async () => {
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example&NickName=Old");
  const info = { follows: 0, fans: 11, descri: "  今天听歌  " };
  const requests = mock(() => ({ status: 1, data: info }));
  await assert.rejects(kg.ownProfile({ user: "124" }), { code: "unsupported" });
  assert.equal(requests.length, 0);
  const read = () => kg.ownProfile({ user: "123" });
  assert.deepEqual(await read(), { id: "123", follows: 0, followers: 11, signature: "今天听歌" });
  info.userid = 124;
  await assert.rejects(read(), { code: "unavailable" });
  info.userid = 123;
  delete info.fans;
  await assert.rejects(read(), { code: "unavailable" });
  info.fans = 11;
  const pending = read();
  kg.signOut();
  await assert.rejects(pending, { code: "signIn" });
});

// An existing KuGoo cookie should restore the user's avatar without another QR.
test("legacy sessions fetch their own profile once and keep credentials out of the account", async () => {
  const secrets = mockHost();
  const cookie = "KuGoo=KugooID=123&t=example&NickName=Old";
  secrets.set("session", cookie);
  const signal = new AbortController().signal;
  const requests = mock(() => ({ status: 1, data: {
    userid: 123, nickname: "林光", pic: "//c1.kgimg.com/head/%7Bsize%7D/face.jpg"
  } }));
  const user = await kg.account({ signal });
  assert.deepEqual(user, { id: "123", name: "林光", imageUrl: "https://c1.kgimg.com/head/{size}/face.jpg" });
  assert.deepEqual(await kg.account(), user);
  assert.equal(requests.length, 1);
  const { url, init } = requests[0];
  assert.equal(url.hostname, "gateway.kugou.com");
  assert.equal(url.pathname, "/v3/get_my_info");
  assert.equal(init.signal, signal);
  assert.equal(init.redirect, "error");
  assert.equal(init.headers["x-router"], "usercenter.kugou.com");
  assert.equal(init.headers.Cookie, undefined);
  assert.equal(JSON.parse(init.body).userid, 123);
  assert.match(JSON.parse(init.body).p, /^[0-9A-F]{256}$/);
  assert.equal(secrets.get("session"), cookie);
  kg.signOut();
  assert.equal(await kg.account(), null);
});

// A cloud slot can coincide with a public specialid. Only the signed-in
// listener may open that slot. Saved albums aren't playlist entries.
test("cloud lists identify liked, own and saved cards and resolve the right tracks", async () => {
  const secrets = mockHost();
  const signal = new AbortController().signal;
  const requests = mock((url, init) => {
    assert.equal(url.hostname, "gateway.kugou.com");
    assert.equal(init.signal, signal);
    assert.equal(init.redirect, "error");
    assert.ok(url.searchParams.get("signature"));
    if (url.pathname === "/pubsongs/v2/get_other_list_file_nofilt") {
      assert.equal(url.searchParams.get("global_collection_id"), "collection_3_456_3_0");
      assert.equal(url.searchParams.has("token"), false);
      assert.equal(init.headers.Cookie, undefined);
      return { status: 1, data: { songs: [{ hash, name: "乐队 - 收藏歌曲" }] } };
    }
    const body = JSON.parse(init.body);
    assert.equal(init.method, "POST");
    assert.equal(init.headers["x-router"], "cloudlist.service.kugou.com");
    assert.equal(body.token, "example");
    assert.equal(body.userid, "123");
    if (url.pathname === "/v7/get_all_list") return { status: 1, data: { info: [
      { listid: 1, name: "默认收藏", is_def: 1, count: 0 },
      { listid: 2, name: "我喜欢", is_def: 2, count: 2, pic: "", cover: "//imge.kugou.com/{size}/test.jpg" },
      { listid: 3, name: "自建", list_create_userid: "123", is_pri: 1, count: 3 },
      { listid: 4, name: "收藏", type: 1, list_create_userid: "456", list_create_gid: "collection_3_456_3_0" },
      { listid: 5, name: "专辑", source: 2 }
    ] } };
    assert.equal(url.pathname, "/v4/get_list_all_file_v3");
    if (body.listid === 1) return { status: 1, data: { songs: [] } };
    assert.equal(body.listid, 3);
    return { status: 1, data: { songs: [
      { hash: "B".repeat(32), name: "乐队 - 第二首.mp3", sort: 20, duration: 242 },
      { hash: "0".repeat(32), name: "无效文件", sort: 21 },
      { sort: 10, base: { audio_name: "第一首", author_name: "歌手" },
        audio_info: { hash_128: hash.toLowerCase(), duration: 195300 },
        album_info: { album_id: 66, name: "专辑", sizable_cover: "http://imge.kugou.com/stdmusic/{size}/cover.jpg" } }
    ] } };
  });
  assert.deepEqual(await kg.playlists(), []);
  assert.equal(requests.length, 0);
  secrets.set("session", "KuGoo=KugooID=123&t=example&NickName=Test");
  const cards = await kg.playlists({ signal });
  assert.deepEqual(cards.map(c => c.name), ["默认收藏", "我喜欢", "自建", "收藏"]);
  assert.deepEqual(cards.map(c => c.mine), [true, true, true, false]);
  assert.deepEqual(cards.filter(c => c.fixed).map(c => c.name), ["我喜欢"]);
  assert.equal(cards[1].imageUrl, "https://imge.kugou.com/{size}/test.jpg");
  assert.equal(cards[3].saved, true);
  assert.notEqual(cards[2].id, "3");
  const own = await kg.playlist({ id: cards[2].id, signal });
  assert.equal(own.mine, true);
  assert.deepEqual(own.tracks.map(t => t.name), ["第一首", "第二首"]);
  assert.deepEqual(own.tracks.map(t => t.duration), [195300, 242000]);
  assert.equal(own.tracks[0].id, hash);
  assert.equal(own.tracks[0].album.id, "66");
  assert.equal(own.tracks[0].artists[0].name, "歌手");
  assert.equal(own.imageUrl, "https://imge.kugou.com/stdmusic/{size}/cover.jpg");
  const saved = await kg.playlist({ id: cards[3].id, signal });
  assert.equal(saved.tracks[0].name, "收藏歌曲");
  const empty = await kg.playlist({ id: cards[0].id, signal });
  assert.deepEqual(empty.tracks, []);
  kg.signOut();
  secrets.set("session", "KuGoo=KugooID=456&t=other");
  await assert.rejects(kg.playlist({ id: cards[2].id }), { code: "signIn" });
  assert.equal(requests.length, 4);
});

test("saved tracks keep unavailable file slots and prefer valid playback hashes", async () => {
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example");
  const requests = mock(url => {
    if (url.pathname === "/v7/get_all_list") return { status: 1, data: { info: [
      { listid: 7, type: 1, list_create_gid: "collection_3_456_7_0", count: 3 }
    ] } };
    return { status: 1, data: { songs: [
      { hash, name: "首曲" }, { fileid: 42 },
      { name: "末曲", hash: "0".repeat(32), audio_info: { hash_128: "b".repeat(32) } }
    ] } };
  });
  const [card] = await kg.playlists();
  const pl = await kg.playlist({ id: card.id });
  assert.equal(pl.trackCount, 3);
  const [first, missing, last] = pl.tracks;
  assert.equal(first.id, hash);
  assert.equal(last.id, "B".repeat(32));
  assert.equal(missing.id, card.id + ":file:42");
  assert.equal(missing.name, "歌曲暂不可用");
  assert.equal(missing.unavailable, true);
  assert.equal(missing.downloadable, false);
  assert.equal(missing.url, undefined);
  await assert.rejects(kg.stream({ id: missing.id }), { code: "unavailable" });
  assert.equal(requests.length, 2);
});

// Fetch all cloud pages before sorting. A card also opens on a fresh launch.
test("library and private track pagination survive a profile reload", async () => {
  const secrets = mockHost();
  const cookie = "KuGoo=KugooID=123&t=example";
  secrets.set("session", cookie);
  const requests = mock((url, init) => {
    const { page, pagesize } = JSON.parse(init.body);
    if (url.pathname === "/v7/get_all_list") {
      const info = Array.from({ length: page === 1 ? pagesize : 1 }, (_, i) => ({
        listid: i + 1 + (page - 1) * pagesize, name: "歌单" + page, count: 301
      }));
      return { status: 1, data: { info, total: pagesize + 1 } };
    }
    const songs = Array.from({ length: page === 1 ? pagesize : 1 }, (_, i) =>
      ({ hash, filename: "第" + page + "页", sort: 2 - page + i }));
    return { status: 1, data: { songs, count: pagesize + 1 } };
  });
  const cards = await kg.playlists();
  assert.equal(cards.at(-1).name, "歌单2");
  kg.signOut();
  secrets.set("session", cookie);
  const detail = await kg.playlist({ id: cards.at(-1).id });
  assert.equal(detail.tracks.length, 301);
  assert.equal(detail.tracks[0].name, "第2页");
  assert.equal(requests.length, 6);
});

// No failed or stale account fetch may expose a ticket or repopulate the library.
test("cloud failures are sanitized and obsolete account replies are dropped", async () => {
  const secrets = mockHost();
  secrets.set("session", "KuGoo=KugooID=123&t=example");
  mock(url => { throw new Error(url.href); });
  await assert.rejects(kg.playlists(), e => e.code === "unavailable" && !e.message.includes("example"));
  mock(() => ({ status: 1, data: { userid: 123, pic: "https://external.example/face.png", info: [] } }));
  assert.deepEqual(await kg.account(), { id: "123", name: "酷狗用户 123" });
  const pending = kg.playlists(), profile = kg.account();
  kg.signOut();
  await Promise.all([
    assert.rejects(pending, { code: "signIn" }),
    assert.rejects(profile, { code: "signIn" })
  ]);
});

function simulateScan(t, results) {
  const secrets = mockHost(), prompts = [];
  host.signInPrompt = prompt => prompts.push(prompt);
  const schedule = globalThis.setTimeout;
  t.mock.method(globalThis, "setTimeout", (fn, ms) => schedule(fn, ms === 2000 ? 0 : ms));
  const requests = mock((url, init) => {
    assert.equal(url.hostname, "login-user.kugou.com");
    assert.equal(init.redirect, "error");
    assert.equal(init.headers?.Cookie, undefined);
    assert.equal(secrets.size, 0);
    assert.ok(url.searchParams.get("signature"));
    if (url.pathname === "/v2/qrcode") return { status: 1, data: { qrcode: "demo&qr" } };
    assert.equal(url.pathname, "/v2/get_userinfo_qrcode");
    assert.equal(url.searchParams.get("qrcode"), "demo&qr");
    assert.ok(results.length);
    return { status: 1, data: results.shift() };
  });
  return { secrets, prompts, requests };
}

test("native QR waits for phone confirmation and remembers only the approved account", async t => {
  const { secrets, prompts, requests } = simulateScan(t, [
    { status: 1 }, { status: 2 }, { status: 2 },
    { status: 4, userid: 173, nickname: "林光 & +", token: "example", pic: "http://c1.kgimg.com/face.png" }
  ]);
  const user = await kg.signIn();
  assert.deepEqual(user, { id: "173", name: "林光 & +", imageUrl: "https://c1.kgimg.com/face.png" });
  assert.deepEqual(await kg.account(), user);
  assert.equal(requests.length, 5);
  assert.equal(prompts.length, 2);
  assert.equal(prompts[0].qr, "https://h5.kugou.com/apps/loginQRCode/html/index.html?qrcode=demo%26qr");
  assert.deepEqual(prompts[1], { scanned: true });
  assert.equal(secrets.size, 1);
  assert.ok(!secrets.get("session").includes("demo"));
  kg.signOut();
  assert.equal(await kg.account(), null);
});

test("expiration, refusal and incomplete confirmations cannot create a session", async t => {
  const { secrets } = simulateScan(t, [
    { status: 0 }, { status: 3 }, { status: 4, userid: 123 }, { status: 4, token: "example" },
    { status: 4, userid: 123, token: "a;bad" }
  ]);
  await assert.rejects(kg.signIn(), /已过期/);
  for (let i = 0; i < 4; i++) await assert.rejects(kg.signIn(), { code: "signIn" });
  assert.equal(secrets.size, 0);
});

// Closing the dialog or switching sources must also discard pending replies.
test("sign-in cancellation and sign-out invalidate late replies", async t => {
  const { secrets, requests } = simulateScan(t, []);
  const controller = new AbortController();
  const first = kg.signIn({ signal: controller.signal });
  controller.abort();
  await assert.rejects(first, { code: "signIn" });
  const second = kg.signIn({});
  kg.signOut();
  await assert.rejects(second, { code: "signIn" });
  host.signInPrompt = () => kg.signOut();
  await assert.rejects(kg.signIn(), { code: "signIn" });
  assert.equal(requests.length, 3);
  assert.equal(secrets.size, 0);
});
