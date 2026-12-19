import test, { afterEach } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";

const source = await readFile(new URL("../index.js", import.meta.url));
const kg = await import("data:text/javascript;base64," + source.toString("base64"));
const manifest = JSON.parse(await readFile(new URL("../plugin.json", import.meta.url)));
const original = globalThis.fetch;
const hash = "A".repeat(32);
const other = "B".repeat(32);
const song = { hash, songname: "曲名", author_name: "歌手", time_length: 192 };
const songInfo = { hash, songName: "曲名", albumid: 8, album_audio_id: 43 };
const cards = [
  { listid: 2, name: "红心", is_def: 2 },
  { listid: 5, name: "自建" },
  { listid: 6, name: "收藏", type: 1, list_create_userid: 700 }
];
function ok(data) { return { status: 1, data }; }

// Run the actual ES module with a synthetic session and no live network.
function stub(handler, signedIn = true) {
  const secrets = new Map();
  if (signedIn) secrets.set("session", "KuGoo=KugooID=123&t=sample");
  globalThis.host = {
    storage: new Map(),
    secrets: { get: key => secrets.get(key), remove: key => secrets.delete(key) },
    crypto: { md5: text => createHash("md5").update(text).digest("hex") }
  };
  const calls = [];
  globalThis.fetch = async (raw, init) => {
    const url = new URL(raw);
    assert.equal(url.protocol, "https:");
    assert.ok(manifest.permissions.network.includes(url.hostname));
    assert.equal(init.redirect, "error");
    if (url.hostname !== "gateway.kugou.com") {
      assert.equal(init.headers.Cookie, undefined);
      assert.equal(url.searchParams.has("token"), false);
    }
    const call = { host: url.hostname, path: url.pathname, params: url.searchParams, body: init.body && JSON.parse(init.body), init };
    calls.push(call);
    return Response.json(await handler(call));
  };
  return calls;
}

afterEach(() => {
  kg.signOut();
  delete globalThis.host;
  globalThis.fetch = original;
});

// A history listing holds short previews. The full list belongs to both a date and its name.
test("history opens full days using only the signed-in account's directory", async () => {
  const { historyDates, historyDaily } = kg.cloudy.discover;
  const first = { date: "20261003", history_name: "first", song_list: [song] };
  const second = { date: "20261015", history_name: "second", song_list: [song] };
  let wrong = false;
  const calls = stub(({ path, params, init }) => {
    assert.equal(path, "/everyday/api/v1/get_history");
    assert.equal(init.headers["x-router"], "everydayrec.service.kugou.com");
    assert.equal(params.get("userid"), "123");
    if (params.get("mode") === "list") return ok({ lists: [
      first, second, second, { ...first, date: "20260231" }, { date: "20261016" },
    ] });
    assert.equal(params.get("mode"), "song");
    assert.equal(params.get("date"), second.date);
    assert.equal(params.get("history_name"), "second");
    return ok({ lists: [{ ...second, history_name: wrong ? "first" : "second",
      song_list: [song, { ...song, hash: other }] }] });
  });
  assert.deepEqual((await historyDates({})).dates, ["2026-10-15", "2026-10-03"]);
  assert.deepEqual((await historyDaily({ date: "2026-10-15" })).map(t => t.id), [hash, other]);
  assert.equal(calls.length, 2);
  await assert.rejects(historyDaily({ date: "2026-10-04" }), { code: "unavailable" });
  assert.equal(calls.length, 2);
  wrong = true;
  await assert.rejects(historyDaily({ date: "2026-10-15" }), { code: "unavailable" });
  kg.signOut();
  await assert.rejects(historyDaily({ date: "2026-10-15" }), { code: "signIn" });
});

