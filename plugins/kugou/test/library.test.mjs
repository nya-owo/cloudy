import test, { afterEach } from "node:test";
import assert from "node:assert/strict";
import { createHash, createCipheriv } from "node:crypto";
import { readFile } from "node:fs/promises";

const source = await readFile(new URL("../index.js", import.meta.url));
const kg = await import("data:text/javascript;base64," + source.toString("base64"));
const original = globalThis.fetch;
const gid = "collection_3_456_36_0";
const saved = { listid: 8, source: 1, type: 1, list_create_userid: 456, list_create_listid: 36,
  list_create_gid: gid, global_collection_id: "collection_3_123_8_0", count: 1, name: "收藏" };

afterEach(() => {
  kg.signOut();
  delete globalThis.host;
  globalThis.fetch = original;
});

// All writes stop at the mock. Check the request before changing that mock's directory.
function library() {
  const own = { source: 1, type: 0, list_create_userid: 123 };
  const state = {
    rows: [
      { ...own, listid: 1, is_def: 1, name: "默认收藏" },
      { ...own, listid: 2, is_def: 2, name: "我喜欢" },
      { ...own, listid: 7, name: "自建", is_pri: 1, list_ver: 4, sort: 12, intro: "原简介", tags: "原标签" }
    ],
    followed: [], writes: [], fail: "", skip: false, version: 4,
    songs: ["A", "A", "B", "C"].map((s, sort) => ({ fileid: sort + 11, sort, hash: s.repeat(32), songname: s }))
  };
  const token = "mock-session";
  let session = "KuGoo=KugooID=123&t=" + token;
  let envelope;
  let plaintext, ciphertext;
  globalThis.host = {
    storage: new Map(),
    secrets: { get: () => session, remove: () => { session = ""; } },
    crypto: {
      md5: s => createHash("md5").update(s).digest("hex"),
      aesCbcEncrypt(key, iv, text) {
        const cipher = createCipheriv("aes-" + (key.length * 8) + "-cbc", key, iv);
        plaintext = JSON.parse(text);
        ciphertext = Buffer.concat([cipher.update(text), cipher.final()]);
        return ciphertext.toString("hex");
      },
      rsaPkcs1Encrypt(modulus, text) {
        assert.match(modulus, /^[0-9a-f]{256}$/);
        envelope = JSON.parse(text);
        return "ab".repeat(128);
      }
    }
  };
  globalThis.fetch = async (raw, init) => {
    const u = new URL(raw), path = u.pathname;
    assert.equal(init.redirect, "error");
    const ok = data => Response.json({ status: 1, data });
    if (u.origin === "https://mobiles.kugou.com") {
      assert.equal(raw.includes(token), false);
      if (path.endsWith("/album/info")) return ok({ albumid: 29, albumname: "专辑", singerid: 32, singername: "歌手" });
      if (path.endsWith("/special/info")) return ok({ specialid: 55, suid: 456, global_specialid: gid });
      if (path.endsWith("/singer/info")) return ok({ singerid: 32, singername: "歌手" });
      return ok({ info: [] });
    }
    assert.equal(u.origin, "https://gateway.kugou.com");
    if (path === "/v7/get_all_list") {
      const rows = structuredClone(state.rows);
      if (state.onDirectory) state.onDirectory();
      return ok({ info: rows });
    }
    if (path === "/v3/get_list_info") {
      assert.equal(init.headers["x-router"], "pubsongs.kugou.com");
      assert.deepEqual(JSON.parse(init.body).data, [{ global_collection_id: gid }]);
      if (state.noDetails) return Response.json({ status: 0 });
      return ok([{ ...saved, global_collection_id: gid, specialid: state.special ?? 55 }]);
    }
    if (path === "/v4/get_list_all_file_v3") {
      const body = JSON.parse(init.body);
      assert.equal(body.listid, 7);
      return ok({ songs: state.songs, count: state.total ?? state.songs.length, list_ver: state.version });
    }
    if (path.includes("get_other_list_file")) {
      assert.equal(u.searchParams.get("global_collection_id"), gid);
      assert.ok(!u.searchParams.has("token"));
      return ok({ songs: [{ hash: "B".repeat(32), songname: "原曲" }] });
    }
    if (path === "/v4/follow_list") {
      return ok({ lists: state.followed.map(singerid => ({ singerid, nickname: "歌手" })) });
    }
    assert.equal(init.method, "POST");
    state.writes.push(path);
    if (state.fail) throw new Error(raw);
    if (path === "/v4/delete_songs") {
      const body = JSON.parse(init.body);
      assert.equal(body.listid, 7);
      assert.deepEqual(body.data, [{ fileid: 12 }]);
      state.songs = state.songs.filter(file => file.fileid !== 12);
      return ok({});
    }
    if (path.startsWith("/followservice/")) {
      const p = JSON.parse(init.body);
      assert.equal(p.userid, 123);
      assert.equal(p.singerid, 32);
      assert.equal(p.params, ciphertext.toString("hex"));
      assert.equal(envelope.clienttime, Number(u.searchParams.get("clienttime")));
      assert.equal(envelope.key.length, 16);
      assert.deepEqual(plaintext, { singerid: 32, token });
      if (!state.skip) state.followed = path.endsWith("/follow_singer") ? [32] : [];
      return ok({});
    }
    if (path === "/cloudlist.service/v5/add_list") {
      const p = JSON.parse(init.body);
      assert.equal(p.type, 1);
      assert.equal(p.userid, 123);
      assert.equal(p.token, token);
      if (p.source === 1) {
        assert.equal(p.list_create_gid, gid);
        assert.equal(p.list_create_listid, 36);
        assert.equal(p.list_create_userid, 456);
        if (!state.skip) state.rows.push({ ...saved });
      } else {
        assert.equal(p.source, 2);
        assert.equal(p.list_create_userid, 32);
        assert.equal(p.list_create_listid, 29);
        if (!state.skip) state.rows.push({ type: 1, source: 2, listid: 19, musiclib_id: 29, name: p.name });
      }
      return ok({});
    }
    assert.equal(init.headers["x-router"], "cloudlist.service.kugou.com");
    assert.equal(envelope.uid, 123);
    assert.equal(envelope.token, token);
    assert.equal(envelope.aes.length, 6);
    assert.equal(u.searchParams.get("p"), "AB".repeat(128));
    const row = state.rows.find(r => r.listid === plaintext.listid);
    assert.equal(plaintext.type, row.type);
    if (path === "/v1/modify_song_sort") {
      assert.equal(plaintext.list_ver, state.version);
      assert.equal(plaintext.data.length, state.songs.length);
      assert.deepEqual(Buffer.from(init.body), ciphertext);
      state.version++;
      if (!state.skip) for (const item of plaintext.data) {
        state.songs.find(file => file.fileid === item.fileid).sort = item.sort;
      }
    } else if (path === "/v1/modify_list") {
      assert.ok(!u.searchParams.has("token"));
      assert.deepEqual(Buffer.from(init.body), ciphertext);
      assert.equal(plaintext.total_ver, 4);
      assert.equal(plaintext.sort, row.sort);
      assert.equal(plaintext.tags, row.tags);
      assert.equal(plaintext.intro, row.intro);
      if (!state.skip) row.name = plaintext.name;
    } else {
      assert.equal(path, "/v2/delete_list");
      assert.equal(init.body, ciphertext.toString("base64"));
      assert.ok(u.searchParams.has("signature"));
      if (!state.skip) state.rows = state.rows.filter(r => r !== row);
    }
    return new Response(new Uint8Array([4, 2]));
  };
  return state;
}

