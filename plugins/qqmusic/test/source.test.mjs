import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

// Import the unbundled plugin as ESM even when the project's package is CommonJS.
const source = await readFile(new URL("../index.js", import.meta.url), "base64");
let run = 0;

// A header alone is enough to check that the plugin sends the original
// image bytes to Cloudy. No real QR, user account or network is involved.
const image = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]);
const authCode = "AB".repeat(16);
function mockScan(scan, url, options) {
  const { pathname } = url;
  if (pathname.endsWith("/ptqrshow")) {
    scan.polls = 0;
    return new Response(image, { headers: {
      "content-type": "image/png",
      "set-cookie": "qrsig=private123; Domain=.ptlogin2.qq.com; Path=/",
    } });
  }
  if (pathname.endsWith("/ptqrlogin")) {
    const status = scan.statuses?.[scan.polls++] ?? "0";
    const callback = scan.callback ?? "https://ssl.ptlogin2.graph.qq.com/check_sig?test=1";
    return new Response("ptuiCB('" + status + "','0','" + (status === "0" ? callback : "") + "','0','ok','demo');");
  }
  if (pathname === "/check_sig") {
    const headers = new Headers({ location: scan.jump ?? "https://graph.qq.com/oauth2.0/login_jump" });
    for (const pair of ["p_uin=o00012", "p_skey=privateKey", "pt_oauth_token=privateToken", "other=private"]) {
      headers.append("set-cookie", pair + "; Domain=.graph.qq.com; Path=/");
    }
    return new Response(null, { status: 302, headers });
  }
  if (pathname === "/oauth2.0/login_jump") return new Response(null);
  if (pathname === "/oauth2.0/authorize") {
    const state = scan.state ?? new URLSearchParams(options.body).get("state");
    const location = "https://y.qq.com/portal/wx_redirect.html?" + new URLSearchParams({ code: authCode, state });
    return new Response(null, { status: 302, headers: { location } });
  }
}

async function setup(t, handler, scan = {}) {
  const saved = new Map();
  const prompts = [], calls = [];
  const original = { host: globalThis.host, fetch: globalThis.fetch };
  t.after(() => Object.assign(globalThis, original));
  const schedule = globalThis.setTimeout;
  t.mock.method(globalThis, "setTimeout", (fn, ms, ...args) => schedule(fn, ms === 2000 ? 0 : ms, ...args));
  globalThis.host = {
    secrets: {
      get: key => saved.get(key),
      set: (key, value) => saved.set(key, value),
      remove: key => saved.delete(key),
    },
    signInPrompt(prompt) { prompts.push({ ...prompt }); },
  };
  globalThis.fetch = async (url, options = {}) => {
    const target = new URL(url);
    calls.push(target);
    const reply = mockScan(scan, target, options);
    if (reply) {
      assert.equal(options.redirect, "manual");
      return reply;
    }
    const payload = options.body?.startsWith("{") ? JSON.parse(options.body) : {};
    if (payload.req?.method === "QQLogin") {
      assert.equal(target.origin, "https://u.y.qq.com");
      assert.equal(payload.req.param.code, authCode);
      assert.ok(!JSON.stringify(options).includes("private"));
      const data = { musicid: 12, musickey: "secret", loginType: 2 };
      return Response.json({ code: 0, req: { code: 0, data } });
    }
    const { module, method, param } = payload.req_0 || {};
    const answer = await handler({ url, options, module, method, param, comm: payload.comm });
    if (answer instanceof Response) return answer;
    return Response.json(method ? { code: 0, req_0: { code: 0, data: answer } } : answer);
  };
  const plugin = await import("data:text/javascript;base64," + source + "#" + ++run);
  return { plugin, saved, prompts, calls };
}

const song = { mid: "s01", id: 11, name: "A &amp; B", interval: 123, file: { media_mid: "a02" } };
const detail = { track_info: song };
const sip = ["http://aqqmusic.tc.qq.com/"];
const keyResult = row => ({ sip, midurlinfo: [{ songmid: "s01", ...row }] });
const profile = { info: { nick: "测试用户" } };

// A matching encrypted ID alone does not prove this is the signed-in listener.
test("own profile verifies the login and distinguishes no followers from missing counts", async t => {
  const base = { IsHost: 1, EncryptedUin: "mine" };
  const info = { BaseInfo: base, FollowNum: { Num: 12 }, FansNum: { Num: 0 } };
  const { plugin, saved, calls } = await setup(t, ({ method, param, comm }) => {
    assert.equal(method, "GetHomepageHeader");
    assert.equal(comm.uin, "12");
    assert.equal(param.uin, "mine");
    assert.equal(param.IsQueryTabDetail, 0);
    return { Status: 0, Info: info };
  });
  saved.set("qqmusic.session", JSON.stringify({ id: "12", key: "test", type: "1", encryptUin: "mine" }));
  await assert.rejects(plugin.ownProfile({ user: "13" }), { code: "unsupported" });
  assert.equal(calls.length, 0);
  const read = () => plugin.ownProfile({ user: "12" });
  assert.deepEqual(await read(), { id: "12", follows: 12, followers: 0 });
  base.IsHost = 0;
  await assert.rejects(read(), { code: "unavailable" });
  base.IsHost = 1;
  base.EncryptedUin = "other";
  await assert.rejects(read(), { code: "unavailable" });
  base.EncryptedUin = "mine";
  delete info.FansNum;
  await assert.rejects(read(), { code: "unavailable" });
});

// Reading counts or another page with the same numeric ID cannot reset a comment cursor.
test("album and playlist discussions are separate from each other and the song", async t => {
  const { plugin, saved } = await setup(t, ({ method, param }) => {
    if (method === "get_song_detail_yqq") return detail;
    assert.equal(method, "GetNewCommentList");
    assert.equal(param.BizId, "11");
    if (param.PageNum) assert.equal(param.LastCommentSeqNo, "next-" + param.BizType);
    const text = String(param.BizType) + "/" + param.PageNum;
    return { CommentList: { Total: 2, HasMore: Number(!param.PageNum),
      Comments: [{ CmId: "id" + text, Content: text, SeqNo: "next-" + param.BizType }] } };
  });
  saved.set("qqmusic.session", JSON.stringify({ id: "12", key: "test", type: "1" }));
  const th = plugin.cloudy.threads;
  const songPage = await th.comments({ thread: song.mid });
  assert.equal(songPage.comments[0].text, "1/0");
  assert.ok(!songPage.readOnly);
  assert.equal((await th.comments({ thread: "album:11" })).comments[0].text, "2/0");
  const list = await th.comments({ thread: "playlist:11" });
  assert.equal(list.comments[0].text, "3/0");
  assert.ok(!list.readOnly);
  assert.equal((await th.counts({ thread: "album:11" })).comments, 2);
  assert.equal((await th.comments({ thread: "album:11", offset: 1 })).comments[0].text, "2/1");
  assert.equal((await th.comments({ thread: "playlist:11", offset: 1 })).comments[0].text, "3/1");
  await assert.rejects(th.post({ thread: "album:12", text: "未读页面" }), { code: "unavailable" });
  await assert.rejects(th.like({ thread: "album:11", id: list.comments[0].id, on: true }), { code: "refused" });
});

