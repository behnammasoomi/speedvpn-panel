# <img src="assets/icon.svg" width="42" align="center" alt=""> SpeedVPN Panel

**پنل مدیریت اکانت و اشتراک VPN** — یک پنل متن‌باز، سبک و بدون هیچ محدودیتی (نه سقف کاربر، نه سقف نود) با لایسنس GPL-3.0 که از **۲۲ پروتکل** پشتیبانی می‌کند: از VLESS + REALITY و VMess و Trojan و Shadowsocks تا Hysteria/Hysteria2، TUIC، NaiveProxy، ShadowTLS، AnyTLS، Mieru، Snell، MTProxy، SSH، TrustTunnel، Sudoku، SOCKS، HTTP، WireGuard، Tailscale، OpenVPN و OpenConnect.

معماری مثل پنل‌های مدرن است: **یک باینری پنل** روی سرور کنترل + **یک عامل سبک (speedvpn-node)** روی هر سرور نود. کل کد در همین ریپو است.

> ⚠️ **اصالت پروژه:** SpeedVPN از صفر و مستقل نوشته شده و کد بسته یا کپی‌شده `nx-panel` نیست. NX Panel متن‌باز نیست و لایسنس اختصاصی دارد؛ SpeedVPN یک جایگزین متن‌باز با امکانات مشابه است. هیچ محدودیت لایسنس، سقف کاربر یا سقف نود وجود ندارد.

---

## ✨ امکانات

- **رابط دو زبانه**: پیش‌فرض **انگلیسی (LTR)** و امکان تغییر به **فارسی (RTL)** با یک کلیک از بالای صفحه (زبان پیش‌فرض در تنظیمات هم قابل تغییر است).
- **نصب یک‌خطی** پنل و نود روی Ubuntu/Debian/CentOS/Alpine (systemd) — معماری‌های `amd64`، `arm64` و `armv7`.
- **داشبورد مدیریتی**: کاربران کل/فعال/آنلاین، نودهای آنلاین، اینباندهای فعال، قالب‌ها و گواهی‌نامه‌ها، ترافیک کل، وضعیت سلامت سرویس‌ها، جدول نودها، کاربران پرمصرف/اخیر و فعالیت‌های اخیر.
- **مدیریت نودها**: افزودن سرور با IP/دامنه، پورت و SNI، تولید خودکار کلیدهای REALITY، اینباند پیش‌فرض VLESS+REALITY، دستور نصب یک‌خطی، تغییر توکن، ریست ترافیک و حذف نود.
- **اینباندها (Inbounds)**: ساخت/ویرایش/حذف برای همه ۲۲ پروتکل با فرم پویا بر اساس پروتکل، ترنسپورت و امنیت؛ کلید/گواهی خودکار؛ چرخش کلید‌ها؛ تشخیص تداخل پورت TCP/UDP.
- **تونل‌ها (Tunnels)**: پورت‌فورواردینگ TCP/UDP/هر دو از نود رله به هاست و پورت مقصد؛ قابل مدیریت از پنل و اجرا توسط عامل نود.
- **کاربران**: ساخت/ویرایش/حذف، یادداشت، حجم مجاز، تاریخ انقضا، پلن، فعال/غیرفعال، ریست مصرف، ابطال/چرخش UUID (Revoke) و لینک اشتراک.
- **اشتراک (Subscription)**: خروجی با فرمت‌های `links`، `base64`، `clash` (Clash/Mihomo)، `singbox`، `xray`، `wireguard` و `openvpn`؛ تشخیص خودکار از روی User-Agent یا `?format=`؛ هدرهای `Subscription-Userinfo`، `Profile-Title` و `Profile-Update-Interval`.
- **پلن‌ها (Plans)**: حجم، مدت اعتبار (روز)، قیمت و توضیحات؛ اعمال خودکار روی کاربر.
- **گواهی‌نامه‌ها**: ساخت self-signed خودکار (ECDSA P-256، ۱۸۰ روز) در زمان ساخت اینباند، ساخت دستی self-signed، ایمپورت PEM/کلید و حذف.
- **قالب‌ها (Templates)**: ۲۸ قالب آماده برای همه پروتکل‌ها + قالب‌های سفارشی؛ اعمال یک‌کلیکی روی هر نود با پورت/نام دلخواه.
- **سرویس‌ها (Services)**: نمایش وضعیت unitهای systemd روی هر نود، نسخه هسته‌ها، باینری‌های نصب‌شده، CPU/RAM/Disk/Load/Uptime، لیست اینباندهای هر نود و خطای سرویس‌ها.
- **دسترسی (Access)**:
  - نقش‌ها: `owner` (مالک)، `admin` (نویسنده) و `viewer` (فقط خواندن)
  - ورود دو مرحله‌ای **TOTP** (RFC 6238، سازگار با Google Authenticator و برنامه‌های مشابه)
  - توکن‌های API با اسکوپ `read`/`write` و احراز هویت `Authorization: Bearer <token>`
  - لاگ فعالیت‌ها (Audit log)
  - تغییر رمز عبور