// The creator's ID, catalogue number and private slot are different identifiers.
test("one saved playlist opens from search, the sidebar and a previous local link", async () => {
  const state = library();
  state.rows.push({ ...saved });
  const lists = await kg.playlists();
  assert.equal(lists[0].managed, true);
  assert.equal(lists[1].fixed, true);
  assert.equal(lists[2].private, true);
  assert.equal(lists[3].id, "55");
  for (const id of ["55", "cloud:123:8"]) {
    const pl = await kg.playlist({ id });
    assert.equal(pl.id, id);
    assert.equal(pl.saved, true);
    assert.equal(pl.tracks[0].name, "原曲");
  }
  assert.deepEqual(state.writes, []);
});

// Missing public metadata must not remove a listener's saved list.
test("failed public matching falls back to the private library link", async () => {
  const state = library();
  state.rows.push({ ...saved });
  state.noDetails = true;
  const card = (await kg.playlists()).at(-1);
  assert.equal(card.id, "cloud:123:8");
  assert.equal((await kg.playlist({ id: card.id })).tracks.length, 1);
  await kg.savePlaylist({ id: card.id, on: false });
  assert.equal(state.rows.some(r => r.listid === 8), false);
});

// The owner can change the name, keeping all other fields, then delete the same list.
test("own list changes use the current slot, version and account", async () => {
  const state = library();
  const id = "cloud:123:7";
  await kg.renamePlaylist({ id, name: "  新名 " });
  assert.equal((await kg.playlists())[2].name, "新名");
  await kg.renamePlaylist({ id, name: "新名" });
  await kg.deletePlaylist({ id });
  assert.equal((await kg.playlists()).length, 2);
  assert.deepEqual(state.writes, ["/v1/modify_list", "/v2/delete_list"]);
});