// The same numeric ID can name a record and a playlist, with different discussion domains.
test("authenticated QQ page comments, likes and deletes stay within the active thread", async t => {
  const writes = [];
  const { plugin } = await setup(t, ({ method, module, param, options }) => {
    if (method === "GetLoginUserInfo") return { info: { nick: "测试用户", encryptUin: "myid" } };
    assert.ok(options.headers.Cookie);
    if (method === "GetNewCommentList") return { CommentList: { Comments: [
      { CmId: "own_" + param.BizType, IsSelf: 1, IsPraised: 1, EncryptUin: "myid" },
      { CmId: "other_" + param.BizType, Nick: "测试用户" },
      { CmId: "mixed_" + param.BizType, IsSelf: 1, EncryptUin: "other" },
    ] } };
    if (!method) {
      writes.push(new URLSearchParams(options.body).get("commentid"));
      return { code: 0, subcode: 0 };
    }
    assert.equal(module, "music.globalComment.CommentWriteServer");
    writes.push(param);
    if (method === "AddComment") return { SubCode: 0, AddedCmId: "new_" + param.BizType };
    assert.equal(method, "DelComment");
    return { SubCode: param.CommentId === "own_3" ? 1 : 0 };
  });
  await plugin.signIn();
  const api = plugin.cloudy.threads;
  for (const [thread, type] of [["album:11", 2], ["playlist:11", 3]]) {
    const page = await api.comments({ thread });
    assert.deepEqual(page.comments.map(c => c.authorId), ["12", undefined, undefined]);
    assert.equal(page.comments[0].liked, true);
    const result = await api.post({ thread, text: "  测试 " });
    assert.equal(result.authorId, "12");
    assert.deepEqual(writes.at(-1), { BizType: type, BizId: "11", Content: "测试" });
    await api.like({ thread, id: result.id, on: true });
    assert.equal(writes.at(-1), result.id);
    const before = writes.length;
    for (const id of ["mixed_" + type, "other_" + type, "absent"]) {
      await assert.rejects(api.delete({ thread, id }), { code: "refused" });
    }
    assert.equal(writes.length, before);
    await api.delete({ thread, id: result.id });
    assert.deepEqual(writes.at(-1), { CommentId: result.id });
    await assert.rejects(api.delete({ thread, id: result.id }), { code: "refused" });
  }
  await assert.rejects(api.delete({ thread: "album:11", id: "own_3" }), { code: "refused" });
  await assert.rejects(api.delete({ thread: "playlist:11", id: "own_3" }), { code: "refused" });
  assert.equal(writes.length, 7);
  plugin.signOut();
  await assert.rejects(api.delete({ thread: "album:11", id: "own_2" }), { code: "signIn" });
});

// Expired levels are not active plans, and the higher badge takes precedence.
test("QQ membership reads current flags and parses expiry in local time", async t => {
  let vip = { identity: { vip: 0, level: 6 } };
  const { plugin, saved } = await setup(t, ({ method }) => {
    assert.equal(method, "vip_login_base");
    return vip;
  });
  saved.set("qqmusic.session", JSON.stringify({ id: "12", key: "test", type: "1" }));
  const m = plugin.cloudy.membership;
  assert.deepEqual(await m.memberships({}), []);
  vip.identity = { ...vip.identity, vip: 1, HugeVip: 1, HugeVipEnd: "2032-02-01 08:15:30" };
  assert.deepEqual(await m.memberships({}), [{ name: "豪华绿钻", level: 6, expires: Date.UTC(2032, 1, 1, 0, 15, 30) }]);
  vip.svip = 1;
  assert.deepEqual(await m.memberships({}), [{ name: "超级会员", level: 6, expires: 0 }]);
});

// Category cards open by dissid, while suggestions must carry the matching MID.
test("discovery uses public tags and the right suggestion IDs", async t => {
  const { plugin, calls } = await setup(t, ({ url: raw, options }) => {
    const url = new URL(raw);
    assert.equal(options.headers.Cookie, undefined);
    if (url.pathname.endsWith("smartbox_new.fcg")) return { code: 0, data: {
      singer: { itemlist: [{ name: "甲", mid: "ar12", id: 22 }, { name: "缺编号" }] },
      song: { itemlist: [{ mid: "s01", name: "A &amp; B", singer: "甲" }] },
      album: { itemlist: [{ mid: "al34", name: "专辑", singer: "乙" }] }
    } };
    assert.equal(url.searchParams.get("categoryId"), "8");
    assert.equal(url.searchParams.get("ein"), "1");
    const card = { dissid: "42", dissname: "R&amp;B", imgurl: "https://y.gtimg.cn/cover.jpg" };
    return { code: 0, data: { list: [card, card, { ...card, dissid: "x" }] } };
  });
  const d = plugin.cloudy.discover;
  assert.deepEqual(await d.recommended({}), []);
  const rows = await d.category({ category: "R&B/Soul", limit: 2 });
  assert.deepEqual(rows.map(r => [r.id, r.name]), [["42", "R&B"]]);
  await assert.rejects(d.category({ category: "__proto__" }), { code: "unsupported" });
  const hints = await d.suggestions({ query: "甲" });
  assert.deepEqual(hints.artists, [{ id: "ar12", name: "甲" }]);
  assert.equal(hints.tracks[0].name, "A & B");
  assert.equal(hints.albums[0].id, "al34");
  assert.equal(calls.length, 2);
});

// Wiki pages may only expose the recording requested and human-readable credits.
test("song facts, tags and artist intros stay bound to QQ MIDs", async t => {
  const field = value => ({ content: [{ value }, { value }] });
  const { plugin } = await setup(t, ({ method }) => {
    if (method === "get_singer_detail_info") return {
      singer_info: { mid: "ar12", other_name: "A" }, singer_brief: "艺人 &amp; 乐队",
    };
    if (method === "SongProducer") return Response.json({ code: 0 });
    assert.equal(method, "get_song_detail_yqq");
    return {
      track_info: { ...song, bpm: 92, time_public: "2020-01-02",
        singer: [{ mid: "ar12", name: "甲" }], album: { mid: "al34", name: "专辑" } },
      info: { genre: field("民谣"), lan: field("国语"), lyricist: field("乙"), intro: field("介绍") },
    };
  });
  const info = plugin.cloudy.songInfo;
  const wiki = await info.wiki({ id: song.mid });
  assert.equal(wiki.album.id, "al34");
  assert.equal(wiki.credits[0].people[0].id, "ar12");
  assert.deepEqual(wiki.credits[1].people, [{ name: "乙" }]);
  assert.deepEqual(wiki.features, { bpm: 92, genres: ["民谣"], languages: ["国语"] });
  assert.deepEqual((await info.tags({ id: song.mid })).genres, ["民谣"]);
  assert.equal((await info.artistIntro({ id: "ar12" })).brief, "艺人 & 乐队");
  await assert.rejects(info.wiki({ id: "other" }), { code: "unavailable" });
  await assert.rejects(info.artistIntro({ id: "ar13" }), { code: "unavailable" });
});

