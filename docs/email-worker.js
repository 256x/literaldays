// Cloudflare Email Worker: turns a mail into a Markdown file in a GitHub
// repository, which makes the site host rebuild.
//
// Variables (Worker settings):
//   GITHUB_TOKEN  secret. A fine-grained token with "Contents: read and write"
//                 on the site repository only.
//   REPO          "owner/name" of the site repository
//   ALLOW         comma separated sender addresses that may post
//   BRANCH        optional, default "main"
//   DIR           optional, default "content/hoge"
//   TAGS          optional, a TOML array body, default '"hoge"'
//   OFFSET_HOURS  optional, hours east of UTC for the post's date, default 0
export default {
  async email(message, env) {
    const allowed = (env.ALLOW || '').split(',').map(s => s.trim().toLowerCase());
    if (!allowed.includes(message.from.toLowerCase())) return;

    const text = extractPlainText(await streamToText(message.raw)).trim();
    if (!text) return;

    const offset = Number(env.OFFSET_HOURS || 0);
    const local = new Date(Date.now() + offset * 3600 * 1000);
    const pad = n => String(n).padStart(2, '0');
    const sign = offset < 0 ? '-' : '+';
    const zone = `${sign}${pad(Math.abs(offset))}:00`;
    const stamp = local.toISOString().slice(0, 19); // 2026-12-09T17:48:42
    const name = stamp.replace(/[-T:]/g, '');       // 20261209174842

    const body = `+++\ndate = "${stamp}${zone}"\ntags = [${env.TAGS ?? '"hoge"'}]\ntitle = ""\n+++\n\n${text}\n`;
    const path = `${env.DIR || 'content/hoge'}/${name}.md`;
    const res = await fetch(`https://api.github.com/repos/${env.REPO}/contents/${path}`, {
      method: 'PUT',
      headers: {
        Authorization: `Bearer ${env.GITHUB_TOKEN}`,
        'Content-Type': 'application/json',
        'User-Agent': 'email-worker',
        Accept: 'application/vnd.github+json',
      },
      body: JSON.stringify({
        message: `post: ${stamp}`,
        content: btoa(unescape(encodeURIComponent(body))),
        branch: env.BRANCH || 'main',
      }),
    });
    if (!res.ok) throw new Error(`GitHub API ${res.status}: ${await res.text()}`);
  },
};

async function streamToText(stream) {
  const reader = stream.getReader();
  const chunks = [];
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
  }
  const merged = new Uint8Array(chunks.reduce((n, c) => n + c.length, 0));
  let at = 0;
  for (const c of chunks) {
    merged.set(c, at);
    at += c.length;
  }
  return new TextDecoder().decode(merged);
}

// The text/plain part of a mail, decoded. Plain and multipart mails work.
function extractPlainText(raw) {
  const split = raw.indexOf('\r\n\r\n');
  if (split === -1) return raw;
  const headers = raw.slice(0, split);
  const body = raw.slice(split + 4);
  const type = (headers.match(/(?:^|\r\n)Content-Type:\s*([^\r\n;]+)/i)?.[1] ?? 'text/plain').trim().toLowerCase();

  if (type === 'text/plain') return decodeBody(headers, body);
  if (type.startsWith('multipart/')) {
    const boundary = headers.match(/boundary="?([^";\r\n]+)"?/i)?.[1];
    if (!boundary) return body;
    for (const part of body.split('--' + boundary.trim())) {
      if (!/content-type:\s*text\/plain/i.test(part)) continue;
      const at = part.indexOf('\r\n\r\n');
      if (at !== -1) return decodeBody(part.slice(0, at), part.slice(at + 4));
    }
  }
  return body;
}

function decodeBody(headers, body) {
  const enc = (headers.match(/(?:^|\r\n)Content-Transfer-Encoding:\s*([^\r\n]+)/i)?.[1] ?? '7bit').trim().toLowerCase();
  if (enc === 'quoted-printable') return utf8(body.replace(/=\r?\n/g, '').replace(/=([0-9A-F]{2})/gi, (_, h) => String.fromCharCode(parseInt(h, 16))));
  if (enc === 'base64') return utf8(atob(body.replace(/\s/g, '')));
  return body;
}

function utf8(binary) {
  return new TextDecoder('utf-8').decode(Uint8Array.from(binary, c => c.charCodeAt(0)));
}