// System lists, non-owners and ambiguous private slots must never dispatch a write.
test("saving and deleting do not cross accounts, system lists or albums", async () => {
  const state = library();
  state.rows.push({ ...saved }, { listid: 9, source: 2, type: 1, musiclib_id: 29 });
  for (const id of ["cloud:123:1", "cloud:123:2", "cloud:123:8", "cloud:123:9", "cloud:456:7", "55", "chart:12"]) {
    await assert.rejects(kg.renamePlaylist({ id, name: "test" }));
    await assert.rejects(kg.deletePlaylist({ id }));
  }
  await assert.rejects(kg.savePlaylist({ id: "cloud:123:7", on: false }));
  await assert.rejects(kg.savePlaylist({ id: "cloud:456:8", on: false }));
  await assert.rejects(kg.savePlaylist({ id: "chart:42", on: true }));
  state.rows.push({ ...state.rows[2], listid: 8 });
  await assert.rejects(kg.savePlaylist({ id: "55", on: false }));
  state.onDirectory = () => kg.signOut();
  await assert.rejects(kg.deletePlaylist({ id: "cloud:123:7" }), { code: "signIn" });
  assert.deepEqual(state.writes, []);
});

// Repeating an action after a refresh does not toggle the saved state a second time.
test("saving albums and public playlists uses distinct source codes and private slots", async () => {
  const state = library();
  for (const on of [true, false]) {
    for (let i = 0; i < 2; i++) {
      await kg.savePlaylist({ id: "55", on });
      await kg.saveAlbum({ id: "29", on });
    }
    assert.equal((await kg.playlists()).some(c => c.id === "55" && c.saved), on);
    assert.equal((await kg.savedAlbums()).albums.some(a => a.id === "29"), on);
  }
  assert.equal(state.writes.length, 4);
  assert.deepEqual(state.rows.map(r => r.listid), [1, 2, 7]);
});

// A stale catalogue response cannot cause a save for a different public list.
test("collection metadata must agree with the public ID before saving", async () => {
  const state = library();
  state.special = 56;
  await assert.rejects(kg.savePlaylist({ id: "55", on: true }), { code: "unavailable" });
  assert.deepEqual(state.writes, []);
});

