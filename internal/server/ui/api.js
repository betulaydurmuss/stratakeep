// Talks to the server. A token in the address of the page goes along with
// every request.

const token = new URLSearchParams(location.search).get("token");
const headers = token ? { Authorization: "Bearer " + token } : {};

async function call(path, options = {}) {
  const res = await fetch(path, { ...options, headers });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error ?? `the server answered ${res.status}`);
  return body;
}

export const get = (path, query) => call("api/" + path + (query ? "?" + new URLSearchParams(query) : ""));
export const post = (path, body) => call("api/" + path, { method: "POST", body: JSON.stringify(body) });

// The browser cannot send headers along with a stream.
export const stream = () => new EventSource("api/live" + (token ? "?" + new URLSearchParams({ token }) : ""));
