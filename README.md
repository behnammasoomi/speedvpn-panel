# <img src="assets/icon.svg" width="42" align="center" alt=""> SpeedVPN Panel

**پنل مدیریت اکانت‌های VPN** — یک پنل سبک، متن‌باز و بدون هیچ محدودیتی (نه سقف کاربر، نه سقف نود) برای فروش و مدیریت اکانت‌های VLESS + REALITY روی سرورهای مجازی لینوکسی.

الهام‌گرفته از معماری پنل‌های مدرن (پنل + نود): یک باینری Go روی سرور پنل، و روی هر سرور دیگر فقط یک عامل سبک که Xray-core را مدیریت می‌کند. کد کامل در همین ریپو است، با لایسنس GPL-3.0.

> ⚠️ **یادآوری مهم:** این پروژه از صفر نوشته شده و کد بسته `nx-panel` نیست. پنل NX متن‌باز نیست و لایسنس اختصاصی دارد؛ SpeedVPN یک جایگزین متن‌باز و بدون محدودیت با معماری مشابه است.

---

## ✨ امکانات

- **نصب یک‌خطی** روی سرور مجازی (Ubuntu/Debian/CentOS/Alpine با systemd) — پنل و نود
- **ویزارد راه‌اندازی اولیه** با توکن یک‌بارمصرف (مثل NX): تا قبل از ساخت مدیر اصلی، هیچ چیز در دسترس نیست
- **مدیریت کاربران**: نام، یادداشت، حجم مجاز (GB)، تاریخ انقضا (روز)، فعال/غیرفعال، ریست مصرف، تغییر UUID
- **لینک اشتراک برای هر کاربر** با فرمت‌های خودکار:
  - `Base64` (v2rayN و بیشتر کلاینت‌ها)
  - لینک‌های خام `vless://`
  - **Clash / Mihomo** YAML
  - **sing-box** JSON
  - تشخیص خودکار فرمت از روی User-Agent کلاینت + پارامتر `?format=`
- **هدرهای استاندارد اشتراک**: `Subscription-Userinfo` (حجم مصرفی/سقف/انقضا)، `Profile-Title`، `Profile-Update-Interval`
- **مدیریت نودها**: افزودن سرور با IP/دامنه، پورت و SNI، تولید خودکار کلیدهای REALITY (X25519) و Short ID، دستور نصب یک‌خطی برای هر نود
- **پنل + نود**: نودها با توکن اختصاصی به پنل وصل می‌شوند، کانفیگ را می‌گیرند، خودکار اعمال می‌کنند و وضعیت آنلاین/آفلاین و ترافیک مصرفی‌شان نمایش داده می‌شود
- **حسابداری ترافیک** به تفکیک کاربر و نود (از Stats API داخلی Xray-core)
- **اعمال خودکار محدودیت‌ها**: کاربر منقضی‌شده، غیرفعال یا تمام‌حجم‌شده خودکار از کانفیگ نودها حذف می‌شود
- **داشبورد فارسی RTL** با آمار لحظه‌ای، کاربران پرمصرف و وضعیت نودها
- **بدون محدودیت**: تعداد کاربر، تعداد نود، پروتکل و امکانات هیچ سقفی ندارند
- **تک‌فایل و بدون وابستگی خارجی**: پنل فقط یک باینری با UI جاسازی‌شده و فایل `state.json` است

## 🧭 معماری

```
+----------------------------+          HTTPS/HTTP (token)         +-----------------------------+
|        SpeedVPN Panel      | <------------------------------------ |        speedvpn-node       |
|  Go + UI فارسی (embed)     | ----- config (VLESS+REALITY) -------> |  agent روی هر سرور مجازی    |
|  state.json (کاربر/نود)    | <---- heartbeat + traffic stats ---- |  Xray-core (VLESS+REALITY) |
+----------------------------+                                       +-----------------------------+
          ^                                                                       ^
          |  /sub/<token>  (اشتراک کاربر)                                           |  ترافیک کاربران
          |                                                                         |
     کلاینت‌ها (v2rayN / Clash / sing-box / ...)  <-------------------------------+
```