// Only the matching recording's count and public relationships belong in the wiki.
test("QQ credits, versions, recommendations and red hearts keep their identities", async t => {
  let countId = 11, requests = 0, sent;
  const { plugin } = await setup(t, ({ method, param, options }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_song_detail_yqq") return detail;
    if (method === "GetSongFansNumberById") {
      assert.deepEqual(param.v_songId, [11]);
      return { m_numbers: { [countId]: 240000 }, m_show: { [countId]: "24w+" } };
    }
    assert.equal(method, "SongProducer");
    requests++;
    sent = options;
    const alt = { ...song, mid: "ver" };
    const ok = data => ({ code: 0, data });
    return Response.json({ code: 0,
      req_0: ok({ Lst: [{ Title: "作曲", Producers: [{ Name: "甲" }, { Name: "甲", SingerMid: "p01" }] }] }),
      req_1: ok({ versionList: [song, alt] }),
      req_2: ok({ vecSong: [{ track: alt }, { track: { ...song, mid: "other" } }] }),
      req_3: ok({ vecPlaylist: [{ tid: 22, title: "A &amp; B" }, { tid: 0, title: "invalid" }] }),
      req_4: ok({ labels: [{ tagType: 1, tagTxt: "#Pop" }, { tagType: 23, tagTxt: "#comment" }] }),
    });
  });
  await plugin.signIn();
  const { wiki, redCount } = plugin.cloudy.songInfo;
  const info = await wiki({ id: song.mid });
  assert.equal(requests, 1);
  assert.equal(new Headers(sent.headers).has("cookie"), false);
  assert.equal(JSON.parse(sent.body).req_3.param.songid, 11);
  assert.equal(JSON.stringify(sent).includes("secret"), false);
  assert.deepEqual(info.credits, [{ role: "作曲", people: [{ name: "甲", id: "p01" }] }]);
  assert.deepEqual(info.versions.map(t => t.id), ["ver"]);
  assert.deepEqual(info.similar.map(t => t.id), ["other"]);
  assert.deepEqual(info.playlists.map(p => [p.id, p.name]), [["22", "A & B"]]);
  assert.deepEqual(info.facts.map(f => f.values), [["Pop"]]);
  assert.deepEqual(await redCount({ id: song.mid }), { count: 240000, description: "24万+" });
  countId = 12;
  assert.equal(await redCount({ id: song.mid }), null);
});

// Mock the entire directory and verify the full sequence, including special song types.
test("QQ moves songs with their type and only accepts a confirmed full order", async t => {
  const types = [1, 5, 113, 8];
  let list = types.map((type, i) => ({ ...song, mid: "s0" + (i + 1), id: 11 + i, type }));
  const writes = [];
  const { plugin } = await setup(t, ({ module, method, param }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: [{ tid: 13, dirId: 3, uin: 12, songNum: 4 }] };
    if (method === "uniform_get_Dissinfo") return { dirinfo: { id: 13 }, songlist: list, total_song_num: list.length };
    assert.equal(method, "SeqSonglist");
    assert.equal(module, "music.musicasset.PlaylistDetailWrite");
    writes.push(param);
    if (writes.length === 1) list = param.v_songPair.map(p => list.find(t => t.id === p.songId));
    return { retCode: 0 };
  });
  await plugin.signIn();
  const move = (ids, before) => plugin.cloudy.library.moveTracks({ playlist: "13", ids, before });
  assert.equal((await plugin.playlist({ id: "13" })).reorderable, true);
  assert.deepEqual(await move(["s02"], "s04"), ["s01", "s03", "s02", "s04"]);
  assert.deepEqual(writes, [{ dirId: 3, tid: 13, v_songPair: [
    { songId: 11, songType: 0 }, { songId: 13, songType: 113 },
    { songId: 12, songType: 5 }, { songId: 14, songType: 1 },
  ] }]);
  await move(["s02"], "s04");
  assert.equal(writes.length, 1);
  await assert.rejects(move(["s01", "s03"]), { code: "unavailable" });
  assert.equal(writes.length, 2);
});

// A partial or ambiguous order sent to SeqSonglist could move unrelated tracks too.
test("QQ refuses stale, ambiguous, foreign and protected playlist moves", async t => {
  const row = { tid: 13, dirId: 3, uin: 12, songNum: 2 };
  const other = { ...song, mid: "s02", id: 12 };
  let writes = 0, total = 2;
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: [row] };
    if (method === "uniform_get_Dissinfo") return { dirinfo: { id: 13 },
      songlist: param.song_begin ? [] : [song, other], total_song_num: total };
    writes++;
    throw new Error("unexpected write");
  });
  await plugin.signIn();
  const move = (ids = ["s02"], before = "s01") => plugin.cloudy.library.moveTracks({ playlist: "13", ids, before });
  await assert.rejects(move(["s02", "s02"]));
  await assert.rejects(move(["s02"], "missing"));
  await assert.rejects(move(["s02"], "s02"));
  await assert.rejects(move(["missing"]));
  for (const invalid of [{ dirId: 201 }, { uin: 123 }, { songNum: 3 }]) {
    const old = { ...row };
    Object.assign(row, invalid);
    await assert.rejects(move());
    Object.assign(row, old);
  }
  total = 3;
  assert.equal((await plugin.playlist({ id: "13" })).reorderable, false);
  await assert.rejects(move());
  total = 2;
  other.id = 11;
  await assert.rejects(move());
  other.id = 12;
  other.mid = song.mid;
  assert.equal((await plugin.playlist({ id: "13" })).reorderable, false);
  await assert.rejects(move());
  assert.equal(writes, 0);
});

// The newest tab uses release order and advances the source's offset.
test("library paginates releases and rejects another artist's page", async t => {
  const { plugin } = await setup(t, ({ method, param, options }) => {
    assert.equal(options.headers.Cookie, undefined);
    if (method === "get_singer_detail_info") {
      assert.equal(param.sort, 2);
      assert.equal(param.sin, 50);
      return { singer_info: { mid: "singer1" }, total_song: 52, songlist: [song] };
    }
    if (method === "GetAlbumList") {
      assert.equal(param.begin, 30);
      return { singerMid: "singer1", total: 31, albumList: [{ albumMid: "a1", albumName: "Album", singerName: "Artist" }] };
    }
    assert.equal(method, "get_song_detail_yqq");
    return detail;
  });
  const lib = plugin.cloudy.library;
  const songs = await lib.artistSongs({ id: "singer1", limit: 100, offset: 50 });
  assert.equal(songs.tracks[0].id, song.mid);
  assert.equal(songs.more, true);
  const albums = await lib.artistAlbums({ id: "singer1", offset: 30 });
  assert.equal(albums.more, false);
  assert.equal(albums.albums[0].artists[0].id, "singer1");
  await assert.rejects(lib.artistAlbums({ id: "singer2", offset: 30 }), { code: "unavailable" });
  await assert.rejects(lib.artistSongs({ id: "singer2", offset: 50 }), { code: "unavailable" });
  const tracks = await lib.details({ ids: [song.mid] });
  assert.equal(tracks[0].name, "A & B");
  await assert.rejects(lib.userPlaylists({ user: "12" }), { code: "signIn" });
});

// Playlist IDs can collide with chart IDs, but opening a card must keep the right catalog.
test("public feeds keep QQ playlist and chart IDs distinct across detail pages", async t => {
  const signal = new AbortController().signal;
  const chart = { topId: 42, title: "热歌榜", recType: 10005, totalNum: 2, headPicUrl: "http://y.gtimg.cn/a" };
  const list = { tid: 42, title: "A &amp; B", cover: { default_url: "https://qpic.y.qq.com/b" } };
  let period = "2026-12-18";
  const { plugin } = await setup(t, ({ method, param, options, comm }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "uniform_get_Dissinfo") {
      assert.equal(param.disstid, list.tid);
      return { dirinfo: { id: list.tid, title: list.title }, songlist: [song], total_song_num: 1 };
    }
    assert.equal(options.signal, signal);
    assert.equal(options.headers.Cookie, undefined);
    assert.equal(comm.uin, "0");
    if (method === "GetRecommendFeed") {
      return { List: [{}, { Playlist: { basic: list } }, { Playlist: { basic: { ...list, tid: "9007199254740993" } } }] };
    }
    if (method === "GetAll") return { group: [{ toplist: [chart, { ...chart, recType: 0 }] }] };
    assert.equal(method, "GetDetail");
    assert.equal(param.topid, chart.topId);
    assert.equal(param.period, param.offset ? "2026-12-18" : "");
    return {
      data: { ...chart, period: param.offset ? period : "2026-12-18" },
      songInfoList: [{ ...song, mid: "chartSong" + param.offset }],
    };
  });
  const { sections } = await plugin.home({ signal });
  assert.deepEqual(sections.map(s => s.playlists.map(p => p.id)), [["42"]]);
  const featured = sections[0].playlists[0];
  const ranking = (await plugin.browse({ page: "charts", signal })).sections[0].playlists[0];
  assert.equal(ranking.id, "chart:42");
  assert.equal(featured.name, "A & B");
  assert.equal(featured.imageUrl, list.cover.default_url);
  assert.equal(ranking.imageUrl, "https://y.gtimg.cn/a");
  assert.equal((await plugin.playlist({ id: featured.id })).tracks[0].id, song.mid);
  const result = await plugin.playlist({ id: ranking.id, signal });
  assert.equal(result.id, ranking.id);
  assert.deepEqual(result.tracks.map(t => t.id), ["chartSong0", "chartSong1"]);
  period = "2026-12-19";
  await assert.rejects(plugin.playlist({ id: ranking.id, signal }), { code: "unavailable" });
  await assert.rejects(plugin.playlist({ id: "chart:-1", signal }), { code: "unavailable" });
});

