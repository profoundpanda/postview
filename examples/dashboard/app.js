// A minimal Postview dashboard with no build step. It covers every page the server
// sends people to (see docs/dashboard.md), and nothing else.

const page = document.getElementById('page')
const params = new URLSearchParams(location.search)

async function api(method, path, body) {
  const init = { method, credentials: 'same-origin', headers: {} }
  if (body instanceof Blob) {
    init.body = body
    init.headers['Content-Type'] = 'application/octet-stream'
  } else if (body !== undefined) {
    init.body = JSON.stringify(body)
    init.headers['Content-Type'] = 'application/json'
  }
  const res = await fetch(`/api/v1${path}`, init)
  if (res.status === 204) return undefined
  const data = await res.json().catch(() => ({}))
  if (!res.ok) throw new Error(data.message || res.statusText)
  return data
}

const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)
const show = (html) => (page.innerHTML = html)
const fail = (e) => show(`<p class="error">${esc(e.message || e)}</p>`)
// Only same-site paths: anything else would let a link send a signed-in person to
// another site, or run a javascript: URL on this one. Parsing the way the browser will
// catches tricks a string check misses, such as /<tab>/evil.com becoming //evil.com.
// The parsed path can itself start with // (/..//evil.com), and is refused then too.
function safeNext(next) {
  try {
    const url = new URL(next || '/', location.origin)
    return url.origin === location.origin && !url.pathname.startsWith('//') ? url.pathname + url.search + url.hash : '/'
  } catch {
    return '/'
  }
}
const goToLogin = () => location.replace(`/login?next=${encodeURIComponent(location.pathname + location.search)}`)

async function sha256(file) {
  const digest = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('')
}

function login(session) {
  const next = safeNext(params.get('next'))
  if (session.user) return location.replace(next)
  const error = params.get('error') ? `<p class="error">${esc(params.get('error'))}</p>` : ''
  if (session.setupNeeded) return show(`<h1>Sign in</h1>${error}<p>This instance isn't set up yet. Open the setup link printed in the server logs.</p>`)
  const buttons = session.providers
    .map((p) => `<p><a class="button primary" href="${esc(p.startUrl)}?next=${encodeURIComponent(next)}">Continue with ${esc(p.name)}</a></p>`)
    .join('')
  show(`<h1>Sign in</h1>${error}${buttons || '<p>No sign-in method is configured.</p>'}`)
}

async function setup(session) {
  if (!session.setupNeeded) return location.replace('/')
  const token = params.get('token') || ''
  const status = await api('GET', `/setup?token=${encodeURIComponent(token)}`)
  const checks = status.checks.map((c) => `<li>${c.ok ? '✓' : '✗'} ${esc(c.label)}${c.detail ? `: ${esc(c.detail)}` : ''}</li>`).join('')
  const buttons = session.providers
    .map((p) => `<p><a class="button primary" href="${esc(p.startUrl)}?setup=${encodeURIComponent(token)}&next=/">Sign in with ${esc(p.name)} to become the administrator</a></p>`)
    .join('')
  show(`<h1>Set up ${esc(session.appName)}</h1><ul>${checks}</ul>${buttons || '<p>Configure Google sign-in first.</p>'}`)
}

async function consent(session) {
  const info = await api('GET', `/oauth/consent${location.search}`)
  if (info.redirect) return location.assign(info.redirect)
  show(`<h1>Connect ${esc(info.client.name)}?</h1>
    <p><strong>${esc(info.client.name)}</strong> (${esc(info.client.redirectHost)}) will be able to publish, update and share artifacts as
    <strong>${esc(session.user.email)}</strong>, and see the artifacts you can see.</p>
    <button data-approve="false">Cancel</button> <button class="primary" data-approve="true">Allow</button>`)
  for (const b of page.querySelectorAll('button')) {
    b.onclick = async () => {
      try {
        const { redirect } = await api('POST', '/oauth/consent', { query: location.search.slice(1), approve: b.dataset.approve === 'true' })
        location.assign(redirect)
      } catch (e) {
        fail(e)
      }
    }
  }
}