- **پنل** (`speedvpn-panel`): تنها منبع حقیقت — کاربران، نودها، تنظیمات، آمار. UI و API روی یک پورت (پیش‌فرض `2095`).
- **نود** (`speedvpn-node`): عامل بدون دیتابیس. هر ۱۰ ثانیه با توکن خودش با پنل sync می‌کند، اگر کانفیگ عوض شده باشد `config.json` را می‌نویسد و `xray` را ری‌استارت می‌کند، و آمار ترافیک هر کاربر را برمی‌گرداند.
- **Xray-core**: روی نود با پروتکل **VLESS + REALITY** (TCP، Flow: `xtls-rprx-vision`) — بدون نیاز به دامنه یا سرتیفیکیت.

## 🚀 نصب سریع پنل (یک دستور)

روی سرور مجازی (ترجیحاً Ubuntu 22.04/24.04 یا Debian 12) با کاربر `root`:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh)
```

اسکریپت به‌طور خودکار:
1. آخرین نسخه `speedvpn-panel` را از GitHub Releases دانلود می‌کند (`amd64` / `arm64` / `armv7`)
2. سرویس systemd به نام `speedvpn-panel` را می‌سازد
3. پنل را روی پورت `2095` بالا می‌آورد (قابل تغییر با `--port`)

در پایان، لینک راه‌اندازی با توکن یک‌بارمصرف چاپ می‌شود:

```
============================================================
 SpeedVPN Panel installed and running on port 2095
============================================================

  Open this link to create the main admin account:
  http://SERVER_IP:2095/setup?token=xxxxxxxxxxxxxxxxxxxxxxxx
