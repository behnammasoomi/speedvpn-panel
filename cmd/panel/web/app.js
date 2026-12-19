(() => {
  'use strict';

  // ---------- tiny helpers ----------
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));
  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  const FA = {
    'Loading…': 'در حال بارگذاری…',
    'Dashboard': 'داشبورد', 'Nodes': 'نودها', 'Inbounds': 'اینباندها', 'Tunnels': 'تونل‌ها',
    'Users': 'کاربران', 'Plans': 'پلن‌ها', 'Certificates': 'گواهی‌نامه‌ها', 'Templates': 'قالب‌ها',
    'Services': 'سرویس‌ها', 'Access': 'دسترسی', 'Settings': 'تنظیمات',
    'Overview': 'نمای کلی', 'Network': 'شبکه', 'Management': 'مدیریت', 'System': 'سیستم',
    'Sign in': 'ورود', 'Sign out': 'خروج', 'Username': 'نام کاربری', 'Password': 'رمز عبور',
    'Two-factor code': 'کد دو مرحله‌ای', 'Setup': 'راه‌اندازی اولیه',
    'Setup token': 'توکن راه‌اندازی', 'Create owner account': 'ساخت حساب مالک',
    'Initial setup': 'راه‌اندازی اولیه', 'Enter the setup token printed by the installer and create the owner account.':
      'توکن راه‌اندازی که نصب‌کننده چاپ کرده را وارد کنید و حساب مالک را بسازید.',
    'Invalid credentials': 'نام کاربری یا رمز اشتباه است', 'Network error': 'خطای شبکه',
    'Total users': 'کل کاربران', 'Online users': 'کاربران آنلاین', 'Active users': 'کاربران فعال',
    'Inactive users': 'کاربران غیرفعال', 'Nodes online': 'نودهای آنلاین', 'Inbounds enabled': 'اینباندهای فعال',
    'Templates': 'قالب‌ها', 'Traffic': 'ترافیک', 'Traffic up': 'آپلود', 'Traffic down': 'دانلود',
    'Service health': 'وضعیت سرویس‌ها', 'Healthy': 'سالم', 'Failed': 'خطا', 'Unknown': 'نامشخص',
    'Fleet': 'نودها', 'Top users': 'کاربران پرمصرف', 'Recent users': 'کاربران اخیر', 'Recent activity': 'فعالیت‌های اخیر',
    'Name': 'نام', 'Address': 'آدرس', 'Port': 'پورت', 'Status': 'وضعیت', 'Version': 'نسخه', 'Used': 'مصرف',
    'Enabled': 'فعال', 'Actions': 'عملیات', 'Node': 'نود', 'Protocol': 'پروتکل', 'Engine': 'موتور',
    'Network': 'شبکه', 'Security': 'امنیت', 'SNI': 'SNI', 'Add node': 'افزودن نود', 'Edit': 'ویرایش',
    'Delete': 'حذف', 'Save': 'ذخیره', 'Cancel': 'انصراف', 'Close': 'بستن', 'Copy': 'کپی', 'Copied': 'کپی شد',
    'Reset traffic': 'بازنشانی ترافیک', 'Rotate token': 'تغییر توکن', 'Install command': 'دستور نصب',
    'Add inbound': 'افزودن اینباند', 'Inbound': 'اینباند', 'Path': 'مسیر', 'Host': 'هاست', 'Service name': 'نام سرویس',
    'Flow': 'Flow', 'Certificate': 'گواهی‌نامه', 'Auto (self-signed)': 'خودکار (self-signed)',
    'Handshake server': 'سرور Handshake', 'Handshake port': 'پورت Handshake', 'Encryption': 'رمزنگاری',
    'Method': 'متد', 'Up Mbps': 'آپلود Mbps', 'Down Mbps': 'دانلود Mbps', 'Obfs type': 'نوع Obfs',
    'Obfs password': 'رمز Obfs', 'Congestion control': 'کنترل ازدحام', 'Naive UDP': 'Naive UDP',
    'Snell version': 'نسخه Snell', 'Key (optional)': 'کلید (اختیاری)', 'Tailscale auth key': 'کلید Tailscale',
    'Templates': 'قالب‌ها', 'Rotate keys': 'چرخش کلیدها', 'Apply': 'اعمال', 'Create': 'ایجاد',
    'Add tunnel': 'افزودن تونل', 'Relay node': 'نود رله', 'Target host': 'هاست مقصد', 'Target port': 'پورت مقصد',
    'Ports (comma separated)': 'پورت‌ها (با کاما جدا کنید)', 'Add user': 'افزودن کاربر', 'Note': 'یادداشت',
    'Plan': 'پلن', 'Data limit (GB)': 'حجم (گیگابایت)', 'Expires at': 'تاریخ انقضا', 'Subscription': 'اشتراک',
    'Subscription link': 'لینک اشتراک', 'Copy link': 'کپی لینک', 'Open': 'باز کردن',
    'Enable': 'فعال‌سازی', 'Disable': 'غیرفعال‌سازی', 'Revoke': 'ابطال', 'Add plan': 'افزودن پلن',
    'Duration (days)': 'مدت (روز)', 'Price': 'قیمت', 'Description': 'توضیحات', 'Features': 'قابلیت‌ها',
    'No users yet': 'هنوز کاربری نیست', 'No nodes yet': 'هنوز نودی نیست', 'No inbounds yet': 'هنوز اینباندی نیست',
    'No tunnels yet': 'هنوز تونلی نیست', 'No plans yet': 'هنوز پلنی نیست', 'No certificates yet': 'هنوز گواهی‌نامه‌ای نیست',
    'Import certificate': 'وارد کردن گواهی‌نامه', 'Self-signed certificate': 'گواهی‌نامه self-signed',
    'Certificate (PEM)': 'گواهی (PEM)', 'Private key (PEM)': 'کلید خصوصی (PEM)', 'Domain': 'دامنه',
    'Built-in templates': 'قالب‌های آماده', 'Custom templates': 'قالب‌های سفارشی', 'Add template': 'افزودن قالب',
    'System': 'سیستم', 'CPU': 'پردازنده', 'Memory': 'حافظه', 'Disk': 'دیسک', 'Load': 'بار', 'Uptime': 'آپ‌تایم',
    'Units': 'سرویس‌ها', 'Core versions': 'نسخه هسته‌ها', 'Installed binaries': 'برنامه‌های نصب‌شده',
    'Admins': 'مدیران', 'API tokens': 'توکن‌های API', 'Audit log': 'لاگ فعالیت‌ها', 'Security': 'امنیت',
    'Add admin': 'افزودن مدیر', 'Role': 'نقش', 'Owner': 'مالک', 'Admin': 'مدیر', 'Viewer': 'بیننده',
    'Create token': 'ساخت توکن', 'Scopes': 'دسترسی‌ها', 'Read': 'خواندن', 'Write': 'نوشتن', 'Token': 'توکن',
    'Created': 'ایجاد', 'Last used': 'آخرین استفاده', 'Time': 'زمان', 'Who': 'کاربر', 'Action': 'عملیات',
    'Detail': 'جزئیات', 'IP': 'IP', 'Change password': 'تغییر رمز عبور',
    'Current password': 'رمز فعلی', 'New password': 'رمز جدید', 'Two-factor authentication': 'ورود دو مرحله‌ای',
    'Enable 2FA': 'فعال‌سازی 2FA', 'Disable 2FA': 'غیرفعال‌سازی 2FA', 'Authenticator code': 'کد برنامه احراز هویت',
    'Two-factor is enabled.': 'ورود دو مرحله‌ای فعال است.', 'Two-factor is disabled.': 'ورود دو مرحله‌ای غیرفعال است.',
    'Scan this secret in your authenticator app, then enter the generated code.':
      'این کلید را در برنامه احراز هویت وارد کنید و سپس کد تولیدشده را وارد نمایید.',
    'Default language': 'زبان پیش‌فرض', 'Subscription title': 'عنوان اشتراک', 'Update interval (hours)': 'بازه بروزرسانی (ساعت)',
    'Default subscription format': 'فرمت پیش‌فرض اشتراک', 'Panel base URL': 'آدرس پایه پنل',
    'Node script URL': 'آدرس اسکریپت نود', 'Snapshot interval (seconds)': 'بازه اسنپ‌شات (ثانیه)',
    'Optional': 'اختیاری', 'All': 'همه', 'Never': 'هرگز', 'Unlimited': 'نامحدود', 'Just now': 'همین الان',
    'Expired': 'منقضی', 'Disabled': 'غیرفعال', 'Active': 'فعال', 'Inactive': 'غیرفعال', 'Online': 'آنلاین',
    'Offline': 'آفلاین', 'No data': 'داده‌ای نیست', 'Something went wrong': 'خطایی رخ داد',
    'Applied': 'اعمال شد', 'Saved': 'ذخیره شد', 'Deleted': 'حذف شد', 'Done': 'انجام شد',
    'Confirm delete?': 'آیا از حذف مطمئن هستید؟', 'Delete this item?': 'این مورد حذف شود؟',
    'This action cannot be undone.': 'این عمل قابل بازگشت نیست.', 'Yes, delete': 'بله، حذف کن',
    'Subscription formats': 'فرمت‌های اشتراک', 'Raw link': 'لینک خام', 'Expiry': 'انقضا',
    'Copy token': 'کپی توکن', 'Copy this token now. It will not be shown again.': 'این توکن را همین حالا کپی کنید؛ دیگر نمایش داده نمی‌شود.',
  };
  let lang = localStorage.getItem('svp_lang') || 'en';
  function t(k, vars) {
    let s = lang === 'fa' ? (FA[k] || k) : k;
    if (vars) for (const [a, b] of Object.entries(vars)) s = s.replaceAll('{' + a + '}', b);
    return s;
  }
  function applyDir() {
    document.documentElement.lang = lang;
    document.documentElement.dir = lang === 'fa' ? 'rtl' : 'ltr';
  }
  function setLang(l) {
    lang = l === 'fa' ? 'fa' : 'en';
    localStorage.setItem('svp_lang', lang);
    applyDir();
    if (S.booted) { if (S.me) { renderShell(); showPage(); } else bootAuth(); }
  }
  function langSwitch() {
    return `<div class="lang-switch"><button type="button" data-lang="en" class="${lang === 'en' ? 'active' : ''}">English</button><button type="button" data-lang="fa" class="${lang === 'fa' ? 'active' : ''}">فارسی</button></div>`;
  }
  document.addEventListener('click', (e) => {
    const b = e.target.closest('[data-lang]');
    if (b) { setLang(b.dataset.lang); }
  });

  // ---------- state & api ----------
  const S = { booted: false, state: null, me: null, meta: null, view: 'dashboard', accessTab: 'admins', subFormat: 'links' };

  async function api(method, path, body) {
    const opts = { method, credentials: 'same-origin', headers: {} };
    if (body !== undefined) { opts.headers['Content-Type'] = 'application/json'; opts.body = JSON.stringify(body); }
    let resp;
    try { resp = await fetch(path, opts); } catch (e) { throw new Error(t('Network error')); }
    let data = null;
    try { data = await resp.json(); } catch (e) { /* ignore */ }
    if (!resp.ok) {
      const err = new Error((data && data.error) || ('HTTP ' + resp.status));
      err.status = resp.status; err.data = data;
      throw err;
    }
    return data;
  }

  function toast(msg, type = 'ok') {
    const el = document.createElement('div');
    el.className = 'toast ' + type;
    el.textContent = msg;
    $('#toast-root').appendChild(el);
    setTimeout(() => el.remove(), 3200);
  }
  async function copyText(text, okMsg) {
    try {
      if (navigator.clipboard && window.isSecureContext) await navigator.clipboard.writeText(text);
      else {
        const ta = document.createElement('textarea'); ta.value = text; ta.style.position = 'fixed'; ta.style.opacity = '0';
        document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove();
      }
      toast(okMsg || t('Copied'));
    } catch (e) { toast(String(text), 'ok'); }
  }

  // ---------- formatting ----------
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
  const loc = () => (lang === 'fa' ? 'fa-IR' : 'en-GB');
  function fmtDate(ts) { if (!ts) return t('Never'); try { return new Date(ts * 1000).toLocaleDateString(loc()); } catch (e) { return '—'; } }
  function fmtDateTime(ts) { if (!ts) return '—'; try { return new Date(ts * 1000).toLocaleString(loc()); } catch (e) { return '—'; } }
  function fmtRel(ts) {
    if (!ts) return t('Never');
    const d = Math.floor(Date.now() / 1000) - ts;
    if (d < 60) return t('Just now');
    if (d < 3600) return Math.floor(d / 60) + (lang === 'fa' ? ' دقیقه پیش' : 'm ago');
    if (d < 86400) return Math.floor(d / 3600) + (lang === 'fa' ? ' ساعت پیش' : 'h ago');
    return Math.floor(d / 86400) + (lang === 'fa' ? ' روز پیش' : 'd ago');
  }
  function fmtUptime(sec) {
    sec = Number(sec) || 0;
    if (sec <= 0) return '—';
    const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
    return (d ? d + 'd ' : '') + h + 'h ' + m + 'm';
  }
  function canWrite() { return S.me && S.me.role !== 'viewer'; }
  function isOwner() { return S.me && S.me.role === 'owner'; }

  function userStatus(u) {
    if (!u.enabled) return { cls: 'gray', text: t('Disabled') };
    if (!u.active) {
      if (u.expire_at && u.expire_at <= Date.now() / 1000) return { cls: 'amber', text: t('Expired') };
      return { cls: 'red', text: t('Inactive') };
    }
    return { cls: 'green', text: t('Active') };
  }
  function badge(cls, text) { return `<span class="badge ${cls}">${esc(text)}</span>`; }

  // ---------- modal helpers ----------
  function modal({ title, body, submit, wide, onSubmit, hideSubmit }) {
    const root = $('#modal-root');
    root.innerHTML = `<div class="modal-back"><div class="modal ${wide ? 'wide' : ''}"><h3>${esc(title)}</h3>
      <form id="modal-form" autocomplete="off">${body}<div class="err" id="modal-err"></div>
      <div class="modal-foot"><button type="button" class="btn" id="modal-cancel">${esc(t('Cancel'))}</button>${hideSubmit ? '' : `<button type="submit" class="btn btn-primary" id="modal-ok">${esc(submit || t('Save'))}</button>`}</div>
      </form></div></div>`;
    const back = $('.modal-back', root);
    const form = $('#modal-form', root);
    const err = $('#modal-err', root);
    const close = () => { root.innerHTML = ''; document.removeEventListener('keydown', onKey); };
    const onKey = (e) => { if (e.key === 'Escape') close(); };
    document.addEventListener('keydown', onKey);
    const cancelBtn = $('#modal-cancel', root);
    if (cancelBtn) cancelBtn.onclick = close;
    back.addEventListener('mousedown', (e) => { if (e.target === back) close(); });
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      err.textContent = '';
      const okBtn = $('#modal-ok', root);
      if (okBtn) okBtn.disabled = true;
      try {
        await onSubmit(new FormData(form), form, close);
        close();
      } catch (ex) {
        err.textContent = ex.message || String(ex);
      } finally {
        if (okBtn) okBtn.disabled = false;
      }
    });
    return { close, form };
  }
  function confirmModal(onYes) {
    modal({
      title: t('Confirm delete?'),
      body: `<p class="muted">${esc(t('This action cannot be undone.'))}</p>`,
      submit: t('Yes, delete'),
      onSubmit: async () => { await onYes(); },
    });
  }

  // ---------- form builders ----------
  function field(name, label, inputHtml, hint) {
    return `<div class="field"><label>${esc(t(label))}</label>${inputHtml}${hint ? `<span class="hint">${esc(hint)}</span>` : ''}</div>`;
  }
  function fInput(name, label, value = '', attrs = '') {
    return field(name, label, `<input name="${esc(name)}" value="${esc(value ?? '')}" ${attrs}>`);
  }
  function fNum(name, label, value = '', attrs = '') {
    return field(name, label, `<input type="number" name="${esc(name)}" value="${esc(value ?? '')}" ${attrs}>`);
  }
  function fSelect(name, label, options, value = '') {
    const html = options.map((o) => {
      const [v, l] = Array.isArray(o) ? o : [o, o];
      return `<option value="${esc(v)}" ${String(v) === String(value ?? '') ? 'selected' : ''}>${esc(l === v ? (v === '' ? '—' : v) : l)}</option>`;
    }).join('');
    return field(name, label, `<select name="${esc(name)}">${html}</select>`);
  }
  function fCheck(name, label, checked) {
    return `<label class="check"><input type="checkbox" name="${esc(name)}" ${checked ? 'checked' : ''}> ${esc(t(label))}</label>`;
  }
  function fTextarea(name, label, value = '', attrs = '') {
    return field(name, label, `<textarea name="${esc(name)}" ${attrs}>${esc(value ?? '')}</textarea>`);
  }
  function fdGet(fd, k) { const v = fd.get(k); return v == null ? '' : String(v).trim(); }
  function fdNum(fd, k) { const v = parseInt(fdGet(fd, k), 10); return Number.isFinite(v) ? v : 0; }
  function fdInt64(fd, k) { const v = parseInt(fdGet(fd, k), 10); return Number.isFinite(v) ? v : 0; }

  // ---------- auth screens ----------
  async function boot() {
    applyDir();
    try {
      S.state = await api('GET', '/api/state');
    } catch (e) {
      $('#app').innerHTML = `<div class="auth-wrap"><div class="auth-card"><div class="err">${esc(e.message)}</div></div></div>`;
      return;
    }
    if (!localStorage.getItem('svp_lang') && S.state.language) lang = S.state.language === 'fa' ? 'fa' : 'en';
    applyDir();
    S.booted = true;
    if (S.state.authenticated) {
      S.me = { username: S.state.username, role: S.state.role || 'admin' };
      await enterApp();
    } else {
      bootAuth();
    }
  }

  function bootAuth() {
    const app = $('#app');
    if (!S.state.setup_done) {
      app.innerHTML = `<div class="auth-wrap"><div class="auth-card">
        <div class="auth-brand"><img src="/icon.svg" alt=""><div><h1>SpeedVPN</h1><small>${esc(t('Initial setup'))}</small></div></div>
        <p class="auth-sub">${esc(t('Enter the setup token printed by the installer and create the owner account.'))}</p>
        <form id="setup-form">
          ${fInput('token', 'Setup token', '', 'required')}
          ${fInput('username', 'Username', '', 'required minlength="3"')}
          ${fInput('password', 'Password', '', 'type="password" required minlength="8"')}
          <div class="err" id="auth-err"></div>
          <button class="btn btn-primary btn-block" type="submit">${esc(t('Create owner account'))}</button>
        </form>
        <div class="auth-foot">${langSwitch()}</div>
      </div></div>`;
      $('#setup-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        const fd = new FormData(e.target);
        try {
          await api('POST', '/api/setup', { token: fdGet(fd, 'token'), username: fdGet(fd, 'username'), password: fdGet(fd, 'password') });
          S.me = { username: fdGet(fd, 'username'), role: 'owner' };
          S.state.setup_done = true; S.state.authenticated = true;
          await enterApp();
        } catch (ex) { $('#auth-err').textContent = ex.message; }
      });
      return;
    }
    app.innerHTML = `<div class="auth-wrap"><div class="auth-card">
      <div class="auth-brand"><img src="/icon.svg" alt=""><div><h1>SpeedVPN</h1><small>${esc(S.state.sub_title || 'VPN Panel')}</small></div></div>
      <p class="auth-sub">${esc(t('Sign in'))}</p>
      <form id="login-form">
        ${fInput('username', 'Username', '', 'required autocomplete="username"')}
        ${fInput('password', 'Password', '', 'type="password" required autocomplete="current-password"')}
        <div id="totp-wrap" style="display:none">${fInput('totp', 'Two-factor code', '', 'inputmode="numeric" autocomplete="one-time-code"')}</div>
        <div class="err" id="auth-err"></div>
        <button class="btn btn-primary btn-block" type="submit">${esc(t('Sign in'))}</button>
      </form>
      <div class="auth-foot">${langSwitch()}</div>
    </div></div>`;
    $('#login-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const fd = new FormData(e.target);
      const err = $('#auth-err');
      err.textContent = '';
      try {
        const res = await api('POST', '/api/login', { username: fdGet(fd, 'username'), password: fdGet(fd, 'password'), totp: fdGet(fd, 'totp') });
        S.me = { username: res.username, role: res.role || 'admin' };
        S.state.authenticated = true;
        await enterApp();
      } catch (ex) {
        if (ex.data && ex.data.totp_required) { $('#totp-wrap').style.display = ''; }
        err.textContent = ex.message === 'invalid username or password' ? t('Invalid credentials') : ex.message;
      }
    });
  }

  const NAV = [
    { group: 'Overview', items: [['dashboard', 'Dashboard', '▦']] },
    { group: 'Network', items: [['nodes', 'Nodes', '▤'], ['inbounds', 'Inbounds', '⇄'], ['tunnels', 'Tunnels', '⇢'], ['services', 'Services', '♥']] },
    { group: 'Management', items: [['users', 'Users', '☺'], ['plans', 'Plans', '★'], ['certificates', 'Certificates', '⛨'], ['templates', 'Templates', '❖']] },
    { group: 'System', items: [['access', 'Access', '⚿'], ['settings', 'Settings', '⚙']] },
  ];

  function renderShell() {
    const navHtml = NAV.map((g) => `<div class="group">${esc(t(g.group))}</div>` + g.items.map(([id, label, ico]) =>
      `<button type="button" data-view="${id}" class="${S.view === id ? 'active' : ''}"><span class="ico">${ico}</span><span>${esc(t(label))}</span></button>`).join('')).join('');
    $('#app').innerHTML = `
      <div class="topbar">
        <div class="top-brand"><img src="/icon.svg" alt=""><div><b>SpeedVPN</b><br><span>${esc(S.state.sub_title || 'Panel')} · v${esc(S.state.version || '')}</span></div></div>
        <div class="top-spacer"></div>
        ${langSwitch()}
        <div class="top-user"><span class="badge gray">${esc(S.me.username)} · ${esc(t(S.me.role === 'owner' ? 'Owner' : S.me.role === 'viewer' ? 'Viewer' : 'Admin'))}</span><button type="button" class="btn btn-sm" id="logout-btn">${esc(t('Sign out'))}</button></div>
      </div>
      <div class="shell">
        <aside class="side"><nav class="nav">${navHtml}</nav></aside>
        <main class="main" id="page"></main>
      </div>`;
    $$('.nav [data-view]').forEach((b) => b.addEventListener('click', () => { location.hash = '#/' + b.dataset.view; }));
    $('#logout-btn').addEventListener('click', async () => {
      try { await api('POST', '/api/logout'); } catch (e) { /* ignore */ }
      S.me = null; S.state.authenticated = false; location.hash = ''; bootAuth();
    });
  }
  function refreshNav() {
    $$('.nav [data-view]').forEach((b) => b.classList.toggle('active', b.dataset.view === S.view));
  }
  function parseHash() {
    const v = (location.hash || '').replace(/^#\/?/, '');
    return NAV.some((g) => g.items.some(([id]) => id === v)) ? v : 'dashboard';
  }
  async function enterApp() {
    try { S.meta = await api('GET', '/api/meta'); } catch (e) { S.meta = { protocols: [], formats: [], templates: [], ss_methods: [] }; }
    S.view = parseHash();
    window.addEventListener('hashchange', () => {
      const v = parseHash();
      if (v !== S.view) { S.view = v; refreshNav(); showPage(); }
    });
    renderShell();
    await showPage();
  }

  const PAGES = {};
  function pageError(el, e) {
    el.innerHTML = `<div class="card"><div class="err">${esc(e.message || String(e))}</div></div>`;
  }

  // ---------- Dashboard ----------
  PAGES.dashboard = async (el) => {
    const d = await api('GET', '/api/dashboard');
    const stat = (k, v, s) => `<div class="stat"><div class="k">${esc(t(k))}</div><div class="v">${esc(v)}</div>${s ? `<div class="s">${esc(s)}</div>` : ''}</div>`;
    const nodesRows = (d.nodes || []).map((n) => `<tr>
      <td><b>${esc(n.name)}</b></td><td class="mono">${esc(n.address)}:${n.port}</td>
      <td>${n.online ? badge('green', t('Online')) : badge('gray', t('Offline'))}</td>
      <td>${n.inbounds_count}</td><td class="mono">${esc(n.node_version || '—')}</td>
      <td>${fmtBytes(n.used_up + n.used_down)}</td></tr>`).join('') || `<tr><td colspan="6" class="empty">${esc(t('No nodes yet'))}</td></tr>`;
    const userRows = (row) => row.map((u) => `<tr><td><b>${esc(u.name)}</b></td><td>${fmtBytes(u.used)}</td><td>${u.data_limit_bytes > 0 ? fmtBytes(u.data_limit_bytes) : t('Unlimited')}</td><td>${fmtDate(u.expire_at)}</td></tr>`).join('');
    const audit = (d.recent_audit || []).map((a) => `<tr><td class="small nowrap">${fmtRel(a.time)}</td><td>${esc(a.user)}</td><td><span class="badge gray mono">${esc(a.action)}</span></td><td class="small muted">${esc(a.detail)}</td></tr>`).join('') || `<tr><td colspan="4" class="empty">${esc(t('No data'))}</td></tr>`;
    const healthTotal = (d.service_ok || 0) + (d.service_failed || 0) + (d.service_unknown || 0);
    el.innerHTML = `
      <div class="page-head"><div><h2>${esc(t('Dashboard'))}</h2><p>${esc(S.state.sub_title || 'SpeedVPN')} · ${esc(t('Overview'))}</p></div></div>
      <div class="stats">
        ${stat('Total users', d.users_total, `${d.users_active} ${t('Active')} · ${d.users_inactive} ${t('Inactive')}`)}
        ${stat('Online users', d.users_online)}
        ${stat('Nodes online', `${d.nodes_online}/${d.nodes_total}`)}
        ${stat('Inbounds enabled', `${d.inbounds_enabled}/${d.inbounds_total}`)}
        ${stat('Templates', d.templates_total + (d.certificates ? ` · ${d.certificates} ${t('Certificates')}` : ''))}
        ${stat('Traffic', fmtBytes((d.traffic_up || 0) + (d.traffic_down || 0)), `↑ ${fmtBytes(d.traffic_up)} · ↓ ${fmtBytes(d.traffic_down)}`)}
      </div>
      <div class="grid2">
        <div class="card"><h3>${esc(t('Fleet'))}</h3><div class="table-wrap"><table>
          <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Address'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Inbounds'))}</th><th>${esc(t('Version'))}</th><th>${esc(t('Used'))}</th></tr></thead>
          <tbody>${nodesRows}</tbody></table></div></div>
        <div class="card"><h3>${esc(t('Service health'))}</h3>
          <div class="row mb">${badge('green', `${t('Healthy')}: ${d.service_ok || 0}`)}${badge('red', `${t('Failed')}: ${d.service_failed || 0}`)}${badge('gray', `${t('Unknown')}: ${d.service_unknown || 0}`)}</div>
          <div class="bar"><i style="width:${healthTotal ? Math.round((d.service_ok || 0) * 100 / healthTotal) : 0}%"></i></div>
          <div class="row mt"><a href="#/services" class="btn btn-sm">${esc(t('Services'))}</a></div>
        </div>
      </div>
      <div class="grid2 mt">
        <div class="card"><h3>${esc(t('Top users'))}</h3><div class="table-wrap"><table>
          <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Used'))}</th><th>${esc(t('Data limit (GB)'))}</th><th>${esc(t('Expiry'))}</th></tr></thead>
          <tbody>${userRows(d.top_users || []) || `<tr><td colspan="4" class="empty">${esc(t('No users yet'))}</td></tr>`}</tbody></table></div></div>
        <div class="card"><h3>${esc(t('Recent users'))}</h3><div class="table-wrap"><table>
          <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Used'))}</th><th>${esc(t('Data limit (GB)'))}</th><th>${esc(t('Expiry'))}</th></tr></thead>
          <tbody>${userRows(d.recent_users || []) || `<tr><td colspan="4" class="empty">${esc(t('No users yet'))}</td></tr>`}</tbody></table></div></div>
      </div>
      <div class="card mt"><h3>${esc(t('Recent activity'))}</h3><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Time'))}</th><th>${esc(t('Who'))}</th><th>${esc(t('Action'))}</th><th>${esc(t('Detail'))}</th></tr></thead>
        <tbody>${audit}</tbody></table></div></div>`;
  };

  // ---------- Nodes ----------
  PAGES.nodes = async (el) => {
    const nodes = await api('GET', '/api/nodes');
    const rows = nodes.map((n) => `<tr>
      <td><b>${esc(n.name)}</b>${n.remote_host ? `<div class="small muted">${esc(n.remote_host)}</div>` : ''}</td>
      <td class="mono">${esc(n.address)}:${n.port}</td>
      <td>${n.online ? badge('green', t('Online')) : badge('gray', t('Offline'))}<div class="small muted">${n.last_seen ? fmtRel(n.last_seen) : ''}</div></td>
      <td>${esc(n.node_version || '—')}</td>
      <td>${n.inbounds_count}</td>
      <td class="small">↑ ${fmtBytes(n.used_up)}<br>↓ ${fmtBytes(n.used_down)}</td>
      <td><div class="row">
        <button class="btn btn-sm" data-act="install" data-id="${n.id}">${esc(t('Install command'))}</button>
        ${canWrite() ? `<button class="btn btn-sm" data-act="edit" data-id="${n.id}">${esc(t('Edit'))}</button>
        <button class="btn btn-sm" data-act="rotate" data-id="${n.id}">${esc(t('Rotate token'))}</button>
        <button class="btn btn-sm" data-act="reset" data-id="${n.id}">${esc(t('Reset traffic'))}</button>
        <button class="btn btn-sm btn-danger" data-act="del" data-id="${n.id}">${esc(t('Delete'))}</button>` : ''}
      </div></td></tr>`).join('') || `<tr><td colspan="7" class="empty">${esc(t('No nodes yet'))}</td></tr>`;

    el.innerHTML = `
      <div class="page-head"><div><h2>${esc(t('Nodes'))}</h2><p>${esc(t('Nodes'))}: ${nodes.length}</p></div>
        ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-node">＋ ${esc(t('Add node'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Address'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Version'))}</th><th>${esc(t('Inbounds'))}</th><th>${esc(t('Used'))}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;

    const byId = Object.fromEntries(nodes.map((n) => [String(n.id), n]));
    const openForm = (n) => {
      modal({
        title: n ? t('Edit') + ' · ' + n.name : t('Add node'),
        body: `
          ${fInput('name', 'Name', n ? n.name : '', 'required')}
          ${fInput('address', 'Address', n ? n.address : '', 'required placeholder="203.0.113.10"')}
          <div class="field-row">${fNum('port', 'Port', n ? n.port : 443, 'min="1" max="65535"')}${fInput('sni', 'SNI', n ? n.sni : 'www.yahoo.com')}</div>
          ${fInput('flow', 'Flow', n ? n.flow : '', 'placeholder="xtls-rprx-vision"')}
          ${fCheck('enabled', 'Enabled', n ? n.enabled : true)}
          ${!n ? fCheck('no_default_inbound', 'Do not create a default VLESS Reality inbound', false) : ''}`,
        onSubmit: async (fd) => {
          const body = {
            name: fdGet(fd, 'name'), address: fdGet(fd, 'address'), port: fdNum(fd, 'port') || 443,
            sni: fdGet(fd, 'sni'), flow: fdGet(fd, 'flow'), enabled: fd.get('enabled') === 'on',
            no_default_inbound: fd.get('no_default_inbound') === 'on',
          };
          if (n) await api('PUT', '/api/nodes/' + n.id, body); else await api('POST', '/api/nodes', body);
          toast(t('Saved')); showPage();
        },
      });
    };

    const addBtn = $('#add-node', el);
    if (addBtn) addBtn.onclick = () => openForm(null);
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      const n = byId[b.dataset.id];
      if (!n) return;
      const act = b.dataset.act;
      if (act === 'edit') openForm(n);
      else if (act === 'install') {
        modal({ title: t('Install command'), submit: t('Close'), hideSubmit: true,
          body: `<p class="muted small">${esc(n.name)} · ${esc(n.address)}</p><textarea class="mono" rows="5" readonly onclick="this.select()">${esc(n.install_command)}</textarea>`,
          onSubmit: async () => {} });
      } else if (act === 'rotate') {
        confirmModal(async () => { await api('POST', `/api/nodes/${n.id}/rotate-token`); toast(t('Done')); showPage(); });
      } else if (act === 'reset') {
        confirmModal(async () => { await api('POST', `/api/nodes/${n.id}/reset-traffic`); toast(t('Done')); showPage(); });
      } else if (act === 'del') {
        confirmModal(async () => { await api('DELETE', '/api/nodes/' + n.id); toast(t('Deleted')); showPage(); });
      }
    });
  };

  // ---------- Inbounds ----------
  PAGES.inbounds = async (el) => {
    const [inbounds, nodes, templates, certs] = await Promise.all([
      api('GET', '/api/inbounds'), api('GET', '/api/nodes'), api('GET', '/api/templates'), api('GET', '/api/certificates'),
    ]);
    const protocols = S.meta.protocols || [];
    const protoById = Object.fromEntries(protocols.map((p) => [p.id, p]));
    const nodeName = Object.fromEntries(nodes.map((n) => [n.id, n.name]));

    const rows = inbounds.map((ib) => `<tr>
      <td><b>${esc(ib.name)}</b></td>
      <td>${esc(nodeName[ib.node_id] || ('#' + ib.node_id))}</td>
      <td><span class="badge gray">${esc(protoById[ib.protocol] ? protoById[ib.protocol].name : ib.protocol)}</span></td>
      <td class="small">${esc(ib.engine)}</td>
      <td class="mono">${ib.port || '—'}</td>
      <td class="small">${esc(ib.network || '')}${ib.security && ib.security !== 'none' ? ' · ' + esc(ib.security) : ''}</td>
      <td>${ib.enabled ? badge('green', t('Enabled')) : badge('gray', t('Disabled'))}</td>
      <td><div class="row">
        ${canWrite() ? `<button class="btn btn-sm" data-act="edit" data-id="${ib.id}">${esc(t('Edit'))}</button>
        <button class="btn btn-sm" data-act="rotate" data-id="${ib.id}">${esc(t('Rotate keys'))}</button>
        <button class="btn btn-sm btn-danger" data-act="del" data-id="${ib.id}">${esc(t('Delete'))}</button>` : ''}
      </div></td></tr>`).join('') || `<tr><td colspan="8" class="empty">${esc(t('No inbounds yet'))}</td></tr>`;

    el.innerHTML = `
      <div class="page-head"><div><h2>${esc(t('Inbounds'))}</h2><p>${protocols.length} ${esc(t('Protocol'))} · ${inbounds.length} ${esc(t('Inbounds'))}</p></div>
        ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-inb">＋ ${esc(t('Add inbound'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Node'))}</th><th>${esc(t('Protocol'))}</th><th>${esc(t('Engine'))}</th><th>${esc(t('Port'))}</th><th>${esc(t('Network'))} / ${esc(t('Security'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;

    const TPL_FIELDS = ['protocol', 'port', 'network', 'security', 'sni', 'flow', 'path', 'host', 'service_name', 'cert_id', 'encryption',
      'up_mbps', 'down_mbps', 'obfs_type', 'obfs_password', 'handshake_server', 'handshake_port', 'ss_method', 'shadowtls_version',
      'snell_version', 'congestion_control', 'naive_udp', 'key', 'extra'];

    const dynamicFields = (ib, onlyProto) => {
      const proto = ib.protocol || 'vless';
      const info = protoById[proto] || { networks: ['tcp'], security: ['none'] };
      const network = ib.network || (info.networks && info.networks[0]) || 'tcp';
      const security = ib.security || ((info.security || ['none']).includes('none') ? 'none' : (info.security || ['none'])[0]);
      const isProxyT = ['vless', 'vmess', 'trojan'].includes(proto);
      const needPath = isProxyT && ['ws', 'httpupgrade', 'http', 'xhttp'].includes(network);
      let h = '';
      if (onlyProto) {
        h += fSelect('network', 'Network', info.networks || ['tcp'], network);
        h += fSelect('security', 'Security', info.security || ['none'], security);
      }
      h += `<div class="field-row">` + fInput('port', 'Port', ib.port || info.default_port || 443, 'type="number" min="1" max="65535"') + fInput('sni', 'SNI', ib.sni || '', 'placeholder="www.example.com"') + `</div>`;
      if (security === 'tls' || ['naive', 'anytls', 'trusttunnel', 'openconnect'].includes(proto)) {
        const opts = [['', t('Auto (self-signed)')]].concat(certs.map((c) => [String(c.id), `${c.name} (${fmtDate(c.not_after)})`]));
        h += fSelect('cert_id', 'Certificate', opts, ib.cert_id || '');
      }
      if (security === 'reality') {
        h += `<div class="field-row">` + fInput('handshake_server', 'Handshake server', ib.handshake_server || '', 'placeholder="www.yahoo.com"') + fInput('handshake_port', 'Handshake port', ib.handshake_port || 443, 'type="number"') + `</div>`;
      }
      if (proto === 'vless') {
        h += `<div class="field-row">` + fSelect('flow', 'Flow', ['', 'xtls-rprx-vision'], ib.flow || '') + fInput('encryption', 'Encryption', ib.encryption || '', `placeholder="VLESS Encryption"`) + `</div>`;
      }
      if (network === 'grpc') h += fInput('service_name', 'Service name', ib.service_name || 'grpc');
      if (needPath || (proto === 'trojan' && ['ws', 'httpupgrade', 'xhttp'].includes(network))) {
        h += `<div class="field-row">` + fInput('path', 'Path', ib.path || '', 'placeholder="/path"') + fInput('host', 'Host', ib.host || '') + `</div>`;
      }
      if (proto === 'shadowsocks') {
        h += fSelect('ss_method', 'Method', S.meta.ss_methods || [], ib.ss_method || 'chacha20-ietf-poly1305');
      }
      if (proto === 'hysteria' || proto === 'hysteria2') {
        h += `<div class="field-row">` + fNum('up_mbps', 'Up Mbps', ib.up_mbps || 100) + fNum('down_mbps', 'Down Mbps', ib.down_mbps || 100) + `</div>`;
      }
      if (proto === 'hysteria2') {
        h += `<div class="field-row">` + fSelect('obfs_type', 'Obfs type', [['', '—'], ['salamander', 'salamander']], ib.obfs_type || '') + fInput('obfs_password', 'Obfs password', ib.obfs_password || '') + `</div>`;
      }
      if (proto === 'tuic') h += fSelect('congestion_control', 'Congestion control', ['bbr', 'cubic', 'new_reno'], ib.congestion_control || 'bbr');
      if (proto === 'naive') {
        h += fSelect('congestion_control', 'Congestion control', ['bbr', 'cubic', 'reno'], ib.congestion_control || 'bbr');
        h += fCheck('naive_udp', 'Naive UDP', !!ib.naive_udp);
      }
      if (proto === 'shadowtls') {
        h += `<div class="field-row">` + fInput('handshake_server', 'Handshake server', ib.handshake_server || 'www.microsoft.com') + fNum('handshake_port', 'Handshake port', ib.handshake_port || 443) + `</div>`;
      }
      if (proto === 'snell') {
        h += `<div class="field-row">` + fSelect('snell_version', 'Snell version', [['5', 'v5'], ['6', 'v6']], String(ib.snell_version || 5)) + fInput('obfs_type', 'Obfs type', ib.obfs_type || '', 'placeholder="http / default"') + `</div>`;
      }
      if (proto === 'tailscale') {
        h += fInput('key', 'Tailscale auth key', ib.key || '', 'placeholder="tskey-auth-…"');
      } else if (['mtproxy', 'sudoku', 'wireguard', 'snell', 'shadowsocks', 'trusttunnel'].includes(proto)) {
        h += fInput('key', 'Key (optional)', ib.key || '', 'autocomplete="off"');
      }
      if (proto === 'mieru') h += `<p class="muted small">${esc(t('Mieru'))}: TCP / UDP / both</p>`;
      if (proto === 'openvpn') h += fInput('address', 'Tunnel subnet (CIDR)', (ib.extra && ib.extra.address) || '10.8.0.1/24');
      return h;
    };

    const openForm = (ib) => {
      const editing = !!ib;
      const init = ib || { node_id: nodes.length ? nodes[0].id : 0, protocol: 'vless', network: 'tcp', security: 'reality', sni: 'www.yahoo.com', enabled: true, port: 443 };
      const nodeOpts = nodes.map((n) => [String(n.id), n.name]);
      const protoOpts = protocols.map((p) => [p.id, `${p.name} — ${p.engine}`]);
      const tplOpts = [['', '—']].concat((templates || []).map((tp) => [tp.key ? 'key:' + tp.key : 'id:' + tp.id, (tp.builtin ? '★ ' : '') + tp.name]));
      const m = modal({
        title: editing ? t('Edit') + ' · ' + ib.name : t('Add inbound'),
        wide: true,
        body: `
          ${editing ? '' : `<div class="field-row">${fSelect('template', 'Templates', tplOpts, '')}${fSelect('node_id', 'Node', nodeOpts, String(init.node_id))}</div>`}
          <div class="field-row">${fSelect('protocol', 'Protocol', protoOpts, init.protocol)}${fInput('name', 'Name', ib ? ib.name : '', 'placeholder="' + esc(t('Optional')) + '"')}</div>
          ${editing ? `<p class="muted small">${esc(t('Node'))}: ${esc(nodeName[ib.node_id] || '#' + ib.node_id)} · ${esc(ib.engine)}</p>` : ''}
          <div id="dyn-fields">${dynamicFields(init, true)}</div>
          ${fCheck('enabled', 'Enabled', init.enabled)}`,
        onSubmit: async (fd) => {
          const get = (k) => fd.get(k);
          const val = (k) => { const v = fd.get(k); return v == null ? '' : String(v); };
          const body = {
            node_id: editing ? ib.node_id : (parseInt(fd.get('node_id'), 10) || 0),
            protocol: val('protocol') || 'vless',
            name: val('name'),
            port: parseInt(val('port'), 10) || 0,
            network: val('network'),
            security: val('security'),
            sni: val('sni'),
            cert_id: parseInt(val('cert_id'), 10) || 0,
            flow: val('flow'),
            path: val('path'),
            host: val('host'),
            service_name: val('service_name'),
            encryption: val('encryption'),
            up_mbps: parseInt(val('up_mbps'), 10) || 0,
            down_mbps: parseInt(val('down_mbps'), 10) || 0,
            obfs_type: val('obfs_type'),
            obfs_password: val('obfs_password'),
            handshake_server: val('handshake_server'),
            handshake_port: parseInt(val('handshake_port'), 10) || 0,
            ss_method: val('ss_method'),
            shadowtls_version: parseInt(val('shadowtls_version'), 10) || 0,
            snell_version: parseInt(val('snell_version'), 10) || 0,
            congestion_control: val('congestion_control'),
            naive_udp: fd.get('naive_udp') === 'on',
            key: val('key'),
            enabled: fd.get('enabled') === 'on',
            extra: {},
          };
          if (body.protocol === 'openvpn' && val('address')) body.extra.address = val('address');
          if (editing) await api('PUT', '/api/inbounds/' + ib.id, body);
          else await api('POST', '/api/inbounds', body);
          toast(t('Saved')); showPage();
        },
      });
      const form = m.form;
      const redraw = () => {
        const cur = {
          protocol: valOf('protocol'), network: valOf('network'), security: valOf('security'), node_id: init.node_id,
          sni: valOf('sni'), cert_id: valOf('cert_id'), flow: valOf('flow'), path: valOf('path'), host: valOf('host'),
          service_name: valOf('service_name'), encryption: valOf('encryption'), port: valOf('port'),
          up_mbps: valOf('up_mbps'), down_mbps: valOf('down_mbps'), obfs_type: valOf('obfs_type'),
          obfs_password: valOf('obfs_password'), handshake_server: valOf('handshake_server'), handshake_port: valOf('handshake_port'),
          ss_method: valOf('ss_method'), snell_version: valOf('snell_version'), congestion_control: valOf('congestion_control'),
          naive_udp: form.elements.naive_udp ? form.elements.naive_udp.checked : false, key: valOf('key'),
          extra: { address: valOf('address') },
        };
        $('#dyn-fields', form).innerHTML = dynamicFields(cur, true);
        bindProto();
      };
      const valOf = (k) => { const e = form.elements[k]; return e ? String(e.value) : ''; };
      const bindProto = () => {
        ['protocol', 'network', 'security'].forEach((k) => {
          const e = form.elements[k];
          if (e) e.onchange = redraw;
        });
        const tp = form.elements.template;
        if (tp) tp.onchange = () => {
          const v = tp.value;
          if (!v) return;
          let tpl = null;
          if (v.startsWith('key:')) tpl = (templates || []).find((x) => x.key === v.slice(4));
          else tpl = (templates || []).find((x) => 'id:' + x.id === v);
          if (!tpl) return;
          form.elements.protocol.value = tpl.protocol;
          const f = tpl.fields || {};
          Object.keys(f).forEach((k) => {
            if (['protocol', 'port', 'network', 'security', 'sni', 'flow', 'path', 'host', 'service_name', 'cert_id',
              'up_mbps', 'down_mbps', 'obfs_type', 'obfs_password', 'handshake_server', 'handshake_port', 'ss_method',
              'snell_version', 'congestion_control', 'key'].includes(k) && form.elements[k]) {
              form.elements[k].value = f[k] == null ? '' : String(f[k]);
            }
          });
          redraw();
        };
      };
      if (!editing) bindProto();
    };

    const addBtn = $('#add-inb', el);
    if (addBtn) addBtn.onclick = () => openForm(null);
    const byId = Object.fromEntries(inbounds.map((x) => [String(x.id), x]));
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      const ib = byId[b.dataset.id];
      if (!ib) return;
      if (b.dataset.act === 'edit') openForm(ib);
      else if (b.dataset.act === 'rotate') {
        confirmModal(async () => { await api('POST', `/api/inbounds/${ib.id}/rotate-keys`); toast(t('Done')); showPage(); });
      } else if (b.dataset.act === 'del') {
        confirmModal(async () => { await api('DELETE', '/api/inbounds/' + ib.id); toast(t('Deleted')); showPage(); });
      }
    });
  };

  // ---------- Tunnels ----------
  PAGES.tunnels = async (el) => {
    const [tunnels, nodes] = await Promise.all([api('GET', '/api/tunnels'), api('GET', '/api/nodes')]);
    const nodeName = Object.fromEntries(nodes.map((n) => [n.id, n.name]));
    const rows = tunnels.map((x) => `<tr>
      <td><b>${esc(x.name)}</b></td><td>${esc(nodeName[x.relay_node_id] || ('#' + x.relay_node_id))}</td>
      <td class="mono">${esc(x.target_host)}:${x.target_port}</td><td class="mono">${esc((x.ports || []).join(', '))}</td>
      <td>${esc(x.network)}</td><td>${x.enabled ? badge('green', t('Enabled')) : badge('gray', t('Disabled'))}</td>
      <td><div class="row">${canWrite() ? `<button class="btn btn-sm" data-act="edit" data-id="${x.id}">${esc(t('Edit'))}</button><button class="btn btn-sm btn-danger" data-act="del" data-id="${x.id}">${esc(t('Delete'))}</button>` : ''}</div></td></tr>`).join('')
      || `<tr><td colspan="7" class="empty">${esc(t('No tunnels yet'))}</td></tr>`;
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Tunnels'))}</h2><p>${esc(t('Tunnels'))}: ${tunnels.length}</p></div>
      ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-tunnel">＋ ${esc(t('Add tunnel'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Relay node'))}</th><th>${esc(t('Target host'))} : ${esc(t('Target port'))}</th><th>${esc(t('Ports (comma separated)'))}</th><th>${esc(t('Network'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;
    const byId = Object.fromEntries(tunnels.map((x) => [String(x.id), x]));
    const openForm = (x) => {
      modal({
        title: x ? t('Edit') + ' · ' + x.name : t('Add tunnel'),
        body: `
          ${fInput('name', 'Name', x ? x.name : '', 'required')}
          ${fSelect('relay_node_id', 'Relay node', nodes.map((n) => [String(n.id), n.name]), x ? String(x.relay_node_id) : (nodes[0] ? String(nodes[0].id) : ''))}
          <div class="field-row">${fInput('target_host', 'Target host', x ? x.target_host : '', 'required')}${fNum('target_port', 'Target port', x ? x.target_port : 80, 'min="1" max="65535" required')}</div>
          ${fInput('ports', 'Ports (comma separated)', x ? (x.ports || []).join(', ') : '', 'required placeholder="8080, 8443"')}
          ${fSelect('network', 'Network', [['tcp', 'TCP'], ['udp', 'UDP'], ['both', 'TCP + UDP']], x ? x.network : 'tcp')}
          ${fCheck('enabled', 'Enabled', x ? x.enabled : true)}`,
        onSubmit: async (fd) => {
          const ports = fdGet(fd, 'ports').split(/[,\s]+/).map((s) => parseInt(s, 10)).filter((n) => Number.isFinite(n) && n > 0);
          const body = {
            name: fdGet(fd, 'name'), relay_node_id: parseInt(fdGet(fd, 'relay_node_id'), 10) || 0,
            target_host: fdGet(fd, 'target_host'), target_port: fdNum(fd, 'target_port'),
            ports, network: fdGet(fd, 'network'), enabled: fd.get('enabled') === 'on',
          };
          if (x) await api('PUT', '/api/tunnels/' + x.id, body); else await api('POST', '/api/tunnels', body);
          toast(t('Saved')); showPage();
        },
      });
    };
    const add = $('#add-tunnel', el);
    if (add) add.onclick = () => openForm(null);
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      const x = byId[b.dataset.id];
      if (!x) return;
      if (b.dataset.act === 'edit') openForm(x);
      else if (b.dataset.act === 'del') confirmModal(async () => { await api('DELETE', '/api/tunnels/' + x.id); toast(t('Deleted')); showPage(); });
    });
  };

  // ---------- Users ----------
  PAGES.users = async (el) => {
    const [users, plans] = await Promise.all([api('GET', '/api/users'), api('GET', '/api/plans')]);
    const planName = Object.fromEntries(plans.map((p) => [p.id, p.name]));
    const subBase = location.origin;
    const rows = users.map((u) => {
      const st = userStatus(u);
      const pct = u.data_limit_bytes > 0 ? Math.min(100, Math.round(u.used * 100 / u.data_limit_bytes)) : 0;
      return `<tr>
        <td><b>${esc(u.name)}</b><div class="small muted">${esc(u.login)}</div></td>
        <td>${badge(st.cls, st.text)}${u.online ? ' ' + badge('green', t('Online')) : ''}</td>
        <td class="small">${fmtBytes(u.used)}${u.data_limit_bytes > 0 ? ' / ' + fmtBytes(u.data_limit_bytes) : ' / ' + t('Unlimited')}
          ${u.data_limit_bytes > 0 ? `<div class="bar" style="max-width:140px;margin-top:4px"><i style="width:${pct}%"></i></div>` : ''}</td>
        <td class="small nowrap">${fmtDate(u.expire_at)}</td>
        <td class="small muted nowrap">${u.last_active ? fmtRel(u.last_active) : t('Never')}</td>
        <td><div class="row">
          <button class="btn btn-sm" data-act="sub" data-id="${u.id}">${esc(t('Subscription'))}</button>
          ${canWrite() ? `<button class="btn btn-sm" data-act="edit" data-id="${u.id}">${esc(t('Edit'))}</button>
          <button class="btn btn-sm" data-act="${u.enabled ? 'disable' : 'enable'}" data-id="${u.id}">${esc(t(u.enabled ? 'Disable' : 'Enable'))}</button>
          <button class="btn btn-sm" data-act="reset" data-id="${u.id}">${esc(t('Reset traffic'))}</button>
          <button class="btn btn-sm" data-act="revoke" data-id="${u.id}">${esc(t('Revoke'))}</button>
          <button class="btn btn-sm btn-danger" data-act="del" data-id="${u.id}">${esc(t('Delete'))}</button>` : ''}
        </div></td></tr>`;
    }).join('') || `<tr><td colspan="6" class="empty">${esc(t('No users yet'))}</td></tr>`;

    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Users'))}</h2><p>${esc(t('Users'))}: ${users.length} · ${esc(t('Plans'))}: ${plans.length}</p></div>
      ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-user">＋ ${esc(t('Add user'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Used'))}</th><th>${esc(t('Expiry'))}</th><th>${esc(t('Last used'))}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;

    const byId = Object.fromEntries(users.map((u) => [String(u.id), u]));
    const planOpts = [['0', '—']].concat(plans.map((p) => [String(p.id), `${p.name} (${p.data_limit_bytes > 0 ? fmtBytes(p.data_limit_bytes) : t('Unlimited')} / ${p.duration_days || '∞'}d)`]));
    const dateVal = (ts) => {
      if (!ts) return '';
      const d = new Date(ts * 1000);
      const p = (n) => String(n).padStart(2, '0');
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
    };
    const openForm = (u) => {
      const limitGB = u && u.data_limit_bytes > 0 ? (u.data_limit_bytes / GB).toFixed(2).replace(/\.?0+$/, '') : '';
      const m = modal({
        title: u ? t('Edit') + ' · ' + u.name : t('Add user'),
        body: `
          ${fInput('name', 'Name', u ? u.name : '', 'required')}
          ${fInput('note', 'Note', u ? u.note : '')}
          ${fSelect('plan_id', 'Plan', planOpts, u ? String(u.plan_id || 0) : '0')}
          <div class="field-row">${fInput('data_limit_gb', 'Data limit (GB)', limitGB, 'type="number" step="0.01" min="0" placeholder="0 = unlimited"')}${fInput('expire_date', 'Expires at', dateVal(u ? u.expire_at : 0), 'type="date"')}</div>
          ${fCheck('enabled', 'Enabled', u ? u.enabled : true)}`,
        onSubmit: async (fd) => {
          const gb = parseFloat(fdGet(fd, 'data_limit_gb')) || 0;
          const dateStr = fdGet(fd, 'expire_date');
          let expireAt = 0;
          if (dateStr) { const d = new Date(dateStr + 'T23:59:59'); expireAt = Math.floor(d.getTime() / 1000) || 0; }
          const body = {
            name: fdGet(fd, 'name'), note: fdGet(fd, 'note'), plan_id: parseInt(fdGet(fd, 'plan_id'), 10) || 0,
            data_limit_bytes: Math.round(gb * GB), expire_at: expireAt, enabled: fd.get('enabled') === 'on',
          };
          if (u) await api('PUT', '/api/users/' + u.id, body); else await api('POST', '/api/users', body);
          toast(t('Saved')); showPage();
        },
      });
      const planSel = m.form.elements.plan_id;
      if (planSel) planSel.onchange = () => {
        const p = plans.find((x) => String(x.id) === planSel.value);
        if (!p) return;
        const gbEl = m.form.elements.data_limit_gb;
        if (gbEl) gbEl.value = p.data_limit_bytes > 0 ? (p.data_limit_bytes / GB).toFixed(2).replace(/\.?0+$/, '') : '';
      };
    };

    const openSub = async (u) => {
      const fmts = S.meta.formats || ['links', 'base64', 'clash', 'singbox', 'xray', 'wireguard', 'openvpn'];
      const sel = S.subFormat || 'links';
      const m = modal({
        title: t('Subscription') + ' · ' + u.name, wide: true, submit: t('Close'), hideSubmit: true,
        body: `<div class="field">${esc(t('Subscription link'))}: <div class="row"><input class="mono" readonly value="${esc(subBase + u.sub_path)}" onclick="this.select()"><button type="button" class="btn btn-sm" id="copy-sub">${esc(t('Copy link'))}</button></div></div>
          <div class="field"><label>${esc(t('Subscription formats'))}</label><div class="row">
            ${fmts.map((f) => `<a class="btn btn-sm ${f === sel ? 'btn-primary' : ''}" target="_blank" rel="noopener" href="${esc(subBase + u.sub_path + '?format=' + f)}">${esc(f)}</a>`).join('')}
          </div></div>
          <textarea class="mono" rows="10" readonly onclick="this.select()" id="sub-content">${esc(t('Loading…'))}</textarea>`,
        onSubmit: async () => {},
      });
      $('#copy-sub', m.form).onclick = () => copyText(subBase + u.sub_path, t('Copied'));
      try {
        const r = await fetch(subBase + u.sub_path + '?format=' + sel, { credentials: 'omit' });
        const txt = await r.text();
        const ta = $('#sub-content', m.form); if (ta) ta.value = r.ok ? txt : (t('Error') || 'Error') + ': ' + txt;
      } catch (e) { const ta = $('#sub-content', m.form); if (ta) ta.value = e.message; }
    };

    const addBtn = $('#add-user', el);
    if (addBtn) addBtn.onclick = () => openForm(null);
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]');
      if (!b) return;
      const u = byId[b.dataset.id];
      if (!u) return;
      const act = b.dataset.act;
      if (act === 'edit') openForm(u);
      else if (act === 'sub') openSub(u);
      else if (act === 'enable' || act === 'disable') { await api('POST', `/api/users/${u.id}/${act}`); showPage(); }
      else if (act === 'reset') confirmModal(async () => { await api('POST', `/api/users/${u.id}/reset-traffic`); toast(t('Done')); showPage(); });
      else if (act === 'revoke') confirmModal(async () => { await api('POST', `/api/users/${u.id}/revoke`); toast(t('Done')); showPage(); });
      else if (act === 'del') confirmModal(async () => { await api('DELETE', '/api/users/' + u.id); toast(t('Deleted')); showPage(); });
    });
  };

  // ---------- Plans ----------
  PAGES.plans = async (el) => {
    const plans = await api('GET', '/api/plans');
    const rows = plans.map((p) => `<tr>
      <td><b>${esc(p.name)}</b><div class="small muted">${esc(p.description || '')}</div></td>
      <td>${p.data_limit_bytes > 0 ? fmtBytes(p.data_limit_bytes) : t('Unlimited')}</td>
      <td>${p.duration_days || '∞'}</td><td>${esc(p.price || '—')}</td>
      <td>${p.enabled ? badge('green', t('Enabled')) : badge('gray', t('Disabled'))}</td>
      <td><div class="row">${canWrite() ? `<button class="btn btn-sm" data-act="edit" data-id="${p.id}">${esc(t('Edit'))}</button><button class="btn btn-sm btn-danger" data-act="del" data-id="${p.id}">${esc(t('Delete'))}</button>` : ''}</div></td></tr>`).join('')
      || `<tr><td colspan="6" class="empty">${esc(t('No plans yet'))}</td></tr>`;
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Plans'))}</h2><p>${esc(t('Plans'))}: ${plans.length}</p></div>
      ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-plan">＋ ${esc(t('Add plan'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Traffic'))}</th><th>${esc(t('Duration (days)'))}</th><th>${esc(t('Price'))}</th><th>${esc(t('Status'))}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;
    const byId = Object.fromEntries(plans.map((p) => [String(p.id), p]));
    const openForm = (p) => {
      modal({
        title: p ? t('Edit') + ' · ' + p.name : t('Add plan'),
        body: `${fInput('name', 'Name', p ? p.name : '', 'required')}
          <div class="field-row">${fInput('data_gb', 'Data limit (GB)', p && p.data_limit_bytes > 0 ? (p.data_limit_bytes / GB).toFixed(2).replace(/\.?0+$/, '') : '', 'type="number" step="0.01" min="0" placeholder="0 = unlimited"')}${fNum('duration_days', 'Duration (days)', p ? p.duration_days : 30, 'min="0"')}</div>
          ${fInput('price', 'Price', p ? p.price : '')}
          ${fInput('description', 'Description', p ? p.description : '')}
          ${fCheck('enabled', 'Enabled', p ? p.enabled : true)}`,
        onSubmit: async (fd) => {
          const body = {
            name: fdGet(fd, 'name'), data_limit_bytes: Math.round((parseFloat(fdGet(fd, 'data_gb')) || 0) * GB),
            duration_days: fdNum(fd, 'duration_days'), price: fdGet(fd, 'price'), description: fdGet(fd, 'description'),
            enabled: fd.get('enabled') === 'on',
          };
          if (p) await api('PUT', '/api/plans/' + p.id, body); else await api('POST', '/api/plans', body);
          toast(t('Saved')); showPage();
        },
      });
    };
    const add = $('#add-plan', el);
    if (add) add.onclick = () => openForm(null);
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]'); if (!b) return;
      const p = byId[b.dataset.id]; if (!p) return;
      if (b.dataset.act === 'edit') openForm(p);
      else if (b.dataset.act === 'del') confirmModal(async () => { await api('DELETE', '/api/plans/' + p.id); toast(t('Deleted')); showPage(); });
    });
  };

  // ---------- Certificates ----------
  PAGES.certificates = async (el) => {
    const certs = await api('GET', '/api/certificates');
    const now = Date.now() / 1000;
    const rows = certs.map((c) => `<tr>
      <td><b>${esc(c.name)}</b></td><td class="mono">${esc(c.domain)}</td>
      <td>${c.self_signed ? badge('amber', 'self-signed') : badge('gray', 'CA')}</td>
      <td class="small nowrap">${fmtDate(c.not_after)} ${c.expired || c.not_after < now ? badge('red', t('Expired')) : ''}</td>
      <td>${c.in_use}</td>
      <td><div class="row">${canWrite() ? `<button class="btn btn-sm btn-danger" data-act="del" data-id="${c.id}">${esc(t('Delete'))}</button>` : ''}</div></td></tr>`).join('')
      || `<tr><td colspan="6" class="empty">${esc(t('No certificates yet'))}</td></tr>`;
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Certificates'))}</h2><p>${esc(t('Certificates'))}: ${certs.length}</p></div>
      ${canWrite() ? `<div class="head-actions"><button class="btn" id="self-cert">＋ ${esc(t('Self-signed certificate'))}</button><button class="btn btn-primary" id="import-cert">＋ ${esc(t('Import certificate'))}</button></div>` : ''}</div>
      <div class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Domain'))}</th><th>${esc(t('Type')) || ''}</th><th>${esc(t('Expiry'))}</th><th>${esc(t('In use')) || 'In use'}</th><th>${esc(t('Actions'))}</th></tr></thead>
        <tbody>${rows}</tbody></table></div></div>`;
    const byId = Object.fromEntries(certs.map((c) => [String(c.id), c]));
    const selfBtn = $('#self-cert', el);
    if (selfBtn) selfBtn.onclick = () => modal({
      title: t('Self-signed certificate'),
      body: `${fInput('domain', 'Domain', 'www.example.com', 'required')}${fInput('name', 'Name', '', 'placeholder="' + esc(t('Optional')) + '"')}`,
      onSubmit: async (fd) => { await api('POST', '/api/certificates/self-signed', { domain: fdGet(fd, 'domain'), name: fdGet(fd, 'name') }); toast(t('Saved')); showPage(); },
    });
    const impBtn = $('#import-cert', el);
    if (impBtn) impBtn.onclick = () => modal({
      title: t('Import certificate'), wide: true,
      body: `${fInput('name', 'Name', '')}${fTextarea('cert_pem', 'Certificate (PEM)', '', 'rows="6" required placeholder="-----BEGIN CERTIFICATE-----"')}${fTextarea('key_pem', 'Private key (PEM)', '', 'rows="6" required placeholder="-----BEGIN PRIVATE KEY-----"')}`,
      onSubmit: async (fd) => { await api('POST', '/api/certificates', { name: fdGet(fd, 'name'), cert_pem: fdGet(fd, 'cert_pem'), key_pem: fdGet(fd, 'key_pem') }); toast(t('Saved')); showPage(); },
    });
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]'); if (!b) return;
      const c = byId[b.dataset.id]; if (!c) return;
      if (b.dataset.act === 'del') confirmModal(async () => { await api('DELETE', '/api/certificates/' + c.id); toast(t('Deleted')); showPage(); });
    });
  };

  // ---------- Templates ----------
  PAGES.templates = async (el) => {
    const templates = await api('GET', '/api/templates');
    const nodes = await api('GET', '/api/nodes');
    const protoById = Object.fromEntries((S.meta.protocols || []).map((p) => [p.id, p]));
    const card = (tp) => `<div class="tmpl">
      <div class="spread"><b>${esc(tp.name)}</b>${tp.builtin ? badge('green', 'built-in') : badge('gray', 'custom')}</div>
      <div class="muted">${esc(tp.description || '')}</div>
      <div class="chips"><span class="chip">${esc(protoById[tp.protocol] ? protoById[tp.protocol].name : tp.protocol)}</span>${Object.entries(tp.fields || {}).slice(0, 4).map(([k, v]) => `<span class="chip">${esc(k)}=${esc(String(v))}</span>`).join('')}</div>
      <div class="foot"><button class="btn btn-sm btn-primary" data-act="apply" data-key="${tp.key ? 'key:' + esc(tp.key) : 'id:' + tp.id}">${esc(t('Apply'))}</button>
        ${tp.builtin || !canWrite() ? '' : `<button class="btn btn-sm btn-danger" data-act="del" data-id="${tp.id}">${esc(t('Delete'))}</button>`}</div></div>`;
    const builtin = templates.filter((x) => x.builtin), custom = templates.filter((x) => !x.builtin);
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Templates'))}</h2><p>${esc(t('Templates'))}: ${templates.length}</p></div>
      ${canWrite() ? `<div class="head-actions"><button class="btn btn-primary" id="add-tpl">＋ ${esc(t('Add template'))}</button></div>` : ''}</div>
      <div class="card"><h3>${esc(t('Built-in templates'))} (${builtin.length})</h3><div class="tmpl-grid">${builtin.map(card).join('')}</div></div>
      <div class="card"><h3>${esc(t('Custom templates'))} (${custom.length})</h3>${custom.length ? `<div class="tmpl-grid">${custom.map(card).join('')}</div>` : `<div class="empty">${esc(t('No data'))}</div>`}</div>`;

    const addBtn = $('#add-tpl', el);
    if (addBtn) addBtn.onclick = () => {
      const protoOpts = (S.meta.protocols || []).map((p) => [p.id, p.name]);
      modal({
        title: t('Add template'), wide: true,
        body: `${fInput('name', 'Name', '', 'required')}${fSelect('protocol', 'Protocol', protoOpts, 'vless')}${fInput('description', 'Description', '')}
          ${fTextarea('fields', 'Features (JSON)', '{"network":"tcp","security":"tls","port":443,"sni":"www.example.com"}', 'rows="5"')}`,
        onSubmit: async (fd) => {
          let fields = {};
          try { fields = JSON.parse(fdGet(fd, 'fields') || '{}'); } catch (e) { throw new Error('invalid JSON'); }
          await api('POST', '/api/templates', { name: fdGet(fd, 'name'), protocol: fdGet(fd, 'protocol'), description: fdGet(fd, 'description'), fields });
          toast(t('Saved')); showPage();
        },
      });
    };
    el.addEventListener('click', async (e) => {
      const b = e.target.closest('[data-act]'); if (!b) return;
      if (b.dataset.act === 'del') {
        confirmModal(async () => { await api('DELETE', '/api/templates/' + b.dataset.id); toast(t('Deleted')); showPage(); });
      } else if (b.dataset.act === 'apply') {
        if (!nodes.length) { toast(t('No nodes yet'), 'err'); return; }
        const ref = b.dataset.key;
        modal({
          title: t('Apply'), 
          body: `${fSelect('node_id', 'Node', nodes.map((n) => [String(n.id), n.name]), String(nodes[0].id))}
            ${fInput('port', 'Port', '', 'type="number" min="1" max="65535" placeholder="' + esc(t('Optional')) + '"')}
            ${fInput('name', 'Name', '', 'placeholder="' + esc(t('Optional')) + '"')}`,
          onSubmit: async (fd) => {
            const body = { node_id: parseInt(fdGet(fd, 'node_id'), 10) || 0 };
            const port = parseInt(fdGet(fd, 'port'), 10); if (port > 0) body.port = port;
            const name = fdGet(fd, 'name'); if (name) body.name = name;
            if (ref.startsWith('key:')) body.key = ref.slice(4); else body.template_id = parseInt(ref.slice(3), 10) || 0;
            await api('POST', '/api/templates/apply', body); toast(t('Applied')); showPage();
          },
        });
      }
    });
  };

  // ---------- Services ----------
  PAGES.services = async (el) => {
    const list = await api('GET', '/api/services');
    const cards = list.map((n) => {
      const sys = n.system || {};
      const units = Object.entries(n.service_status || {});
      const errs = n.service_errors || {};
      const vers = Object.entries(n.core_versions || {});
      const bins = Object.entries(n.installed_bins || {});
      return `<div class="card">
        <div class="spread"><div><h3 style="margin:0">${esc(n.node_name)}</h3><span class="muted small mono">${esc(n.address)}</span></div>
          <div>${n.online ? badge('green', t('Online')) : badge('gray', t('Offline'))} ${badge('gray', n.node_version || '—')}</div></div>
        <div class="grid2 mt">
          <div>
            <div class="kv">
              <span class="k">${esc(t('CPU'))}</span><span>${sys.cpu_percent != null ? Number(sys.cpu_percent).toFixed(1) + '%' : '—'} · ${sys.cpu_cores || 0} cores</span>
              <span class="k">${esc(t('Load'))}</span><span>${sys.load1 != null ? [sys.load1, sys.load5, sys.load15].map((x) => Number(x).toFixed(2)).join(' / ') : '—'}</span>
              <span class="k">${esc(t('Memory'))}</span><span>${sys.mem_total ? fmtBytes(sys.mem_used) + ' / ' + fmtBytes(sys.mem_total) : '—'}</span>
              <span class="k">${esc(t('Disk'))}</span><span>${sys.disk_total ? fmtBytes(sys.disk_used) + ' / ' + fmtBytes(sys.disk_total) : '—'}</span>
              <span class="k">${esc(t('Uptime'))}</span><span>${fmtUptime(sys.uptime_sec)}</span>
              <span class="k">OS</span><span>${esc(sys.os || '')} ${esc(sys.arch || '')}${sys.hostname ? ' · ' + esc(sys.hostname) : ''}</span>
              <span class="k">${esc(t('Last used'))}</span><span>${n.last_seen ? fmtRel(n.last_seen) : t('Never')}</span>
            </div>
          </div>
          <div>
            <div class="small muted mb">${esc(t('Units'))}</div>
            <div class="chips">${units.length ? units.map(([u, ok]) => `<span class="chip ${ok ? 'ok' : 'bad'}" title="${esc(errs[u] || '')}">${ok ? '●' : '○'} ${esc(u)}</span>`).join('') : `<span class="muted small">${esc(t('No data'))}</span>`}</div>
          </div>
        </div>
        <div class="grid2 mt">
          <div><div class="small muted mb">${esc(t('Core versions'))}</div><div class="chips">${vers.length ? vers.map(([k, v]) => `<span class="chip">${esc(k)}: ${esc(v)}</span>`).join('') : `<span class="muted small">${esc(t('No data'))}</span>`}</div></div>
          <div><div class="small muted mb">${esc(t('Installed binaries'))}</div><div class="chips">${bins.length ? bins.map(([k, ok]) => `<span class="chip ${ok ? 'ok' : ''}">${ok ? '✓' : '✗'} ${esc(k)}</span>`).join('') : `<span class="muted small">${esc(t('No data'))}</span>`}</div></div>
        </div>
        <div class="mt small muted">${esc(t('Inbounds'))}: ${(n.inbounds || []).length} · ${(n.inbounds || []).slice(0, 8).map((ib) => esc(ib.name) + (ib.enabled ? '' : ' (off)')).join(' · ')}</div>
      </div>`;
    }).join('') || `<div class="card empty">${esc(t('No nodes yet'))}</div>`;
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Services'))}</h2><p>${esc(t('Nodes'))}: ${list.length}</p></div>
      <div class="head-actions"><button class="btn" id="svc-refresh">↻</button></div></div>${cards}`;
    $('#svc-refresh', el).onclick = () => showPage();
  };

  // ---------- Access ----------
  PAGES.access = async (el) => {
    const tab = S.accessTab || 'admins';
    const tabs = [['admins', 'Admins'], ['tokens', 'API tokens'], ['audit', 'Audit log'], ['security', 'Security']];
    let body = '';
    if (tab === 'admins') {
      const admins = await api('GET', '/api/admins');
      body = `<div class="card"><div class="spread mb"><h3 style="margin:0">${esc(t('Admins'))}</h3>${isOwner() ? `<button class="btn btn-primary btn-sm" id="add-admin">＋ ${esc(t('Add admin'))}</button>` : ''}</div>
        <div class="table-wrap"><table><thead><tr><th>${esc(t('Username'))}</th><th>${esc(t('Role'))}</th><th>2FA</th><th>${esc(t('Created'))}</th><th>${esc(t('Actions'))}</th></tr></thead><tbody>
        ${admins.map((a) => `<tr><td><b>${esc(a.username)}</b></td>
          <td>${badge(a.role === 'owner' ? 'green' : a.role === 'viewer' ? 'gray' : 'amber', t(a.role === 'owner' ? 'Owner' : a.role === 'viewer' ? 'Viewer' : 'Admin'))}</td>
          <td>${a.totp_enabled ? badge('green', 'on') : badge('gray', 'off')}</td>
          <td class="small">${fmtDate(a.created_at)}</td>
          <td><div class="row">${isOwner() ? `<button class="btn btn-sm" data-act="edit-admin" data-name="${esc(a.username)}">${esc(t('Edit'))}</button>${a.username !== S.me.username ? `<button class="btn btn-sm btn-danger" data-act="del-admin" data-name="${esc(a.username)}">${esc(t('Delete'))}</button>` : ''}` : ''}</div></td></tr>`).join('')}
        </tbody></table></div></div>`;
    } else if (tab === 'tokens') {
      const tokens = await api('GET', '/api/tokens');
      body = `<div class="card"><div class="spread mb"><h3 style="margin:0">${esc(t('API tokens'))}</h3>${canWrite() ? `<button class="btn btn-primary btn-sm" id="add-token">＋ ${esc(t('Create token'))}</button>` : ''}</div>
        <div class="table-wrap"><table><thead><tr><th>${esc(t('Name'))}</th><th>${esc(t('Token'))}</th><th>${esc(t('Scopes'))}</th><th>${esc(t('Created'))}</th><th>${esc(t('Last used'))}</th><th>${esc(t('Actions'))}</th></tr></thead><tbody>
        ${tokens.map((tk) => `<tr><td><b>${esc(tk.name)}</b></td>
          <td class="mono small">${esc(tk.token.slice(0, 12))}… <button class="btn btn-sm" data-act="copy-token" data-token="${esc(tk.token)}">${esc(t('Copy'))}</button></td>
          <td>${(tk.scopes || []).map((s) => badge(s === 'write' ? 'amber' : 'gray', s)).join(' ')}</td>
          <td class="small">${fmtDate(tk.created_at)}</td><td class="small">${tk.last_used ? fmtRel(tk.last_used) : t('Never')}</td>
          <td><div class="row">${canWrite() ? `<button class="btn btn-sm btn-danger" data-act="del-token" data-id="${tk.id}">${esc(t('Delete'))}</button>` : ''}</div></td></tr>`).join('')
          || `<tr><td colspan="6" class="empty">${esc(t('No data'))}</td></tr>`}
        </tbody></table></div><p class="small muted mt">Authorization: Bearer &lt;token&gt;</p></div>`;
    } else if (tab === 'audit') {
      const entries = await api('GET', '/api/audit?limit=300');
      body = `<div class="card"><h3>${esc(t('Audit log'))}</h3><div class="table-wrap"><table><thead><tr><th>${esc(t('Time'))}</th><th>${esc(t('Who'))}</th><th>${esc(t('Action'))}</th><th>${esc(t('Detail'))}</th><th>IP</th></tr></thead><tbody>
        ${entries.map((a) => `<tr><td class="small nowrap" title="${esc(fmtDateTime(a.time))}">${fmtRel(a.time)}</td><td>${esc(a.user)}</td><td><span class="badge gray mono">${esc(a.action)}</span></td><td class="small muted">${esc(a.detail)}</td><td class="mono small">${esc(a.ip || '')}</td></tr>`).join('')
          || `<tr><td colspan="5" class="empty">${esc(t('No data'))}</td></tr>`}
      </tbody></table></div></div>`;
    } else {
      const admins = await api('GET', '/api/admins');
      const meAdm = admins.find((a) => a.username === S.me.username) || {};
      body = `<div class="grid2">
        <div class="card"><h3>${esc(t('Change password'))}</h3>
          <form id="pw-form">${fInput('current_password', 'Current password', '', 'type="password" required autocomplete="current-password"')}${fInput('new_password', 'New password', '', 'type="password" required minlength="8" autocomplete="new-password"')}
          <div class="err" id="pw-err"></div><button class="btn btn-primary" type="submit">${esc(t('Save'))}</button></form></div>
        <div class="card"><h3>${esc(t('Two-factor authentication'))}</h3>
          <p class="muted small">${esc(t(meAdm.totp_enabled ? 'Two-factor is enabled.' : 'Two-factor is disabled.'))}</p>
          <div id="tfa-box"></div>
          ${meAdm.totp_enabled
            ? `<form id="tfa-disable">${fInput('password', 'Password', '', 'type="password" required')}${fInput('code', 'Authenticator code', '', 'inputmode="numeric" required')}<div class="err" id="tfa-err"></div><button class="btn btn-danger" type="submit">${esc(t('Disable 2FA'))}</button></form>`
            : `<button class="btn btn-primary" id="tfa-start">${esc(t('Enable 2FA'))}</button><div id="tfa-enable-wrap" style="display:none" class="mt"><form id="tfa-enable">${fInput('code', 'Authenticator code', '', 'inputmode="numeric" required')}<div class="err" id="tfa-err"></div><button class="btn btn-primary" type="submit">${esc(t('Enable 2FA'))}</button></form></div>`}
        </div></div>`;
    }
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Access'))}</h2><p>${esc(t('Access'))}</p></div></div>
      <div class="tabs">${tabs.map(([id, label]) => `<button type="button" data-tab="${id}" class="${tab === id ? 'active' : ''}">${esc(t(label))}</button>`).join('')}</div><div id="access-body">${body}</div>`;

    $$('[data-tab]', el).forEach((b) => b.onclick = () => { S.accessTab = b.dataset.tab; showPage(); });

    if (tab === 'admins') {
      const admins = await api('GET', '/api/admins');
      const byName = Object.fromEntries(admins.map((a) => [a.username, a]));
      const openAdmin = (a) => modal({
        title: a ? t('Edit') + ' · ' + a.username : t('Add admin'),
        body: `${a ? '' : fInput('username', 'Username', '', 'required minlength="3"')}
          ${fSelect('role', 'Role', [['owner', t('Owner')], ['admin', t('Admin')], ['viewer', t('Viewer')]], a ? a.role : 'admin')}
          ${fInput('password', 'Password', '', a ? 'type="password" minlength="8" placeholder="' + esc(t('Optional')) + '"' : 'type="password" required minlength="8"')}`,
        onSubmit: async (fd) => {
          const body = { username: fdGet(fd, 'username'), role: fdGet(fd, 'role'), password: fdGet(fd, 'password') };
          if (a) await api('PUT', '/api/admins/' + encodeURIComponent(a.username), { role: body.role, password: body.password });
          else await api('POST', '/api/admins', body);
          toast(t('Saved')); showPage();
        },
      });
      const add = $('#add-admin', el); if (add) add.onclick = () => openAdmin(null);
      el.addEventListener('click', (e) => {
        const b = e.target.closest('[data-act]'); if (!b) return;
        const a = byName[b.dataset.name]; if (!a) return;
        if (b.dataset.act === 'edit-admin') openAdmin(a);
        else if (b.dataset.act === 'del-admin') confirmModal(async () => { await api('DELETE', '/api/admins/' + encodeURIComponent(a.username)); toast(t('Deleted')); showPage(); });
      });
    } else if (tab === 'tokens') {
      const add = $('#add-token', el);
      if (add) add.onclick = () => modal({
        title: t('Create token'),
        body: `${fInput('name', 'Name', '', 'required')}${fCheck('write', 'Write', false)}<p class="muted small">${esc(t('Read'))} + ${esc(t('Write'))}</p>`,
        onSubmit: async (fd) => {
          const scopes = ['read']; if (fd.get('write') === 'on') scopes.push('write');
          const res = await api('POST', '/api/tokens', { name: fdGet(fd, 'name'), scopes });
          toast(t('Created')); await showPage();
          // The outer modal closes itself right after this callback returns, so
          // show the one-time token modal on the next tick.
          setTimeout(() => {
            const m = modal({
              title: t('Token'), hideSubmit: true,
              body: `<p class="small muted">${esc(t('Copy this token now. It will not be shown again.'))}</p>
                <textarea class="mono" rows="3" readonly onclick="this.select()">${esc(res.token)}</textarea>
                <div class="row mt"><button type="button" class="btn btn-primary btn-sm" id="copy-new-token">${esc(t('Copy token'))}</button></div>`,
              onSubmit: async () => {},
            });
            const cb = $('#copy-new-token', m.form);
            if (cb) cb.onclick = () => copyText(res.token, t('Copied'));
          }, 0);
        },
      });
      el.addEventListener('click', async (e) => {
        const b = e.target.closest('[data-act]'); if (!b) return;
        if (b.dataset.act === 'copy-token') copyText(b.dataset.token, t('Copied'));
        else if (b.dataset.act === 'del-token') confirmModal(async () => { await api('DELETE', '/api/tokens/' + b.dataset.id); toast(t('Deleted')); showPage(); });
      });
    } else if (tab === 'security') {
      const pwForm = $('#pw-form', el);
      if (pwForm) pwForm.addEventListener('submit', async (e) => {
        e.preventDefault(); const fd = new FormData(pwForm);
        try { await api('POST', '/api/change-password', { current_password: fdGet(fd, 'current_password'), new_password: fdGet(fd, 'new_password') }); toast(t('Saved')); pwForm.reset(); }
        catch (ex) { $('#pw-err', el).textContent = ex.message; }
      });
      const startBtn = $('#tfa-start', el);
      if (startBtn) startBtn.onclick = async () => {
        try {
          const res = await api('POST', '/api/2fa/setup');
          const box = $('#tfa-box', el);
          box.innerHTML = `<p class="muted small">${esc(t('Scan this secret in your authenticator app, then enter the generated code.'))}</p>
            <div class="row mb"><code class="mono">${esc(res.secret)}</code><button class="btn btn-sm" type="button" id="copy-sec">${esc(t('Copy'))}</button></div>
            <div class="small muted mono" style="word-break:break-all">${esc(res.otpauth_url)}</div>`;
          $('#copy-sec', box).onclick = () => copyText(res.secret, t('Copied'));
          $('#tfa-enable-wrap', el).style.display = '';
        } catch (ex) { toast(ex.message, 'err'); }
      };
      const enForm = $('#tfa-enable', el);
      if (enForm) enForm.addEventListener('submit', async (e) => {
        e.preventDefault(); const fd = new FormData(enForm);
        try { await api('POST', '/api/2fa/enable', { code: fdGet(fd, 'code') }); toast(t('Saved')); showPage(); }
        catch (ex) { $('#tfa-err', el).textContent = ex.message; }
      });
      const disForm = $('#tfa-disable', el);
      if (disForm) disForm.addEventListener('submit', async (e) => {
        e.preventDefault(); const fd = new FormData(disForm);
        try { await api('POST', '/api/2fa/disable', { code: fdGet(fd, 'code'), password: fdGet(fd, 'password') }); toast(t('Saved')); showPage(); }
        catch (ex) { $('#tfa-err', el).textContent = ex.message; }
      });
    }
  };

  // ---------- Settings ----------
  PAGES.settings = async (el) => {
    const s = await api('GET', '/api/settings');
    const fmts = ['links', 'base64', 'clash', 'singbox', 'xray', 'wireguard', 'openvpn'];
    const fmtOpts = fmts.map((f) => [f, (S.meta.formats || []).includes(f) ? f : f + ' (n/a)']);
    el.innerHTML = `<div class="page-head"><div><h2>${esc(t('Settings'))}</h2><p>SpeedVPN v${esc(s.version || '')}</p></div></div>
      <div class="card" style="max-width:760px"><form id="settings-form">
        ${fInput('panel_base_url', 'Panel base URL', s.panel_base_url || '', 'placeholder="' + esc(s.detected_base_url || '') + '"')}
        <p class="small muted">${esc(t('Optional'))}: ${esc(s.detected_base_url || '')}</p>
        ${fInput('sub_title', 'Subscription title', s.sub_title || 'SpeedVPN', 'required maxlength="40"')}
        <div class="field-row">${fNum('sub_update_hours', 'Update interval (hours)', s.sub_update_hours || 12, 'min="1" max="168"')}${fNum('snapshot_interval', 'Snapshot interval (seconds)', s.snapshot_interval || 10, 'min="1" max="3600"')}</div>
        ${fSelect('default_format', 'Default subscription format', fmtOpts, s.default_format || 'links')}
        ${fInput('node_script_url', 'Node script URL', s.node_script_url || '', 'placeholder="' + esc(s.default_script || '') + '"')}
        ${fSelect('language', 'Default language', [['en', 'English'], ['fa', 'فارسی']], s.language || 'en')}
        <div class="err" id="set-err"></div>
        <button class="btn btn-primary" type="submit">${esc(t('Save'))}</button>
      </form></div>`;
    const form = $('#settings-form', el);
    if (!canWrite()) { $$('input,select,button', form).forEach((x) => x.disabled = true); }
    form.addEventListener('submit', async (e) => {
      e.preventDefault(); const fd = new FormData(form);
      try {
        await api('PUT', '/api/settings', {
          panel_base_url: fdGet(fd, 'panel_base_url'), sub_title: fdGet(fd, 'sub_title'),
          sub_update_hours: fdNum(fd, 'sub_update_hours'), default_format: fdGet(fd, 'default_format'),
          node_script_url: fdGet(fd, 'node_script_url'), snapshot_interval: fdNum(fd, 'snapshot_interval'),
          language: fdGet(fd, 'language'),
        });
        toast(t('Saved'));
        S.state = await api('GET', '/api/state');
        renderShell(); showPage();
      } catch (ex) { $('#set-err', el).textContent = ex.message; }
    });
  };

  async function showPage() {
    // Use a fresh <main> for every page render so per-page event listeners are
    // discarded automatically instead of accumulating across navigations.
    const old = $('#page');
    if (!old) return;
    const el = old.cloneNode(false);
    old.replaceWith(el);
    el.innerHTML = `<div class="boot" style="min-height:200px">${esc(t('Loading…'))}</div>`;
    const fn = PAGES[S.view] || PAGES.dashboard;
    try { await fn(el); } catch (ex) {
      if (ex && ex.status === 401) { S.me = null; S.state.authenticated = false; bootAuth(); return; }
      pageError(el, ex);
    }
  }

  boot();
})();