- **تنظیمات**: آدرس پایه پنل، عنوان اشتراک، بازه به‌روزرسانی، فرمت پیش‌فرض اشتراک، آدرس اسکریپت نود، بازه اسنپ‌شات و زبان پیش‌فرض.
- **حسابداری ترافیک** به تفکیک کاربر برای sing-box، Xray، WireGuard و SSH؛ اعمال خودکار محدودیت‌ها (کاربر غیرفعال/منقضی/تمام‌حجم از کانفیگ نودها حذف می‌شود و اشتراکش `403` می‌دهد).
- **بدون محدودیت تعداد کاربر/نود** و بدون وابستگی خارجی در باینری پنل (فقط `state.json`).

## 🧩 پروتکل‌ها و موتورها

| پروتکل | موتور روی نود | ترنسپورت / امنیت | حساب ترافیک |
|---|---|---|---|
| VLESS | sing-box (و Xray برای `xhttp` یا VLESS Encryption) | tcp/ws/grpc/httpupgrade/http/quic/xhttp — reality/tls/none | ✅ |
| VMess | sing-box (و Xray برای xhttp) | tcp/ws/grpc/httpupgrade/http/quic/xhttp — none/tls | ✅ |
| Trojan | sing-box (و Xray برای xhttp) | tcp/ws/grpc/httpupgrade/xhttp — tls/reality | ✅ |
| Shadowsocks | sing-box (و Xray برای xhttp) | tcp — none (متدهای 2022 و کلاسیک) | ✅ |
| Hysteria | sing-box | udp — tls | ✅ |
| Hysteria2 | sing-box | udp — tls (+ obfs salamander) | ✅ |
| TUIC | sing-box | udp — tls | ✅ |
| NaiveProxy | sing-box | tcp — tls | ✅ |
| ShadowTLS | sing-box | tcp (ShadowTLS v3 + Shadowsocks داخلی) | ✅ |
| AnyTLS | sing-box | tcp — tls | ✅ |
| Mieru | mita (Mieru) | tcp/udp/both | ❌ (اشتراکی/بدون شمارش) |
| Snell | sing-box | tcp — v4/v5/v6 | ✅ (کلید مشترک) |
| MTProxy | mtg | tcp — Telegram | ❌ (کلید مشترک) |
| SSH | سرور SSH داخلی عامل نود | tcp — پسورد کاربر (ssh -D) | ✅ |
| TrustTunnel | trusttunnel_endpoint | tcp/udp — tls | ❌ |
| Sudoku | sing-box-extended | tcp — کلید مشترک | ❌ (کلید مشترک) |
| SOCKS | sing-box | tcp — username/password | ✅ |
| HTTP | sing-box (و Xray برای xhttp) | tcp — none/tls | ✅ |
| WireGuard | wg-quick (کرنل لینوکس) | udp — کلید peer | ✅ (با `wg show dump`) |
| Tailscale | endpoint داخلی sing-box | udp — auth key | — (اتصال نود به tailnet) |
| OpenVPN | endpoint `openvpn-server` داخلی sing-box | udp/tcp — tls | ✅ |
| OpenConnect | ocserv | tcp/udp — tls | ❌ |

