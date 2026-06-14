// Thin fetch() wrapper around the REST gateway. Persists the JWT in
// localStorage and attaches it to every request.
const API = (() => {
  const TOKEN_KEY = "fv_token";
  const USER_KEY = "fv_user";

  const getToken = () => localStorage.getItem(TOKEN_KEY);
  const setSession = (token, user) => {
    localStorage.setItem(TOKEN_KEY, token);
    localStorage.setItem(USER_KEY, JSON.stringify(user));
  };
  const getUser = () => {
    try { return JSON.parse(localStorage.getItem(USER_KEY)); } catch { return null; }
  };
  const clear = () => { localStorage.removeItem(TOKEN_KEY); localStorage.removeItem(USER_KEY); };

  async function request(method, path, body, isForm) {
    const headers = {};
    const token = getToken();
    if (token) headers["Authorization"] = "Bearer " + token;
    let payload = body;
    if (body && !isForm) {
      headers["Content-Type"] = "application/json";
      payload = JSON.stringify(body);
    }
    const res = await fetch(path, { method, headers, body: payload });
    if (res.status === 401 && !path.includes("/auth/")) {
      clear();
      location.reload();
      throw new Error("session expired");
    }
    const ctype = res.headers.get("Content-Type") || "";
    if (ctype.includes("application/json")) {
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "request failed");
      return data;
    }
    if (!res.ok) throw new Error("request failed (" + res.status + ")");
    return res;
  }

  return {
    getToken, getUser, setSession, clear,
    get: (p) => request("GET", p),
    post: (p, b) => request("POST", p, b),
    patch: (p, b) => request("PATCH", p, b),
    del: (p) => request("DELETE", p),
    upload: (p, formData) => request("POST", p, formData, true),
    // Auth
    register: (b) => request("POST", "/api/auth/register", b),
    login: (b) => request("POST", "/api/auth/login", b),
    // Files
    listFiles: (q) => request("GET", "/api/files" + (q ? "?q=" + encodeURIComponent(q) : "")),
    stats: () => request("GET", "/api/stats"),
    fileVersions: (id) => request("GET", `/api/files/${id}/versions`),
    compare: (id, from, to) => request("GET", `/api/files/${id}/compare?from=${from}&to=${to}`),
    downloadURL: (id, v) => `/api/files/${id}/download${v ? "?version=" + v : ""}`,
    // Teams
    teams: () => request("GET", "/api/teams"),
    members: (id) => request("GET", `/api/teams/${id}/members`),
    // Audit
    audit: (limit) => request("GET", "/api/audit?limit=" + (limit || 100)),
    myActivity: (limit) => request("GET", "/api/audit/me?limit=" + (limit || 20)),
  };
})();
