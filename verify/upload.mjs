const [app, path, field, name, type, total] = process.argv.slice(2);
const starts = {
  "image/png": "\x89PNG\r\n\x1a\n\0\0\0\rIHDR",
  "audio/mpeg": "ID3\x03\0\0\0\0\0\x0a",
  "video/mp4": "\0\0\0\x18ftypisom\0\0\x02\0isommp41",
  "application/pdf": "%PDF-1.7\n",
};
const size = Number(total);
const contentType = process.env.CONTENT_TYPE || type;
const partOf = (offset, length) => {
  const content = Buffer.alloc(length);
  if (offset === 0) content.write(starts[contentType], "latin1");
  return content;
};
const answer = await fetch(app + path, {
  method: "POST",
  headers: { Accept: "application/json", "Content-Type": "application/json" },
  body: JSON.stringify({ field, name, type, size }),
});
const link = await answer.json();
if (!answer.ok) {
  console.log(answer.status + " " + JSON.stringify(link));
  process.exit(0);
}
for (const part of link.parts) {
  const sent = await fetch(new URL(part.url, app), { method: part.method, headers: part.headers, body: partOf(part.offset, part.size) });
  if (!sent.ok) throw new Error(part.url + ": " + sent.status + " " + (await sent.text()));
  await sent.arrayBuffer();
}
console.log(link.key);