// A failed personalized feed still leaves public picks. Losing both allows a retry.
test("home recovers partial results and surfaces a failed page", async t => {
  let down = false;
  const { plugin } = await setup(t, ({ method }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (down || method === "get_recommend_feed") return new Response(null, { status: 429 });
    return { List: [{ Playlist: { basic: { tid: 42, title: "歌单" } } }] };
  });
  await plugin.signIn();
  const result = await plugin.home();
  assert.deepEqual(result.sections.map(s => s.playlists.map(p => p.id)), [["42"]]);
  down = true;
  await assert.rejects(plugin.home(), { code: "rateLimited" });
});

// QQ sends both numeric identifiers and MIDs. Only MIDs round-trip through playback.
test("search maps MIDs, milliseconds, anonymous restrictions and the actual page offset", async t => {
  const controller = new AbortController();
  const { plugin } = await setup(t, ({ method, param, options }) => {
    assert.equal(method, "DoSearchForQQMusicDesktop");
    assert.equal(param.page_num, 2);
    assert.equal(param.num_per_page, 20);
    assert.equal(options.signal, controller.signal);
    return {
      body: { song: { list: [{
        ...song, album: { mid: "album1", id: 9 }, singer: [{ mid: "singer1", name: "歌手" }],
        pay: { pay_play: 1, pay_month: 1 }, file: { size_try: 123 },
      }] } }, meta: { sum: 21 },
    };
  });
  const result = await plugin.search({ query: "测试", offset: 20, limit: 60, signal: controller.signal });
  assert.equal(result.total, 21);
  assert.equal(result.more, false);
  const track = result.tracks[0];
  assert.equal(track.duration, 123000);
  assert.equal(track.id, "s01");
  assert.equal(track.album.id, "album1");
  assert.equal(track.artists[0].id, "singer1");
  assert.equal(track.name, "A & B");
  assert.equal(track.unavailable, true);
  assert.deepEqual(track.badges, ["vip", "preview"]);
  assert.deepEqual(await plugin.search({ query: "test", kind: "shows" }), {});
});

// The desktop gateway can reject guests with 2001 or return a filtered empty page.
test("public web fallbacks return results without repeating a non-paged response", async t => {
  const { plugin } = await setup(t, ({ method, param, url }) => {
    if (method === "DoSearchForQQMusicDesktop") {
      if (param.search_type === 0) return Response.json({ code: 0, req_0: { code: 2001 } });
      return { body: { singer: { list: [] } }, meta: { is_filter: -2 } };
    }
    if (method === "do_search_v2") return { body: { item_song: { items: [song] } } };
    assert.equal(new URL(url).searchParams.get("key"), "a & b");
    return { code: 0, data: { singer: { itemlist: [{ mid: "a", name: "歌手" }] } } };
  });
  const tracks = await plugin.search({ query: "abc" });
  assert.equal(tracks.tracks[0].id, song.mid);
  assert.equal(tracks.more, false);
  const artists = await plugin.search({ query: "a & b", kind: "artists" });
  assert.equal(artists.artists[0].id, "a");
});

// A short web page still consumes one full service page, even if the desktop API recovers.
test("playlist continuation keeps the same search backend after a short page", async t => {
  let calls = 0;
  const { plugin } = await setup(t, ({ method, url }) => {
    if (method) {
      assert.equal(++calls, 1);
      return Response.json({ code: 0, req_0: { code: 2001 } });
    }
    const page = new URL(url).searchParams.get("page_no");
    return { code: 0, data: { sum: 21, list: [{ dissid: "123" + page }] } };
  });
  const options = { query: "歌单", kind: "playlists", limit: 60 };
  const first = await plugin.search(options);
  assert.equal(first.playlists[0].id, "1230");
  assert.equal(first.more, true);
  const second = await plugin.search({ ...options, offset: 1 });
  assert.equal(second.playlists[0].id, "1231");
  assert.equal(second.more, false);
});

// An unscanned code stays pending. Phone confirmation precedes profile
// verification, and no temporary grant should reach the UI or storage.
test("native QR sign-in reports the scan and saves only a verified profile's session", async t => {
  const scan = { statuses: ["66", "67", "0"] };
  const { plugin, saved, prompts } = await setup(t, ({ method, options }) => {
    assert.equal(method, "GetLoginUserInfo");
    assert.equal(saved.size, 0);
    assert.ok(!JSON.stringify(options).includes("private"));
    return profile;
  }, scan);
  const user = await plugin.signIn();
  assert.equal(user.id, "12");
  assert.equal(user.name, profile.info.nick);
  assert.equal(scan.polls, 3);
  assert.equal(prompts[0].qrImage, image.toString("base64"));
  assert.ok(prompts[0].text.includes("QQ"));
  assert.ok(prompts.slice(1).some(prompt => prompt.scanned));
  assert.doesNotMatch(JSON.stringify({ prompts, user }), /secret|private/);
  assert.equal(saved.size, 1);
  assert.doesNotMatch([...saved.values()][0], /private/);
});

// Expiry is terminal for this scan. Only a new attempt may display another code.
test("an expired QR stops before requesting account data and leaves the guest signed out", async t => {
  const scan = { statuses: ["66", "65"] };
  const { plugin, saved, prompts, calls } = await setup(t, () => assert.fail("unexpected profile request"), scan);
  await assert.rejects(plugin.signIn(), { code: "signIn" });
  assert.equal(scan.polls, 2);
  assert.ok(!prompts.some(p => p.scanned));
  assert.ok(!calls.some(url => url.hostname === "u.y.qq.com"));
  assert.equal(saved.size, 0);
  assert.equal(await plugin.account(), null);
});

// Reject look-alike origins and a mismatched state before following the
// redirect or sending even a synthetic authorization code to the music API.
test("native QR sign-in stops on foreign redirects or mismatched state", async t => {
  for (const [key, value] of [
    ["callback", "https://ssl.ptlogin2.graph.qq.com.invalid/check_sig"],
    ["jump", "https://graph.qq.com.invalid/oauth2.0/login_jump"],
    ["state", "different"],
  ]) {
    await t.test(key, async t => {
      const { plugin, saved, calls } = await setup(t, () => assert.fail("unexpected profile request"), { [key]: value });
      await assert.rejects(plugin.signIn(), { code: "signIn" });
      assert.ok(!calls.some(url => url.hostname.endsWith(".invalid") || url.hostname === "u.y.qq.com"));
      assert.equal(saved.size, 0);
    });
  }
});