// Keep only confirmed tags from one category. A second account starts with its own defaults.
test("style requests validate multiple selections and store them per KuGou account", async () => {
  const { styles, styleDaily, saveStyleTags } = kg.cloudy.discover;
  let mismatch = false;
  const calls = stub(({ path, params }) => {
    assert.equal(path, "/everydayrec.service/everyday_style_recommend");
    const tagids = mismatch ? "L1" : params.get("tagids") || "S1";
    return ok({ tagids, tag_info: [
      { name: "风格", child: [{ id: "S1", name: "民谣" }, { id: "S2", name: "摇滚" }] },
      { name: "语种", child: [{ id: "L1", name: "国语" }] },
    ], song_list: [{ ...song, hash: tagids === "S1" ? hash : other }] });
  });
  const save = tags => saveStyleTags({ category: "风格", tags });
  assert.equal((await styles({})).length, 2);
  for (const ids of [["S2", "L1"], ["S1", "S1"], ["S3"], [], null]) {
    await assert.rejects(save(ids), { code: "setup" });
  }
  assert.equal(calls.length, 1);
  await save(["S1", "S2"]);
  const changed = await styleDaily({});
  assert.equal(changed.tracks[0].id, other);
  assert.deepEqual(changed.picked.tags.map(t => t.id), ["S1", "S2"]);
  assert.equal(calls.length, 2);
  mismatch = true;
  await assert.rejects(save(["S2"]), { code: "unavailable" });
  mismatch = false;
  assert.equal((await styleDaily({})).tracks[0].id, other);
  assert.equal(calls.at(-1).params.get("tagids"), "S1,S2");
  kg.signOut();
  host.secrets = { get: () => "KuGoo=KugooID=456&t=other", remove() {} };
  assert.equal((await styleDaily({})).tracks[0].id, hash);
  assert.equal(calls.at(-1).params.get("tagids"), "");
});

// Only personal recommendations may carry the listener's ticket to the playlist square.
test("tagged playlists are public and search completions retain real singer IDs", async () => {
  const card = { specialid: 22, specialname: "歌单", pic: "https://img.kgimg.com/cover.jpg", play_count: 61 };
  const calls = stub(({ path, body, params }) => {
    if (path === "/getSearchTip") return ok([{ RecordDatas: [
      { singerid: 123, HintInfo: "歌手" }, { HintInfo: "歌手的歌" }, { HintInfo: "歌手的歌" }
    ] }]);
    assert.equal(path, "/v2/special_recommend");
    if (body.special_recommend.categoryid === 34) {
      assert.equal(body.userid, 0);
      assert.equal(params.has("token"), false);
    } else {
      assert.equal(body.special_recommend.categoryid, 0);
      assert.equal(params.get("token"), "sample");
    }
    return ok({ special_list: [card, card, { ...card, specialid: -1 }] });
  });
  const d = kg.cloudy.discover;
  const rows = await d.category({ category: "轻音乐", limit: 2 });
  assert.deepEqual(rows.map(p => [p.id, p.playCount]), [["22", 61]]);
  assert.equal((await d.recommended({}))[0].id, "22");
  await assert.rejects(d.category({ category: "toString" }), { code: "unsupported" });
  const hints = await d.suggestions({ query: "歌" });
  assert.deepEqual(hints.artists, [{ id: "123", name: "歌手" }]);
  assert.deepEqual(hints.terms, ["歌手的歌"]);
  kg.signOut();
  assert.deepEqual(await d.recommended({}), []);
  assert.equal(calls.length, 3);
});

// Chorus markers must belong to the current recording and fit its duration.
test("song wiki, performer, chorus and red counts refer to the same KuGou recording", async () => {
  let start = 12300, audio = 9;
  stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return { ...songInfo, audio_id: 9,
      url: "private", authors: [{ author_id: 12, author_name: "甲" }], timeLength: 121,
      climax_info: { audio_id: audio, start_time: start, end_time: 30000 } };
    if (path.endsWith("album/info")) return ok({ albumid: 8, albumname: "专辑", publish_time: "2021-01-02" });
    if (path.endsWith("singer/info")) return ok({ singerid: 12, mix_intro: "简介" });
    if (path === "/search") return { candidates: [] };
    assert.equal(path, "/mcomment/v1/cmtlist");
    return { status: 1, song_like_num: 45, count: 87 };
  });
  const info = kg.cloudy.songInfo, wiki = await info.wiki({ id: hash });
  assert.equal(wiki.album.id, "8");
  assert.equal(wiki.artists[0].id, "12");
  assert.equal(wiki.facts.at(-1).values[0], "2:01");
  assert.ok(!JSON.stringify(wiki).includes("private"));
  assert.equal((await info.artistIntro({ id: "12" })).brief, "简介");
  await assert.rejects(info.artistIntro({ id: "13" }), { code: "unavailable" });
  assert.deepEqual(await info.redCount({ id: hash }), { count: 45 });
  assert.deepEqual(await info.choruses({ ids: [hash, hash] }), { [hash]: { start, end: 30000 } });
  audio = 10;
  assert.deepEqual(await info.choruses({ ids: [hash] }), {});
  audio = 9;
  start = 40000;
  assert.deepEqual(await info.choruses({ ids: [hash] }), {});
});

