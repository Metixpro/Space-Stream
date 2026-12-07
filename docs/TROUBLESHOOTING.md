# راهنمای عیب‌یابی Space Stream Bot

این راهنما خطاهای رایج هنگام نصب، اتصال تلگرام، استریم HTTPS و تست با VLC / MX Player را پوشش می‌دهد. هنگام خواندن یا اشتراک‌گذاری لاگ‌ها هرگز فایل `config.env` یا توکن‌ها را نمایش ندهید.

## ۱. بررسی سلامت اولیه سرویس و تنظیمات

```bash
# وضعیت سرویس systemd
sudo systemctl status space-stream-bot

# آخرین لاگ‌های سرویس (بدون چاپ اسرار)
sudo journalctl -u space-stream-bot -n 100 --no-pager

# بررسی سلامت HTTP محلی (باید HTTP 204 بدهد)
curl -i http://127.0.0.1:8098/healthz

# بررسی اعتبار تنظیمات، بات مدیریتی و اتصال MTProto بات‌های استریم
sudo -u space-stream /usr/local/bin/space-stream-bot -env /etc/space-stream-bot/config.env check
```

## ۲. مشکلات ربات مدیریتی

| علامت | علت رایج | راه‌حل |
|---|---|---|
| ربات به `/start` پاسخ نمی‌دهد | ارسال پیام در گروه/کانال یا نبودن شناسه عددی در `ALLOWED_USER_IDS` | فقط در **چت خصوصی** پیام بدهید و شناسه عددی تلگرام خود را در `ALLOWED_USER_IDS` بررسی کنید. |
| پیام `another process is polling this bot token` در لاگ | اجرای هم‌زمان دو نمونه با یک `MANAGER_BOT_TOKEN` (خطای HTTP 409) | سرویس تکراری یا نسخه دیگر را متوقف کنید؛ برای نمونه آزمایشی همیشه بات جدا استفاده کنید. |
| خطای دسترسی به کانال در `/channel` | بات استریم ادمین کانال خصوصی نیست یا لینک کانال عمومی ارسال شده | همه بات‌های `STREAM_BOT_TOKENS` را ادمین کانال خصوصی کنید و لینک `t.me/c/<channel>/<msg>` بفرستید. |
| پیام `این پیام حاوی فایل ویدیویی نیست` | پیام متنی، عکس، فایل صوتی، زیرنویس یا ویدیوی دایره‌ای (Round) است | پیام باید فایل ویدیویی یا فایل Document با پسوند ویدیویی معتبر (`.mkv`, `.mp4`, …) باشد. |

## ۳. مشکلات استریم، پرش (Seek) و کدهای HTTP

تست دقیق هدرها و بازه‌ها از بیرون سرور بدون پلیر:

```bash
URL="https://stream.example.com/stream/<LINK_ID>.mkv"

# ۱) HEAD — باید 200، Accept-Ranges: bytes و Content-Length دقیق بدهد
curl -fsSI "$URL"

# ۲) بازه ابتدا — باید 206 Partial Content و Content-Range: bytes 0-1023/<size> بدهد
curl -sS -D - -o /dev/null -r 0-1023 "$URL"

# ۳) بازه وسط (مثلاً بایت 2097152 تا 2098175) — باید 206 بدهد
curl -sS -D - -o /dev/null -r 2097152-2098175 "$URL"

# ۴) بازه باز تا انتها — باید 206 بدهد
curl -sS -D - -o /dev/null -r 2097152- "$URL" | head -n 20

# ۵) بازه نامعتبر — باید 416 Range Not Satisfiable و Content-Range: bytes */<size> بدهد
curl -sS -D - -o /dev/null -H "Range: bytes=999999999999-" "$URL"
```

### کدهای وضعیت HTTP

- **`200 OK` / `206 Partial Content`:** پخش و پرش عادی.
- **`404 Not Found`:** لینک ناموجود است، پسوند URL با فایل مطابقت ندارد، مسیر قدیمی `/s/...` فراخوانی شده، یا پیام اصلی در تلگرام حذف شده است.
- **`410 Gone`:** لینک منقضی شده یا توسط مالک لغو شده است.
- **`416 Range Not Satisfiable`:** هدر `Range` نامعتبر یا خارج از اندازه فایل است.
- **`502 Bad Gateway`:** خطای موقت تلگرام، قطع بودن همه بات‌های استریم، یا `FLOOD_WAIT` طولانی روی تمام بات‌ها. لاگ سرویس را بررسی کنید و در صورت ترافیک بالا بات استریم دوم اضافه کنید.

## ۴. مشکلات پراکسی معکوس (Caddy / Nginx)

- **شروع کند پخش یا پر شدن RAM پراکسی:** مطمئن شوید در Caddy گزینه `flush_interval -1` و `read_timeout 0` / `write_timeout 0` تنظیم شده است. (در Nginx نیز `proxy_buffering off;` و `proxy_request_buffering off;` لازم است؛ سرور به‌طور خودکار هدر `X-Accel-Buffering: no` را ارسال می‌کند.)
- **خطای گواهی TLS در VLC / MX Player:** مطمئن شوید دامنه رکورد DNS معتبر دارد و Caddy گواهی Let's Encrypt معتبر گرفته است (`curl -I https://...` بدون `-k`).
- **تنظیمات پس از ری‌استارت:** فایل دیتابیس در `${DATA_DIR}/space-stream.db` نگهداری می‌شود؛ بررسی کنید مالکیت پوشه `DATA_DIR` متعلق به کاربر سرویس (`space-stream`) باشد و `ReadWritePaths` در واحد systemd به همان پوشه اشاره کند.

## ۵. مشکلات کش و دیسک

- کش در `${DATA_DIR}/cache/lru/` ذخیره می‌شود و سقف آن با `CACHE_MAX_MB` کنترل می‌گردد.
- در صورت کمبود فضای دیسک، `CACHE_MAX_MB` را کاهش دهید و سرویس را ری‌استارت کنید؛ سرویس در زمان باز کردن کش بلافاصله بلوک‌های قدیمی‌تر را حذف می‌کند تا حجم زیر سقف جدید بیاید.