// Login credentials stay in host.secrets and go only to QQ's account and playback API.
test("sign-in keeps only the QQ session and a lower grant reports the real quality", async t => {
  const requested = [];
  const { plugin, saved } = await setup(t, ({ method, comm, param, options, url }) => {
    if (method === "get_song_detail_yqq") {
      assert.equal(options.headers.Cookie, undefined);
      return detail;
    }
    assert.equal(url, "https://u.y.qq.com/cgi-bin/musicu.fcg");
    assert.equal(comm.qq, "12");
    assert.equal(comm.authst, "secret");
    assert.ok(!options.headers.Cookie.includes("private"));
    if (method === "GetLoginUserInfo") return profile;
    assert.equal(method, "UrlGetVkey");
    requested.push(param.filename[0]);
    if (requested.length === 1) return keyResult({ result: 104003 });
    return keyResult({ result: 0, wifiurl: "M800a02.mp3?vkey=temporary" });
  });
  assert.equal(await plugin.account(), null);
  assert.equal((await plugin.signIn()).id, "12");
  assert.equal((await plugin.account()).name, profile.info.nick);
  assert.equal(saved.size, 1);
  assert.ok(![...saved.values()][0].includes("private"));
  const audio = await plugin.stream({ id: song.mid, quality: "lossless" });
  assert.deepEqual(requested, ["F000s01a02.flac", "M800s01a02.mp3"]);
  assert.equal(audio.type, "mp3");
  assert.equal(audio.quality, "high");
  assert.equal(audio.bitRate, 320000);
  assert.equal(audio.url, "https://aqqmusic.tc.qq.com/M800a02.mp3?vkey=temporary");
  assert.ok(!JSON.stringify(audio).includes("secret"));
  plugin.signOut();
  assert.equal(saved.size, 0);
  assert.equal(await plugin.account(), null);
});

// A profile request may still answer after the QR dialog was dismissed.
test("cancellation or sign-out during verification cannot restore the old login", async t => {
  const controller = new AbortController();
  let abort = true;
  const { plugin, saved } = await setup(t, () => {
    if (abort) controller.abort();
    else plugin.signOut();
    return profile;
  });
  await assert.rejects(plugin.signIn({ signal: controller.signal }), { code: "signIn" });
  abort = false;
  await assert.rejects(plugin.signIn(), { code: "signIn" });
  assert.equal(saved.size, 0);
});

// An intermittent service failure must not invalidate the login. A confirmed expiry does.
test("only a confirmed expired login clears the session", async t => {
  let call = 0;
  const { plugin, saved } = await setup(t, () => {
    if (++call === 1) return profile;
    if (call === 2) return new Response(null, { status: 503 });
    if (call === 3) return { info: {} };
    return Response.json({ code: 0, req_0: { code: 1000 } });
  });
  await plugin.signIn();
  await assert.rejects(plugin.account());
  assert.equal(saved.size, 1);
  await assert.rejects(plugin.account());
  assert.equal(saved.size, 1);
  assert.equal(await plugin.account(), null);
  assert.equal(saved.size, 0);
});

// Rights decisions, partial tracks, untrusted audio hosts and transient failures are distinct.
test("stream accepts only authorized full tracks on QQ Music's CDN", async t => {
  let row, track = song;
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "get_song_detail_yqq") return { track_info: track };
    assert.equal(method, "CgiGetVkey");
    assert.deepEqual(param.filename, ["M500s01a02.mp3"]);
    return keyResult(row);
  });
  const play = () => plugin.stream({ id: song.mid, quality: "lossless" });
  row = { purl: "M500a02.mp3?temporary" };
  assert.equal((await play()).quality, "standard");
  row = { purl: "https://aqqmusic.tc.qq.com.invalid/M500a02.mp3" };
  await assert.rejects(play(), { code: "noStream" });
  row = { purl: "M500a02.mp3?temporary", is_try: 1 };
  await assert.rejects(play(), { code: "unavailable" });
  row = { opi30surl: "sample.mp3" };
  await assert.rejects(play(), { code: "unavailable" });
  row = { purl: "", result: 0 };
  await assert.rejects(play(), { code: "noStream" });
  row = { purl: "", result: 104003 };
  track = { ...song, pay: { pay_play: 1 } };
  await assert.rejects(play(), { code: "signIn" });
});

// The plain lyric endpoint can still have text if timed lyrics are missing.
test("UTF-8 lyrics, translation, romanization and missing lyrics round-trip", async t => {
  const encoded = text => Buffer.from(text).toString("base64");
  let lyric = "[00:00.30]你好";
  const { plugin } = await setup(t, ({ method }) => method
    ? { lyric: encoded(lyric), trans: encoded("译文"), roma: encoded("ni hao") }
    : { code: 0, lyric });
  assert.deepEqual(await plugin.lyrics({ id: "abc" }), {
    lrc: lyric, translation: "译文", roman: "ni hao",
  });
  lyric = "[00:00.00]暂无歌词";
  assert.equal((await plugin.lyrics({ id: "abc" })).lrc, "");
});

// The liked directory has a stable role, even if renamed. Its ID, unlike
// its directory number, is a normal QQ playlist ID for opening the songs.
test("personal playlists distinguish owned, liked and paginated saved lists by ID", async t => {
  const offsets = [];
  const { plugin, calls } = await setup(t, ({ method, param, comm }) => {
    assert.equal(comm.qq, "12");
    if (method === "GetLoginUserInfo") return { info: { nick: "用户", encryptUin: "profile-id" } };
    if (method === "GetPlaylistByUin") {
      assert.equal(param.uin, "12");
      return { v_playlist: [
        { tid: "42", uin: "o00012", dirId: 8, dirName: "我喜欢" },
        { tid: 55, uin: "88", dirId: 201, title: "别人的歌单" },
        { tid: 77, dissid: 123, dirId: "201", dirName: "已经改名", songNum: 1 },
        { tid: 77, dirName: "重复" },
        { tid: 0, dissid: "78", dirName: "自建", dirId: 9 },
        { tid: "9007199254740993" }, { tid: "0" }, {},
      ] };
    }
    if (method === "CgiGetPlaylistFavInfo") {
      assert.equal(param.uin, "profile-id");
      offsets.push(param.offset);
      return param.offset === 0
        ? { v_list: [{ tid: 77 }, { tid: 55 }, { tid: 80, name: "收藏", coverUrl: "http://y.gtimg.cn/test" }], hasmore: 1 }
        : { v_list: [{ tid: 80 }, { id: 81, title: "下一页" }], hasmore: 0 };
    }
    assert.equal(method, "uniform_get_Dissinfo");
    assert.equal(param.disstid, 77);
    return { dirinfo: { id: 77, title: "已经改名" }, songlist: [song], total_song_num: 1 };
  });
  await plugin.signIn();
  const lists = await plugin.playlists();
  assert.deepEqual(lists.map(p => [p.id, p.mine, p.fixed, p.saved]), [
    ["77", true, true, false], ["42", true, false, false], ["78", true, false, false],
    ["55", false, false, true], ["80", false, false, true], ["81", false, false, true],
  ]);
  assert.equal(lists[0].name, "已经改名");
  assert.equal(lists[0].trackCount, 1);
  assert.equal(lists[4].name, "收藏");
  assert.equal(lists[4].imageUrl, "https://y.gtimg.cn/test");
  assert.deepEqual(offsets, [0, 3]);
  assert.ok(!calls.some(u => u.hostname === "c6.y.qq.com"));
  const opened = await plugin.playlist({ id: lists[0].id });
  assert.equal(opened.id, lists[0].id);
  assert.equal(opened.tracks[0].id, song.mid);
});