// An alternate hot list never redirects login data or mixes two comment pools.
test("hot comments stay on the trusted gateway and match the requested pool", async () => {
  let pool = 77;
  stub(({ path, host }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path.endsWith("cmtlist")) return { status: 1, childrenid: 77, weightListFullApi: "https://invalid.test/",
      list: [{ cmtid: 4, content: "最新" }] };
    assert.equal(host, "gateway.kugou.com");
    assert.equal(path, "/mcomment/v1/weightlist");
    return { status: 1, childrenid: pool, list: [{ cmtid: 8, content: "热门" }] };
  });
  assert.equal((await kg.comments({ trackId: hash })).hot[0].text, "热门");
  pool = 78;
  const result = await kg.comments({ trackId: hash });
  assert.deepEqual(result.hot, []);
  assert.equal(result.comments[0].text, "最新");
});

// Credits come only from a confirmed recording. Never interpret ordinary lines or a cover's text as credits.
test("KuGou wiki checks the proposed lyric's duration and only keeps labelled credits", async () => {
  const id = "C".repeat(32);
  let length = 180;
  const calls = stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return { hash: id, album_audio_id: 77, timeLength: length };
    if (path === "/search") return { proposal: "42", candidates: [{ id: "42", duration: 180420, accesskey: "demo" }] };
    assert.equal(path, "/download");
    return { id: 42, content: "[00:00.01]作词：作家甲 / 作家乙\n[00:00.02]词: 作家甲\n[00:00.03]编曲: 丙\n[00:04.51]不属于署名的文字" };
  });
  await kg.lyrics({ id });
  const wiki = await kg.cloudy.songInfo.wiki({ id });
  assert.deepEqual(wiki.credits, [
    { role: "作词", people: [{ name: "作家甲" }, { name: "作家乙" }] },
    { role: "编曲", people: [{ name: "丙" }] },
  ]);
  assert.equal(calls.filter(c => c.path === "/download").length, 1);
  length = 192;
  assert.deepEqual((await kg.cloudy.songInfo.wiki({ id })).credits, []);
});

// A numeric proposal can point past the first text, which may be a different performance.
test("lyric proposals compare IDs across types and preserve supplied translations", async () => {
  const lrc = "[00:01.20]the line";
  const translated = "[00:01.20]译文";
  const calls = stub(({ path, params }) => {
    if (path === "/search") return { proposal: 9, candidates: [
      { id: "1", accesskey: "other" }, { id: "9", accesskey: "chosen" }
    ] };
    assert.equal(params.get("id"), "9");
    assert.equal(params.get("fmt"), "lrc");
    return { id: 9, content: Buffer.from(lrc).toString("base64"), translation: translated };
  });
  assert.deepEqual(await kg.lyrics({ id: hash }), { lrc, translation: translated });
  assert.equal(calls.length, 2);
});

// Do not substitute another version for a missing candidate.
test("unmatched lyric proposals never download the first candidate", async () => {
  const calls = stub(() => ({ proposal: 9, candidates: [{ id: "1", accesskey: "different" }] }));
  assert.deepEqual(await kg.lyrics({ id: hash }), {});
  assert.equal(calls.length, 1);
});