فرمت‌های اشتراک:
- **Clash/Mihomo**: vless, vmess, trojan, shadowsocks, shadowtls, hysteria, hysteria2, tuic, anytls, socks, http, ssh, wireguard, mieru
- **sing-box**: vless, vmess, trojan, shadowsocks, shadowtls, hysteria, hysteria2, tuic, naive, anytls, snell, socks, http, ssh, wireguard endpoint، openvpn-client endpoint، openconnect endpoint
- **Xray**: vless, vmess, trojan, shadowsocks, socks, http, wireguard (با `pinnedPeerCertSha256` برای گواهی‌های self-signed)
- **WireGuard**: فایل `.conf` و **OpenVPN**: فایل `.ovpn`
- برای Mieru/MTProxy/TrustTunnel/Sudoku/Tailscale قالب استاندارد اشتراک تولید نمی‌شود و باید کلاینت را دستی تنظیم کنید (در جدول پروتکل‌ها/اینباند نمایش داده می‌شود).

## 🧭 معماری

```
+-------------------------------+    HTTP (token)    +----------------------------------------+
|        SpeedVPN Panel         | <----------------- |           speedvpn-node                |
|  Go + UI (en/fa) (embed)      | --- desired state->|  agent روی هر سرور نود                 |
|  state.json                   | <-- stats/system --|  sing-box (پچ‌شده) + Xray              |
|  /sub/<token>  /api/*         |                    |  SSH داخلی + WireGuard + mtg + mita    |
+-------------------------------+                    |  trusttunnel + sing-box-extended + ocserv |
        ^                                            +----------------------------------------+
        |  کلاینت‌ها (v2rayN / Clash / sing-box / ...)
```

- **پنل** (`speedvpn-panel`): تنها منبع حقیقت (کاربران، نودها، اینباندها، تونل‌ها، پلن‌ها، گواهی‌ها، قالب‌ها، مدیران، توکن‌ها، لاگ). UI و API روی یک پورت (پیش‌فرض `2095`).
- **عامل نود** (`speedvpn-node`): هر ۱۰ ثانیه با توکن خودش sync می‌کند؛ اگر hash کانفیگ عوض شده باشد فایل‌ها را می‌نویسد، با باینری هسته اعتبارسنجی می‌کند (`sing-box check` / `xray run -test`) و فقط سرویس‌های تغییریافته را ری‌استارت می‌کند. ترافیک کاربران، وضعیت systemd، نسخه هسته‌ها و منابع سیستم را برمی‌گرداند.
- **sing-box پچ‌شده**: پچ `scripts/patches/singbox-http-stats.patch` روی sing-box v1.14.10، سرور gRPC آمار را با یک HTTP ساده (`GET /stats?reset=1` روی `127.0.0.1:10086`) جایگزین می‌کند تا عامل نود بدون gRPC ترافیک هر کاربر را بخواند. در Release Workflow به‌صورت خودکار برای هر سه معماری از سورس بیلد می‌شود.

## 🚀 نصب سریع پنل (یک دستور)

روی سرور مجازی لینوکسی (ترجیحاً Ubuntu 22.04/24.04 یا Debian 12) با کاربر `root`:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh)
```

اسکریپت آخرین نسخه `speedvpn-panel` را از GitHub Releases دانلود می‌کند، سرویس systemd می‌سازد و پنل را روی پورت `2095` بالا می‌آورد. در پایان لینک راه‌اندازی با توکن یک‌بارمصرف چاپ می‌شود:

```
  Open this link to create the main admin account:
  http://SERVER_IP:2095/setup?token=xxxxxxxxxxxxxxxxxxxxxxxx