// An old web session still works. The optional public lookup is anonymous
// and repeated pages cannot loop or duplicate a user's saved playlists.
test("old sessions can resolve missing profile IDs without disclosing or replacing their login", async t => {
  const lookup = [], offsets = [];
  const { plugin, saved } = await setup(t, ({ url, options, method, param }) => {
    if (!method) {
      lookup.push({ url: new URL(url), options });
      return { code: 0, data: { creator: { uin: 12, encrypt_uin: "profile-id" } } };
    }
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: [{ tid: 99, dirid: 201, dirName: "收藏夹" }] };
    assert.equal(method, "CgiGetPlaylistFavInfo");
    assert.equal(param.uin, "profile-id");
    offsets.push(param.offset);
    return { v_list: [{ tid: 123, name: "收藏" }], hasmore: true };
  });
  const old = JSON.stringify({ id: "12", key: "demo-secret", type: "1" });
  saved.set("qqmusic.session", old);
  assert.equal((await plugin.account()).id, "12");
  for (let i = 0; i < 2; i++) {
    const lists = await plugin.playlists();
    assert.deepEqual(lists.map(p => [p.id, p.fixed]), [["99", true], ["123", false]]);
  }
  assert.deepEqual(offsets, [0, 1, 0, 1]);
  assert.equal(lookup.length, 1);
  const [{ url, options }] = lookup;
  assert.equal(url.origin, "https://c6.y.qq.com");
  assert.equal(url.searchParams.get("userid"), "12");
  assert.equal(options.redirect, "error");
  assert.equal(options.credentials, "omit");
  assert.equal(new Headers(options.headers).has("Cookie"), false);
  assert.doesNotMatch(JSON.stringify(lookup), /demo-secret/);
  assert.equal(saved.get("qqmusic.session"), old);
});

// Refuse a public profile for the wrong account before asking for saved lists.
test("a mismatched public profile leaves the old login and owned lists intact", async t => {
  const requests = [];
  const { plugin, saved } = await setup(t, ({ url, method }) => {
    requests.push(method || new URL(url).hostname);
    if (method === "GetPlaylistByUin") return { v_playlist: [{ tid: 42 }] };
    return { code: 0, data: { creator: { uin: 99, encrypt_uin: "another-id" } } };
  });
  const old = JSON.stringify({ id: "12", key: "demo-secret", type: "1" });
  saved.set("qqmusic.session", old);
  const lists = await plugin.playlists();
  assert.deepEqual(lists.map(p => p.id), ["42"]);
  assert.deepEqual(requests, ["GetPlaylistByUin", "c6.y.qq.com"]);
  assert.equal(saved.get("qqmusic.session"), old);
});

// A broken favorites page leaves existing directories intact. A late
// response after sign-out must never reach the sidebar, even partially.
test("a failed favorites call preserves owned lists but sign-out discards the entire reply", async t => {
  let logout = false;
  const { plugin, saved, calls } = await setup(t, ({ method }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: [{ tid: 42, dir_id: 201 }], encryptUin: "owner" };
    assert.equal(method, "CgiGetPlaylistFavInfo");
    if (!logout) return new Response(null, { status: 503 });
    plugin.signOut();
    return { v_list: [{ tid: 44 }] };
  });
  await assert.rejects(plugin.playlists(), { code: "signIn" });
  assert.equal(calls.length, 0);
  await plugin.signIn();
  const lists = await plugin.playlists();
  assert.deepEqual(lists.map(p => [p.id, p.fixed]), [["42", true]]);
  assert.equal(saved.size, 1);
  logout = true;
  await assert.rejects(plugin.playlists(), { code: "signIn" });
  assert.equal(saved.size, 0);
});

// QQ uses song offsets, while Cloudy expects the complete playlist on return.
test("playlist preserves order across pages and refuses inconsistent IDs", async t => {
  const { plugin } = await setup(t, ({ param }) => ({
    dirinfo: { id: 123, title: "标题" }, total_song_num: 2,
    songlist: [{ ...song, mid: "song" + param.song_begin }],
  }));
  const list = await plugin.playlist({ id: "123" });
  assert.equal(list.id, "123");
  assert.deepEqual(list.tracks.map(t => t.id), ["song0", "song1"]);
  await assert.rejects(plugin.playlist({ id: "456" }), { code: "unavailable" });
  await assert.rejects(plugin.playlist({ id: "9007199254740993" }), { code: "unavailable" });
});

// Newly added comments can shift a page and repeat the last visible comment.
test("QQ comment cursors survive overlapping pages and reset across accounts", async t => {
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "get_song_detail_yqq") return detail;
    if (method === "GetLoginUserInfo") return profile;
    const p = Number(param.PageNum) + 1;
    const rows = p === 1 ? [1] : [p - 1, p];
    return { CommentList: {
      Comments: rows.map(id => ({ CmId: String(id), SeqNo: String(100 + id) })),
      Total: 5, HasMore: 1,
    } };
  });
  for (let offset = 0; offset < 3; offset++) {
    const page = await plugin.comments({ trackId: song.mid, offset });
    assert.deepEqual(page.comments.map(c => c.id), [String(offset + 1)]);
  }
  plugin.signOut();
  await plugin.signIn();
  await assert.rejects(plugin.comments({ trackId: song.mid, offset: 3 }));
  await assert.rejects(plugin.likeComment({ trackId: song.mid, commentId: "3", on: true }), { code: "refused" });
});

// The page number alone returns repeated comments. The cursor can exceed IEEE-754 precision.
test("comment pagination reuses the last sequence number without rounding", async t => {
  const seq = "9115523456789123456";
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "get_song_detail_yqq") return detail;
    assert.equal(param.BizId, "11");
    assert.equal(param.LastCommentSeqNo, param.PageNum ? seq : "");
    return { CommentList: {
      Comments: [{ CmId: String(param.PageNum), SeqNo: seq, PubTime: 123 }],
      Total: 2, HasMore: 1,
    } };
  });
  const first = await plugin.comments({ trackId: "s01" });
  assert.equal(first.comments[0].time, 123000);
  assert.equal(first.more, true);
  const next = await plugin.comments({ trackId: "s01", offset: 1 });
  assert.equal(next.comments[0].id, "1");
  assert.equal(next.more, false);
});

// Daily picks are from today in QQ's timezone and never appear as a second playlist shelf.
test("daily, radio, recent and home retain account boundaries and song order", async t => {
  t.mock.method(Date, "now", () => Date.UTC(2026, 1, 1, 16, 0, 30));
  let time = Date.now() / 1000;
  const second = { ...song, mid: "s02" };
  const { plugin } = await setup(t, ({ method, param, comm }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetRecommendFeed") return { List: [] };
    assert.equal(comm.qq, "12");
    if (method === "get_recommend_feed") return { retcode: 0, v_shelf: [{ v_niche: [{ v_card: [
      { type: 500, subtype: 510, jumptype: 10014, time, id: "77" },
      { type: 500, subtype: 0, jumptype: 10014, title: "feed", id: "88" },
    ] }] }] };
    if (method === "CgiGetDiss") {
      assert.equal(param.disstid, 77);
      return { songlist: [song], total_song_num: 1 };
    }
    if (method === "get_radio_track") {
      assert.equal(param.id, 99);
      return { tracks: [second] };
    }
    assert.equal(method, "GetPlayRecentlyInfo");
    return { type: 2, data: { songList: [{ track: second }, { track: song }] } };
  });
  const daily = () => plugin.browse({ page: "daily" });
  await assert.rejects(daily(), { code: "signIn" });
  await plugin.signIn();
  assert.deepEqual((await plugin.home()).sections[0].playlists.map(p => p.id), ["88"]);
  assert.equal((await daily()).sections[0].tracks[0].id, "s01");
  time -= 60;
  await assert.rejects(daily(), { code: "unavailable" });
  assert.equal((await plugin.stationNext(plugin.stations()[0]))[0].id, "s02");
  assert.deepEqual((await plugin.recent()).map(t => t.id), ["s02", "s01"]);
  plugin.signOut();
  await assert.rejects(plugin.stationNext(plugin.stations()[0]), { code: "signIn" });
});