// Charts and playlists can use the same numbers, but use different detail routes.
test("chart opens all pages in rank order and keeps a distinct ID", async () => {
  stub(({ path, params }) => {
    if (path.endsWith("/rank/list")) return ok({ info: [{ rankid: 8, rankname: "榜", imgurl: "//imge.kugou.com/a" }] });
    assert.ok(path.endsWith("/rank/song"));
    assert.equal(params.get("rankid"), "8");
    const page = Number(params.get("page"));
    return ok({ total: 101, info: page === 1 ? Array(100).fill(song) : [{ ...song, hash: other }] });
  });
  const charts = (await kg.browse({ page: "charts" })).sections[0].playlists;
  assert.equal(charts[0].id, "chart:8");
  const playlist = await kg.playlist({ id: charts[0].id });
  assert.equal(playlist.trackCount, 101);
  assert.equal(playlist.tracks[100].id, other);
  assert.equal(playlist.tracks[0].duration, 192000);
  await assert.rejects(kg.playlist({ id: "chart:11" }), { code: "unavailable" });
});

// The daily route expects a POST with no JSON body. Station requests do have one.
test("daily and FM use their own routes and respect the signed-in listener", async () => {
  const calls = stub(() => ok({ song_list: [song] }));
  assert.equal((await kg.browse({ page: "daily" })).sections[0].tracks[0].id, hash);
  assert.equal((await kg.stationNext({ id: "personal-fm" }))[0].id, hash);
  assert.equal(calls[0].init.method, "POST");
  assert.equal(calls[0].init.body, undefined);
  assert.equal(calls[0].params.get("userid"), "123");
  assert.equal(calls[0].init.headers["x-router"], "everydayrec.service.kugou.com");
  assert.equal(calls[1].body.mode, "normal");
  assert.equal(calls[1].init.headers["x-router"], "persnfm.service.kugou.com");
  assert.equal(calls[1].body.userid, 123);
  kg.signOut();
  await kg.stationNext({ id: "small" });
  assert.equal(calls[2].body.mode, "small");
  assert.equal(calls[2].params.has("token"), false);
  assert.equal(calls[2].body.token, undefined);
});

// Empty chart previews must not remove a chart or fetch entire rankings.
test("home charts request only three songs for each visible preview", async () => {
  const calls = stub(({ path, params }) => {
    if (path.endsWith("/rank/list")) return ok({
      info: Array.from({ length: 5 }, (_, i) => ({ rankid: i + 1, rankname: "榜" + i }))
    });
    assert.equal(params.get("pagesize"), "3");
    if (params.get("rankid") === "2") return { status: 0 };
    return ok({ info: [song], total: 100 });
  });
  const charts = await kg.cloudy.discover.charts({});
  assert.equal(calls.length, 5);
  assert.equal(charts.length, 5);
  assert.equal(charts[0].trackCount, 100);
  assert.deepEqual(charts[0].preview, [{ first: "曲名", second: "歌手" }]);
  assert.equal(charts[1].preview, undefined);
  assert.equal(charts[4].preview, undefined);
});

// The playlist service can hide rows, repeat earlier comments and return a shorter page.
test("album and playlist threads keep independent cursors and never post to song pools", async () => {
  let wrong = false;
  const calls = stub(({ path, params }) => {
    assert.equal(path, "/m.comment.service/v1/cmtlist");
    const pool = params.get("childrenid"), p = Number(params.get("p"));
    assert.ok(["23", "collection_1_22_33"].includes(pool));
    assert.equal(params.get("tag"), pool === "23" ? null : "5");
    const row = { cmtid: 3, content: "页一" };
    return { status: 1, childrenid: wrong ? "999" : pool, count: 70, list: p === 1 ? [row] :
      [row, { cmtid: 4, content: "页二" }], weightList: [{ cmtid: 9, content: "热评" }] };
  });
  const th = kg.cloudy.threads;
  const thread = "playlist:collection_1_22_33";
  const first = await th.comments({ thread });
  assert.ok(!first.readOnly && first.more);
  assert.equal(first.hot[0].text, "热评");
  assert.equal((await th.comments({ thread: "album:23" })).comments[0].text, "页一");
  assert.equal((await th.counts({ thread })).comments, 70);
  const next = await th.comments({ thread, offset: 1 });
  assert.deepEqual(next.comments.map(x => x.text), ["页二"]);
  assert.equal(next.hot.length, 0);
  wrong = true;
  await assert.rejects(th.comments({ thread: "album:23", offset: 1 }), { code: "unavailable" });
  const n = calls.length;
  await assert.rejects(th.post({ thread, text: "错误的页面" }), { code: "unavailable" });
  await assert.rejects(th.like({ thread: "album:23", id: "3", on: true }), { code: "unavailable" });
  assert.equal(calls.length, n + 2);
  assert.ok(calls.every(c => c.path.endsWith("/cmtlist")));
});

