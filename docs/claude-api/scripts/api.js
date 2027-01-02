// Sends the requests of the trials as the demo approver.
const base = process.env.API_URL ?? 'http://127.0.0.1:18081';

async function signIn() {
  const body = JSON.stringify({ username: 'demo-onay', password: 'demo-onay' });
  const response = await fetch(base + '/session', { method: 'POST', body });
  if (!response.ok) throw new Error(`cannot sign in: ${response.status}`);
  return response.headers.get('set-cookie').split(';')[0];
}

// One session is enough for all requests, also for those at the same time.
let cookie;
async function send(path, options) {
  cookie ??= signIn();
  return fetch(base + path, { ...options, headers: { cookie: await cookie } });
}

exports.get = (path) => send(path);
exports.post = (path, body) => send(path, { method: 'POST', body: JSON.stringify(body) });