function cliLogin(session) {
  const code = params.get('code') || ''
  const device = params.get('device') || ''
  show(`<h1>Sign in the command line?</h1>
    <p>The CLI${device ? ` on ${esc(device)}` : ''} will publish as <strong>${esc(session.user.email)}</strong>. Only continue if you just ran the login command.</p>
    <p><code>${esc(code.slice(0, 4).toUpperCase())}-${esc(code.slice(4, 8).toUpperCase())}</code></p>
    <button class="primary">Sign in</button>`)
  page.querySelector('button').onclick = () =>
    api('POST', '/cli/approve', { code, device })
      .then(() => show('<h1>You’re signed in</h1><p>Return to your terminal.</p>'))
      .catch(fail)
}

async function uploadLink(id) {
  const link = await api('GET', `/upload-links/${encodeURIComponent(id)}`)
  if (link.result) {
    const a = link.result.artifact
    return show(`<h1>Already uploaded</h1><p>This link has been used. <a href="/a/${esc(a.slug)}">Open ${esc(a.title)}</a></p>`)
  }
  show(`<h1>${esc(link.options.title || 'Upload files')}</h1><p>Your assistant asked you to upload files here.</p>
    <p><input type="file" multiple /></p><button class="primary">Publish</button>`)
  page.querySelector('button').onclick = async () => {
    try {
      const files = await Promise.all([...page.querySelector('input').files].map(async (file) => ({ file, path: file.name, hash: await sha256(file) })))
      const { missing } = await api('POST', '/artifacts/negotiate', { files: files.map((f) => ({ hash: f.hash })) })
      for (const f of files.filter((f) => missing.includes(f.hash))) await api('PUT', `/blobs/${f.hash}`, f.file)
      const res = await api('POST', `/upload-links/${encodeURIComponent(id)}`, { files: files.map((f) => ({ path: f.path, hash: f.hash, size: f.file.size })) })
      location.assign(`/a/${res.artifact.slug}`)
    } catch (e) {
      fail(e)
    }
  }
}

async function artifact(slug) {
  const a = await api('GET', `/artifacts/${encodeURIComponent(slug)}`)
  show(`<h1>${esc(a.title)}</h1><p>${esc(a.description)}</p>
    <p><a class="button primary" href="${esc(a.url)}">Open</a></p>
    <p>Access: <code>${esc(a.access)}</code> · version ${esc(a.currentVersion)}</p>`)
}

async function home() {
  const { artifacts } = await api('GET', '/artifacts')
  const items = artifacts.map((a) => `<li><a href="/a/${esc(a.slug)}">${esc(a.title)}</a></li>`).join('')
  show(`<h1>Artifacts</h1>${items ? `<ul>${items}</ul>` : '<p>Nothing published yet.</p>'}`)
}

async function main() {
  const session = await api('GET', '/session')
  document.title = session.appName
  document.getElementById('app-name').textContent = session.appName
  if (session.user) {
    document.getElementById('who').innerHTML = `${esc(session.user.email)} <button id="sign-out">Sign out</button>`
    document.getElementById('sign-out').onclick = async () => {
      const res = await fetch('/auth/logout', { method: 'POST', credentials: 'same-origin' }).catch((e) => e)
      if (res instanceof Response && res.ok) location.assign('/login')
      else fail(new Error(`Signing out failed${res instanceof Response ? ` (${res.status})` : ''}. Try again.`))
    }
  }

  const path = location.pathname
  if (path === '/login') return login(session)
  if (path === '/setup') return setup(session)
  if (!session.user) return goToLogin()
  if (path === '/oauth/consent') return consent(session)
  if (path === '/cli/login') return cliLogin(session)
  if (path.startsWith('/upload/')) return uploadLink(decodeURIComponent(path.slice('/upload/'.length)))
  if (path.startsWith('/a/')) return artifact(decodeURIComponent(path.slice('/a/'.length)))
  return home()
}

main().catch(fail)