// A short first page and repeated boundary rows must not strand song comments on page one.
test("short KuGou song pages advance by the gateway's page numbers", async () => {
  const requested = [];
  stub(({ path, params }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    const p = Number(params.get("p"));
    requested.push(p);
    return { status: 1, count: 3, list: (p === 1 ? [1] : [p - 1, p]).map(cmtid => ({ cmtid })) };
  });
  for (let offset = 0; offset < 3; offset++) {
    const page = await kg.comments({ trackId: hash, offset });
    assert.deepEqual(page.comments.map(c => c.id), [String(offset + 1)]);
    assert.equal(page.more, offset < 2);
  }
  assert.deepEqual(requested, [1, 2, 3]);
});

// Comment threads belong to the album-audio ID, not the playback hash.
test("comments read top-level replies and page with the album-audio ID", async () => {
  const calls = stub(({ path }) => path.endsWith("getSongInfo.php") ? songInfo : {
    status: 1, count: 26, list: [{ cmtid: 3, user_name: "甲", content: "评", like: { count: 8 }, addtime: "2020-01-01 08:00:00" }]
  });
  const page = await kg.comments({ trackId: hash, offset: 25 });
  assert.equal(calls[1].params.get("mixsongid"), "43");
  assert.equal(calls[1].params.get("p"), "2");
  assert.equal(page.comments[0].likes, 8);
  assert.equal(page.comments[0].time, Date.UTC(2020, 0, 1));
  assert.equal(page.more, false);
  assert.equal(page.total, 26);
});

// An expired account's cached red hearts must not appear on another account.
test("likes match hashes without case, share the latest list, and reset on logout", async () => {
  const calls = stub(({ path }) => path === "/v7/get_all_list" ? ok({ info: cards }) : ok({ info: [song] }));
  assert.equal((await kg.liked()).tracks[0].id, hash);
  const ids = [hash.toLowerCase(), other];
  assert.deepEqual(await kg.isLiked({ ids }), { [ids[0]]: true, [other]: false });
  assert.equal(calls.length, 2);
  kg.signOut();
  assert.deepEqual(await kg.isLiked({ ids }), { [ids[0]]: false, [other]: false });
  await assert.rejects(kg.like({ id: hash, on: true }), { code: "signIn" });
  assert.equal(calls.length, 2);
});

// Mutations must target the system list and the file ID in that particular list.
test("like, unlike, add, remove and create use exact local IDs", async () => {
  const calls = stub(({ path, body }) => {
    if (path === "/v7/get_all_list") return ok({ info: cards });
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path === "/v4/get_list_all_file_v3") return ok({ info: [{ ...song, fileid: body.listid * 10 + 1 }] });
    if (path.endsWith("add_list")) return ok({ info: { listid: 11, name: body.name } });
    return { status: 1 };
  });
  await kg.like({ id: hash, on: true });
  assert.equal(calls.at(-1).path, "/cloudlist.service/v6/add_song");
  assert.equal(calls.at(-1).body.listid, 2);
  assert.equal(calls.at(-1).body.data[0].mixsongid, 43);
  await kg.like({ id: hash, on: false });
  assert.equal(calls.at(-1).path, "/v4/delete_songs");
  assert.deepEqual(calls.at(-1).body.data, [{ fileid: 21 }]);
  const change = { id: "cloud:123:5", trackIds: [hash] };
  await kg.addToPlaylist(change);
  assert.equal(calls.at(-1).body.listid, 5);
  await kg.removeFromPlaylist(change);
  assert.deepEqual(calls.at(-1).body.data, [{ fileid: 51 }]);
  const created = await kg.createPlaylist({ name: " 自建 " });
  assert.equal(calls.at(-1).body.name, "自建");
  assert.equal(calls.at(-1).body.is_pri, 1);
  assert.equal(created.id, "cloud:123:11");
});