```

لینک را باز کنید، نام کاربری و رمز مدیر اصلی (حداقل ۸ کاراکتر) را بسازید؛ وارد داشبورد می‌شوید.

| گزینه | کاربرد |
|---|---|
| `--port 8080` | تغییر پورت پنل (پیش‌فرض ۲۰۹۵) |
| `--version v0.2.0` | نصب نسخه مشخص |
| `--uninstall` | توقف و حذف پنل (داده‌ها در `/var/opt/speedvpn` باقی می‌ماند) |

اجرای دوباره اسکریپت = **به‌روزرسانی** پنل (کاربران و تنظیمات حفظ می‌شوند).

فایروال:

```bash
ufw allow 2095/tcp     # پورت پنل (یا فقط IP نودها)
```

## 🖥️ افزودن نود و نصب آن

1. در پنل به **Nodes** بروید و **Add node** را بزنید (نام، آدرس عمومی، پورت پیش‌فرض 443 و SNI).
2. روی **Install command** کلیک کنید و دستور یک‌خطی را کپی کنید:

```bash
bash <(curl -fsSL 'https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh') --panel 'http://PANEL_IP:2095' --token 'NODE_TOKEN'
```

3. این دستور را روی سرور نود (root) اجرا کنید. اسکریپت این‌ها را نصب می‌کند:
   - `speedvpn-node` (عامل نود)
   - `speedvpn-sing-box` (بیلد پچ‌شده با آمار HTTP؛ در صورت نبود در Release به sing-box رسمی v1.14.10 برمی‌گردد و هشدار می‌دهد)
   - `xray` (آخرین نسخه رسمی Xray-core برای `xhttp` و VLESS Encryption)
   - و به‌صورت best-effort: `mita` (Mieru)، `mtg` (MTProxy)، `sing-box-extended` (Sudoku)، `trusttunnel_endpoint` (TrustTunnel)، `ocserv` (OpenConnect)، `wireguard-tools` و `iptables`
   - سرویس‌های `speedvpn-node`، `speedvpn-sing-box` و `speedvpn-xray`
4. بعد از چند ثانیه نود در صفحه **Nodes** آنلاین می‌شود.

گزینه‌های نصب‌کننده نود:

| گزینه | کاربرد |
|---|---|
| `--panel URL` | آدرس پایه پنل |
| `--token TOKEN` | توکن نود از پنل |
| `--version vX.Y.Z` | نصب نسخه مشخص SpeedVPN |
| `--no-extras` | نصب نکردن موتورهای اختیاری (Mieru/MTProxy/TrustTunnel/Sudoku/OpenConnect/WireGuard) |
| `--uninstall` | حذف عامل، هسته‌ها و unitها (کانفیگ در `/etc/speedvpn` می‌ماند) |

> ⚠️ پورت‌های اینباندهایی که می‌سازید (مثلاً 443، 8443، 2222، 51820/udp) و پورت‌های تونل‌ها باید در فایروال سرور نود باز باشند. برای WireGuard کرنل لینوکس ۵.۶ به بالا توصیه می‌شود.

دستورهای مفید روی سرور نود:

```bash
systemctl status speedvpn-node           # عامل نود
journalctl -u speedvpn-node -n 50        # لاگ عامل (شامل خطای اعتبارسنجی کانفیگ‌ها)
systemctl status speedvpn-sing-box       # هسته sing-box
journalctl -u speedvpn-sing-box -n 50
systemctl status speedvpn-xray           # هسته Xray
ls /etc/speedvpn/daemons                 # کانفیگ موتورهای خارجی
```

## 🗂️ بخش‌های پنل

- **Dashboard**: آمار کلی، سلامت سرویس‌ها، جدول نودها، کاربران پرمصرف/اخیر و فعالیت‌های اخیر.
- **Nodes**: مدیریت نودها، دستور نصب، توکن، ریست ترافیک.
- **Inbounds**: لیست اینباندهای همه نودها، افزودن با فرم پویا (پروتکل، شبکه، امنیت، SNI، گواهی، REALITY/Handshake، Flow، Path، Host، Obfs، متد Shadowsocks، نسخه Snell، کلید Tailscale و ...)، چرخش کلیدها و حذف. ساخت اینباند باعث تولید خودکار گواهی self-signed (در صورت نیاز) و کلیدهای پروتکل می‌شود.
- **Tunnels**: افزودن تونل (نود رله، هاست/پورت مقصد، لیست پورت‌ها، TCP/UDP/هردو)؛ روی نود به‌صورت forwarder اجرا می‌شود.
- **Services**: وضعیت لحظه‌ای unitها، نسخه هسته‌ها، باینری‌های نصب‌شده، منابع سیستم و اینباندهای هر نود (Core configهای هر نود روی خود سرور نود در `/etc/speedvpn/...` نوشته می‌شوند).
- **Users**: مدیریت کاربران، لینک اشتراک و پیش‌نمایش همه فرمت‌ها.
- **Plans**: پلن‌های حجم/مدت/قیمت.
- **Certificates**: ساخت self-signed، ایمپورت گواهی/کلید PEM و حذف (گواهی در حال استفاده حذف نمی‌شود).
- **Templates**: ۲۸ قالب آماده + قالب سفارشی؛ دکمه Apply روی هر نود اینباند می‌سازد.
- **Access**: Admins (نقش‌ها)، API tokens، Audit log و Security (تغییر رمز + 2FA).
- **Settings**: آدرس پایه، عنوان اشتراک، بازه به‌روزرسانی، فرمت پیش‌فرض، آدرس اسکریپت نود، بازه اسنپ‌شات و زبان پیش‌فرض.

## 👥 کاربران و اشتراک

- در **Users** کاربر بسازید: نام، یادداشت، پلن، حجم مجاز (GB، صفر = نامحدود) و تاریخ انقضا.
- دکمه **Subscription** لینک اشتراک و پیش‌نمایش همه فرمت‌ها را نشان می‌دهد. لینک‌ها روی `/sub/<token>` هستند:
  - `GET /sub/<token>` → فرمت پیش‌فرض تنظیمات یا تشخیص از User-Agent
  - `?format=links` | `base64` | `clash` | `singbox` | `xray` | `wireguard` | `openvpn`
- کاربر غیرفعال، منقضی یا تمام‌حجم به‌طور خودکار از کانفیگ نودها حذف می‌شود و اشتراکش `403 user is not active` می‌دهد.
- **Reset traffic** مصرف را صفر می‌کند؛ **Revoke** UUID/پسورد کاربر را عوض می‌کند (کانفیگ‌های قبلی از کار می‌افتند)؛ **Delete** کاربر را حذف می‌کند.

## 🔐 دسترسی، 2FA و API

- مدیر اصلی (`owner`) می‌تواند مدیر با نقش `admin` (دسترسی نوشتن) یا `viewer` (فقط خواندن) بسازد. آخرین `owner` قابل حذف/تغییر نقش نیست.
- **2FA**: در Access → Security روی Enable 2FA بزنید، secret (و لینک `otpauth://`) را در برنامه احراز هویت ثبت کنید و کد ۶ رقمی را وارد کنید. از آن به بعد ورود کد TOTP می‌خواهد.
- **API tokens**: توکن با پیشوند `svp_` و اسکوپ‌های `read` (و اختیاری `write`). در درخواست‌ها: `Authorization: Bearer svp_...`.
- محدودیت تلاش ناموفق ورود: بعد از ۸ خطا، ۵ دقیقه مسدودیت برای همان IP.
- همه رویدادهای مهم در Audit log ثبت می‌شوند (حداکثر ۱۰۰۰ رکورد اخیر).

