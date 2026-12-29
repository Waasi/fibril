import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
const source = readFileSync(process.argv[2], "utf8").match(/<script>\n([\s\S]*?)<\/script>/)[1];
const run = async ({ kind, returnTo = "/invoices", signedIn = false, storage = new Map(), accepted = false, loadFails = false, signOutFails = false }) => {
  const log = []; let clicked;
  const problem = { hidden: true, textContent: "" };
  const place = kind && { dataset: { clerk: kind, returnTo, ...(accepted && { accepted: "" }) }, replaceChildren: () => log.push("cleared"), querySelector: () => ({ addEventListener: (_, f) => { clicked = f; } }) };
  const Clerk = {
    isSignedIn: signedIn,
    load: async (o) => { if (loadFails) throw new Error("offline"); log.push("load " + o.signInUrl + " ui=" + o.ui.ClerkUI); },
    mountSignIn(node, p) { log.push("mountSignIn " + (this === Clerk) + " " + p.forceRedirectUrl); },
    mountSignUp(node, p) { log.push("mountSignUp " + (this === Clerk) + " " + p.forceRedirectUrl); },
    signOut: async (o) => { if (signOutFails) throw new Error("no"); log.push("signOut " + o.redirectUrl); },
    session: { getToken: async (o) => log.push("getToken " + o.skipCache) },
  };
  let onload;
  const window = { Clerk, __internal_ClerkUICtor: "UI", addEventListener: (_, f) => { onload = f; }, location: { replace: (to) => log.push("go " + to) } };
  const document = { querySelector: (s) => (s === "[data-clerk]" ? place || null : kind ? problem : null) };
  const sessionStorage = { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, v), removeItem: (k) => storage.delete(k) };
  new Function("window", "document", "sessionStorage", "console", source)(window, document, sessionStorage, { error() {} });
  await onload(); if (clicked) { clicked(); await new Promise((r) => setTimeout(r)); }
  return log.concat(problem.hidden ? [] : ["PROBLEM " + problem.textContent]);
};
const loaded = "load /sign-in ui=UI";
const refused = "PROBLEM You're signed in, but this site didn't accept it. Sign out at /sign-out, then try again.";
const expired = { kind: "sign-in", signedIn: true, storage: new Map() };

assert.deepEqual(await run({}), [loaded]);
assert.deepEqual(await run({ loadFails: true }), []);
assert.deepEqual(await run({ kind: "sign-in" }), [loaded, "cleared", "mountSignIn true /invoices"]);
assert.deepEqual(await run({ kind: "sign-up" }), [loaded, "cleared", "mountSignUp true /invoices"]);
assert.deepEqual(await run({ kind: "sign-in", loadFails: true }), ["PROBLEM Sign-in didn't load. Check your connection and try again."]);

assert.deepEqual(await run(expired), [loaded, "getToken true", "go /invoices"]);
assert.deepEqual(await run(expired), [loaded, "cleared", refused]);
assert.deepEqual(await run({ ...expired, returnTo: "/orders" }), [loaded, "getToken true", "go /orders"]);
assert.deepEqual(await run({ ...expired, returnTo: "/orders", accepted: true }), [loaded, "getToken true", "go /orders"]);
expired.storage.set("clerk-return", JSON.stringify(["/invoices", Date.now() - 40000]));
assert.deepEqual(await run(expired), [loaded, "cleared", refused]);
expired.storage.set("clerk-return", JSON.stringify(["/invoices", Date.now() - 60000]));
assert.deepEqual(await run(expired), [loaded, "getToken true", "go /invoices"]);

assert.deepEqual(await run({ kind: "sign-out", storage: expired.storage }), [loaded, "signOut /sign-in"]);
assert.equal(expired.storage.size, 0);
assert.deepEqual(await run({ kind: "sign-out", signOutFails: true }), [loaded, "PROBLEM Signing out failed. Try again."]);
console.log("the script of Clerk's pages works");