// A lookalike name and another account's playlist must never designate a write target.
test("refuse cross-account, saved and ambiguous playlist changes", async () => {
  const calls = stub(({ path }) => path === "/v7/get_all_list"
    ? ok({ info: [{ listid: 7, name: "我喜欢" }, ...cards.slice(1)] })
    : ok({ info: [{ ...song, fileid: 8 }, { ...song, fileid: 9 }] }));
  await assert.rejects(kg.like({ id: hash, on: false }), { code: "unsupported" });
  await assert.rejects(kg.addToPlaylist({ id: "cloud:999:5", trackIds: [hash] }), { code: "unsupported" });
  await assert.rejects(kg.addToPlaylist({ id: "cloud:123:6", trackIds: [hash] }), { code: "unsupported" });
  await assert.rejects(kg.removeFromPlaylist({ id: "cloud:123:5", trackIds: [hash] }), { code: "unavailable" });
  assert.ok(calls.every(call => call.path.startsWith("/v7/get_") || call.path.startsWith("/v4/get_")));
});

// Signing out while the public song details are loading cancels the pending write.
test("a change of login aborts a pending playlist write", async () => {
  const calls = stub(({ path }) => {
    if (path === "/v7/get_all_list") return ok({ info: cards });
    kg.signOut();
    return songInfo;
  });
  await assert.rejects(kg.like({ id: hash, on: true }), { code: "signIn" });
  assert.equal(calls.length, 2);
});

// KuGou can repeat the previous cursor and interleave listening times.
test("recent sorts by most recent play and stops on a repeated cursor", async () => {
  const calls = stub(({ body }) => ok({
    has_more: 1, bp: "page2",
    songs: body.bp ? [{ ot: 7, info: song }] :
      [{ ot: 1, info: song }, { ot: 6, info: { ...song, hash: other } }]
  }));
  assert.deepEqual((await kg.recent()).map(t => t.id), [hash, other]);
  assert.equal(calls.length, 2);
  assert.equal(calls[1].body.bp, "page2");
});

// Some pages consist of albums only. They must not stop pagination of playlists.
test("mixed cloud directory offsets count albums separately from playlists", async () => {
  stub(({ body }) => ok({ total: 201, info: body.page === 3 ? [cards[1]] :
    Array.from({ length: 100 }, (_, i) => {
      const id = (body.page - 1) * 100 + i + 1;
      return { source: 2, listid: id + 500, musiclib_id: id, name: "专辑", list_create_username: "歌手" };
    })
  }));
  const first = await kg.savedAlbums();
  assert.equal(first.more, true);
  assert.equal(first.albums[0].id, "1");
  const next = await kg.savedAlbums({ offset: 100 });
  assert.equal(next.albums[0].id, "101");
  assert.equal(next.albums[0].artists[0].name, "歌手");
  assert.equal(next.more, false);
  assert.deepEqual((await kg.playlists()).map(p => p.name), ["自建"]);
});

// Non-artist accounts can occur in the same follow list.
test("following filters unrelated accounts and groups singers by ID", async () => {
  const calls = stub(() => ok({ lists: {
    a: [{ userid: 1, nickname: "普通用户" }],
    b: [{ singerid: 2, nickname: "歌手" }, { singerid: 2, nickname: "歌手" }]
  } }));
  const artists = (await kg.browse({ page: "following" })).sections[0].artists;
  assert.equal(artists.length, 1);
  assert.equal(artists[0].id, "2");
  assert.equal(artists[0].following, true);
  assert.equal(calls[0].init.headers["x-router"], "relationuser.kugou.com");
});

// Episodes use normal playback hashes; the show itself is the long audio album.
test("recommendations and search lead to the same long-audio show and its episodes", async () => {
  const book = { album_id: 91, category: 2, album_name: "节目", audio_total: 51 };
  const calls = stub(({ path, params }) => {
    if (path.endsWith("/daily_recommend")) return ok({ albums: [book] });
    if (path.endsWith("/search/song")) return ok({ lists: [{ AlbumID: 91 }, { AlbumID: 91 }, { AlbumID: 66 }] });
    if (path.endsWith("/broadcast")) return ok([book, { album_id: 66, category: 1, album_name: "唱片" }]);
    if (path.endsWith("/album/info")) return ok({ albumid: 91, albumname: "节目", category: 2, songcount: 51 });
    assert.equal(params.get("page"), "2");
    return ok({ total: 51, info: [{ hash, filename: "播主 - 第五十一集", album_audio_id: 111, duration: 270 }] });
  });
  const [first] = await kg.shows();
  const search = await kg.search({ kind: "shows", query: "节目" });
  assert.equal(search.shows.length, 1);
  assert.equal(search.shows[0].id, first.id);
  const page = await kg.show({ id: first.id, offset: 50 });
  assert.equal(page.episodes[0].id, hash);
  assert.equal(page.episodes[0].episodeId, "111");
  assert.equal(page.episodes[0].showId, first.id);
  assert.equal(page.more, false);
  assert.ok(calls.every(c => !c.params.has("token")));
});

