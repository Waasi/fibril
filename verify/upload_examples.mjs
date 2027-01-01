import assert from "node:assert/strict";
import { copyFileSync, mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const [app, folder] = process.argv.slice(2);
const example = (name) => JSON.parse(readFileSync(join(folder, name), "utf8"));
readdirSync(folder).filter((name) => name.endsWith(".json")).forEach(example);

const loaded = mkdtempSync(join(tmpdir(), "upload-"));
copyFileSync(join(folder, "upload.js"), join(loaded, "upload.mjs"));
const { upload } = await import(join(loaded, "upload.mjs"));
rmSync(loaded, { recursive: true });

const send = async (path, body) => {
  const answer = await fetch(app + path, { method: "POST", headers: { Accept: "application/json", "Content-Type": "application/json" }, body: JSON.stringify(body) });
  return [answer.status, await answer.json()];
};
const expectShape = (documented, answered, path) => {
  assert.equal(typeof answered, typeof documented, path + " is " + JSON.stringify(answered));
  if (typeof documented !== "object") return;
  for (const [name, value] of Object.entries(documented)) expectShape(value, answered[name], path + "." + name);
};
const fileOf = (name, type, size, start) => {
  const content = Buffer.alloc(size);
  content.write(start, "latin1");
  return new File([content], name, { type });
};

const request = example("link-request.json");
const [created, link] = await send("/episodes/uploads", request);
assert.equal(created, 201);
expectShape(example("link-answer.json"), link, "the link");
assert.deepEqual([link.parts[0].headers, link.parts[0].size], [example("link-answer.json").parts[0].headers, request.size]);
assert.deepEqual(await send("/episodes/uploads", { ...request, size: (10 << 20) + 1 }), [422, example("refused-answer.json")]);

const record = example("record-request.json");
record.cover = await upload(app, "cover", fileOf("cover.png", "image/png", request.size, "\x89PNG\r\n\x1a\n\0\0\0\rIHDR"));
record.audio = await upload(app, "audio", fileOf("first.mp3", "audio/mpeg", 5000, "ID3\x03\0\0\0\0\0\x0a"));
record.clips = [await upload(app, "clips[0]", fileOf("intro.mp4", "video/mp4", 40 << 20, "\0\0\0\x18ftypisom\0\0\x02\0isommp41"))];
await assert.rejects(upload(app, "cover", fileOf("notes.txt", "text/plain", 5, "notes")), /^Error: Cover must be /);
const [saved, episode] = await send("/episodes", record);
assert.equal(saved, 201, JSON.stringify(episode));
expectShape(example("record-answer.json"), episode, "the record");
assert.deepEqual([episode.cover.name, episode.cover.size, episode.clips[0].size], ["cover.png", request.size, 40 << 20]);
console.log("the upload examples of the docs work");
console.log(episode.id);