// Never display a protected romanization as gibberish or discard its plain translation.
test("lyrics preserve explicit syllable times and reject opaque optional fields", async t => {
  const { plugin } = await setup(t, () => ({
    lyric: "[500,800]你(500,300)好(800,500)",
    trans: "[00:00.50]Hello&#33;",
    roma: "AC15".repeat(100),
  }));
  const result = await plugin.lyrics({ id: "s01" });
  assert.equal(result.roman, "");
  assert.equal(result.lines[0].translation, "Hello!");
  assert.deepEqual(result.lines[0].words, [
    { text: "你", start: 500, end: 800 }, { text: "好", start: 800, end: 1300 },
  ]);
});

// Hot comments have a separate list and must not change the next page's offset.
test("hot comments, replies and location use the first page alongside new comments", async t => {
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "get_song_detail_yqq") return detail;
    assert.equal(param.WithHot, param.PageNum ? 0 : 1);
    return {
      CommentList: { Comments: [{ CmId: "1", SeqNo: "2" }], Total: 2, HasMore: 1 },
      CommentList2: { Comments: [{ CmId: "3", Location: "上海", RepliedComments: [{ Nick: "a", Content: "b" }] }] },
    };
  });
  const first = await plugin.comments({ trackId: song.mid });
  assert.equal(first.comments.length, 1);
  assert.equal(first.hot[0].location, "上海");
  assert.deepEqual(first.hot[0].replied, [{ author: "a", text: "b" }]);
  assert.deepEqual((await plugin.comments({ trackId: song.mid, offset: 1 })).hot, []);
});

// An existing like must not be written again, and an unconfirmed change is reported.
test("liked resolves directory 201, checks membership and confirms the new state", async t => {
  let on = true, writes = 0;
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: [{ tid: "10", dirId: 201 }] };
    if (method === "uniform_get_Dissinfo") return { dirinfo: { id: 10 }, songlist: [song], total_song_num: 1 };
    if (method === "IsSongFanByMid") return { m_fan: { s01: on } };
    if (method === "get_song_detail_yqq") return detail;
    assert.deepEqual(param, { dirId: 201, v_songInfo: [{ songId: 11, songType: 0 }] });
    writes++;
    if (method === "DelSonglist") on = false;
    return { retCode: 0, result: {} };
  });
  await plugin.signIn();
  assert.equal((await plugin.liked()).tracks[0].id, "s01");
  await plugin.like({ id: "s01", on: true });
  assert.equal(writes, 0);
  await plugin.like({ id: "s01", on: false });
  assert.deepEqual(await plugin.isLiked({ ids: ["s01"] }), { s01: false });
  await assert.rejects(plugin.like({ id: "s01", on: true }), { code: "refused" });
  assert.equal(writes, 2);
});

// Every write uses the current owner's directory, never a chart, system or foreign list.
test("playlist mutations verify owner, returned playlist ID, name and affected songs", async t => {
  const system = [{ tid: 11, dirId: 201 }, { tid: 12, dirId: 2, uin: 888 }];
  let own = null;
  const writes = [];
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "GetPlaylistByUin") return { v_playlist: own ? [...system, own] : system };
    if (method === "get_song_detail_yqq") return detail;
    writes.push(method);
    if (method === "AddPlaylist") own = { tid: 13, dirId: 3, dirName: param.dirName, uin: 12 };
    else assert.equal(param.dirId, 3);
    if (method === "EditPlaylist") {
      assert.equal(param.mask, 1);
      assert.ok(!("dirShow" in param));
      own.dirName = param.dirNewName;
    }
    if (method === "AddSonglist" || method === "DelSonglist") assert.deepEqual(param.v_songInfo, [{ songId: 11, songType: 0 }]);
    if (method === "DelPlaylist") own = null;
    return { retCode: 0, result: { tid: 13, dirId: 3 } };
  });
  await plugin.signIn();
  for (const id of ["11", "12", "chart:13"]) await assert.rejects(plugin.deletePlaylist({ id }), { code: "refused" });
  const { id } = await plugin.createPlaylist({ name: "新建" });
  assert.equal(id, "13");
  await plugin.renamePlaylist({ id, name: "重命名" });
  await plugin.addToPlaylist({ id, trackIds: [song.mid, song.mid] });
  await plugin.removeFromPlaylist({ id, trackIds: [song.mid] });
  await plugin.deletePlaylist({ id });
  assert.deepEqual(writes, ["AddPlaylist", "EditPlaylist", "AddSonglist", "DelSonglist", "DelPlaylist"]);
});

// A sign-out in flight cannot redirect an old operation to a new account.
test("a cancelled batch only looks up songs, and a stale list reply cannot trigger a deletion", async t => {
  const ac = new AbortController();
  const writes = [];
  const { plugin } = await setup(t, ({ method }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_song_detail_yqq") {
      ac.abort();
      return detail;
    }
    if (method === "GetPlaylistByUin") {
      plugin.signOut();
      return { v_playlist: [{ tid: 11, dirId: 1 }] };
    }
    writes.push(method);
  });
  await plugin.signIn();
  await assert.rejects(plugin.addToPlaylist({ id: "11", trackIds: [song.mid], signal: ac.signal }), { code: "signIn" });
  await assert.rejects(plugin.deletePlaylist({ id: "11" }), { code: "signIn" });
  assert.deepEqual(writes, []);
});

// Distinguish album MIDs from playlist IDs and never treat failed favorites as saved.
test("album and playlist saves validate the affected type and per-item failures", async t => {
  let on = false;
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "GetLoginUserInfo") return { info: { nick: "test", encryptUin: "owner" } };
    if (method === "GetPlaylistByUin") return { v_playlist: [] };
    if (method === "GetAlbumFavInfo_v2") {
      assert.equal(param.euin, "owner");
      return { v_list: [{ mid: "a01", name: "album", v_singer: [{ mid: "s02", name: "artist" }] }], hasmore: 1 };
    }
    if (method === "IsAlbumFan") return { m_fan: { a01: on } };
    if (method === "FavAlbum") {
      on = true;
      return { result: 0, v_failedAlbumId: [], v_failedAlbumMid: [] };
    }
    assert.deepEqual(param.v_playlistId, [11]);
    return { result: 0, v_failedPlaylistId: method === "FavPlaylist" ? [] : [11] };
  });
  await plugin.signIn();
  await plugin.saveAlbum({ id: "a01", on: true });
  const page = await plugin.savedAlbums();
  assert.equal(page.albums[0].artists[0].id, "s02");
  assert.equal(page.more, true);
  await plugin.savePlaylist({ id: "11", on: true });
  await assert.rejects(plugin.savePlaylist({ id: "11", on: false }), { code: "refused" });
});

