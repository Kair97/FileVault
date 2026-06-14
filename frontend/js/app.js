// ─── FileVault SPA ──────────────────────────────────────────────────────
(() => {
  // Inject brand logos.
  document.getElementById("brand-logo").innerHTML = ICONS.shield;
  document.getElementById("brand-logo-2").innerHTML = ICONS.shield;

  const $ = (sel, root = document) => root.querySelector(sel);
  const view = $("#view");

  const NAV = [
    { key: "dashboard", label: "Dashboard", icon: ICONS.dashboard, title: "Dashboard", sub: "Overview of your vault" },
    { key: "files", label: "Files", icon: ICONS.files, title: "File Explorer", sub: "Upload, browse and version your files" },
    { key: "teams", label: "Teams", icon: ICONS.teams, title: "Team Management", sub: "Members, roles and shared files" },
    { key: "audit", label: "Audit Log", icon: ICONS.audit, title: "Audit Log", sub: "Immutable trail of every action" },
  ];

  let state = { view: "dashboard", files: [], gridMode: "grid", teams: [], activeTeam: null };

  // ─── Helpers ──────────────────────────────────────────────────────────
  const fmtBytes = (n) => {
    n = Number(n) || 0;
    if (n < 1024) return n + " B";
    const u = ["KB", "MB", "GB", "TB"]; let i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
    return n.toFixed(1) + " " + u[i];
  };
  const fmtDate = (iso) => {
    if (!iso) return "—";
    const d = new Date(iso.replace(" ", "T"));
    if (isNaN(d)) return iso;
    const diff = (Date.now() - d.getTime()) / 1000;
    if (diff < 60) return "just now";
    if (diff < 3600) return Math.floor(diff / 60) + "m ago";
    if (diff < 86400) return Math.floor(diff / 3600) + "h ago";
    if (diff < 604800) return Math.floor(diff / 86400) + "d ago";
    return d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
  };
  const initials = (s) => (s || "?").trim().split(/\s+/).map(w => w[0]).slice(0, 2).join("").toUpperCase();
  const ext = (name) => { const m = (name || "").match(/\.([a-z0-9]+)$/i); return m ? m[1].toUpperCase() : "FILE"; };
  const COLORS = ["#6366f1", "#8b5cf6", "#ec4899", "#f59e0b", "#10b981", "#0ea5e9", "#ef4444"];
  const colorFor = (s) => { let h = 0; for (const c of (s || "")) h = (h * 31 + c.charCodeAt(0)) >>> 0; return COLORS[h % COLORS.length]; };

  // ─── Auth ─────────────────────────────────────────────────────────────
  function setupAuth() {
    const tabs = document.querySelectorAll(".auth-tab");
    const nameField = $("#name-field");
    const form = $("#auth-form");
    const submit = $("#auth-submit");
    const errBox = $("#auth-error");
    let mode = "login";

    tabs.forEach(t => t.addEventListener("click", () => {
      mode = t.dataset.mode;
      tabs.forEach(x => x.classList.toggle("active", x === t));
      nameField.style.display = mode === "register" ? "block" : "none";
      submit.textContent = mode === "register" ? "Create account" : "Sign in";
      errBox.textContent = "";
    }));

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      errBox.textContent = "";
      const fd = new FormData(form);
      const body = { email: fd.get("email"), password: fd.get("password") };
      submit.disabled = true;
      submit.innerHTML = '<span class="spinner"></span>';
      try {
        const resp = mode === "register"
          ? await API.register({ ...body, name: fd.get("name") })
          : await API.login(body);
        API.setSession(resp.token, resp.user);
        boot();
      } catch (err) {
        errBox.textContent = err.message;
      } finally {
        submit.disabled = false;
        submit.textContent = mode === "register" ? "Create account" : "Sign in";
      }
    });
  }

  // ─── Shell ────────────────────────────────────────────────────────────
  function renderShell() {
    const navItems = document.querySelectorAll('.nav-item[data-view]');
    navItems.forEach((a, i) => {
      const n = NAV[i];
      a.dataset.view = n.key;
      a.innerHTML = n.icon + "<span>" + n.label + "</span>";
      a.addEventListener("click", () => navigate(n.key));
    });
    $("#logout-btn").innerHTML = ICONS.logout + "<span>Sign out</span>";
    $("#logout-btn").addEventListener("click", () => { API.clear(); location.reload(); });
    $("#menu-btn").innerHTML = ICONS.menu;
    $("#menu-btn").addEventListener("click", () => $("#sidebar").classList.toggle("open"));

    const user = API.getUser() || {};
    $("#user-name").textContent = user.name || user.email || "User";
    $("#user-email").textContent = user.email || "";
    $("#user-avatar").textContent = initials(user.name || user.email);
  }

  function navigate(key) {
    state.view = key;
    const n = NAV.find(x => x.key === key);
    document.querySelectorAll('.nav-item[data-view]').forEach(a =>
      a.classList.toggle("active", a.dataset.view === key));
    $("#page-title").textContent = n.title;
    $("#page-sub").textContent = n.sub;
    $("#topbar-actions").innerHTML = "";
    $("#sidebar").classList.remove("open");
    views[key]();
  }

  const skeletons = (n) => '<div class="stat-grid">' + Array(n).fill('<div class="skeleton"></div>').join("") + "</div>";

  // ─── Views ────────────────────────────────────────────────────────────
  const views = {
    async dashboard() {
      view.innerHTML = skeletons(4);
      try {
        const [stats, activity] = await Promise.all([API.stats(), API.myActivity(8)]);
        const cards = [
          { ico: ICONS.files, val: stats.total_files, lbl: "Total files" },
          { ico: ICONS.versions, val: stats.total_versions, lbl: "Versions tracked" },
          { ico: ICONS.teams, val: stats.team_members, lbl: "Team memberships" },
          { ico: ICONS.storage, val: fmtBytes(stats.storage_used), lbl: "Storage used" },
        ];
        view.innerHTML = `
          <div class="stat-grid">
            ${cards.map(c => `<div class="stat-card glass">
              <div class="ico">${c.ico}</div>
              <div class="val">${escapeHtml(c.val)}</div>
              <div class="lbl">${c.lbl}</div>
            </div>`).join("")}
          </div>
          <div class="section-title"><span class="h">Recent activity</span></div>
          <div class="panel glass">${activityTimeline(activity.entries)}</div>`;
      } catch (err) { view.innerHTML = errorState(err); }
    },

    async files() {
      $("#topbar-actions").innerHTML = `<button class="btn btn-primary" id="upload-top">${ICONS.upload}<span>Upload</span></button>`;
      view.innerHTML = '<div class="skeleton" style="height:200px"></div>';
      try {
        const data = await API.listFiles();
        state.files = data.files || [];
        renderFiles();
      } catch (err) { view.innerHTML = errorState(err); }
    },

    async teams() {
      $("#topbar-actions").innerHTML = `<button class="btn btn-primary" id="new-team">${ICONS.plus}<span>New team</span></button>`;
      view.innerHTML = '<div class="skeleton" style="height:160px"></div>';
      try {
        const data = await API.teams();
        state.teams = data.teams || [];
        renderTeams();
      } catch (err) { view.innerHTML = errorState(err); }
    },

    async audit() {
      view.innerHTML = '<div class="skeleton" style="height:300px"></div>';
      try {
        const data = await API.audit(150);
        view.innerHTML = `<div class="panel glass">${activityTimeline(data.entries, true)}</div>`;
      } catch (err) { view.innerHTML = errorState(err); }
    },
  };

  // ─── Files rendering ──────────────────────────────────────────────────
  function renderFiles() {
    const list = state.files;
    view.innerHTML = `
      <div class="toolbar">
        <div class="search">${ICONS.search}<input id="file-search" placeholder="Search files…" /></div>
        <div class="toggle-group">
          <button id="grid-btn" class="${state.gridMode === "grid" ? "active" : ""}">${ICONS.grid}</button>
          <button id="list-btn" class="${state.gridMode === "list" ? "active" : ""}">${ICONS.list}</button>
        </div>
      </div>
      <div class="dropzone" id="dropzone">
        <div class="dz-ico">${ICONS.upload}</div>
        <b>Drop files here or click to upload</b>
        <p>New uploads of an existing name create a new version automatically</p>
        <input type="file" id="file-input" hidden />
      </div>
      <div class="file-grid ${state.gridMode === "list" ? "list" : ""}" id="file-grid"></div>`;

    const grid = $("#file-grid");
    if (!list.length) {
      grid.innerHTML = emptyState(ICONS.files, "No files yet", "Upload your first file to get started.");
    } else {
      grid.innerHTML = list.map(fileCard).join("");
      grid.querySelectorAll(".file-card").forEach(c =>
        c.addEventListener("click", () => openFileModal(c.dataset.id)));
    }

    // Search
    $("#file-search").addEventListener("input", debounce(async (e) => {
      const q = e.target.value.trim();
      try {
        const data = await API.listFiles(q);
        state.files = data.files || [];
        const g = $("#file-grid");
        g.innerHTML = state.files.length ? state.files.map(fileCard).join("")
          : emptyState(ICONS.search, "No matches", "Try a different search term.");
        g.querySelectorAll(".file-card").forEach(c => c.addEventListener("click", () => openFileModal(c.dataset.id)));
      } catch (err) { toast(err.message, "error"); }
    }, 250));

    // Grid / list toggle
    $("#grid-btn").addEventListener("click", () => { state.gridMode = "grid"; renderFiles(); });
    $("#list-btn").addEventListener("click", () => { state.gridMode = "list"; renderFiles(); });

    // Upload wiring
    const input = $("#file-input");
    const dz = $("#dropzone");
    dz.addEventListener("click", () => input.click());
    input.addEventListener("change", () => { if (input.files[0]) doUpload(input.files[0]); });
    ["dragover", "dragenter"].forEach(ev => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.add("drag"); }));
    ["dragleave", "drop"].forEach(ev => dz.addEventListener(ev, (e) => { e.preventDefault(); dz.classList.remove("drag"); }));
    dz.addEventListener("drop", (e) => { const f = e.dataTransfer.files[0]; if (f) doUpload(f); });
    const top = $("#upload-top"); if (top) top.addEventListener("click", () => input.click());
  }

  function fileCard(f) {
    const c = colorFor(f.name);
    const lock = f.locked_by ? `<div class="lock-badge">${ICONS.lock}<span>Locked</span></div>` : "";
    return `<div class="file-card glass" data-id="${f.id}">
      ${lock}
      <div class="file-icon" style="background:linear-gradient(135deg,${c},${c}cc)">${escapeHtml(ext(f.name))}</div>
      <div class="file-body">
        <div class="fname">${escapeHtml(f.name)}</div>
        <div class="fmeta">
          <span>${fmtBytes(f.size)}</span>
          <span class="badge v">v${f.latest_version}</span>
          <span>${fmtDate(f.updated_at)}</span>
        </div>
      </div>
    </div>`;
  }

  async function doUpload(file) {
    const fd = new FormData();
    fd.append("file", file);
    fd.append("name", file.name);
    // If a file with the same name exists, upload as a new version of it.
    const existing = state.files.find(f => f.name === file.name);
    if (existing) fd.append("file_id", existing.id);
    fd.append("message", existing ? "Updated " + file.name : "Initial upload");
    toast(`Uploading ${file.name}…`, "info");
    try {
      const res = await API.upload("/api/files", fd);
      toast(res.deduplicated ? "Uploaded (deduplicated — identical content)" : `Saved ${file.name} as v${res.version}`, "success");
      views.files();
    } catch (err) { toast(err.message, "error"); }
  }

  // ─── File modal (details + versions) ──────────────────────────────────
  async function openFileModal(id) {
    const root = $("#modal-root");
    root.innerHTML = `<div class="modal-overlay"><div class="modal"><div class="modal-body"><div class="skeleton" style="height:200px"></div></div></div></div>`;
    root.querySelector(".modal-overlay").addEventListener("click", (e) => { if (e.target === e.currentTarget) root.innerHTML = ""; });

    try {
      const [meta, versionsData] = await Promise.all([API.get(`/api/files/${id}`), API.fileVersions(id)]);
      const f = meta.file;
      const versions = versionsData.versions || [];
      const c = colorFor(f.name);
      const locked = !!f.locked_by;

      root.querySelector(".modal").innerHTML = `
        <div class="modal-head">
          <div class="ttl">
            <div class="file-icon" style="margin:0;background:linear-gradient(135deg,${c},${c}cc)">${escapeHtml(ext(f.name))}</div>
            <div><h3>${escapeHtml(f.name)}</h3><div class="sub">${fmtBytes(f.size)} · v${f.latest_version} · ${escapeHtml(f.mime_type || "file")}</div></div>
          </div>
          <button class="x" id="modal-close">${ICONS.close}</button>
        </div>
        <div class="modal-body">
          <div class="tabs">
            <button class="active" data-tab="details">Details</button>
            <button data-tab="versions">Versions (${versions.length})</button>
          </div>
          <div id="tab-body"></div>
        </div>`;

      $("#modal-close").addEventListener("click", () => root.innerHTML = "");

      const tabBody = $("#tab-body");
      const renderTab = (tab) => {
        document.querySelectorAll(".tabs button").forEach(b => b.classList.toggle("active", b.dataset.tab === tab));
        tabBody.innerHTML = tab === "details" ? detailsTab(f, locked) : versionsTab(f, versions);
        wireTab(tab, f, versions);
      };
      document.querySelectorAll(".tabs button").forEach(b => b.addEventListener("click", () => renderTab(b.dataset.tab)));
      renderTab("details");
    } catch (err) {
      toast(err.message, "error");
      root.innerHTML = "";
    }
  }

  function detailsTab(f, locked) {
    const rows = [
      ["File ID", f.id], ["SHA-256", f.sha256], ["Size", fmtBytes(f.size)],
      ["MIME type", f.mime_type || "—"], ["Latest version", "v" + f.latest_version],
      ["Lock status", locked ? "🔒 Locked" : "🔓 Unlocked"],
      ["Created", fmtDate(f.created_at)], ["Updated", fmtDate(f.updated_at)],
    ];
    return `
      <div class="meta-grid">
        ${rows.map(([k, v]) => `<div><div class="k">${k}</div><div class="val">${escapeHtml(v)}</div></div>`).join("")}
      </div>
      <div class="tl-actions" style="margin-top:22px">
        <a class="btn btn-primary btn-sm" href="${API.downloadURL(f.id)}" download>${ICONS.download}<span>Download</span></a>
        <button class="btn btn-ghost btn-sm" id="lock-toggle">${locked ? ICONS.unlock : ICONS.lock}<span>${locked ? "Unlock" : "Lock"}</span></button>
        <button class="btn btn-danger btn-sm" id="delete-file">${ICONS.trash}<span>Delete</span></button>
      </div>`;
  }

  function versionsTab(f, versions) {
    if (!versions.length) return emptyState(ICONS.versions, "No versions", "This file has no recorded versions.");
    const opts = versions.map(v => `<option value="${v.version_number}">v${v.version_number}</option>`).join("");
    return `
      <div style="display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-bottom:8px">
        <span class="k">Compare</span>
        <select id="cmp-from" class="field" style="width:auto;padding:7px 10px;border-radius:8px;background:rgba(0,0,0,.25);border:1px solid var(--border);color:var(--text)">${opts}</select>
        <span class="k">→</span>
        <select id="cmp-to" class="field" style="width:auto;padding:7px 10px;border-radius:8px;background:rgba(0,0,0,.25);border:1px solid var(--border);color:var(--text)">${opts}</select>
        <button class="btn btn-ghost btn-sm" id="cmp-run">Show diff</button>
      </div>
      <div id="diff-out"></div>
      <div class="timeline" style="margin-top:18px">
        ${versions.map((v, i) => `
          <div class="tl-item ${i === 0 ? "" : "dim"}">
            <div class="tl-head">
              <b>Version ${v.version_number}</b>
              ${i === 0 ? '<span class="badge v">latest</span>' : ""}
              <span class="tl-time">${fmtDate(v.created_at)}</span>
            </div>
            <div class="tl-msg">${escapeHtml(v.message || "No message")} · ${fmtBytes(v.size)}</div>
            <div class="tl-actions">
              <a class="btn btn-ghost btn-sm" href="${API.downloadURL(f.id, v.version_number)}" download>${ICONS.download}<span>Download</span></a>
              ${i === 0 ? "" : `<button class="btn btn-ghost btn-sm" data-revert="${v.version_number}">${ICONS.revert}<span>Revert to this</span></button>`}
            </div>
          </div>`).join("")}
      </div>`;
  }

  function wireTab(tab, f, versions) {
    if (tab === "details") {
      $("#lock-toggle").addEventListener("click", async (e) => {
        const locking = e.currentTarget.textContent.includes("Lock");
        try {
          await API.post(`/api/files/${f.id}/${locking ? "lock" : "unlock"}`);
          toast(locking ? "File locked" : "File unlocked", "success");
          openFileModal(f.id);
          views.files();
        } catch (err) { toast(err.message, "error"); }
      });
      $("#delete-file").addEventListener("click", async () => {
        if (!confirm(`Delete "${f.name}" and all its versions?`)) return;
        try {
          await API.del(`/api/files/${f.id}`);
          toast("File deleted", "success");
          $("#modal-root").innerHTML = "";
          views.files();
        } catch (err) { toast(err.message, "error"); }
      });
    } else {
      const run = $("#cmp-run");
      if (run) run.addEventListener("click", async () => {
        const from = $("#cmp-from").value, to = $("#cmp-to").value;
        try {
          const d = await API.compare(f.id, from, to);
          $("#diff-out").innerHTML = renderDiff(d);
        } catch (err) { toast(err.message, "error"); }
      });
      document.querySelectorAll("[data-revert]").forEach(btn =>
        btn.addEventListener("click", async () => {
          const v = parseInt(btn.dataset.revert, 10);
          try {
            await API.post(`/api/files/${f.id}/revert`, { version: v });
            toast(`Reverted to v${v}`, "success");
            openFileModal(f.id);
            views.files();
          } catch (err) { toast(err.message, "error"); }
        }));
    }
  }

  function renderDiff(d) {
    if (d.binary) return `<div class="empty" style="padding:24px">Binary content — cannot show a text diff.</div>`;
    if (!d.lines || !d.lines.length) return `<div class="empty" style="padding:24px">No differences.</div>`;
    return `<div style="margin-top:12px;font-size:12px;color:var(--text-dim)">
        <span style="color:var(--green)">+${d.added}</span> &nbsp; <span style="color:var(--red)">−${d.removed}</span>
      </div>
      <div class="diff">${d.lines.map(l => {
        const cls = l.op === "+" ? "add" : l.op === "-" ? "del" : "";
        return `<div class="diff-line ${cls}"><span class="op">${l.op}</span><span>${escapeHtml(l.text)}</span></div>`;
      }).join("")}</div>`;
  }

  // ─── Teams rendering ──────────────────────────────────────────────────
  function renderTeams() {
    const teams = state.teams;
    let html = "";
    if (!teams.length) {
      html = emptyState(ICONS.teams, "No teams yet", "Create a team to collaborate and share files.");
    } else {
      html = `<div class="file-grid">${teams.map(t => `
        <div class="file-card glass" data-team="${t.id}">
          <div class="file-icon" style="background:linear-gradient(135deg,${colorFor(t.name)},${colorFor(t.name)}cc)">${escapeHtml(initials(t.name))}</div>
          <div class="fname">${escapeHtml(t.name)}</div>
          <div class="fmeta"><span>${t.member_count} member${t.member_count == 1 ? "" : "s"}</span><span>${fmtDate(t.created_at)}</span></div>
        </div>`).join("")}</div>`;
    }
    view.innerHTML = html + `<div id="team-detail"></div>`;
    view.querySelectorAll("[data-team]").forEach(c => c.addEventListener("click", () => openTeam(c.dataset.team)));
    const nt = $("#new-team");
    if (nt) nt.addEventListener("click", createTeamPrompt);
  }

  async function createTeamPrompt() {
    const name = prompt("Team name:");
    if (!name) return;
    try {
      await API.post("/api/teams", { name });
      toast("Team created", "success");
      views.teams();
    } catch (err) { toast(err.message, "error"); }
  }

  async function openTeam(id) {
    const team = state.teams.find(t => t.id === id);
    const box = $("#team-detail");
    box.innerHTML = '<div class="skeleton" style="height:160px;margin-top:24px"></div>';
    try {
      const data = await API.members(id);
      const members = data.members || [];
      box.innerHTML = `
        <div class="section-title"><span class="h">${escapeHtml(team ? team.name : "Team")} — members</span></div>
        <div class="panel glass" style="margin-bottom:18px">
          <div style="display:flex;gap:10px;flex-wrap:wrap;margin-bottom:16px">
            <input id="invite-email" placeholder="Invite by email…" style="flex:1;min-width:200px;padding:10px 12px;border-radius:10px;background:rgba(0,0,0,.25);border:1px solid var(--border);color:var(--text)" />
            <select id="invite-role" style="padding:10px 12px;border-radius:10px;background:rgba(0,0,0,.25);border:1px solid var(--border);color:var(--text)">
              <option value="viewer">Viewer</option><option value="editor">Editor</option><option value="admin">Admin</option>
            </select>
            <button class="btn btn-primary btn-sm" id="invite-btn">${ICONS.plus}<span>Invite</span></button>
          </div>
          <table>
            <thead><tr><th>Member</th><th>Email</th><th>Role</th><th></th></tr></thead>
            <tbody>
              ${members.map(m => `<tr>
                <td><div style="display:flex;align-items:center;gap:10px"><div class="avatar" style="width:28px;height:28px;font-size:11px;background:linear-gradient(135deg,${colorFor(m.name || m.email)},${colorFor(m.name || m.email)}cc)">${escapeHtml(initials(m.name || m.email))}</div>${escapeHtml(m.name || "—")}</div></td>
                <td style="color:var(--text-dim)">${escapeHtml(m.email)}</td>
                <td><span class="badge ${m.role}">${m.role}</span></td>
                <td style="text-align:right"><button class="btn btn-ghost btn-sm" data-remove="${m.user_id}">Remove</button></td>
              </tr>`).join("")}
            </tbody>
          </table>
        </div>`;

      $("#invite-btn").addEventListener("click", async () => {
        const email = $("#invite-email").value.trim();
        const role = $("#invite-role").value;
        if (!email) return;
        try {
          await API.post(`/api/teams/${id}/members`, { email, role });
          toast("Member invited", "success");
          openTeam(id);
        } catch (err) { toast(err.message, "error"); }
      });
      box.querySelectorAll("[data-remove]").forEach(b => b.addEventListener("click", async () => {
        try {
          await API.del(`/api/teams/${id}/members/${b.dataset.remove}`);
          toast("Member removed", "success");
          openTeam(id);
        } catch (err) { toast(err.message, "error"); }
      }));
      box.scrollIntoView({ behavior: "smooth", block: "nearest" });
    } catch (err) { box.innerHTML = errorState(err); }
  }

  // ─── Shared fragments ────────────────────────────────────────────────
  function activityTimeline(entries, showResource) {
    entries = entries || [];
    if (!entries.length) return emptyState(ICONS.audit, "No activity", "Actions you take will appear here.");
    return `<div class="timeline">${entries.map(e => `
      <div class="tl-item">
        <div class="tl-head">
          <b>${escapeHtml(actionLabel(e.action))}</b>
          <span class="badge viewer">${escapeHtml(e.resource_type)}</span>
          <span class="tl-time">${fmtDate(e.created_at)}</span>
        </div>
        <div class="tl-msg">by ${escapeHtml(e.user_name || "system")}${showResource && e.resource_id ? " · " + escapeHtml(e.resource_id) : ""}</div>
      </div>`).join("")}</div>`;
  }
  const actionLabel = (a) => ({
    "user.register": "Account created", "user.login": "Signed in",
    "file.upload": "Uploaded a file", "file.delete": "Deleted a file",
    "file.revert": "Reverted a version", "file.lock": "Locked a file",
    "file.unlock": "Unlocked a file", "file.resolve_conflict": "Resolved a conflict",
    "team.create": "Created a team", "team.add_member": "Added a member",
    "team.remove_member": "Removed a member", "team.set_role": "Changed a role",
  })[a] || a;

  const emptyState = (icon, title, sub) =>
    `<div class="empty"><div class="e-ico">${icon}</div><b>${title}</b><div>${sub}</div></div>`;
  const errorState = (err) =>
    `<div class="empty"><div class="e-ico">${ICONS.audit}</div><b>Something went wrong</b><div>${escapeHtml(err.message)}</div></div>`;

  function debounce(fn, ms) { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; }

  // ─── Boot ─────────────────────────────────────────────────────────────
  function boot() {
    if (!API.getToken()) {
      $("#auth-screen").classList.remove("hidden");
      $("#app").classList.add("hidden");
      return;
    }
    $("#auth-screen").classList.add("hidden");
    $("#app").classList.remove("hidden");
    renderShell();
    navigate("dashboard");
  }

  setupAuth();
  boot();
})();