// Hot comments do not take any slots away from the chronological pages.
test("comments separate first-page hot variants from pagination", async () => {
  for (const key of ["weightList", "hot_list", "hotlist", "hotList"]) {
    stub(({ path }) => path.endsWith("getSongInfo.php") ? songInfo : ok({
      count: 26, list: [{ id: 100, content: "最新" }], [key]: [{ cmtid: 42, content: "热门" }]
    }));
    const first = await kg.comments({ trackId: hash });
    assert.equal(first.hot[0].id, "42");
    assert.equal(first.comments[0].id, "100");
    assert.equal(first.more, true);
    assert.deepEqual((await kg.comments({ trackId: hash, offset: 25 })).hot, []);
  }
});

// Only the authorized target receives the post. Its pool and album-audio IDs differ.
test("postComment sends one body to the resolved pool and returns the new comment ID", async () => {
  const calls = stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path.endsWith("cmtlist")) return { status: 1, childrenid: "701" };
    return ok({ addid: "999" });
  });
  const result = await kg.postComment({ trackId: hash, text: "  一条测试评论  " });
  const sent = calls.at(-1);
  assert.equal(sent.host, "gateway.kugou.com");
  assert.equal(sent.init.method, "POST");
  assert.equal(sent.init.headers["x-router"], "m.comment.service.kugou.com");
  assert.equal(sent.params.get("childrenid"), "701");
  assert.equal(sent.params.get("clienttoken"), "sample");
  assert.equal(sent.params.has("content"), false);
  assert.equal(sent.body.data.album_audio_id, 43);
  assert.equal(sent.body.data.content, "一条测试评论");
  assert.equal(result.id, "999");
  assert.equal(result.text, sent.body.data.content);
  assert.equal(calls.length, 3);
});

// The same comment number may appear under different policies for songs, albums and playlists.
test("KuGou page comments keep the correct pool, service code and author on writes", async () => {
  const writes = [];
  let changed = false;
  stub(({ path, params, body, init }) => {
    if (path.endsWith("/getSongInfo.php")) return songInfo;
    if (path.endsWith("/cmtlist")) {
      const pool = params.get("childrenid") || "701";
      return ok({ childrenid: pool, count: 2, list: [
        { id: 52, user_id: 123, content: "我的", special_child_id: pool },
        { id: 53, user_id: 456, content: "其他", special_child_id: pool },
      ].map(c => changed ? { ...c, user_id: 456 } : c) });
    }
    writes.push({ path, params, body, init });
    return path === "/index.php" ? { status: 1, addid: "99" } : { status: 1, islike: 1 };
  });
  const api = kg.cloudy.threads;
  for (const [thread, pool, code] of [
    ["album:701", "701", "94f1792ced1df89aa68a7939eaf2efca"],
    ["playlist:collection_1_22_33", "collection_1_22_33", "ca53b96fe5a1d9c22d71c8f522ef7c4f"],
    [hash, "701", "fc4be23b4e972707f36b8a828a93ba8a"],
  ]) {
    const page = await api.comments({ thread });
    assert.deepEqual(page.comments.map(c => c.authorId), ["123", undefined]);
    const added = await api.post({ thread, text: "验证" });
    assert.equal(added.authorId, "123");
    const create = writes.at(-1);
    assert.equal(create.params.get("r"), "commentsv3/add");
    assert.equal(create.params.get("code"), code);
    assert.equal(create.params.get("childrenid"), pool);
    assert.equal(create.body.data.album_audio_id, thread === hash ? 43 : undefined);
    await api.like({ thread, id: "53", on: true });
    assert.equal(writes.at(-1).params.get("modulecode"), code);
    assert.equal(writes.at(-1).params.get("childrenid"), pool);
    const before = writes.length;
    await assert.rejects(api.delete({ thread, id: "53" }), { code: "refused" });
    await assert.rejects(api.delete({ thread: "album:999", id: "52" }), { code: "refused" });
    changed = true;
    await assert.rejects(api.delete({ thread, id: "52" }), { code: "refused" });
    changed = false;
    assert.equal(writes.length, before);
    await api.delete({ thread, id: "52" });
    const remove = writes.at(-1);
    assert.equal(remove.init.method, "GET");
    assert.equal(remove.path, "/index.php");
    assert.equal(remove.params.get("r"), "commentsv2/delcomment");
    assert.equal(remove.params.get("code"), code);
    assert.equal(remove.params.get("childrenid"), pool);
    assert.equal(remove.params.get("cid"), "52");
    await assert.rejects(api.delete({ thread, id: "52" }), { code: "refused" });
    assert.equal(writes.length, before + 1);
  }
  kg.signOut();
  await assert.rejects(api.delete({ thread: "album:701", id: "99" }), { code: "signIn" });
});