خلاصه API:

| متد | مسیر | توضیح |
|---|---|---|
| `GET` | `/api/state` | وضعیت راه‌اندازی/ورود/زبان |
| `GET` | `/api/meta` | لیست پروتکل‌ها، فرمت‌ها، قالب‌ها و متدهای Shadowsocks |
| `POST` | `/api/setup` | ساخت مدیر اصلی با توکن راه‌اندازی |
| `POST` | `/api/login` / `/api/logout` | ورود (با `totp` در صورت فعال بودن) / خروج |
| `POST` | `/api/change-password` | تغییر رمز عبور |
| `POST` | `/api/2fa/setup` / `enable` / `disable` | مدیریت ورود دو مرحله‌ای |
| `GET` | `/api/dashboard` | آمار داشبورد |
| `GET/POST` `PUT/DELETE` | `/api/users` , `/api/users/{id}` | مدیریت کاربران |
| `POST` | `/api/users/{id}/reset-traffic` , `revoke` , `enable` , `disable` | عملیات کاربر |
| `GET/POST` `PUT/DELETE` | `/api/nodes` , `/api/nodes/{id}` | مدیریت نودها |
| `POST` | `/api/nodes/{id}/reset-traffic` , `rotate-token` | عملیات نود |
| `GET/POST` `PUT/DELETE` | `/api/inbounds` , `/api/inbounds/{id}` | مدیریت اینباندها |
| `POST` | `/api/inbounds/{id}/rotate-keys` | چرخش کلید/گواهی اینباند |
| `GET/POST` `DELETE` | `/api/certificates` , `/api/certificates/{id}` , `/api/certificates/self-signed` | گواهی‌نامه‌ها |
| `GET/POST` `PUT/DELETE` | `/api/plans` , `/api/plans/{id}` | پلن‌ها |
| `GET/POST` `DELETE` | `/api/templates` , `/api/templates/{id}` , `/api/templates/apply` | قالب‌ها |
| `GET/POST` `PUT/DELETE` | `/api/tunnels` , `/api/tunnels/{id}` | تونل‌ها |
| `GET/POST` `PUT/DELETE` | `/api/admins` , `/api/admins/{username}` | مدیران (فقط owner) |
| `GET/POST` `DELETE` | `/api/tokens` , `/api/tokens/{id}` | توکن‌های API |
| `GET` | `/api/audit` , `/api/services` | لاگ فعالیت و وضعیت سرویس‌ها |
| `GET/PUT` | `/api/settings` | تنظیمات |
| `POST` | `/api/node/sync` | ارتباط عامل نود با پنل (با توکن نود) |
| `GET` | `/sub/{token}` | اشتراک کاربر |