// Network failures on a higher level can downgrade while authentication failures cannot.
test("a transient error retries a lower grant once and preserves the actual bitrate", async t => {
  let status = 503;
  const calls = [];
  const { plugin } = await setup(t, ({ method, param, comm }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_song_detail_yqq") return detail;
    assert.equal(comm.tmeAppID, "qqmusic");
    const prefix = param.filename[0].slice(0, 4);
    calls.push(prefix);
    if (prefix === "F000") return new Response(null, { status });
    return { midurlinfo: [{ songmid: "s01", wifiurl: "M800media.mp3?temporary", is_try: "0" }] };
  });
  await plugin.signIn();
  const play = () => plugin.stream({ id: song.mid, quality: "lossless" });
  const response = await play();
  assert.equal(response.quality, "high");
  assert.equal(response.bitRate, 320000);
  status = 403;
  await assert.rejects(play(), { httpStatus: 403 });
  assert.deepEqual(calls, ["F000", "M800", "F000"]);
});

// Spoken albums are separate from music albums. A programme's episode
// uses the track MID for playback and preserves the show's own ID.
test("podcast discovery, saved shows and episode paging reject ordinary music", async t => {
  const { plugin } = await setup(t, ({ method, param }) => {
    if (method === "GetLoginUserInfo") return { info: { nick: "test", encryptUin: "owner" } };
    if (method === "do_search_v2") return { body: { item_song: { items:
      ["show1", "album", "show1"].map(mid => ({ album: { mid } })) } } };
    if (method === "GetAlbumDetail") return { basicInfo: {
      albumName: "test", albumMid: param.albumMid, type: param.albumMid === "show1" ? 10025 : 1,
    } };
    if (method === "GetAlbumSongList") return { albumMid: param.albumMid, totalNum: 2, songList: [
      { songInfo: { ...song, mid: "ep" + param.begin, album: { mid: param.albumMid } } },
    ] };
    if (method === "GetAlbumFavInfo_v2") return { v_list: [
      { mid: "album", type: 1 }, { mid: "show1", type: 10025, name: "test" },
    ] };
    assert.equal(method, "IsAlbumFan");
    return { m_fan: { show1: true } };
  });
  assert.deepEqual(await plugin.shows(), []);
  const publicPage = await plugin.browse({ page: "podcasts" });
  assert.deepEqual(publicPage.sections[0].shows.map(p => p.id), ["show1"]);
  await assert.rejects(plugin.show({ id: "album" }), { code: "unavailable" });
  await plugin.signIn();
  assert.deepEqual((await plugin.shows()).map(p => p.id), ["show1"]);
  const page = await plugin.show({ id: "show1" });
  assert.ok(page.more && page.show.subscribed);
  const last = await plugin.show({ id: "show1", offset: 1 });
  assert.equal(last.more, false);
  const episode = last.episodes[0];
  assert.equal(episode.id, "ep1");
  assert.equal(episode.episodeId, episode.id);
  assert.equal(episode.showId, "show1");
});

// Only the followed-singer endpoint receives its login cookies. Changing
// an existing follow is idempotent and must be acknowledged by QQ.
test("following paginates by artist MID and rejects unconfirmed changes", async t => {
  let following = false;
  const writes = [];
  const { plugin } = await setup(t, ({ method, url, options, param }) => {
    if (!method) {
      const u = new URL(url);
      assert.equal(u.origin + u.pathname, "https://c.y.qq.com/rsc/fcgi-bin/fcg_order_singer_getlist.fcg");
      assert.equal(options.redirect, "error");
      assert.ok(options.headers.Cookie);
      return { code: 0, num: 2, list: [{ singer_mid: "s" + u.searchParams.get("page"), singer_name: "test" }] };
    }
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_singer_detail_info") return { singer_info: { mid: "s1" } };
    if (method === "GetAlbumList") return { albumList: [] };
    if (method === "cgi_qry_concern_status") return { map_singer_status: { s1: Number(following) } };
    assert.equal(method, "cgi_concern_user_v2");
    assert.deepEqual(param.userinfo, { userid: "s1", usertype: 1 });
    writes.push(param.opertype);
    if (param.opertype === 0) following = true;
    return { code: 0 };
  });
  await plugin.signIn();
  const list = await plugin.browse({ page: "following" });
  assert.deepEqual(list.sections[0].artists.map(a => a.id), ["s1", "s2"]);
  await plugin.followArtist({ id: "s1", on: true });
  assert.ok((await plugin.artist({ id: "s1" })).artist.following);
  await plugin.followArtist({ id: "s1", on: true });
  await assert.rejects(plugin.followArtist({ id: "s1", on: false }), { code: "refused" });
  assert.deepEqual(writes, [0, 1]);
});

// Only an explicit post may transmit text, and a like must remain bound
// to its original track even if another comment drawer has opened.
test("comment forms keep text out of URLs and bind opaque likes to their song", async t => {
  const calls = [], text = "听歌 & enjoy + 100%", id = "!opaque.-123*";
  const { plugin } = await setup(t, ({ url, method, options }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_song_detail_yqq") return detail;
    if (method === "GetNewCommentList") return { CommentList: { Comments: [{ CmId: id }] } };
    assert.equal(new URL(url).origin, "https://c.y.qq.com");
    assert.equal(new URL(url).search, "");
    assert.equal(options.redirect, "error");
    assert.equal(options.method, "POST");
    assert.equal(options.headers["Content-Type"], "application/x-www-form-urlencoded");
    assert.ok(options.headers.Cookie);
    const f = Object.fromEntries(new URLSearchParams(options.body));
    assert.ok(f.g_tk);
    assert.equal(f.loginUin, "12");
    assert.ok(!options.body.includes("secret"));
    calls.push(f.cmd);
    if (url.endsWith("_praise_h5.fcg")) {
      assert.equal(f.commentid, id);
      return { code: 0, subcode: 0 };
    }
    assert.equal(f.topid, "11");
    assert.equal(f.content, text);
    return { code: 0, subcode: 0, newcommentid: "!new-22" };
  });
  const post = text => plugin.postComment({ trackId: "s01", text });
  await assert.rejects(post(text), { code: "signIn" });
  await plugin.signIn();
  for (const bad of [" ", "a".repeat(301)]) await assert.rejects(post(bad), { code: "refused" });
  await plugin.comments({ trackId: "s01" });
  await assert.rejects(plugin.likeComment({ trackId: "s02", commentId: id, on: true }), { code: "refused" });
  await plugin.likeComment({ trackId: "s01", commentId: id, on: true });
  await plugin.likeComment({ trackId: "s01", commentId: id, on: false });
  const comment = await post(text);
  assert.equal(comment.id, "!new-22");
  assert.equal(comment.author, profile.info.nick);
  assert.equal(comment.text, text);
  assert.deepEqual(calls, ["1", "2", "1"]);
});

// A missing ID, rejected business code or changed session cannot appear
// as a successful post. In particular, a failed form is not replayed.
test("comment posts require explicit confirmation and never retry a write", async t => {
  let writes = 0;
  const { plugin } = await setup(t, ({ method }) => {
    if (method === "GetLoginUserInfo") return profile;
    if (method === "get_song_detail_yqq") return detail;
    if (++writes === 1) return { code: 0 };
    if (writes === 2) return { code: 0, subcode: 1, newcommentid: "wrong" };
    plugin.signOut();
    return { code: 0, newcommentid: "stale" };
  });
  await plugin.signIn();
  const post = () => plugin.postComment({ trackId: "s01", text: "test" });
  await assert.rejects(post(), { code: "refused" });
  await assert.rejects(post(), { code: "refused" });
  await assert.rejects(post(), { code: "signIn" });
  assert.equal(writes, 3);
});