// The artist page reflects the same subscription state as the user's following list.
test("artist follow actions read back the new state and skip redundant writes", async () => {
  const state = library();
  for (const on of [true, false]) {
    await kg.followArtist({ id: "32", on });
    await kg.followArtist({ id: "32", on });
    assert.equal((await kg.artist({ id: "32" })).artist.following, on);
  }
  assert.deepEqual(state.writes, ["/followservice/v3/follow_singer", "/followservice/v3/unfollow_singer"]);
});

// Numeric inputs must not be compared with string IDs when toggling a library item.
test("KuGou rejects malformed toggles and moves before any write", async () => {
  const state = library();
  for (const toggle of [kg.saveAlbum, kg.savePlaylist, kg.followArtist]) {
    await assert.rejects(toggle({ id: 32, on: true }), { code: "setup" });
  }
  await assert.rejects(kg.cloudy.library.moveTracks({ playlist: "cloud:123:7", ids: 12 }), { code: "setup" });
  assert.deepEqual(state.writes, []);
});

// Song hashes can occur more than once. The cloud service needs the row's file ID.
test("a duplicated recording can be moved and removed independently of its other copy", async () => {
  const state = library();
  const playlist = "cloud:123:7";
  const page = await kg.playlist({ id: playlist });
  const [a, duplicate, b, c] = page.tracks.map(t => t.entryId);
  assert.equal(page.reorderable, true);
  assert.equal(page.tracks[0].id, page.tracks[1].id);
  assert.notEqual(a, duplicate);
  const move = (ids, before) => kg.cloudy.library.moveTracks({ playlist, ids, before });
  assert.deepEqual(await move([duplicate], c), [a, b, duplicate, c]);
  assert.deepEqual(await move([a, duplicate], ""), [b, c, a, duplicate]);
  assert.deepEqual(await move([a, duplicate], ""), [b, c, a, duplicate]);
  await assert.rejects(kg.removeFromPlaylist({ id: playlist, trackIds: [page.tracks[0].id] }));
  await kg.removeFromPlaylist({ id: playlist, trackIds: [duplicate] });
  assert.deepEqual((await kg.playlist({ id: playlist })).tracks.map(t => t.entryId), [b, c, a]);
  await assert.rejects(move([duplicate], a));
  await assert.rejects(kg.removeFromPlaylist({ id: playlist, trackIds: [duplicate] }));
  assert.deepEqual(state.writes, ["/v1/modify_song_sort", "/v1/modify_song_sort", "/v4/delete_songs"]);
});

// A partial response or ambiguous file IDs cannot describe the full order to send back.
test("KuGou does not send partial, stale or ambiguous song orders", async () => {
  const state = library();
  const playlist = "cloud:123:7";
  const [a, b] = (await kg.playlist({ id: playlist })).tracks.map(t => t.entryId);
  const move = () => kg.cloudy.library.moveTracks({ playlist, ids: [b], before: a });
  state.total = 10;
  assert.equal((await kg.playlist({ id: playlist })).reorderable, false);
  await assert.rejects(move());
  state.total = 4;
  state.version = 0;
  await assert.rejects(move());
  state.version = 5;
  state.songs[0].fileid = state.songs[1].fileid;
  await assert.rejects(move());
  state.songs[0].fileid = 11;
  state.songs[1].hash = "D".repeat(32);
  await assert.rejects(move());
  assert.deepEqual(state.writes, []);
});

// An uncertain server response can neither mark a local success nor replay the operation.
test("unknown write outcomes are checked once without retrying the write or leaking session URLs", async () => {
  const state = library();
  state.skip = true;
  await assert.rejects(kg.deletePlaylist({ id: "cloud:123:7" }), { code: "unavailable" });
  state.fail = "offline";
  await assert.rejects(kg.followArtist({ id: "32", on: true }), e => !e.message.includes("mock-session"));
  assert.equal(state.writes.length, 2);
});
