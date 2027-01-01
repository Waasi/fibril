export async function upload(app, field, file) {
  const answer = await fetch(new URL('/episodes/uploads', app), {
    method: 'POST',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify({ field, name: file.name, type: file.type, size: file.size }),
  })
  const link = await answer.json()
  if (!answer.ok) throw new Error(link.errors[field])

  for (const part of link.parts) {
    const content = file.slice(part.offset, part.offset + part.size)
    const sent = await fetch(new URL(part.url, app), { method: part.method, headers: part.headers, body: content })
    if (!sent.ok) throw new Error('The upload failed. Try again.')
  }
  return { key: link.key, name: file.name }
}