## ⚙️ تنظیمات پنل

| تنظیم | توضیح |
|---|---|
| Panel base URL | در لینک‌های اشتراک، ریدایرکت راه‌اندازی و دستور نصب نود؛ خالی = تشخیص خودکار |
| Subscription title | در نام کانفیگ‌ها و هدر `Profile-Title` |
| Update interval (hours) | بازه `Profile-Update-Interval` |
| Default subscription format | `links` / `base64` / `clash` / `singbox` / `xray` / `wireguard` / `openvpn` |
| Node script URL | آدرس اسکریپت نصب نود (پیش‌فرض `scripts/install-node.sh` همین ریپو) |
| Snapshot interval (seconds) | بازه اسنپ‌شات/به‌روزرسانی وضعیت |
| Default language | `en` (پیش‌فرض) یا `fa`؛ کاربر می‌تواند از بالای صفحه عوض کند |

## 📁 فایل‌ها روی سرورها

**سرور پنل:**

| مسیر | توضیح |
|---|---|
| `/usr/local/bin/speedvpn-panel` | باینری پنل |
| `/etc/speedvpn/panel.env` | تنظیمات اجرا (`PANEL_LISTEN`, `PANEL_DATA_DIR`) |
| `/var/opt/speedvpn/state.json` | همه داده‌های پنل — **پشتیبان بگیرید** |
| `/etc/systemd/system/speedvpn-panel.service` | سرویس systemd |

**سرور نود:**

| مسیر | توضیح |
|---|---|
| `/usr/local/bin/speedvpn-node` , `/usr/local/bin/sing-box` , `/usr/local/bin/xray` | عامل نود و هسته‌ها |
| `/usr/local/bin/mita` , `mtg` , `sing-box-extended` , `trusttunnel_endpoint` | موتورهای خارجی (در صورت نصب) |
| `/etc/speedvpn/node.env` | آدرس پنل و توکن نود |
| `/etc/speedvpn/sing-box/config.json` | کانفیگ تولیدشده sing-box |
| `/etc/speedvpn/xray/config.json` و `/etc/speedvpn/xray/certs/` | کانفیگ و گواهی‌های Xray |
| `/etc/speedvpn/daemons/` | کانفیگ و unit موتورهای خارجی (WireGuard، MTProxy، TrustTunnel، Sudoku، OpenConnect، Mieru) |
| `/etc/wireguard/svwg<id>.conf` | کانفیگ‌های WireGuard |
| `/var/lib/speedvpn-node/state.json` | وضعیت عامل نود (هش‌های اعمال‌شده، آمار در انتظار ارسال) |
| `/etc/systemd/system/speedvpn-*.service` | سرویس‌های هسته‌ها و موتورها |

### پشتیبان‌گیری

```bash
cp /var/opt/speedvpn/state.json /root/speedvpn-backup-$(date +%F).json
```

## 🔄 به‌روزرسانی و حذف

```bash
# به‌روزرسانی پنل (اجرای دوباره اسکریپت نصب)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh)

# حذف پنل (داده‌ها می‌ماند)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh) --uninstall

# به‌روزرسانی یا حذف نود (روی سرور نود)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh) --uninstall
```

## 🛠️ ساخت از سورس

پیش‌نیاز: **Go 1.26** یا بالاتر.

```bash
git clone https://github.com/behnammasoomi/speedvpn-panel.git
cd speedvpn-panel

# بیلد پنل و عامل نود
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/speedvpn-panel ./cmd/panel
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/speedvpn-node ./cmd/node

# اجرای محلی پنل
go run ./cmd/panel -listen :2095 -data ./data

# اجرای محلی نود در حالت آزمایشی (نوشتن فایل‌ها زیر root بدون systemctl/باز کردن پورت)
go run ./cmd/node -panel http://127.0.0.1:2095 -token NODE_TOKEN -dry-run -root ./node-dryrun
```

