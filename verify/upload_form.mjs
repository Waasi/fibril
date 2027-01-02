import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
const withoutTemplates = (html) => {
  const outer = html.replace(/<template\b[^>]*>(?:(?!<template\b)[\s\S])*?<\/template>/g, "");
  return outer === html ? html : withoutTemplates(outer);
};
const live = withoutTemplates(readFileSync(process.argv[2], "utf8"));
const scripts = [...live.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(([, script]) => script).filter((script) => script.includes("data-uploading"));
assert.equal(scripts.length, 1, "the page needs one upload script outside its <template> elements, where browsers run it");
assert.match(live, /<style>[^<]*\.upload progress/, "the page needs the styles of uploads outside its <template> elements");
const [source] = scripts;
const settle = () => new Promise((resolve) => setImmediate(resolve));
const settled = async () => { for (let turn = 0; turn < 50; turn++) await settle(); };

const element = (fields = {}) => {
  const attributes = new Set();
  return {
    value: "", hidden: false, textContent: "", dataset: {}, classList: { toggle(name, on) { fields.isProblem = on; } }, ...fields,
    setAttribute: (name) => attributes.add(name), removeAttribute(name) { attributes.delete(name); if (name === "hidden") this.hidden = false; },
    hasAttribute: (name) => attributes.has(name),
  };
};

const page = ({ answers = [], statuses = [], isRequired = true } = {}) => {
  const listeners = {}; const requests = []; const waits = []; let submits = 0;
  const makeUpload = (name) => {
    const parts = { "[data-key]": element(), "[data-name]": element(), "input[type=file]": element({ type: "file", required: isRequired }), progress: element({ hidden: true }), "[data-status]": element(), "[data-clear]": element({ hidden: true }) };
    const upload = element({ dataset: { upload: "/episodes/uploads", field: name }, querySelector: (selector) => parts[selector], querySelectorAll: () => [parts["[data-key]"], parts["[data-name]"], parts["input[type=file]"]], closest: () => form, parts });
    parts["input[type=file]"].closest = (selector) => (selector === "[data-upload]" ? upload : form);
    parts["[data-clear]"].closest = (selector) => ({ "[data-upload]": upload, "[data-clear]": parts["[data-clear]"], form })[selector] ?? null;
    return upload;
  };
  const uploads = [];
  const uploading = () => uploads.filter((upload) => upload.hasAttribute("data-uploading"));
  const form = element({ querySelector: () => uploading()[0] ?? null, querySelectorAll: uploading, requestSubmit: () => { submits++; } });
  uploads.push(makeUpload("cover"), makeUpload("clips[0]"));
  class XMLHttpRequest {
    constructor() { this.headers = {}; this.listeners = {}; this.upload = { addEventListener: (_, run) => { this.onProgress = run; } }; }
    open(method, url) { Object.assign(this, { method, url }); }
    setRequestHeader(name, value) { this.headers[name] = value; }
    addEventListener(name, run) { this.listeners[name] = run; }
    abort() { this.isAborted = true; this.listeners.abort(); }
    send(content) { this.content = content; requests.push(this); if (statuses.length) this.finish(statuses.shift()); }
    finish(status) { if (status === 0) return this.listeners.error(); this.status = status; this.onProgress({ loaded: this.content.length }); this.listeners.load(); }
  }
  const asked = [];
  const fetch = async (url, options) => { asked.push([url, JSON.parse(options.body)]); const answer = answers.shift(); if (!answer) throw new Error("offline"); return { ok: answer.status < 300, status: answer.status, json: async () => { if (answer.body === undefined) throw new Error("no JSON"); return answer.body; } }; };
  const document = { addEventListener: (name, run) => { listeners[name] = run; } };
  new Function("document", "fetch", "XMLHttpRequest", "setTimeout", source)(document, fetch, XMLHttpRequest, (run, time) => { waits.push(time); setImmediate(run); });
  return {
    uploads, form, requests, asked, waits, submits: () => submits,
    choose: async (upload, name = "a.png", size = 5) => { const file = { name, type: "image/png", size, slice: (from, to) => "x".repeat(to - from) }; const input = upload.parts["input[type=file]"]; input.value = name; input.files = [file]; listeners.change({ target: input }); await settled(); },
    clear: async (upload) => { listeners.click({ target: upload.parts["[data-clear]"] }); await settled(); },
    removeRow: async (upload) => { listeners.click({ target: { closest: (selector) => ({ form, "[data-remove]": {}, "[data-row]": { querySelectorAll: () => [upload] } })[selector] } }); await settled(); },
    submit: () => { let isStopped = false; listeners.submit({ target: form, preventDefault: () => { isStopped = true; } }); return isStopped; },
  };
};
const link = (key, ...sizes) => ({ status: 201, body: { key, parts: sizes.map((size, index) => ({ method: "PUT", url: "https://storage.test/" + key + "/" + index, headers: { "Content-Type": "image/png" }, offset: index * sizes[0], size })) } });
const status = (upload) => upload.parts["[data-status]"].textContent;
const keys = (upload) => [upload.parts["[data-key]"].value, upload.parts["[data-name]"].value];

{
  const { uploads: [cover], asked, requests, choose, submit } = page({ answers: [link("uploads/A", 3, 2)], statuses: [200, 200] });
  await choose(cover);
  assert.deepEqual(asked, [["/episodes/uploads", { field: "cover", name: "a.png", type: "image/png", size: 5 }]]);
  assert.deepEqual(requests.map(({ method, url, headers, content }) => [method, url, headers["Content-Type"], content.length]), [["PUT", "https://storage.test/uploads/A/0", "image/png", 3], ["PUT", "https://storage.test/uploads/A/1", "image/png", 2]]);
  assert.deepEqual(keys(cover), ["uploads/A", "a.png"]);
  assert.deepEqual([status(cover), cover.parts.progress.value, cover.parts.progress.hidden, cover.parts["input[type=file]"].required, cover.parts["[data-clear]"].hidden], ["Uploaded: a.png", 1, true, false, false]);
  assert.equal(submit(), false);
}
for (const [answer, message] of [
  [{ status: 422, body: { errors: { cover: "Cover must be at most 10 MB." } } }, /^Cover must be at most 10 MB\.$/],
  [{ status: 401, body: {} }, /signed out/], [{ status: 500 }, /^The upload failed/], [undefined, /^The upload failed/], [{ status: 200, body: {} }, /^The upload failed/],
]) {
  const { uploads: [cover], choose, requests } = page({ answers: [answer] });
  await choose(cover);
  assert.match(status(cover), message);
  assert.deepEqual([requests.length, ...keys(cover), cover.parts["input[type=file]"].value, cover.hasAttribute("data-uploading")], [0, "", "", "", false]);
}
{
  const { uploads: [cover], choose, waits, requests } = page({ answers: [link("uploads/A", 5)], statuses: [0, 503, 200] });
  await choose(cover);
  assert.deepEqual([keys(cover)[0], waits, requests.length], ["uploads/A", [1000, 2000], 3]);
}
for (const [statuses, tries] of [[[403], 1], [[0, 0, 0, 0], 4]]) {
  const { uploads: [cover], choose, requests } = page({ answers: [link("uploads/A", 5)], statuses: [...statuses] });
  await choose(cover);
  assert.match(status(cover), /^The upload failed/);
  assert.deepEqual([requests.length, keys(cover)[0]], [tries, ""]);
}
{
  const { uploads: [cover], choose, requests } = page({ answers: [link("uploads/old", 5), link("uploads/new", 5)] });
  await choose(cover, "old.png"); await choose(cover, "new.png");
  assert.equal(requests[0].isAborted, true);
  requests[1].finish(200); await settled();
  assert.deepEqual([keys(cover), status(cover)], [["uploads/new", "new.png"], "Uploaded: new.png"]);
}
{
  const { uploads: [cover, clip], choose, requests, submit, submits } = page({ answers: [link("uploads/A", 5), link("uploads/B", 5)] });
  await choose(cover); await choose(clip);
  assert.equal(submit(), true);
  assert.match(status(cover), /^Still uploading/);
  requests[0].finish(200); await settled();
  assert.equal(submits(), 0);
  requests[1].finish(200); await settled();
  assert.equal(submits(), 1);
}
{
  const { uploads: [cover], choose, requests, submit, submits } = page({ answers: [link("uploads/A", 5)] });
  await choose(cover); submit(); requests[0].finish(403); await settled();
  assert.equal(submits(), 0);
}
{
  const { uploads: [cover, clip], choose, requests, clear, removeRow, submit } = page({ answers: [link("uploads/A", 5), link("uploads/B", 5)], isRequired: false });
  await choose(cover); await choose(clip); await clear(cover); await removeRow(clip);
  assert.deepEqual([requests.map(({ isAborted }) => isAborted), keys(cover), cover.parts["[data-clear]"].hidden, submit()], [[true, true], ["", ""], true, false]);
  assert.match(status(cover), /^No file/);
}
{
  const { uploads: [cover], choose, clear } = page({ answers: [link("uploads/A", 5)], statuses: [200], isRequired: false });
  await choose(cover); assert.equal(keys(cover)[0], "uploads/A");
  await clear(cover); assert.deepEqual([...keys(cover), cover.parts["input[type=file]"].value], ["", "", ""]);
}
{
  const { uploads: [cover, clip], choose, requests, submit, submits } = page({ answers: [link("uploads/A", 5), link("uploads/B", 5)] });
  await choose(cover); await choose(clip); submit();
  requests[0].finish(403); await settled();
  requests[1].finish(200); await settled();
  assert.equal(submits(), 0, "a form was sent without the file that failed");
}
{
  const { uploads: [cover, clip], choose, requests, removeRow, submit, submits } = page({ answers: [link("uploads/A", 5), link("uploads/B", 5)] });
  await choose(clip); submit(); await removeRow(clip);
  await choose(cover); requests[1].finish(200); await settled();
  assert.equal(submits(), 0, "a form was sent after its upload was removed");
}
console.log("the script of upload forms works");
