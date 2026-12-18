(() => {
  'use strict';

  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  const S = {
    setupDone: false,
    authed: false,
    username: '',
    view: 'dashboard',
    dash: null,
    users: [],
    nodes: [],
    settings: null,
  };

  const COPY = {};
  let copySeq = 0;
  function copyBtn(label, text, cls = '') {
    const key = 'c' + (++copySeq);
    COPY[key] = String(text);
    return `<button type="button" class="btn btn-sm ${cls}" data-action="copy" data-key="${key}">${label}</button>`;
  }

  // ---------- icons ----------
  const IC = {
    dash: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>',
    users: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c.8-3.6 3.4-5.5 6.5-5.5s5.7 1.9 6.5 5.5"/><path d="M16 4.5a3.5 3.5 0 0 1 0 7"/><path d="M18 14.8c2 .7 3.2 2.4 3.6 5.2"/></svg>',
    nodes: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><circle cx="7" cy="7.5" r="1" fill="currentColor"/><circle cx="7" cy="16.5" r="1" fill="currentColor"/></svg>',
    settings: '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="3.2"/><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1.03 1.56V21a2 2 0 1 1-4 0v-.09A1.7 1.7 0 0 0 8.9 19.3a1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.7 15a1.7 1.7 0 0 0-1.56-1.03H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.7 8.9a1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.7 1.7 0 0 0 9 4.7a1.7 1.7 0 0 0 1.03-1.56V3a2 2 0 1 1 4 0v.09c0 .68.4 1.3 1.03 1.56a1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.7 1.7 0 0 0 19.4 9c.26.63.88 1.03 1.56 1.03H21a2 2 0 1 1 0 4h-.09c-.68 0-1.3.4-1.51 1z"/></svg>',
    user: '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="8" r="4"/><path d="M4 21c1-4.2 4-6.2 8-6.2s7 2 8 6.2"/></svg>',
  };

  // ---------- format helpers ----------
  const KB = 1024, MB = KB * 1024, GB = MB * 1024, TB = GB * 1024;

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n <= 0) return '0';
    if (n >= TB) return (n / TB).toFixed(2) + ' TB';
    if (n >= GB) return (n / GB).toFixed(2) + ' GB';
    if (n >= MB) return (n / MB).toFixed(1) + ' MB';
    if (n >= KB) return (n / KB).toFixed(0) + ' KB';
    return n + ' B';
  }
  function fmtDate(ts) {
    if (!ts) return 'بدون انقضا';
    try { return new Date(ts * 1000).toLocaleDateString('fa-IR'); } catch (e) { return new Date(ts * 1000).toLocaleDateString(); }
  }
  function fmtDateTime(ts) {
    if (!ts) return '—';
    try { return new Date(ts * 1000).toLocaleString('fa-IR'); } catch (e) { return new Date(ts * 1000).toLocaleString(); }
  }
  function fmtRelative(ts) {
    if (!ts) return 'هرگز';
    const d = Math.floor(Date.now() / 1000) - ts;
    if (d < 60) return 'همین الان';
    if (d < 3600) return Math.floor(d / 60) + ' دقیقه پیش';
    if (d < 86400) return Math.floor(d / 3600) + ' ساعت پیش';
    return Math.floor(d / 86400) + ' روز پیش';
  }
  function userStatus(u) {
    const now = Date.now() / 1000;
    if (!u.enabled) return { cls: 'gray', text: 'غیرفعال' };
    if (u.expire_at && u.expire_at <= now) return { cls: 'amber', text: 'منقضی' };
    if (u.data_limit_bytes > 0 && u.used >= u.data_limit_bytes) return { cls: 'red', text: 'اتمام حجم' };
    return { cls: 'green', text: 'فعال' };
  }

  function toast(msg, type = 'ok') {
    const root = $('#toast-root');
    const el = document.createElement('div');
    el.className = 'toast ' + type;
    el.textContent = msg;
    root.appendChild(el);
    setTimeout(() => { el.remove(); }, 3500);
  }

  async function copyText(text) {
    text = String(text ?? '');
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      toast('در کلیپ‌بورد کپی شد');
    } catch (e) {
      toast('کپی ناموفق بود؛ متن را دستی انتخاب کنید', 'err');
    }
  }

  // ---------- api ----------
  async function api(method, path, body) {
    const opt = { method, credentials: 'same-origin', headers: {} };
    if (body !== undefined) {
      opt.headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    let res;
    try {
      res = await fetch(path, opt);
    } catch (e) {
      throw new Error('ارتباط با سرور برقرار نشد');
    }
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch (e) { /* ignore */ }
    if (!res.ok) {
      const err = new Error((data && data.error) || ('خطای سرور (' + res.status + ')'));
      err.status = res.status;
      throw err;
    }
    return data;
  }

  function panelBase() {
    if (S.settings && S.settings.panel_base_url) return S.settings.panel_base_url.replace(/\/+$/, '');
    return location.origin;
  }
  function subURL(u, format) {
    let url = panelBase() + u.sub_path;
    if (format) url += '?format=' + format;
    return url;
  }

  // ================= AUTH VIEWS =================

  function authShell(inner) {
    return `<div class="auth-wrap"><div class="auth-card">
      <div class="auth-brand"><img src="/icon.svg" alt="SpeedVPN"><div><h1>SpeedVPN</h1><small>پنل مدیریت اکانت‌های VPN</small></div></div>
      ${inner}
    </div></div>`;
  }

  function renderSetup() {
    const params = new URLSearchParams(location.search);
    const token = params.get('token') || '';
    $('#app').innerHTML = authShell(`
      <p class="auth-sub">راه‌اندازی اولیه: حساب مدیر اصلی را بسازید. توکن راه‌اندازی در خروجی اسکریپت نصب و فایل <span class="mono">setup_token.txt</span> چاپ شده است.</p>
      <div id="auth-err"></div>
      <form id="setup-form" autocomplete="off">
        <div class="field"><label>توکن راه‌اندازی</label><input type="text" id="su-token" class="ltr" value="${esc(token)}" placeholder="setup token" required></div>
        <div class="field"><label>نام کاربری مدیر</label><input type="text" id="su-user" class="ltr" placeholder="admin" required maxlength="32"></div>
        <div class="field"><label>رمز عبور (حداقل ۸ کاراکتر)</label><input type="password" id="su-pass" required minlength="8"></div>
        <div class="field"><label>تکرار رمز عبور</label><input type="password" id="su-pass2" required minlength="8"></div>
        <button type="submit" class="btn btn-primary btn-block">ساخت حساب و ورود</button>
      </form>
    `);
    $('#setup-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const errBox = $('#auth-err');
      errBox.innerHTML = '';
      const tokenV = $('#su-token').value.trim();
      const username = $('#su-user').value.trim();
      const password = $('#su-pass').value;
      if (password !== $('#su-pass2').value) {
        errBox.innerHTML = '<div class="error-box">تکرار رمز عبور مطابقت ندارد</div>';
        return;
      }
      try {
        const res = await api('POST', '/api/setup', { token: tokenV, username, password });
        S.setupDone = true;
        S.authed = true;
        S.username = res.username;
        history.replaceState(null, '', '/');
        toast('پنل با موفقیت راه‌اندازی شد');
        await refreshAll();
        if (S.authed) renderApp();
      } catch (err) {
        errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
      }
    });
  }

  function renderLogin() {
    S.authed = false;
    $('#app').innerHTML = authShell(`
      <p class="auth-sub">برای ورود به پنل، نام کاربری و رمز عبور مدیر را وارد کنید.</p>
      <div id="auth-err"></div>
      <form id="login-form" autocomplete="off">
        <div class="field"><label>نام کاربری</label><input type="text" id="lg-user" class="ltr" required autofocus></div>
        <div class="field"><label>رمز عبور</label><input type="password" id="lg-pass" required></div>
        <button type="submit" class="btn btn-primary btn-block">ورود به پنل</button>
      </form>
    `);
    $('#login-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const errBox = $('#auth-err');
      errBox.innerHTML = '';
      try {
        const res = await api('POST', '/api/login', { username: $('#lg-user').value.trim(), password: $('#lg-pass').value });
        S.authed = true;
        S.username = res.username;
        S.view = 'dashboard';
        await refreshAll();
        if (S.authed) renderApp();
      } catch (err) {
        errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
      }
    });
  }

  async function doLogout() {
    try { await api('POST', '/api/logout'); } catch (e) { /* ignore */ }
    S.authed = false;
    closeModal();
    renderLogin();
    toast('از حساب خارج شدید');
  }

  // ================= APP SHELL =================

  async function refreshAll() {
    try {
      const [dash, users, nodes, settings] = await Promise.all([
        api('GET', '/api/dashboard'),
        api('GET', '/api/users'),
        api('GET', '/api/nodes'),
        api('GET', '/api/settings'),
      ]);
      S.dash = dash;
      S.users = users;
      S.nodes = nodes;
      S.settings = settings;
    } catch (err) {
      if (err.status === 401) {
        S.authed = false;
        closeModal();
        renderLogin();
        return;
      }
      toast(err.message, 'err');
    }
  }

  async function go(view) {
    S.view = view;
    await refreshAll();
    if (S.authed) renderApp();
  }

  function navBtn(view, label, icon) {
    return `<button class="${S.view === view ? 'active' : ''}" data-action="nav" data-view="${view}"><i class="ico">${icon}</i><span>${label}</span></button>`;
  }

  function renderApp() {
    if (!S.authed) return;
    $('#app').innerHTML = `
      <div class="layout">
        <aside class="sidebar">
          <div class="side-brand"><img src="/icon.svg" alt=""><div><b>SpeedVPN</b><span>پنل مدیریت</span></div></div>
          <nav class="nav">
            ${navBtn('dashboard', 'داشبورد', IC.dash)}
            ${navBtn('users', 'کاربران', IC.users)}
            ${navBtn('nodes', 'نودها', IC.nodes)}
            ${navBtn('settings', 'تنظیمات', IC.settings)}
          </nav>
          <div class="side-foot">
            <div class="side-user">${IC.user}<span>مدیر: <b>${esc(S.username)}</b></span></div>
            <button class="btn btn-sm" data-action="logout">خروج از حساب</button>
          </div>
        </aside>
        <main class="main" id="main">${viewHtml()}</main>
      </div>`;
    bindView();
  }

  function viewHtml() {
    switch (S.view) {
      case 'users': return viewUsers();
      case 'nodes': return viewNodes();
      case 'settings': return viewSettings();
      default: return viewDashboard();
    }
  }

  // ================= DASHBOARD =================

  function viewDashboard() {
    const d = S.dash || { users_total: 0, users_active: 0, users_inactive: 0, nodes_total: 0, nodes_online: 0, traffic_up: 0, traffic_down: 0, nodes: [], top_users: [] };
    const totalTraffic = (d.traffic_up || 0) + (d.traffic_down || 0);
    const nodesRows = d.nodes.length
      ? d.nodes.map((n) => `
        <div class="row" style="padding:9px 0;border-bottom:1px solid rgba(36,48,73,.5)">
          <span class="dot ${n.online ? 'on' : 'off'}"></span>
          <div class="grow"><b>${esc(n.name)}</b><div class="small muted ltr">${esc(n.address)}:${n.port}</div></div>
          <div class="small muted">${fmtBytes(n.used_up + n.used_down)}</div>
          <span class="badge ${n.online ? 'green' : 'gray'}">${n.online ? 'آنلاین' : 'آفلاین'}</span>
        </div>`).join('')
      : `<div class="empty"><div class="big">🛰️</div><p>هنوز نودی اضافه نشده است. برای شروع اولین نود را بسازید.</p><button class="btn btn-primary" data-action="node-add">افزودن نود</button></div>`;

    const topRows = d.top_users.length && d.top_users.some((u) => u.used > 0)
      ? `<div class="table-wrap"><table class="tbl">
          <thead><tr><th>کاربر</th><th>مصرف</th><th>سهم از کل</th></tr></thead>
          <tbody>${d.top_users.map((u) => {
            const pct = totalTraffic > 0 ? Math.round((u.used / totalTraffic) * 100) : 0;
            return `<tr><td class="name-cell"><b>${esc(u.name)}</b>${u.note ? `<small>${esc(u.note)}</small>` : ''}</td><td>${fmtBytes(u.used)}</td><td><div class="row"><div class="progress grow"><i style="width:${pct}%"></i></div><span class="small muted">${pct}%</span></div></td></tr>`;
          }).join('')}</tbody>
        </table></div>`
      : `<div class="empty" style="padding:26px 16px">هنوز مصرفی ثبت نشده است.</div>`;

    return `
      <div class="page-head">
        <div><h2>داشبورد</h2><p>نمای کلی پنل ${esc((S.settings && S.settings.sub_title) || 'SpeedVPN')}</p></div>
        <div class="row">
          <button class="btn" data-action="user-add">+ کاربر جدید</button>
          <button class="btn btn-primary" data-action="node-add">+ نود جدید</button>
        </div>
      </div>
      <div class="stats">
        <div class="stat blue"><div class="label">کاربران فعال</div><div class="value">${d.users_active} <span class="muted" style="font-size:13px;font-weight:400">از ${d.users_total}</span></div><div class="hint">${d.users_inactive} کاربر غیرفعال یا منقضی</div></div>
        <div class="stat green"><div class="label">نودهای آنلاین</div><div class="value">${d.nodes_online} <span class="muted" style="font-size:13px;font-weight:400">از ${d.nodes_total}</span></div><div class="hint">${d.nodes_online > 0 ? 'ارتباط پنل با نودها برقرار است' : 'هیچ نودی متصل نیست'}</div></div>
        <div class="stat"><div class="label">کل ترافیک مصرفی</div><div class="value">${fmtBytes(totalTraffic)}</div><div class="hint">آپلود ${fmtBytes(d.traffic_up)} · دانلود ${fmtBytes(d.traffic_down)}</div></div>
        <div class="stat amber"><div class="label">اکانت‌های غیرفعال</div><div class="value">${d.users_inactive}</div><div class="hint">غیرفعال، منقضی یا اتمام حجم</div></div>
      </div>
      <div class="grid2">
        <div class="card">
          <div class="row mb"><h3 style="margin:0">وضعیت نودها</h3><button class="btn btn-sm right" data-action="nav" data-view="nodes">مدیریت نودها</button></div>
          ${nodesRows}
        </div>
        <div class="card">
          <h3>پرمصرف‌ترین کاربران</h3>
          ${topRows}
        </div>
      </div>`;
  }

  // ================= USERS =================

  function viewUsers() {
    const rows = S.users.length
      ? S.users.map((u) => {
          const st = userStatus(u);
          const limit = u.data_limit_bytes;
          const used = u.used;
          let pct = 0, pcls = '';
          if (limit > 0) {
            pct = Math.min(100, Math.round((used / limit) * 100));
            if (pct >= 100) pcls = 'full'; else if (pct >= 80) pcls = 'warn';
          }
          let expTxt = 'بدون انقضا';
          if (u.expire_at) {
            const dl = Math.ceil((u.expire_at - Date.now() / 1000) / 86400);
            expTxt = `${fmtDate(u.expire_at)}${dl > 0 ? ` <span class="small muted">(${dl} روز)</span>` : ''}`;
          }
          return `<tr>
            <td class="name-cell"><b>${esc(u.name)}</b>${u.note ? `<small>${esc(u.note)}</small>` : ''}</td>
            <td>
              <div class="small">${fmtBytes(used)} ${limit > 0 ? '/ ' + fmtBytes(limit) : '/ نامحدود'}</div>
              ${limit > 0 ? `<div class="progress ${pcls}" style="margin-top:4px"><i style="width:${pct}%"></i></div>` : ''}
            </td>
            <td>${expTxt}</td>
            <td><span class="badge ${st.cls}">${st.text}</span></td>
            <td>
              <div class="row" style="gap:5px;flex-wrap:nowrap">
                ${copyBtn('کپی لینک', subURL(u))}
                ${copyBtn('Clash', subURL(u, 'clash'))}
                ${copyBtn('Sing-box', subURL(u, 'singbox'))}
              </div>
            </td>
            <td>
              <div class="row" style="gap:5px;flex-wrap:nowrap">
                <button class="btn btn-sm" data-action="user-edit" data-id="${u.id}">ویرایش</button>
                <button class="btn btn-sm" data-action="user-reset" data-id="${u.id}" title="صفر کردن مصرف">ریست</button>
                <button class="btn btn-sm btn-danger" data-action="user-del" data-id="${u.id}">حذف</button>
              </div>
            </td>
          </tr>`;
        }).join('')
      : '';
    return `
      <div class="page-head">
        <div><h2>کاربران</h2><p>${S.users.length} کاربر ثبت شده است</p></div>
        <button class="btn btn-primary" data-action="user-add">+ افزودن کاربر</button>
      </div>
      ${S.users.length
        ? `<div class="card" style="padding:6px 14px"><div class="table-wrap"><table class="tbl">
            <thead><tr><th>کاربر</th><th>مصرف / سقف</th><th>انقضا</th><th>وضعیت</th><th>لینک اشتراک</th><th>عملیات</th></tr></thead>
            <tbody>${rows}</tbody></table></div></div>`
        : `<div class="empty"><div class="big">👤</div><p>هنوز کاربری نساخته‌اید. اولین کاربر را اضافه کنید.</p><button class="btn btn-primary" data-action="user-add">افزودن کاربر</button></div>`}
      <div class="info-box mt">لینک اشتراک هر کاربر را در برنامه‌های v2rayN، Clash/Mihomo، sing-box یا Streisand وارد کنید. فرمت‌های Clash و Sing-box به‌صورت خودکار بر اساس برنامه تشخیص داده می‌شوند.</div>`;
  }

  function openUserModal(u) {
    const isEdit = !!u;
    const now = Date.now() / 1000;
    const initGB = u && u.data_limit_bytes ? +(u.data_limit_bytes / GB).toFixed(2) : '';
    let initDays = '';
    if (u && u.expire_at) initDays = Math.max(0, Math.ceil((u.expire_at - now) / 86400));
    const enabled = u ? u.enabled : true;
    openModal(`
      <div class="modal-head"><h3>${isEdit ? 'ویرایش کاربر' : 'افزودن کاربر جدید'}</h3><button class="modal-x" data-action="modal-close">×</button></div>
      <div class="modal-body">
        <div id="modal-err"></div>
        <form id="user-form" autocomplete="off">
          <div class="field"><label>نام کاربر</label><input type="text" id="uf-name" value="${esc(u ? u.name : '')}" placeholder="مثلاً علی رضایی" required maxlength="80"></div>
          <div class="field"><label>یادداشت (اختیاری)</label><input type="text" id="uf-note" value="${esc(u ? u.note : '')}" placeholder="شماره تماس، توضیح…" maxlength="300"></div>
          <div class="row" style="gap:12px;align-items:flex-start">
            <div class="field grow"><label>حجم مجاز (GB)</label><input type="number" id="uf-gb" min="0" step="0.1" value="${initGB}" placeholder="0 = نامحدود"><div class="hint">۰ یعنی بدون محدودیت حجم</div></div>
            <div class="field grow"><label>مدت اعتبار (روز)</label><input type="number" id="uf-days" min="0" step="1" value="${initDays}" placeholder="0 = بدون انقضا"><div class="hint">از الان محاسبه می‌شود؛ ۰ یعنی بدون تاریخ انقضا</div></div>
          </div>
          <div class="field"><label class="check"><input type="checkbox" id="uf-enabled" ${enabled ? 'checked' : ''}> حساب فعال باشد</label></div>
          ${isEdit ? `<div class="field"><label>UUID کاربر</label><div class="code-box">${esc(u.uuid)}</div></div>` : ''}
          <div class="row" style="justify-content:flex-end">
            <button type="button" class="btn" data-action="modal-close">انصراف</button>
            <button type="submit" class="btn btn-primary">${isEdit ? 'ذخیره تغییرات' : 'ساخت کاربر'}</button>
          </div>
        </form>
      </div>`);
    $('#user-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const errBox = $('#modal-err');
      errBox.innerHTML = '';
      const name = $('#uf-name').value.trim();
      if (!name) { errBox.innerHTML = '<div class="error-box">نام کاربر را وارد کنید</div>'; return; }
      const gbVal = Math.max(0, parseFloat($('#uf-gb').value));
      const gbSafe = isNaN(gbVal) ? 0 : gbVal;
      const daysStr = $('#uf-days').value.trim();
      const daysVal = daysStr === '' ? 0 : Math.max(0, parseInt(daysStr, 10) || 0);
      let expireAt;
      if (isEdit && u.expire_at && String(daysVal) === String(initDays)) {
        expireAt = u.expire_at; // unchanged expiry keeps exact timestamp
      } else {
        expireAt = daysVal > 0 ? Math.floor(Date.now() / 1000) + daysVal * 86400 : 0;
      }
      const payload = {
        name,
        note: $('#uf-note').value.trim(),
        data_limit_bytes: Math.round(gbSafe * GB),
        expire_at: expireAt,
        enabled: $('#uf-enabled').checked,
      };
      try {
        if (isEdit) await api('PUT', '/api/users/' + u.id, payload);
        else await api('POST', '/api/users', payload);
        closeModal();
        toast(isEdit ? 'تغییرات کاربر ذخیره شد' : 'کاربر ساخته شد');
        await refreshAll();
        renderApp();
      } catch (err) {
        errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
      }
    });
  }

  async function userAction(id, action) {
    try {
      await api('POST', '/api/users/' + id + '/' + action, {});
      toast(action === 'revoke' ? 'UUID و لینک اشتراک کاربر عوض شد' : 'مصرف کاربر صفر شد');
      await refreshAll();
      renderApp();
    } catch (err) { toast(err.message, 'err'); }
  }

  function confirmDeleteUser(id) {
    const u = S.users.find((x) => x.id === id);
    if (!u) return;
    openModal(`
      <div class="modal-head"><h3>حذف کاربر</h3><button class="modal-x" data-action="modal-close">×</button></div>
      <div class="modal-body">
        <p>کاربر <b>${esc(u.name)}</b> برای همیشه حذف می‌شود و لینک اشتراک او از کار می‌افتد. مطمئن هستید؟</p>
        <div class="row" style="justify-content:flex-end">
          <button class="btn" data-action="modal-close">انصراف</button>
          <button class="btn btn-danger" id="confirm-user-del">بله، حذف شود</button>
        </div>
      </div>`);
    $('#confirm-user-del').addEventListener('click', async () => {
      try {
        await api('DELETE', '/api/users/' + id);
        closeModal();
        toast('کاربر حذف شد');
        await refreshAll();
        renderApp();
      } catch (err) { toast(err.message, 'err'); }
    });
  }

  // ================= NODES =================

  function viewNodes() {
    const cards = S.nodes.map((n) => `
      <div class="node-card">
        <div class="top">
          <span class="dot ${n.online ? 'on' : 'off'}"></span>
          <b>${esc(n.name)}</b>
          <span class="badge ${n.enabled ? 'green' : 'gray'} right">${n.enabled ? 'فعال' : 'غیرفعال'}</span>
        </div>
        <div class="meta">
          <div><span>آدرس</span><span class="ltr">${esc(n.address)}:${n.port}</span></div>
          <div><span>SNI / Flow</span><span class="ltr">${esc(n.sni)}${n.flow ? ' · ' + esc(n.flow) : ''}</span></div>
          <div><span>وضعیت اتصال</span><span>${n.online ? 'آنلاین' : 'آفلاین'} · ${n.last_seen ? fmtRelative(n.last_seen) : 'هنوز وصل نشده'}</span></div>
          <div><span>ترافیک مصرفی</span><span>${fmtBytes(n.used_up + n.used_down)}</span></div>
          ${n.remote_host ? `<div><span>هاست نود</span><span class="ltr small">${esc(n.remote_host)}${n.node_version ? ' · ' + esc(n.node_version) : ''}</span></div>` : ''}
        </div>
        <div class="actions">
          <button class="btn btn-sm btn-primary" data-action="node-install" data-id="${n.id}">دستور نصب</button>
          <button class="btn btn-sm" data-action="node-edit" data-id="${n.id}">ویرایش</button>
          <button class="btn btn-sm" data-action="node-reset" data-id="${n.id}">ریست مصرف</button>
          <button class="btn btn-sm btn-danger right" data-action="node-del" data-id="${n.id}">حذف</button>
        </div>
      </div>`).join('');

    return `
      <div class="page-head">
        <div><h2>نودها</h2><p>سرورهایی که ترافیک کاربران را حمل می‌کنند (${S.nodes.length} نود)</p></div>
        <button class="btn btn-primary" data-action="node-add">+ افزودن نود</button>
      </div>
      ${S.nodes.length
        ? `<div class="node-grid">${cards}</div>`
        : `<div class="empty"><div class="big">🖥️</div><p>هنوز نودی اضافه نشده است. یک نود بسازید و دستور نصب را روی سرور مقصد اجرا کنید.</p><button class="btn btn-primary" data-action="node-add">افزودن نود</button></div>`}
      <div class="info-box mt">هر نود یک سرور لینوکسی است که با یک دستور نصب، عامل SpeedVPN و Xray-core را نصب می‌کند و به‌صورت خودکار به پنل وصل می‌شود. کاربران و تنظیمات از پنل روی نود اعمال می‌شوند.</div>`;
  }

  function openNodeModal(n) {
    const isEdit = !!n;
    const flow = n ? n.flow : 'xtls-rprx-vision';
    openModal(`
      <div class="modal-head"><h3>${isEdit ? 'ویرایش نود' : 'افزودن نود جدید'}</h3><button class="modal-x" data-action="modal-close">×</button></div>
      <div class="modal-body">
        <div id="modal-err"></div>
        <form id="node-form" autocomplete="off">
          <div class="field"><label>نام نود</label><input type="text" id="nf-name" value="${esc(n ? n.name : '')}" placeholder="مثلاً آلمان - فرانکفورت" required maxlength="80"></div>
          <div class="row" style="gap:12px;align-items:flex-start">
            <div class="field grow"><label>آدرس عمومی (IP یا دامنه)</label><input type="text" id="nf-address" class="ltr" value="${esc(n ? n.address : '')}" placeholder="1.2.3.4" required></div>
            <div class="field" style="width:110px"><label>پورت</label><input type="number" id="nf-port" class="ltr" value="${n ? n.port : 443}" min="1" max="65535" required></div>
          </div>
          <div class="field"><label>دامنه SNI (برای REALITY)</label><input type="text" id="nf-sni" class="ltr" value="${esc(n ? n.sni : 'www.yahoo.com')}" placeholder="www.yahoo.com" required><div class="hint">دامنه‌ای که ترافیک نود شبیه آن دیده می‌شود؛ مثلاً www.microsoft.com یا www.yahoo.com</div></div>
          <div class="field"><label>Flow</label><select id="nf-flow">
            <option value="xtls-rprx-vision" ${flow === 'xtls-rprx-vision' ? 'selected' : ''}>xtls-rprx-vision (پیشنهادی)</option>
            <option value="" ${flow === '' ? 'selected' : ''}>بدون Flow</option>
          </select></div>
          <div class="field"><label class="check"><input type="checkbox" id="nf-enabled" ${!n || n.enabled ? 'checked' : ''}> نود فعال باشد</label></div>
          ${isEdit ? `<div class="field"><label>کلید عمومی REALITY</label><div class="code-box">${esc(n.public_key)}</div></div>` : ''}
          <div class="row" style="justify-content:flex-end">
            <button type="button" class="btn" data-action="modal-close">انصراف</button>
            <button type="submit" class="btn btn-primary">${isEdit ? 'ذخیره تغییرات' : 'ساخت نود و نمایش دستور نصب'}</button>
          </div>
        </form>
      </div>`);
    $('#node-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const errBox = $('#modal-err');
      errBox.innerHTML = '';
      const payload = {
        name: $('#nf-name').value.trim(),
        address: $('#nf-address').value.trim(),
        port: parseInt($('#nf-port').value, 10) || 443,
        sni: $('#nf-sni').value.trim(),
        flow: $('#nf-flow').value,
        enabled: $('#nf-enabled').checked,
      };
      try {
        let created;
        if (isEdit) created = await api('PUT', '/api/nodes/' + n.id, payload);
        else created = await api('POST', '/api/nodes', payload);
        await refreshAll();
        toast(isEdit ? 'نود ذخیره شد' : 'نود ساخته شد');
        renderApp();
        const fresh = S.nodes.find((x) => x.id === created.id) || created;
        if (!isEdit) openInstallModal(fresh);
      } catch (err) {
        errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
      }
    });
  }

  function openInstallModal(n) {
    if (!n) return;
    openModal(`
      <div class="modal-head"><h3>نصب نود «${esc(n.name)}»</h3><button class="modal-x" data-action="modal-close">×</button></div>
      <div class="modal-body">
        <div class="info-box">روی سرور مقصد (لینوکس با systemd؛ Ubuntu/Debian پیشنهادی) با کاربر <b>root</b> این دستور را اجرا کنید. اسکریپت به‌صورت خودکار Xray-core و عامل نود را نصب کرده و نود را به پنل وصل می‌کند.</div>
        <div class="field">
          <label>دستور نصب یک‌خطی</label>
          <div class="copy-row"><div class="code-box" id="install-cmd">${esc(n.install_command)}</div>${copyBtn('کپی', n.install_command, 'btn-primary')}</div>
        </div>
        <div class="field">
          <label>مشخصات اتصال</label>
          <div class="meta small muted">
            <div>آدرس نود: <span class="ltr">${esc(n.address)}:${n.port}</span></div>
            <div>پورت باید روی فایروال سرور باز باشد (مثلاً <span class="mono">ufw allow ${n.port}/tcp</span>).</div>
            <div>پس از نصب، وضعیت نود در صفحه «نودها» آنلاین می‌شود.</div>
          </div>
        </div>
        <div class="row" style="justify-content:flex-end">
          <button class="btn" data-action="modal-close">بستن</button>
          <button class="btn btn-primary" data-action="nav" data-view="nodes">مشاهده نودها</button>
        </div>
      </div>`, true);
  }

  async function nodeReset(id) {
    try {
      await api('POST', '/api/nodes/' + id + '/reset-traffic', {});
      toast('آمار مصرف نود صفر شد');
      await refreshAll();
      renderApp();
    } catch (err) { toast(err.message, 'err'); }
  }

  function confirmDeleteNode(id) {
    const n = S.nodes.find((x) => x.id === id);
    if (!n) return;
    openModal(`
      <div class="modal-head"><h3>حذف نود</h3><button class="modal-x" data-action="modal-close">×</button></div>
      <div class="modal-body">
        <p>نود <b>${esc(n.name)}</b> از پنل حذف می‌شود و لینک‌های آن از اشتراک کاربران برداشته می‌شود. مطمئن هستید؟</p>
        <div class="row" style="justify-content:flex-end">
          <button class="btn" data-action="modal-close">انصراف</button>
          <button class="btn btn-danger" id="confirm-node-del">بله، حذف شود</button>
        </div>
      </div>`);
    $('#confirm-node-del').addEventListener('click', async () => {
      try {
        await api('DELETE', '/api/nodes/' + id);
        closeModal();
        toast('نود حذف شد');
        await refreshAll();
        renderApp();
      } catch (err) { toast(err.message, 'err'); }
    });
  }

  // ================= SETTINGS =================

  function viewSettings() {
    const st = S.settings || {};
    const fmtOpt = (v, label) => `<option value="${v}" ${st.default_format === v ? 'selected' : ''}>${label}</option>`;
    return `
      <div class="page-head">
        <div><h2>تنظیمات</h2><p>تنظیمات عمومی پنل، اشتراک‌ها و امنیت حساب</p></div>
      </div>
      <div class="grid2">
        <div class="card">
          <h3>تنظیمات عمومی</h3>
          <div id="settings-err"></div>
          <form id="settings-form" autocomplete="off">
            <div class="field">
              <label>آدرس عمومی پنل (Base URL)</label>
              <input type="url" id="sf-base" class="ltr" value="${esc(st.panel_base_url || '')}" placeholder="${esc(st.detected_base_url || 'http://1.2.3.4:2095')}">
              <div class="hint">در لینک‌های اشتراک و دستور نصب نود استفاده می‌شود. خالی بگذارید تا از آدرس فعلی مرورگر تشخیص داده شود.</div>
            </div>
            <div class="field"><label>عنوان اشتراک</label><input type="text" id="sf-title" value="${esc(st.sub_title || 'SpeedVPN')}" maxlength="40" required><div class="hint">در نام کانفیگ‌ها و هدر Profile-Title نمایش داده می‌شود.</div></div>
            <div class="row" style="gap:12px;align-items:flex-start">
              <div class="field grow"><label>بازه به‌روزرسانی اشتراک (ساعت)</label><input type="number" id="sf-hours" class="ltr" value="${st.sub_update_hours || 12}" min="1" max="168" required></div>
              <div class="field grow"><label>فرمت پیش‌فرض اشتراک</label><select id="sf-format">
                ${fmtOpt('base64', 'Base64 (v2rayN و بیشتر برنامه‌ها)')}
                ${fmtOpt('links', 'لینک‌های خام vless://')}
                ${fmtOpt('clash', 'Clash / Mihomo YAML')}
                ${fmtOpt('singbox', 'sing-box JSON')}
              </select></div>
            </div>
            <div class="field"><label>آدرس اسکریپت نصب نود</label><input type="url" id="sf-script" class="ltr" value="${esc(st.node_script_url || st.default_script || '')}" required><div class="hint">این آدرس در دستور نصب نودها قرار می‌گیرد.</div></div>
            <button type="submit" class="btn btn-primary">ذخیره تنظیمات</button>
          </form>
        </div>
        <div>
          <div class="card mb">
            <h3>تغییر رمز عبور</h3>
            <div id="password-err"></div>
            <form id="password-form" autocomplete="off">
              <div class="field"><label>رمز فعلی</label><input type="password" id="pf-cur" required></div>
              <div class="field"><label>رمز جدید (حداقل ۸ کاراکتر)</label><input type="password" id="pf-new" required minlength="8"></div>
              <div class="field"><label>تکرار رمز جدید</label><input type="password" id="pf-new2" required minlength="8"></div>
              <button type="submit" class="btn">تغییر رمز</button>
            </form>
          </div>
          <div class="card">
            <h3>درباره پنل</h3>
            <div class="small muted" style="line-height:2">
              <div>نسخه پنل: <span class="ltr">SpeedVPN Panel ${esc(st.version || '')}</span></div>
              <div>موتور پروتکل نودها: <span class="ltr">Xray-core</span> (VLESS + REALITY)</div>
              <div>احراز هویت نودها: توکن اختصاصی هر نود روی HTTPS/HTTP</div>
              <div>ذخیره‌سازی: فایل <span class="mono">state.json</span> در پوشه داده پنل</div>
            </div>
          </div>
        </div>
      </div>`;
  }

  function bindView() {
    if (S.view === 'settings') {
      const sf = $('#settings-form');
      if (sf) {
        sf.addEventListener('submit', async (e) => {
          e.preventDefault();
          const errBox = $('#settings-err');
          errBox.innerHTML = '';
          try {
            await api('PUT', '/api/settings', {
              panel_base_url: $('#sf-base').value.trim(),
              sub_title: $('#sf-title').value.trim(),
              sub_update_hours: parseInt($('#sf-hours').value, 10) || 12,
              default_format: $('#sf-format').value,
              node_script_url: $('#sf-script').value.trim(),
            });
            toast('تنظیمات ذخیره شد');
            await refreshAll();
            renderApp();
          } catch (err) {
            errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
          }
        });
      }
      const pf = $('#password-form');
      if (pf) {
        pf.addEventListener('submit', async (e) => {
          e.preventDefault();
          const errBox = $('#password-err');
          errBox.innerHTML = '';
          if ($('#pf-new').value !== $('#pf-new2').value) {
            errBox.innerHTML = '<div class="error-box">تکرار رمز جدید مطابقت ندارد</div>';
            return;
          }
          try {
            await api('POST', '/api/change-password', { current_password: $('#pf-cur').value, new_password: $('#pf-new').value });
            errBox.innerHTML = '<div class="error-box" style="background:rgba(34,197,94,.1);border-color:rgba(34,197,94,.35);color:#bbf7d0">رمز عبور با موفقیت تغییر کرد</div>';
            pf.reset();
          } catch (err) {
            errBox.innerHTML = `<div class="error-box">${esc(err.message)}</div>`;
          }
        });
      }
    }
  }

  // ================= MODALS =================

  function openModal(html, wide = false) {
    const root = $('#modal-root');
    root.innerHTML = `<div class="modal-back" data-backdrop="1"><div class="modal ${wide ? 'wide' : ''}">${html}</div></div>`;
    document.body.style.overflow = 'hidden';
  }
  function closeModal() {
    $('#modal-root').innerHTML = '';
    document.body.style.overflow = '';
  }

  // ================= GLOBAL EVENTS =================

  document.addEventListener('click', async (e) => {
    // backdrop click closes the modal
    if (e.target && e.target.dataset && e.target.dataset.backdrop) {
      closeModal();
      return;
    }
    const el = e.target.closest('[data-action]');
    if (!el) return;
    const action = el.dataset.action;
    const id = el.dataset.id ? Number(el.dataset.id) : 0;
    try {
      switch (action) {
        case 'nav': {
          const view = el.dataset.view || 'dashboard';
          closeModal();
          if (view === S.view) { renderApp(); } else { await go(view); }
          break;
        }
        case 'logout': await doLogout(); break;
        case 'modal-close': closeModal(); break;
        case 'copy': await copyText(COPY[el.dataset.key] || ''); break;
        case 'user-add': openUserModal(null); break;
        case 'user-edit': openUserModal(S.users.find((u) => u.id === id)); break;
        case 'user-del': confirmDeleteUser(id); break;
        case 'user-reset': await userAction(id, 'reset-traffic'); break;
        case 'user-revoke': await userAction(id, 'revoke'); break;
        case 'node-add': openNodeModal(null); break;
        case 'node-edit': openNodeModal(S.nodes.find((n) => n.id === id)); break;
        case 'node-del': confirmDeleteNode(id); break;
        case 'node-reset': await nodeReset(id); break;
        case 'node-install': openInstallModal(S.nodes.find((n) => n.id === id)); break;
      }
    } catch (err) {
      toast(err.message || 'خطای غیرمنتظره', 'err');
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && $('#modal-root').innerHTML.trim()) closeModal();
  });

  // periodic refresh for dashboard and nodes (paused while a modal is open)
  setInterval(async () => {
    if (!S.authed) return;
    if ($('#modal-root').innerHTML.trim()) return;
    if (S.view === 'dashboard' || S.view === 'nodes') {
      await refreshAll();
      if (S.authed && !$('#modal-root').innerHTML.trim()) renderApp();
    }
  }, 15000);

  // ================= BOOT =================

  async function boot() {
    let st;
    try {
      st = await api('GET', '/api/state');
    } catch (err) {
      $('#app').innerHTML = authShell(`<div class="error-box">${esc(err.message)}</div><button class="btn btn-block" onclick="location.reload()">تلاش دوباره</button>`);
      return;
    }
    S.setupDone = st.setup_done;
    S.authed = st.authenticated;
    S.username = st.username || '';
    if (!S.setupDone) { renderSetup(); return; }
    if (!S.authed) { renderLogin(); return; }
    await refreshAll();
    if (S.authed) renderApp();
  }

  boot();
})();