```

لینک را در مرورگر باز کنید، نام کاربری و رمز مدیر اصلی (حداقل ۸ کاراکتر) را بسازید؛ وارد داشبورد می‌شوید.

### گزینه‌های نصب‌کننده پنل

| گزینه | کاربرد |
|---|---|
| `--port 8080` | تغییر پورت پنل (پیش‌فرض ۲۰۹۵) |
| `--version v0.1.0` | نصب نسخه مشخص |
| `--uninstall` | توقف و حذف پنل (داده‌ها در `/var/opt/speedvpn` باقی می‌ماند) |

اجرای دوباره اسکریپت = **به‌روزرسانی** پنل (کاربران و تنظیمات حفظ می‌شوند).

### فایروال

پورت پنل و پورت نودها را روی سرور باز کنید:

```bash
ufw allow 2095/tcp     # پورت پنل (اگر پنل روی سرور عمومی است)
ufw allow 443/tcp      # پورت پیش‌فرض REALITY روی نودها
```

## 🖥️ افزودن نود و نصب آن

1. در پنل به صفحه **نودها** بروید و **«+ افزودن نود»** را بزنید.
2. نام، آدرس عمومی (IP یا دامنه)، پورت (پیش‌فرض 443) و SNI (مثلاً `www.yahoo.com`) را وارد کنید و ذخیره کنید.
3. پنجره **«دستور نصب»** باز می‌شود؛ دستور یک‌خطی را کپی کنید:

```bash
bash <(curl -fsSL 'https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh') --panel 'http://PANEL_IP:2095' --token 'NODE_TOKEN'
```

4. این دستور را روی **سرور نود** (کاربر root) اجرا کنید. اسکریپت `speedvpn-node` و `Xray-core` را نصب می‌کند و نود را به پنل وصل می‌کند.
5. بعد از ۱۰–۲۰ ثانیه، نود در صفحه «نودها» **آنلاین** می‌شود و می‌توانید برای کاربران لینک اشتراک بسازید.

> نکته: سرور نود باید به پنل دسترسی شبکه‌ای داشته باشد (پورت پنل روی IP سرور نود باز باشد). برای امنیت بیشتر می‌توانید پورت پنل را فقط به IP نودها محدود کنید یا پنل را پشت HTTPS/nginx ببرید.

### دستورهای مفید روی سرور نود

```bash
systemctl status speedvpn-node      # وضعیت عامل نود
journalctl -u speedvpn-node -n 50   # لاگ عامل نود
journalctl -u xray -n 50            # لاگ Xray
```

## 👥 کاربران و لینک اشتراک

- در صفحه **کاربران**، «+ افزودن کاربر»: نام، یادداشت، حجم مجاز به گیگابایت (۰ = نامحدود) و مدت اعتبار به روز (۰ = بدون انقضا).
- برای هر کاربر سه دکمه کپی سریع وجود دارد: **کپی لینک** (Base64)، **Clash**، **Sing-box**.
- خود کلاینت‌ها هم با User-Agent خودشان فرمت درست را می‌گیرند، مثلاً:
  - `GET /sub/<token>` → فرمت پیش‌فرض (قابل تنظیم در تنظیمات)
  - `GET /sub/<token>?format=clash` → YAML کلش
  - `GET /sub/<token>?format=singbox` → JSON سینگ‌باکس
  - `GET /sub/<token>?format=links` → لینک‌های خام vless
  - `GET /sub/<token>?format=base64` → Base64
- با **ریست** مصرف کاربر صفر می‌شود؛ با **حذف**، لینک اشتراک از کار می‌افتد؛ در ویرایش می‌توانید UUID را عوض کنید (از طریق API: `POST /api/users/{id}/revoke`).
- کاربر غیرفعال، منقضی یا تمام‌حجم به‌طور خودکار از کانفیگ نودها حذف می‌شود و لینک اشتراکش خطای `403` می‌دهد.

## ⚙️ تنظیمات پنل

در صفحه **تنظیمات**:

| تنظیم | توضیح |
|---|---|
| آدرس عمومی پنل (Base URL) | در لینک‌های اشتراک و دستور نصب نود استفاده می‌شود؛ خالی = تشخیص از روی مرورگر |
| عنوان اشتراک | در نام کانفیگ‌ها و هدر `Profile-Title` |
| بازه به‌روزرسانی اشتراک | ساعت (۱ تا ۱۶۸) در هدر `Profile-Update-Interval` |
| فرمت پیش‌فرض اشتراک | `base64` / `links` / `clash` / `singbox` |
| آدرس اسکریپت نصب نود | پیش‌فرض: `scripts/install-node.sh` همین ریپو |
| تغییر رمز عبور | با رمز فعلی؛ نشست‌های دیگر بسته می‌شوند |

## 🗂️ فایل‌ها روی سرور

| مسیر | توضیح |
|---|---|
| `/usr/local/bin/speedvpn-panel` | باینری پنل |
| `/etc/speedvpn/panel.env` | تنظیمات اجرا (`PANEL_LISTEN`, `PANEL_DATA_DIR`) |
| `/var/opt/speedvpn/state.json` | همه داده‌های پنل (کاربران، نودها، تنظیمات) — **پشتیبان بگیرید** |
| `/etc/systemd/system/speedvpn-panel.service` | سرویس systemd |
| `/usr/local/bin/speedvpn-node` | باینری عامل نود |
| `/etc/speedvpn/node.env` | آدرس پنل و توکن نود (روی سرور نود) |
| `/usr/local/etc/xray/config.json` | کانفیگ تولیدشده Xray (روی نود) |
| `/usr/local/bin/xray` | باینری Xray-core (روی نود) |

### پشتیبان‌گیری

کل وضعیت پنل در یک فایل است:

```bash
cp /var/opt/speedvpn/state.json /root/speedvpn-backup-$(date +%F).json
```

## 🔄 به‌روزرسانی و حذف

```bash
# به‌روزرسانی پنل (اجرای دوباره اسکریپت نصب)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh)

# حذف پنل (داده‌ها می‌ماند)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install.sh) --uninstall

# حذف نود (روی سرور نود)
bash <(curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpn-panel/main/scripts/install-node.sh) --uninstall
```

## 🛠️ ساخت از سورس

پیش‌نیاز: Go 1.24 یا بالاتر (فقط کتابخانه استاندارد — هیچ وابستگی خارجی ندارد).

```bash
git clone https://github.com/behnammasoomi/speedvpn-panel.git
cd SpeedVPN

# بیلد پنل (لینوکس amd64؛ برای ویندوز GOOS را حذف کنید)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/speedvpn-panel ./cmd/panel

# بیلد نود
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/speedvpn-node ./cmd/node

