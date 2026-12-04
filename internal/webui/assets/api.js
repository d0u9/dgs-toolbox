// Every JSON request decodes the body once. Callers that need a structured
// rejection (such as a retry with confirmation) can inspect error.body.
export async function readJSON(url, options) {
  const response = await fetch(url, options);
  const body = await response.json().catch(() => ({}));
  return { response, body };
}

export async function getJSON(url, options) {
  const { response, body } = await readJSON(url, options);
  if (!response.ok) {
    const error = new Error(body?.error || [response.status, response.statusText].filter(Boolean).join(" "));
    error.status = response.status;
    error.body = body;
    throw error;
  }
  return body;
}

export function send(method, url, type, body, options = {}) {
  const headers = { ...options.headers, "Content-Type": type };
  return getJSON(url, { ...options, method, headers, body });
}

export function sendJSON(method, url, body, options) {
  return send(method, url, "application/json", JSON.stringify(body), options);
}

export function postJSON(url, body, options) {
  return sendJSON("POST", url, body, options);
}