ساخت sing-box پچ‌شده (همان کاری که Release Workflow انجام می‌دهد):

```bash
git clone --depth 1 --branch v1.14.10 https://github.com/SagerNet/sing-box.git sing-box-src
cd sing-box-src
git apply ../scripts/patches/singbox-http-stats.patch
CGO_ENABLED=0 go build \
  -tags "with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_openvpn,with_openconnect,http2legacy,with_v2ray_api" \
  -trimpath \
  -ldflags "-s -w -X github.com/sagernet/sing-box/constant.Version=1.14.10-speedvpn" \
  -o ../dist/speedvpn-sing-box ./cmd/sing-box
```

اجرای تست‌ها (در صورت تنظیم بودن باینری‌ها، کانفیگ‌های تولیدی با sing-box و Xray واقعی اعتبارسنجی می‌شوند):

```bash
SINGBOX_BIN=/path/to/speedvpn-sing-box \
SINGBOX_CLIENT_BIN=/path/to/official/sing-box \
XRAY_BIN=/path/to/xray \
go test ./...
```

### انتشار نسخه جدید

```bash
git tag v0.2.0
git push origin v0.2.0
```

ورک‌فلو `Release` برای هر سه معماری (`linux-amd64`، `linux-arm64`، `linux-armv7`) این‌ها را می‌سازد و در GitHub Releases می‌گذارد:
`speedvpn-panel-linux-*`، `speedvpn-node-linux-*` و `speedvpn-sing-box-linux-*` (بیلد پچ‌شده).

## 📁 ساختار پروژه

```
SpeedVPN/
├── cmd/
│   ├── panel/                 # پنل (کنترل‌پلین)
│   │   ├── main.go            # سرور HTTP، embed کردن UI
│   │   ├── store.go           # مدل داده و state.json (schema v2)
│   │   ├── api.go             # API اصلی، sync نود، /sub، ورود/خروج، 2FA، توکن‌ها
│   │   ├── api_features.go    # اینباندها، قالب‌ها، پلن‌ها، تونل‌ها، گواهی‌ها، مدیران، سرویس‌ها
│   │   ├── protocols.go       # کاتالوگ ۲۲ پروتکل و انتخاب موتور
│   │   ├── render.go          # ساخت کانفیگ sing-box و Xray برای هر نود
│   │   ├── render_daemons.go  # WireGuard، SSH، MTProxy، Mieru، TrustTunnel، Sudoku، OpenConnect، تونل‌ها
│   │   ├── sub.go             # لینک‌ها و خروجی‌های اشتراک (links/base64/clash/singbox/xray/wireguard/openvpn)
│   │   ├── certs.go           # گواهی self-signed و کلیدها (REALITY، WireGuard، SS2022)
│   │   ├── totp.go            # TOTP (RFC 6238)
│   │   ├── protocols_test.go  # تست رندر همه پروتکل‌ها + اعتبارسنجی با باینری واقعی
│   │   └── web/               # UI خالص HTML/CSS/JS (انگلیسی LTR + فارسی RTL)
│   └── node/                  # عامل نود (دیتاپلین)
│       ├── main.go            # sync، اعمال کانفیگ، مدیریت unitها
│       ├── stats.go           # آمار sing-box (HTTP)، Xray، WireGuard
│       ├── ssh.go             # سرور SSH داخلی با احراز هویت پسورد و شمارش ترافیک
│       ├── tunnel.go          # پورت‌فورواردینگ TCP/UDP تونل‌ها
│       ├── system.go          # وضعیت سرویس‌ها، نسخه‌ها و منابع سیستم
│       ├── sys_linux.go       # CPU/RAM/load/disk روی لینوکس
│       └── main_test.go       # تست‌های عامل نود
├── scripts/
│   ├── install.sh             # نصب/به‌روزرسانی/حذف پنل
│   ├── install-node.sh        # نصب/حذف نود + هسته‌ها + موتورهای اختیاری
│   └── patches/
│       └── singbox-http-stats.patch  # پچ آمار HTTP روی sing-box v1.14.10
├── assets/icon.svg            # لوگوی SpeedVPN
├── .github/workflows/         # CI و Release
└── LICENSE                    # GPL-3.0
```