// A toggle is not an idempotent operation. Avoid it if the fresh server state agrees.
test("likeComment skips an existing like and only toggles an explicit mismatch", async () => {
  let next = 0;
  const calls = stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path.endsWith("cmtlist")) return ok({ childrenid: 701, list: [{ id: 52, like: { haslike: 1 } }] });
    return { status: 1, err_code: 0, islike: next++ };
  });
  const args = { trackId: hash, commentId: "52", on: true };
  await kg.likeComment(args);
  assert.equal(next, 0);
  await kg.likeComment({ ...args, on: false });
  assert.equal(next, 1);
  const sent = calls.at(-1);
  assert.equal(sent.host, "mlike.kugou.com");
  assert.equal(sent.params.get("object"), "52");
  assert.equal(sent.params.get("childrenid"), "701");
  assert.equal(sent.params.get("clienttoken"), "sample");
});

// The service may report a stale initial toggle. Only a confirmed opposite
// state permits one corrective request.
test("likeComment reconciles exactly one confirmed opposite state", async () => {
  let flips = 0;
  stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path.endsWith("cmtlist")) return ok({ childrenid: 701, list: [{ id: 25 }] });
    return { status: 1, err_code: 0, islike: String(flips++) };
  });
  await kg.likeComment({ trackId: hash, commentId: "25", on: true });
  assert.equal(flips, 2);
});

// A reply for a previous listener is not permission to post under a new one.
test("postComment stops on a change of account during pool lookup", async () => {
  const calls = stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    kg.signOut();
    return ok({ childrenid: 701 });
  });
  await assert.rejects(kg.postComment({ trackId: hash, text: "测试" }), { code: "signIn" });
  assert.equal(calls.length, 2);
});

// Never repeat a write whose server outcome is unknown, or expose its URL on failure.
test("comment requests stop on expired sessions, absent pools and uncertain responses", async () => {
  const args = { trackId: hash, text: "测试", commentId: "50", on: true };
  const empty = stub(() => ({}), false);
  await assert.rejects(kg.postComment(args), { code: "signIn" });
  await assert.rejects(kg.likeComment(args), { code: "signIn" });
  assert.equal(empty.length, 0);
  const missing = stub(({ path }) => path.endsWith("getSongInfo.php") ? songInfo : ok({}));
  await assert.rejects(kg.postComment({ ...args, text: " " }), { code: "setup" });
  await assert.rejects(kg.postComment(args), { code: "unavailable" });
  assert.equal(missing.length, 2);
  const failed = stub(({ path }) => {
    if (path.endsWith("getSongInfo.php")) return songInfo;
    if (path.endsWith("cmtlist")) return ok({ childrenid: 123, list: [{ id: 50 }] });
    throw new Error("clienttoken=sample");
  });
  await assert.rejects(kg.likeComment(args), e => e.code === "unavailable" && !e.message.includes("sample"));
  assert.equal(failed.length, 3);
});