# اجرای محلی پنل برای تست (روی ویندوز/لینوکس/مک)
go run ./cmd/panel -listen :2095 -data ./data
```

اجرای محلی نود در حالت آزمایشی (بدون ری‌استارت Xray، فقط نوشتن کانفیگ):

```bash
go run ./cmd/node -panel http://127.0.0.1:2095 -token NODE_TOKEN -dry-run -xray-config ./xray-config.json
```

### انتشار نسخه جدید

```bash
git tag v0.1.1
git push origin v0.1.1
```

ورک‌فلو `Release` به‌طور خودکار باینری‌های `linux-amd64`، `linux-arm64` و `linux-armv7` را می‌سازد و در GitHub Releases می‌گذارد؛ اسکریپت‌های نصب همیشه آخرین نسخه را برمی‌دارند.

## 📁 ساختار پروژه

```
SpeedVPN/
├── cmd/
│   ├── panel/            # پنل (کنترل‌پلین)
│   │   ├── main.go       # اجرای سرور، embed کردن UI
│   │   ├── store.go      # ذخیره‌سازی JSON، رمزنگاری رمز، نشست‌ها
│   │   ├── api.go        # API مدیریت، sync نود، اشتراک /sub
│   │   ├── sub.go        # ساخت کانفیگ Xray، REALITY، لینک‌ها و فرمت‌ها
│   │   └── web/          # UI فارسی RTL (HTML/CSS/JS خالص، بدون build)
│   └── node/             # عامل نود (دیتاپلین)
│       └── main.go       # sync با پنل، مدیریت Xray، جمع‌آوری آمار ترافیک
├── scripts/
│   ├── install.sh        # نصب/به‌روزرسانی/حذف پنل
│   └── install-node.sh   # نصب/حذف نود + Xray-core
├── assets/icon.svg       # لوگوی SpeedVPN
├── .github/workflows/    # CI و Release (بیلد خودکار باینری‌ها)
└── LICENSE               # GPL-3.0
```

## 🧪 API خلاصه

| متد | مسیر | توضیح |
|---|---|---|
| `GET` | `/api/state` | وضعیت راه‌اندازی/ورود |
| `POST` | `/api/setup` | ساخت مدیر اصلی با توکن راه‌اندازی |
| `POST` | `/api/login` / `/api/logout` | ورود/خروج (کوکی HttpOnly) |
| `GET` | `/api/dashboard` | آمار کلی |
| `GET/POST` | `/api/users` | لیست/ساخت کاربر |
| `PUT/DELETE` | `/api/users/{id}` | ویرایش/حذف کاربر |
| `POST` | `/api/users/{id}/reset-traffic` | صفر کردن مصرف |
| `POST` | `/api/users/{id}/revoke` | تغییر UUID و لینک اشتراک |
| `GET/POST` | `/api/nodes` | لیست/ساخت نود (تولید کلید REALITY) |
| `PUT/DELETE` | `/api/nodes/{id}` | ویرایش/حذف نود |
| `POST` | `/api/node/sync` | ارتباط نود با پنل (با توکن نود) |
| `GET` | `/sub/{token}` | اشتراک کاربر (`?format=clash\|singbox\|links\|base64`) |
| `GET/PUT` | `/api/settings` | تنظیمات |

## 🗺️ نقشه راه (نسخه‌های بعدی)

- پروتکل‌های بیشتر (VMess, Trojan, Shadowsocks, Hysteria2, TUIC) و ترنسپورت‌ها (WS, gRPC, XHTTP)
- چند نود/چند کاربر روی یک پنل با گروه‌بندی و قالب‌های آماده (Templates)
- نقش‌ها و نمای نمایندگی (Reseller)، توکن API، وبهوک، لاگ رویدادها
- ورود دو مرحله‌ای (TOTP)، بکاپ‌گیری زمان‌بندی‌شده، به‌روزرسانی از داخل پنل
- HTTPS خودکار (ACME) یا نصب پشت Nginx

## 📄 لایسنس

این پروژه تحت لایسنس **GNU GPL v3** منتشر می‌شود — استفاده شخصی و تجاری آزاد است و هیچ محدودیتی در تعداد کاربر یا نود وجود ندارد.