## ⚠️ محدودیت‌ها و نکات صادقانه

- **حسابداری ترافیک** برای همه پروتکل‌ها یکسان نیست: sing-box (اکثر پروتکل‌ها)، Xray (`xhttp`/VLESS Encryption)، WireGuard (خواندن `wg show dump`) و SSH (شمارنده داخلی) ترافیک هر کاربر را گزارش می‌کنند. اما **Mieru، MTProxy، TrustTunnel، Sudoku، OpenConnect و تونل‌های TCP/UDP** شمارش ترافیک به تفکیک کاربر ندارند (چون سرویس‌دهنده خارجی یا کلید مشترک هستند). برای این‌ها محدودیت حجم/انقضا روی دسترسی کاربر اثر ندارد؛ پروتکل‌های با کلید مشترک (Sudoku/MTProxy/Snell) هم طبعاً حساب کاربری جدا ندارند.
- **Snell** با sing-box پشتیبانی می‌شود ولی کلاینت‌های Snell معمولاً کلید مشترک دارند؛ حساب‌های کاربری در اینباند به‌صورت کلید مشترک/کاربران داخلی sing-box رندر می‌شوند.
- **Xray** فقط برای ترنسپورت `xhttp` و VLESS Encryption استفاده می‌شود؛ بقیه پروتکل‌ها روی sing-box هستند.
- **کلیدهای خودکار**: گواهی‌های self-signed با ECDSA P-256 ساخته می‌شوند و ۱۸۰ روز اعتبار دارند؛ با چرخش کلیدها (`Rotate keys`) گواهی/کلید جدید ساخته می‌شود. کلاینت‌ها برای گواهی self-signed باید پینگ/اجازه گواهی داشته باشند (در کانفیگ‌های تولیدی sing-box/Xray پین SHA-256 قرار داده می‌شود).
- **بازه‌های REALITY/ShadowTLS/TrustTunnel/Naive** به SNI و دسترسی سرور نود به سرور Handshake نیاز دارند؛ اگر سرور نود نتواند به `handshake_server:port` وصل شود، REALITY/ShadowTLS کار نمی‌کند.
- **OpenConnect (ocserv)** از پکیج‌های توزیع نصب می‌شود و سرویس پیش‌فرض آن غیرفعال می‌شود تا با پنل تداخل نکند؛ روی armv7 بیلد TrustTunnel وجود ندارد و این پروتکل در دسترس نخواهد بود.
- **WireGuard** به باینری‌های `wg-quick`/`wg` و پشتیبانی کرنل (یا ماژول) نیاز دارد؛ اسکریپت‌های NAT از `iptables` استفاده می‌کنند.
- **حالت تست**: در محیط توسعه این نسخه، کانفیگ‌های تولیدی همه پروتکل‌ها با باینری‌های واقعی sing-box (پچ‌شده و رسمی) و Xray اعتبارسنجی شدند، پچ آمار HTTP به‌صورت واقعی تست شد، سرور SSH و تونل TCP به‌صورت واقعی تست شدند، و sync عامل نود با پنل به‌صورت dry-run تست شد؛ اما موتورهای خارجی (mita/mtg/trusttunnel/sing-box-extended/ocserv/wg-quick) روی یک سرور لینوکسی واقعی در این محیط اجرا و تست ترافیک نشده‌اند — قبل از استفاده تولیدی، هر کدام را روی سرور نود آزمایش کنید و لاگ `journalctl -u speedvpn-node` را ببینید.
- **HTTPS**: پنل به‌صورت پیش‌فرض HTTP روی پورت 2095 است؛ برای دسترسی عمومی توصیه می‌شود پشت Nginx/HTTPS یا با محدودیت IP نودها قرار گیرد.
- **فایروال**: باز بودن پورت‌های اینباند/تونل روی سرور نود و پورت پنل بین نود و پنل الزامی است.

## 📄 لایسنس

این پروژه تحت لایسنس **GNU GPL v3** منتشر می‌شود — استفاده شخصی و تجاری آزاد است و هیچ محدودیتی در تعداد کاربر یا نود وجود ندارد. باینری sing-box پچ‌شده تابع لایسنس GPL-3.0 پروژه sing-box است و پچ آن در `scripts/patches/` قرار دارد.
