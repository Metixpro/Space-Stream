package bot

import (
	"fmt"
	"html"
	"strings"
	"time"

	"movra-stream-bot/internal/config"
	"movra-stream-bot/internal/media"
	"movra-stream-bot/internal/store"
)

type texts struct {
	unauthorized string

	// Navigation & primary buttons
	btnNewLink     string
	btnActiveLinks string
	btnBots        string
	btnCache       string
	btnSettings    string
	btnStatus      string
	btnHelp        string
	btnBack        string
	btnCancel      string
	btnRefresh     string

	// Settings, bots & cache buttons
	btnSetChannel  string
	btnDomain      string
	btnRelays      string
	btnAdmins      string
	btnEdgeCache   string
	btnStreamLimit string
	btnLanguage    string
	btnSetDomain   string
	btnResetDomain string
	btnAddAdmin    string
	btnRemoveAdmin string
	btnAddBot      string
	btnCheckBots   string
	btnBotConc     string
	btnDelBots     string
	btnAddRelay    string
	btnCheckRelays string
	btnRelayMode   string
	btnRelayUse    string
	btnDiskCache   string
	btnRAMCache    string
	btnReadahead   string
	btnClearCache  string
	btnCustomValue string
	btnDisable     string
	btnUnlimited   string
	btnConfirmYes  string
	btnConfirmNo   string
	btnRevoke      string
	btnRevokeAll   string
	btnPrevPage    string
	btnNextPage    string

	// Expiry buttons
	btnExp1H     string
	btnExp2H     string
	btnExpCustom string
	btnExpNever  string

	// Main menu & help
	menuTitle        string
	menuChannelLabel string
	menuChannelUnset string
	menuLinksLabel   string
	menuBotsLabel    string
	menuViewersLabel string
	menuCacheLabel   string
	menuDomainLabel  string
	menuHint         string
	helpBody         string

	// Language
	langPrompt  string
	langUpdated string

	// Channel setup
	channelPrompt        string
	channelVerifySuccess string
	channelNeedSample    string
	channelErrAccess     string
	channelErrNoBots     string
	channelErrMissingMsg string
	channelErrPublicLink string
	channelErrInvalid    string

	// Link creation
	linkPromptNoChannel    string
	linkPrompt             string
	linkErrOutsideChannel  string
	linkErrNotFound        string
	linkErrNotVideo        string
	linkErrAccess          string
	linkErrNoBots          string
	linkErrTelegram        string
	linkErrPublicLink      string
	linkErrInvalidInput    string
	linkVerifiedTitle      string
	customDurationPrompt   string
	customDurationInvalid  string
	customDurationTooShort string
	customDurationTooLong  string
	pendingExpired         string
	cancelled              string
	linkIssuedTitle        string
	linkSecurityNotice     string
	linkExpiryLabel        string
	linkExpiresAtLabel     string
	linkRemainingLabel     string
	linkNoExpiry           string
	expType1H              string
	expType2H              string
	expTypeCustom          string
	expTypeNever           string

	// Active links & revocation
	activeLinksEmpty     string
	activeLinksHeader    string
	linkRevokedDone      string
	linkAlreadyRevoked   string
	revokeAllConfirmText string
	revokeAllDone        string

	// Settings hub
	settingsTitle       string
	settingsLangLabel   string
	settingsAdminsLabel string
	settingsEdgeLabel   string
	settingsLimitLabel  string
	settingsCustomTag   string
	settingsDefaultTag  string
	settingsOffLabel    string
	settingsUnlimLabel  string

	// Domain / Relay URL
	domainTitle       string
	domainActiveLabel string
	domainDefLabel    string
	domainHint        string
	domainPrompt      string
	domainUpdated     string
	domainResetDone   string
	domainInvalid     string

	// Edge Cache & Concurrent Stream Limit
	edgeTitle    string
	edgeHint     string
	edgeUpdated  string
	limitTitle   string
	limitHint    string
	limitPrompt  string
	limitInvalid string
	limitUpdated string

	// Admins
	adminsTitle        string
	adminsPrimaryTag   string
	adminsExtraEmpty   string
	adminsPrompt       string
	adminsInvalidID    string
	adminsAdded        string
	adminsAlreadyAdded string
	adminsRemoved      string
	adminsNotFound     string
	adminsCannotDelOwn string

	// Stream Bots panel
	botsTitle          string
	botsConfigTag      string
	botsDynamicTag     string
	botsConcLabel      string
	botsPrompt         string
	botsParseInvalid   string
	botsAddedItem      string
	botsDuplicateItem  string
	botsFailedItem     string
	botsNeedChannelTip string
	botsCheckTitle     string
	botsCheckNoChan    string
	botsCheckOK        string
	botsCheckDenied    string
	botsCheckOffline   string
	botsConcTitle      string
	botsConcUpdated    string
	botsDelTitle       string
	botsDelEmpty       string
	botsDelConfirm     string
	botsDeleted        string
	botsProtected      string
	botsNotFound       string

	// Cache & Memory panel
	cacheTitle            string
	cacheDiskLabel        string
	cacheRAMLabel         string
	cacheReadaheadLabel   string
	cacheFreeSpaceLabel   string
	cacheHitRateLabel     string
	cacheEvictionsLabel   string
	cacheDiskTitle        string
	cacheRAMTitle         string
	cacheReadaheadTitle   string
	cacheDiskPrompt       string
	cacheRAMPrompt        string
	cacheSizeInvalid      string
	cacheDiskTooBig       string
	cacheRAMTooBig        string
	cacheDiskUpdated      string
	cacheRAMUpdated       string
	cacheReadaheadUpdated string

	// Status & Cache
	statusTitle       string
	statusUptimeLabel string
	statusStreamHdr   string
	statusProcRAMHdr  string
	statusBotsHeader  string
	statusBotReady    string
	statusBotOffline  string
	statusCacheHeader string
	statusCacheOff    string
	statusLinksHeader string
	cacheClearConfirm string
	cacheCleared      string

	// Multi-Relay Fleet panel
	relaysTitle       string
	relaysModeLabel   string
	relaysModeSingle  string
	relaysModeRR      string
	relaysEmpty       string
	relaysPrompt      string
	relaysInvalid     string
	relaysAdded       string
	relaysDuplicate   string
	relaysCheckTitle  string
	relaysOriginTag   string
	relaysOnline      string
	relaysOffline     string
	relaysRemoved     string
	relaysNotFound    string
	relaysUseDone     string
	relaysEnabledTag  string
	relaysDisabledTag string
	relaysModeUpdated string

	// API Keys & Automation panel
	btnAPIKeys       string
	btnAPICreate     string
	btnAPIEndpoint   string
	btnAPIUsageList  string
	btnAPISetBaseURL string
	btnAPIResetURL   string
	btnAPISetPrefix  string
	btnAPIReveal     string
	btnAPIBan        string
	btnAPIUnban      string
	btnAPIFreeze     string
	btnAPIUnfreeze   string
	btnAPILimits     string
	btnAPIDelete     string
	btnWinDaily      string
	btnWinWeekly     string
	btnWinMonthly    string
	btnMetricReqs    string
	btnMetricFiles   string
	btnMetricSpace   string

	apiTitle             string
	apiEndpointLabel     string
	apiPrefixLabel       string
	apiKeysCountLabel    string
	apiTotalUsageLabel   string
	apiEmpty             string
	apiCreatePrompt      string
	apiCreatedSuccess    string
	apiEndpointTitle     string
	apiBaseURLPrompt     string
	apiPrefixPrompt      string
	apiEndpointUpdated   string
	apiEndpointReset     string
	apiEndpointInvalid   string
	apiStatusActive      string
	apiStatusFrozen      string
	apiStatusBanned      string
	apiKeyNotFound       string
	apiBannedDone        string
	apiUnbannedDone      string
	apiFreezeTitle       string
	apiFreezeCustomPrmpt string
	apiFrozenDone        string
	apiUnfrozenDone      string
	apiLimitsTitle       string
	apiLimitWinTitle     string
	apiLimitValPrompt    string
	apiLimitInvalid      string
	apiLimitUpdated      string
	apiDelConfirm        string
	apiDeletedDone       string

	internalError string
}

var catalogTexts = map[string]texts{
	"fa": {
		unauthorized: "دسترسی به این ربات فقط برای مدیران مجاز است.",

		btnNewLink:     "ساخت لینک",
		btnActiveLinks: "لینک‌های فعال",
		btnBots:        "بات‌های استریم",
		btnCache:       "مدیریت کش",
		btnSettings:    "تنظیمات",
		btnStatus:      "وضعیت زنده",
		btnHelp:        "راهنما",
		btnBack:        "بازگشت",
		btnCancel:      "انصراف",
		btnRefresh:     "به‌روزرسانی",

		btnSetChannel:  "تغییر کانال",
		btnDomain:      "دامنه پخش",
		btnRelays:      "رله‌های ایران",
		btnAdmins:      "مدیران مجاز",
		btnEdgeCache:   "کش لبه / CDN",
		btnStreamLimit: "سقف بیننده",
		btnLanguage:    "زبان (FA/EN)",
		btnSetDomain:   "تغییر آدرس",
		btnResetDomain: "بازگشت به پیش‌فرض",
		btnAddAdmin:    "افزودن مدیر",
		btnRemoveAdmin: "حذف",
		btnAddBot:      "افزودن بات جدید",
		btnCheckBots:   "تست دسترسی کانال",
		btnBotConc:     "همزمانی هر بات",
		btnDelBots:     "حذف بات",
		btnAddRelay:    "افزودن رله",
		btnCheckRelays: "تست سلامت همه",
		btnRelayMode:   "تغییر حالت توزیع",
		btnRelayUse:    "انتخاب به‌عنوان پخش",
		btnDiskCache:   "سقف کش دیسک",
		btnRAMCache:    "کش رم (RAM)",
		btnReadahead:   "پیش‌خوانی",
		btnClearCache:  "پاک‌سازی کش",
		btnCustomValue: "مقدار دلخواه",
		btnDisable:     "خاموش (0)",
		btnUnlimited:   "نامحدود (0)",
		btnConfirmYes:  "بله، انجام بده",
		btnConfirmNo:   "خیر، برگشت",
		btnRevoke:      "لغو لینک",
		btnRevokeAll:   "لغو همه لینک‌ها",
		btnPrevPage:    "قبلی",
		btnNextPage:    "بعدی",

		btnExp1H:     "۱ ساعت",
		btnExp2H:     "۲ ساعت",
		btnExpCustom: "زمان دلخواه",
		btnExpNever:  "بدون انقضا",

		menuTitle:        "<b>موورا استریم</b>",
		menuChannelLabel: "کانال فعلی",
		menuChannelUnset: "هنوز تنظیم نشده",
		menuLinksLabel:   "لینک‌های فعال",
		menuBotsLabel:    "بات‌های استریم",
		menuViewersLabel: "بیننده فعال",
		menuCacheLabel:   "کش دیسک",
		menuDomainLabel:  "دامنه پخش",
		menuHint:         "برای ساخت سریع لینک، پست ویدیو را از کانال فوروارد کنید یا لینک <code>t.me/c/...</code> بفرستید.",
		helpBody:         "<b>راهنمای موورا استریم</b>\n\n• با فرستادن لینک <code>t.me/c/...</code>، شماره پیام، یا فوروارد پست از کانال، لینک مستقیم HTTPS برای VLC و MX Player ساخته می‌شود.\n• از بخش <code>/bots</code> می‌توانید هر تعداد بات استریم جدید بدون ری‌استارت اضافه کنید.\n• از بخش <code>/cache</code> می‌توانید سقف کش دیسک، کش رم و پیش‌خوانی را تنظیم کنید.\n\n<b>دستورها:</b>\n<code>/link</code> — ساخت لینک پخش\n<code>/links</code> — لیست و لغو لینک‌های فعال\n<code>/bots</code> — افزودن/حذف بات استریم و همزمانی\n<code>/cache</code> — مدیریت کش دیسک، کش رم و پیش‌خوانی\n<code>/settings</code> — کانال، دامنه/رله، کش لبه، سقف بیننده، مدیران و زبان\n<code>/status</code> — ترافیک زنده، بیننده‌ها، وضعیت بات‌ها و کش\n<code>/channel</code> — انتخاب کانال خصوصی\n<code>/cancel</code> — لغو مرحله فعلی",

		langPrompt:  "زبان رابط ربات را انتخاب کنید:",
		langUpdated: "زبان ربات روی <b>فارسی</b> ذخیره شد.",

		channelPrompt:        "یک لینک پیام نمونه از کانال خصوصی بفرستید (یا یک پیام از آن کانال فوروارد کنید) تا دسترسی خواندن بررسی شود.\n\nمثال:\n<code>https://t.me/c/1234567890/42</code>\nیا:\n<code>-1001234567890 42</code>\n\nبات‌های استریم باید ادمین کانال باشند.",
		channelVerifySuccess: "کانال خصوصی تأیید و ذخیره شد.\n\n<b>کانال:</b> %s\n<b>شناسه:</b> <code>%s</code>\n<b>پیام بررسی‌شده:</b> <code>%d</code>\n<b>بات‌های آماده:</b> %d از %d",
		channelNeedSample:    "برای تست دسترسی، علاوه بر شناسه کانال شماره یک پیام نمونه هم لازم است.\nمثال: <code>https://t.me/c/1234567890/42</code> یا <code>-1001234567890 42</code>",
		channelErrAccess:     "بات‌های استریم به این کانال دسترسی ندارند. مطمئن شوید بات در کانال ادمین است.",
		channelErrNoBots:     "الان هیچ بات استریمی به تلگرام وصل نیست. وضعیت سرویس را چک کنید.",
		channelErrMissingMsg: "پیام نمونه در این کانال پیدا نشد یا پاک شده است. لینک یک پیام موجود را بفرستید.",
		channelErrPublicLink: "کانال عمومی پشتیبانی نمی‌شود. فقط لینک کانال خصوصی (<code>t.me/c/...</code>) معتبر است.",
		channelErrInvalid:    "ورودی قابل تشخیص نبود. لینک <code>https://t.me/c/1234567890/42</code> یا <code>-1001234567890 42</code> بفرستید.",

		linkPromptNoChannel:    "هنوز کانالی تنظیم نشده است. اول از تنظیمات یا دستور <code>/channel</code> کانال را وصل کنید.",
		linkPrompt:             "لینک پیام (<code>https://t.me/c/...</code>)، شماره پیام یا خود پست ویدیو را از کانال بفرستید:",
		linkErrOutsideChannel:  "این پیام مال کانال مجاز فعلی نیست.\nکانال فعلی: <code>%s</code>",
		linkErrNotFound:        "این پیام پیدا نشد یا از کانال پاک شده است.",
		linkErrNotVideo:        "در این پیام فایل ویدیویی وجود ندارد. فقط ویدیو (از جمله MKV و MP4 به‌صورت Document) پشتیبانی می‌شود.",
		linkErrAccess:          "بات به کانال خصوصی دسترسی ندارد. ادمین بودن بات استریم را بررسی کنید.",
		linkErrNoBots:          "الان هیچ بات استریمی متصل نیست.",
		linkErrTelegram:        "ارتباط با تلگرام خطا داد. چند لحظه دیگر دوباره امتحان کنید.",
		linkErrPublicLink:      "لینک کانال عمومی قابل استفاده نیست. از لینک کانال خصوصی <code>t.me/c/...</code> یا شماره پیام استفاده کنید.",
		linkErrInvalidInput:    "متوجه ورودی نشدم. لینک <code>https://t.me/c/...</code>، شماره پیام، یا پست فورواردشده از کانال بفرستید.",
		linkVerifiedTitle:      "<b>فایل آماده است</b>\n\n<b>نام:</b> <code>%s</code>\n<b>حجم:</b> %s\n<b>فرمت:</b> <code>%s</code>\n<b>پیام:</b> <code>%d</code>\n\nاعتبار لینک چقدر باشد؟",
		customDurationPrompt:   "مدت اعتبار دلخواه را بفرستید (از ۵ ثانیه تا ۳۶۵ روز).\n\nمثال:\n<code>30s</code> • <code>15m</code> • <code>3h</code> • <code>1h30m</code> • <code>2d</code>\nیا فارسی: <code>۴۵ دقیقه</code> • <code>۳ ساعت</code> • <code>۲ روز</code>",
		customDurationInvalid:  "فرمت زمان درست نیست. واحد زمان را مشخص کنید، مثل <code>15m</code>، <code>3h</code>، <code>1h30m</code> یا <code>2d</code>.",
		customDurationTooShort: "حداقل مدت مجاز ۵ ثانیه است.",
		customDurationTooLong:  "حداکثر مدت مجاز ۳۶۵ روز است. برای لینک همیشگی، «بدون انقضا» را بزنید.",
		pendingExpired:         "این انتخاب منقضی شده است. دوباره لینک یا شماره پیام را بفرستید.",
		cancelled:              "لغو شد.",
		linkIssuedTitle:        "<b>لینک پخش آماده است</b>",
		linkSecurityNotice:     "هر کسی این لینک را داشته باشد، تا زمان انقضا یا لغو می‌تواند همین فایل را پخش کند.",
		linkExpiryLabel:        "اعتبار",
		linkExpiresAtLabel:     "پایان (UTC)",
		linkRemainingLabel:     "باقی‌مانده",
		linkNoExpiry:           "بدون انقضا",
		expType1H:              "۱ ساعت",
		expType2H:              "۲ ساعت",
		expTypeCustom:          "زمان دلخواه",
		expTypeNever:           "بدون انقضا",

		activeLinksEmpty:     "هیچ لینک فعالی در حال حاضر وجود ندارد.",
		activeLinksHeader:    "<b>لینک‌های فعال</b> (%d مورد — صفحه %d از %d)",
		linkRevokedDone:      "لینک لغو شد و دیگر پخش نمی‌شود.",
		linkAlreadyRevoked:   "این لینک قبلاً لغو شده یا وجود ندارد.",
		revokeAllConfirmText: "همه <b>%d لینک فعال</b> لغو شوند؟ درخواست‌های جدید بلافاصله رد می‌شوند.",
		revokeAllDone:        "%d لینک فعال لغو شدند.",

		settingsTitle:       "<b>تنظیمات و شبکه</b>",
		settingsLangLabel:   "زبان",
		settingsAdminsLabel: "مدیران مجاز",
		settingsEdgeLabel:   "کش لبه / CDN",
		settingsLimitLabel:  "سقف بیننده همزمان",
		settingsCustomTag:   "سفارشی / رله",
		settingsDefaultTag:  "پیش‌فرض سرور",
		settingsOffLabel:    "خاموش",
		settingsUnlimLabel:  "نامحدود",

		domainTitle:       "<b>دامنه و آدرس پخش</b>",
		domainActiveLabel: "آدرس فعال لینک‌ها",
		domainDefLabel:    "پیش‌فرض سرور",
		domainHint:        "اگر سرور رله داخل ایران دارید، آدرس HTTPS آن را اینجا بگذارید تا لینک‌های جدید با همان دامنه ساخته شوند (بدون ری‌استارت).",
		domainPrompt:      "آدرس کامل پایه (مثل <code>https://dl.example.ir</code> یا <code>https://example.ir/movra</code>) را بفرستید:",
		domainUpdated:     "دامنه پخش به‌روزرسانی شد:\n<code>%s</code>",
		domainResetDone:   "دامنه پخش به آدرس پیش‌فرض سرور برگشت.",
		domainInvalid:     "آدرس معتبر نیست. باید با <code>http://</code> یا <code>https://</code> شروع شود.",

		edgeTitle:    "<b>کش لبه / CDN</b>",
		edgeHint:     "وقتی روشن باشد، هدر <code>Cache-Control: public</code> تا سقف زمان باقی‌مانده لینک ارسال می‌شود تا سرور کش ایران (Nginx slice / CDN) تکه‌های ویدیو را برای هزاران بیننده کش کند.",
		edgeUpdated:  "کش لبه روی <b>%s</b> ذخیره شد.",
		limitTitle:   "<b>سقف بیننده همزمان</b>",
		limitHint:    "برای جلوگیری از پر شدن پهنای باند یا رم سرور، می‌توانید سقف اتصال همزمان بگذارید. درخواست‌های اضافی پاسخ <code>503 Retry-After</code> می‌گیرند.",
		limitPrompt:  "عدد سقف بیننده همزمان را بفرستید (یا <code>0</code> برای نامحدود):",
		limitInvalid: "عدد نامعتبر است. یک عدد صحیح ۰ یا بزرگ‌تر بفرستید.",
		limitUpdated: "سقف بیننده همزمان روی <b>%s</b> ذخیره شد.",

		adminsTitle:        "<b>مدیران مجاز</b>",
		adminsPrimaryTag:   "اصلی (کانفیگ سرور)",
		adminsExtraEmpty:   "هیچ مدیر اضافه‌ای ثبت نشده است.",
		adminsPrompt:       "شناسه عددی تلگرام کاربر جدید را بفرستید (فقط عدد):",
		adminsInvalidID:    "شناسه باید یک عدد مثبت تلگرام باشد (مثل <code>123456789</code>).",
		adminsAdded:        "کاربر <code>%d</code> به مدیران مجاز اضافه شد.",
		adminsAlreadyAdded: "کاربر <code>%d</code> از قبل در لیست مدیران هست.",
		adminsRemoved:      "دسترسی کاربر <code>%d</code> برداشته شد.",
		adminsNotFound:     "این شناسه در لیست مدیران اضافه پیدا نشد.",
		adminsCannotDelOwn: "مدیران اصلی از فایل تنظیمات سرور خوانده می‌شوند و از اینجا حذف نمی‌شوند.",

		botsTitle:          "<b>مدیریت بات‌های استریم</b>",
		botsConfigTag:      "کانفیگ",
		botsDynamicTag:     "افزوده‌شده",
		botsConcLabel:      "همزمانی هر بات",
		botsPrompt:         "توکن بات یا چند توکن را بفرستید (با کاما یا خط جدید جدا کنید).\nپیام شما پس از دریافت بلافاصله از چت پاک می‌شود تا توکن باقی نماند.",
		botsParseInvalid:   "فرمت توکن درست نبود. توکن معتبر از @BotFather بفرستید (مثل <code>123456:ABC...</code>).",
		botsAddedItem:      "• بات <code>%s</code> وصل و ذخیره شد.",
		botsDuplicateItem:  "• بات <code>#%d</code> از قبل در استخر هست.",
		botsFailedItem:     "• اتصال بات <code>#%d</code> ناموفق بود: %s",
		botsNeedChannelTip: "یادآوری: بات‌های جدید را در کانال خصوصی <b>ادمین</b> کنید تا بتوانند فایل‌ها را بخوانند.",
		botsCheckTitle:     "<b>نتیجه تست دسترسی به کانال</b>",
		botsCheckNoChan:    "هنوز کانالی تنظیم نشده است. اول از بخش تنظیمات کانال را وصل کنید.",
		botsCheckOK:        "دسترسی دارد",
		botsCheckDenied:    "ادمین کانال نیست",
		botsCheckOffline:   "آفلاین",
		botsConcTitle:      "<b>تنظیم همزمانی هر بات</b>\n\nهر چه تعداد بالاتر باشد سرعت خواندن از تلگرام بیشتر است (پیش‌فرض: ۲).",
		botsConcUpdated:    "همزمانی هر بات روی <b>%d</b> ذخیره شد.",
		botsDelTitle:       "<b>حذف بات استریم</b>\n\nفقط بات‌هایی که از داخل ربات اضافه شده‌اند قابل حذف‌اند:",
		botsDelEmpty:       "هیچ بات افزوده‌شده‌ای برای حذف وجود ندارد.",
		botsDelConfirm:     "بات <code>%s</code> قطع و از لیست حذف شود؟",
		botsDeleted:        "بات <code>#%d</code> حذف شد.",
		botsProtected:      "بات‌های اصلی داخل فایل کانفیگ سرور قابل حذف از اینجا نیستند.",
		botsNotFound:       "این بات در لیست استخر پیدا نشد.",

		cacheTitle:            "<b>مدیریت کش و حافظه</b>",
		cacheDiskLabel:        "کش دیسک (L2 LRU)",
		cacheRAMLabel         : "کش رم داغ (L1 RAM)",
		cacheReadaheadLabel:   "پیش‌خوانی متوالی",
		cacheFreeSpaceLabel:   "فضای آزاد پارتیشن",
		cacheHitRateLabel:     "نرخ اصابت کش",
		cacheEvictionsLabel:   "حذف خودکار (LRU)",
		cacheDiskTitle:        "<b>سقف کش دیسک (L2)</b>\n\nتکه‌های ۱ مگابایتی ویدیو روی دیسک نگه داشته می‌شوند و با پر شدن سقف، قدیمی‌ها خودکار پاک می‌شوند.",
		cacheRAMTitle:         "<b>کش رم داغ (L1 RAM)</b>\n\nتکه‌های پرتکرار بین تمام بیننده‌ها در رم به اشتراک گذاشته می‌شوند تا دیسک درگیر نشود.",
		cacheReadaheadTitle:   "<b>پیش‌خوانی متوالی</b>\n\nتعداد بلوک‌های ۱ مگابایتی که هنگام پخش منظم پیشاپیش خوانده می‌شوند.",
		cacheDiskPrompt:       "حجم جدید کش دیسک را بفرستید، مثلاً <code>5GB</code> یا <code>512MB</code> (یا <code>0</code> برای خاموش):",
		cacheRAMPrompt:        "حجم جدید کش رم را بفرستید (حداکثر ۴ گیگ)، مثلاً <code>256MB</code> یا <code>1GB</code> (یا <code>0</code> برای خاموش):",
		cacheSizeInvalid:      "مقدار حجم معتبر نیست. مثالی مثل <code>512MB</code>، <code>10GB</code> یا <code>0</code> بفرستید.",
		cacheDiskTooBig:       "فضای دیسک کافی نیست. حداکثر سقف ایمن روی این پارتیشن با حفظ حاشیه امن: <b>%s</b>.",
		cacheRAMTooBig:        "حداکثر سقف مجاز کش رم <b>4.00 GiB</b> است.",
		cacheDiskUpdated:      "سقف کش دیسک روی <b>%s</b> تنظیم و ذخیره شد.",
		cacheRAMUpdated:       "سقف کش رم روی <b>%s</b> تنظیم و ذخیره شد.",
		cacheReadaheadUpdated: "پیش‌خوانی روی <b>%d بلوک</b> تنظیم و ذخیره شد.",

		statusTitle:       "<b>وضعیت زنده سرویس</b>",
		statusUptimeLabel: "مدت روشن‌بودن",
		statusStreamHdr:   "<b>استریم زنده</b>",
		statusProcRAMHdr:  "<b>حافظه و دیسک</b>",
		statusBotsHeader:  "<b>بات‌های استریم</b>",
		statusBotReady:    "آماده",
		statusBotOffline:  "قطع",
		statusCacheHeader: "<b>وضعیت کش</b>",
		statusCacheOff:    "غیرفعال",
		statusLinksHeader: "<b>آمار لینک‌ها</b>",
		cacheClearConfirm: "تمام فایل‌های کش ویدیو از دیسک و رم پاک شوند؟ (لینک‌های فعال سالم می‌مانند.)",
		cacheCleared:      "کش دیسک و رم پاک‌سازی شد.",

		relaysTitle:       "<b>ناوگان رله‌های ایران</b>",
		relaysModeLabel:   "حالت صدور لینک",
		relaysModeSingle:  "تکی (دامنه فعال)",
		relaysModeRR:      "چرخشی بین رله‌های فعال (Round-Robin)",
		relaysEmpty:       "هنوز رله‌ای ثبت نشده است. با «افزودن رله» آدرس سرور ایران را ثبت کنید.",
		relaysPrompt:      "آدرس رله یا نام و آدرس را بفرستید:\n\nمثال:\n<code>https://ir1.example.ir</code>\nیا:\n<code>تهران-۱ https://ir1.example.ir</code>",
		relaysInvalid:     "آدرس رله معتبر نیست. باید با <code>http://</code> یا <code>https://</code> شروع شود.",
		relaysAdded:       "رله <b>%s</b> ثبت شد.\n<code>%s</code>\nوضعیت زنده: %s",
		relaysDuplicate:   "این آدرس رله از قبل ثبت شده است:\n<code>%s</code>\nوضعیت زنده: %s",
		relaysCheckTitle:  "<b>نتیجه تست سلامت ناوگان</b>",
		relaysOriginTag:   "سرور اصلی (Origin)",
		relaysOnline:      "آنلاین (%d ms)",
		relaysOffline:     "آفلاین (%s)",
		relaysRemoved:     "رله حذف شد.",
		relaysNotFound:    "رله پیدا نشد.",
		relaysUseDone:     "دامنه فعال پخش روی %s قرار گرفت.",
		relaysEnabledTag:  "فعال",
		relaysDisabledTag: "غیرفعال",
		relaysModeUpdated: "حالت صدور لینک روی <b>%s</b> ذخیره شد.",

		btnAPIKeys:       "مدیریت API",
		btnAPICreate:     "ساخت API Key",
		btnAPIEndpoint:   "تغییر اندپوینت",
		btnAPIUsageList:  "کلیدها و مصرف",
		btnAPISetBaseURL: "تغییر دامنه API",
		btnAPIResetURL:   "بازنشانی دامنه",
		btnAPISetPrefix:  "تغییر مسیر روت",
		btnAPIReveal:     "نمایش کلید کامل",
		btnAPIBan:        "مسدودسازی (Ban)",
		btnAPIUnban:      "رفع مسدودی",
		btnAPIFreeze:     "فریز موقت (Freeze)",
		btnAPIUnfreeze:   "رفع فریز",
		btnAPILimits:     "محدودیت‌ها و سهمیه",
		btnAPIDelete:     "حذف کلید",
		btnWinDaily:      "روزانه (Daily)",
		btnWinWeekly:     "هفتگی (Weekly)",
		btnWinMonthly:    "ماهانه (Monthly)",
		btnMetricReqs:    "تعداد درخواست (Rebs)",
		btnMetricFiles:   "تعداد فایل (Files)",
		btnMetricSpace:   "حجم فضا (GB/MB)",

		apiTitle:             "<b>پنل اتوماسیون و مدیریت API</b>",
		apiEndpointLabel:     "اندپوینت فعال API",
		apiPrefixLabel:       "مسیر روت API",
		apiKeysCountLabel:    "کلیدهای API",
		apiTotalUsageLabel:   "مصرف کل",
		apiEmpty:             "هنوز هیچ API Key ساخته نشده است. با دکمه «ساخت API Key» اولین کلید را بسازید.",
		apiCreatePrompt:      "یک نام دلخواه برای این API Key بفرستید (مثلاً <code>AutoUploader</code> یا <code>SitePanel</code>):",
		apiCreatedSuccess:    "<b>API Key جدید ساخته شد</b>\n\n<b>نام:</b> %s\n<b>کلید API:</b>\n<code>%s</code>\n\n<b>اندپوینت آپلود خودکار فایل:</b>\n<code>POST %s/upload</code>\n<b>اندپوینت آپلود از لینک (فیلم/زیرنویس):</b>\n<code>POST %s/upload-url</code>\n\nهدر احراز هویت:\n<code>Authorization: Bearer %s</code>",
		apiEndpointTitle:     "<b>تنظیمات اندپوینت API</b>",
		apiBaseURLPrompt:     "دامنه پایه جدید API را بفرستید (مثلاً <code>https://api.example.com</code>):",
		apiPrefixPrompt:      "مسیر روت جدید API را بفرستید (مثلاً <code>/api/v1</code> یا <code>/v2/ingest</code>):",
		apiEndpointUpdated:   "اندپوینت API به‌روزرسانی شد:\n<code>%s</code>",
		apiEndpointReset:     "دامنه API به آدرس پیش‌فرض سرور بازگشت.",
		apiEndpointInvalid:   "آدرس یا مسیر اندپوینت معتبر نیست.",
		apiStatusActive:      "فعال",
		apiStatusFrozen:      "فریز موقت تا %s",
		apiStatusBanned:      "مسدود (Banned)",
		apiKeyNotFound:       "API Key پیدا نشد.",
		apiBannedDone:        "کلید API مسدود (Ban) شد و بلافاصله از کار افتاد.",
		apiUnbannedDone:      "مسدودیت کلید API برداشته شد.",
		apiFreezeTitle:       "<b>فریز موقت API Key</b>\n\nمدت زمان منقضی شدن موقت کلید را انتخاب کنید:",
		apiFreezeCustomPrmpt: "مدت زمان فریز موقت را بفرستید (مثلاً <code>30m</code>، <code>6h</code>، <code>2d</code>):",
		apiFrozenDone:        "کلید API تا <code>%s</code> فریز شد.",
		apiUnfrozenDone:      "فریز موقت کلید API لغو شد و کلید دوباره فعال است.",
		apiLimitsTitle:       "<b>تنظیم محدودیت‌های API Key</b>\n\nبازه زمانی مورد نظر را برای محدود کردن درخواست (Rebs)، تعداد فایل و حجم فضا انتخاب کنید:",
		apiLimitWinTitle:     "<b>محدودیت‌های %s</b>\n\nگزینه مورد نظر را برای تغییر انتخاب کنید (مقدار <code>0</code> یعنی نامحدود):",
		apiLimitValPrompt:    "مقدار جدید را بفرستید (مثلاً برای تعداد: <code>1</code> یا <code>100</code> — برای فضا: <code>1GB</code> یا <code>500MB</code> — یا <code>0</code> برای نامحدود):",
		apiLimitInvalid:      "مقدار واردشده معتبر نیست.",
		apiLimitUpdated:      "محدودیت کلید API ذخیره و اعمال شد.",
		apiDelConfirm:        "کلید <b>%s</b> و تمام آمار مصرف آن برای همیشه حذف شوند؟",
		apiDeletedDone:       "کلید API حذف شد.",

		internalError: "خطای داخلی سرور رخ داد. لاگ سرویس را بررسی کنید.",
	},
	"en": {
		unauthorized: "Access to this bot is restricted to authorized admins.",

		btnNewLink:     "New Link",
		btnActiveLinks: "Active Links",
		btnBots:        "Stream Bots",
		btnCache:       "Cache & RAM",
		btnSettings:    "Settings",
		btnStatus:      "Live Status",
		btnHelp:        "Help",
		btnBack:        "Back",
		btnCancel:      "Cancel",
		btnRefresh:     "Refresh",

		btnSetChannel:  "Change Channel",
		btnDomain:      "Stream Domain",
		btnRelays:      "Iran Relays",
		btnAdmins:      "Admins",
		btnEdgeCache:   "Edge / CDN Cache",
		btnStreamLimit: "Viewer Limit",
		btnLanguage:    "Language (FA/EN)",
		btnSetDomain:   "Set Address",
		btnResetDomain: "Reset to Default",
		btnAddAdmin:    "Add Admin",
		btnRemoveAdmin: "Remove",
		btnAddBot:      "Add Stream Bot",
		btnCheckBots:   "Test Channel Access",
		btnBotConc:     "Bot Concurrency",
		btnDelBots:     "Remove Bot",
		btnAddRelay:    "Add Relay",
		btnCheckRelays: "Health Check All",
		btnRelayMode:   "Switch Distribution",
		btnRelayUse:    "Use Active",
		btnDiskCache:   "Disk Cache Cap",
		btnRAMCache:    "RAM Hot Cache",
		btnReadahead:   "Read-ahead",
		btnClearCache:  "Clear Cache",
		btnCustomValue: "Custom",
		btnDisable:     "Off (0)",
		btnUnlimited:   "Unlimited (0)",
		btnConfirmYes:  "Confirm",
		btnConfirmNo:   "Keep",
		btnRevoke:      "Revoke",
		btnRevokeAll:   "Revoke All",
		btnPrevPage:    "Prev",
		btnNextPage:    "Next",

		btnExp1H:     "1 Hour",
		btnExp2H:     "2 Hours",
		btnExpCustom: "Custom",
		btnExpNever:  "No Expiry",

		menuTitle:        "<b>Movra Stream</b>",
		menuChannelLabel: "Channel",
		menuChannelUnset: "Not set",
		menuLinksLabel:   "Active links",
		menuBotsLabel:    "Stream bots",
		menuViewersLabel: "Active viewers",
		menuCacheLabel:   "Disk cache",
		menuDomainLabel:  "Stream base",
		menuHint:         "Send a <code>t.me/c/...</code> link, a message ID, or forward a channel video post here.",
		helpBody:         "<b>Movra Stream Help</b>\n\n• Send a <code>t.me/c/...</code> link, message ID, or forward a channel post to generate a direct HTTPS URL for VLC and MX Player.\n• Use <code>/bots</code> to hot-add or remove stream bots without restarting.\n• Use <code>/cache</code> to resize Disk LRU and L1 RAM caches or adjust read-ahead live.\n\n<b>Commands:</b>\n<code>/link</code> — Create stream link\n<code>/links</code> — Manage & revoke active links\n<code>/bots</code> — Manage stream bot pool & concurrency\n<code>/cache</code> — Resize disk cache, RAM cache & read-ahead\n<code>/settings</code> — Channel, relay domain, edge cache, viewer limit, admins\n<code>/status</code> — Live bandwidth, viewers, bots, and cache metrics\n<code>/channel</code> — Set or switch private channel\n<code>/cancel</code> — Cancel current step",

		langPrompt:  "Choose interface language:",
		langUpdated: "Interface language saved as <b>English</b>.",

		channelPrompt:        "Send a sample message link from your private channel (or forward a post from it) so read access can be verified.\n\nExample:\n<code>https://t.me/c/1234567890/42</code>\nor:\n<code>-1001234567890 42</code>\n\nStream bots must be channel admins.",
		channelVerifySuccess: "Private channel verified and saved.\n\n<b>Channel:</b> %s\n<b>ID:</b> <code>%s</code>\n<b>Sample message:</b> <code>%d</code>\n<b>Bots ready:</b> %d of %d",
		channelNeedSample:    "Both a channel ID and a sample message ID are needed to verify read access.\nExample: <code>https://t.me/c/1234567890/42</code> or <code>-1001234567890 42</code>",
		channelErrAccess:     "Stream bots cannot read this channel. Ensure they are admins of the private channel.",
		channelErrNoBots:     "No stream bots are currently connected to Telegram. Check service status on the server.",
		channelErrMissingMsg: "Sample message not found or deleted in that channel. Send an existing message link.",
		channelErrPublicLink: "Public channel links are not supported. Use a private <code>t.me/c/...</code> link.",
		channelErrInvalid:    "Invalid input. Send <code>https://t.me/c/1234567890/42</code> or <code>-1001234567890 42</code>.",

		linkPromptNoChannel:    "No private channel is configured yet. Open Settings or run <code>/channel</code> first.",
		linkPrompt:             "Send a private message link (<code>https://t.me/c/...</code>), message ID, or forward the video post:",
		linkErrOutsideChannel:  "This message is outside the configured private channel.\nAllowed channel: <code>%s</code>",
		linkErrNotFound:        "Message not found or has been deleted.",
		linkErrNotVideo:        "This message does not contain a video file. Videos (including MKV and MP4 uploaded as Documents) are supported.",
		linkErrAccess:          "Stream bots cannot access the private channel. Check admin permissions.",
		linkErrNoBots:          "No stream bots are currently connected.",
		linkErrTelegram:        "Telegram request failed. Please try again in a moment.",
		linkErrPublicLink:      "Public channel links are not supported. Use <code>t.me/c/...</code> or a message ID.",
		linkErrInvalidInput:    "Invalid input. Send <code>https://t.me/c/...</code>, a numeric message ID, or forward a channel post.",
		linkVerifiedTitle:      "<b>Video verified</b>\n\n<b>File:</b> <code>%s</code>\n<b>Size:</b> %s\n<b>Type:</b> <code>%s</code>\n<b>Message:</b> <code>%d</code>\n\nSelect validity:",
		customDurationPrompt:   "Send a custom duration (5 seconds to 365 days).\n\nExamples:\n<code>30s</code> • <code>15m</code> • <code>3h</code> • <code>1h30m</code> • <code>2d</code>",
		customDurationInvalid:  "Invalid duration format. Include a unit such as <code>15m</code>, <code>3h</code>, <code>1h30m</code>, or <code>2d</code>.",
		customDurationTooShort: "Minimum allowed duration is 5 seconds.",
		customDurationTooLong:  "Maximum duration is 365 days. Choose 'No Expiry' for a permanent link.",
		pendingExpired:         "This selection expired. Send the message link or ID again.",
		cancelled:              "Cancelled.",
		linkIssuedTitle:        "<b>Stream link ready</b>",
		linkSecurityNotice:     "Anyone with this link can stream this file until it expires or is revoked.",
		linkExpiryLabel:        "Validity",
		linkExpiresAtLabel:     "Expires (UTC)",
		linkRemainingLabel:     "Remaining",
		linkNoExpiry:           "No expiry",
		expType1H:              "1 hour",
		expType2H:              "2 hours",
		expTypeCustom:          "Custom",
		expTypeNever:           "No expiry",

		activeLinksEmpty:     "There are no active links right now.",
		activeLinksHeader:    "<b>Active links</b> (%d total — page %d of %d)",
		linkRevokedDone:      "Link revoked. Playback is blocked immediately.",
		linkAlreadyRevoked:   "This link was already revoked or does not exist.",
		revokeAllConfirmText: "Revoke all <b>%d active links</b>? New playback requests will fail immediately.",
		revokeAllDone:        "Revoked %d active links.",

		settingsTitle:       "<b>Settings & Network</b>",
		settingsLangLabel:   "Language",
		settingsAdminsLabel: "Authorized admins",
		settingsEdgeLabel:   "Edge / CDN Cache",
		settingsLimitLabel:  "Max viewers",
		settingsCustomTag:   "custom / relay",
		settingsDefaultTag:  "server default",
		settingsOffLabel:    "Off",
		settingsUnlimLabel:  "Unlimited",

		domainTitle:       "<b>Stream Domain / Relay URL</b>",
		domainActiveLabel: "Active base URL",
		domainDefLabel:    "Server default",
		domainHint:        "Point this to an Iran relay proxy URL (e.g. Caddy/Nginx) so newly issued links use that domain immediately without restarting.",
		domainPrompt:      "Send the new base URL (e.g. <code>https://dl.example.ir</code> or <code>https://example.ir/movra</code>):",
		domainUpdated:     "Stream base URL updated:\n<code>%s</code>",
		domainResetDone:   "Stream base URL reset to server default.",
		domainInvalid:     "Invalid URL. Must start with <code>http://</code> or <code>https://</code>.",

		edgeTitle:    "<b>Edge / CDN Cache Headers</b>",
		edgeHint:     "When enabled, responses send <code>Cache-Control: public</code> clamped to link expiry so an Iran edge proxy (Nginx slice / CDN) can serve thousands of viewers.",
		edgeUpdated:  "Edge cache headers set to <b>%s</b>.",
		limitTitle:   "<b>Max Concurrent Viewers</b>",
		limitHint:    "Protect server bandwidth and RAM by capping simultaneous HTTP GET streams. Excess viewers receive <code>503 Retry-After</code>.",
		limitPrompt:  "Send max concurrent viewer count (or <code>0</code> for unlimited):",
		limitInvalid: "Invalid number. Send a non-negative integer.",
		limitUpdated: "Max concurrent viewers set to <b>%s</b>.",

		adminsTitle:        "<b>Authorized Admins</b>",
		adminsPrimaryTag:   "primary (server config)",
		adminsExtraEmpty:   "No additional admins added.",
		adminsPrompt:       "Send the numeric Telegram user ID to authorize:",
		adminsInvalidID:    "User ID must be a positive number (e.g. <code>123456789</code>).",
		adminsAdded:        "Authorized user <code>%d</code>.",
		adminsAlreadyAdded: "User <code>%d</code> is already authorized.",
		adminsRemoved:      "Removed user <code>%d</code>.",
		adminsNotFound:     "User ID not found in dynamic admins.",
		adminsCannotDelOwn: "Primary admins are defined in server config and cannot be removed here.",

		botsTitle:          "<b>Stream Bots Pool</b>",
		botsConfigTag:      "config",
		botsDynamicTag:     "added",
		botsConcLabel:      "Concurrency per bot",
		botsPrompt:         "Send one or more bot tokens (comma or newline separated).\nYour message will be deleted immediately so tokens stay off chat history.",
		botsParseInvalid:   "Invalid bot token format. Send valid tokens from @BotFather (e.g. <code>123456:ABC...</code>).",
		botsAddedItem:      "• Added and connected <code>%s</code>.",
		botsDuplicateItem:  "• Bot <code>#%d</code> is already in the pool.",
		botsFailedItem:     "• Failed to connect bot <code>#%d</code>: %s",
		botsNeedChannelTip: "Make sure new bots are added as <b>Admins</b> in your private channel.",
		botsCheckTitle:     "<b>Channel Access Check</b>",
		botsCheckNoChan:    "No private channel is configured yet. Set a channel first.",
		botsCheckOK:        "accessible",
		botsCheckDenied:    "not channel admin",
		botsCheckOffline:   "offline",
		botsConcTitle:      "<b>Per-Bot Concurrency</b>\n\nHigher values fetch more parallel MTProto blocks per bot (default: 2).",
		botsConcUpdated:    "Bot concurrency updated to <b>%d</b>.",
		botsDelTitle:       "<b>Remove Stream Bot</b>\n\nOnly dynamically added bots can be removed here:",
		botsDelEmpty:       "No dynamically added bots exist.",
		botsDelConfirm:     "Disconnect and remove <code>%s</code>?",
		botsDeleted:        "Removed stream bot <code>#%d</code>.",
		botsProtected:      "Primary stream bots from server config cannot be removed here.",
		botsNotFound:       "Stream bot not found.",

		cacheTitle:            "<b>Cache & Memory Manager</b>",
		cacheDiskLabel:        "Disk Cache (L2 LRU)",
		cacheRAMLabel:         "Hot RAM Cache (L1)",
		cacheReadaheadLabel:   "Sequential Read-ahead",
		cacheFreeSpaceLabel:   "Partition Free Space",
		cacheHitRateLabel:     "Cache Hit Ratio",
		cacheEvictionsLabel:   "Disk Evictions",
		cacheDiskTitle:        "<b>Disk Cache Cap (L2)</b>\n\nStores 1 MiB video blocks on disk and evicts oldest blocks automatically at the cap.",
		cacheRAMTitle:         "<b>RAM Hot Cache (L1)</b>\n\nShares hot 1 MiB blocks in RAM across all concurrent viewers with zero disk reads.",
		cacheReadaheadTitle:   "<b>Sequential Read-ahead</b>\n\nNumber of 1 MiB blocks prefetched ahead during steady sequential playback.",
		cacheDiskPrompt:       "Send new disk cache size, e.g. <code>5GB</code> or <code>512MB</code> (or <code>0</code> to disable):",
		cacheRAMPrompt:        "Send new RAM cache size (max 4GB), e.g. <code>256MB</code> or <code>1GB</code> (or <code>0</code> to disable):",
		cacheSizeInvalid:      "Invalid size format. Send e.g. <code>512MB</code>, <code>10GB</code>, or <code>0</code>.",
		cacheDiskTooBig:       "Not enough free disk space. Max safe limit leaving partition headroom: <b>%s</b>.",
		cacheRAMTooBig:        "Maximum allowed RAM cache is <b>4.00 GiB</b>.",
		cacheDiskUpdated:      "Disk cache cap saved as <b>%s</b>.",
		cacheRAMUpdated:       "RAM cache cap saved as <b>%s</b>.",
		cacheReadaheadUpdated: "Read-ahead updated to <b>%d blocks</b>.",

		statusTitle:       "<b>Live Service Status</b>",
		statusUptimeLabel: "Uptime",
		statusStreamHdr:   "<b>Live Streaming</b>",
		statusProcRAMHdr:  "<b>Process RAM & Disk</b>",
		statusBotsHeader:  "<b>Stream bots</b>",
		statusBotReady:    "ready",
		statusBotOffline:  "offline",
		statusCacheHeader: "<b>Disk & RAM cache</b>",
		statusCacheOff:    "disabled",
		statusLinksHeader: "<b>Links</b>",
		cacheClearConfirm: "Clear all cached video blocks from disk and RAM? Active links keep working and re-fetch on next playback.",
		cacheCleared:      "Disk and RAM caches cleared.",

		relaysTitle:       "<b>Iran Edge Relays Fleet</b>",
		relaysModeLabel:   "Link distribution",
		relaysModeSingle:  "Single (active domain)",
		relaysModeRR:      "Round-Robin across enabled relays",
		relaysEmpty:       "No relays added yet. Click 'Add Relay' to register an Iran relay URL.",
		relaysPrompt:      "Send relay URL (or name + URL):\n\nExample:\n<code>https://ir1.example.ir</code>\nor:\n<code>Tehran-1 https://ir1.example.ir</code>",
		relaysInvalid:     "Invalid relay URL. Must start with <code>http://</code> or <code>https://</code>.",
		relaysAdded:       "Relay <b>%s</b> saved.\n<code>%s</code>\nLive probe: %s",
		relaysDuplicate:   "Relay URL already registered:\n<code>%s</code>\nLive probe: %s",
		relaysCheckTitle:  "<b>Fleet Health Check</b>",
		relaysOriginTag:   "Origin (default)",
		relaysOnline:      "online (%d ms)",
		relaysOffline:     "offline (%s)",
		relaysRemoved:     "Relay removed.",
		relaysNotFound:    "Relay not found.",
		relaysUseDone:     "Active stream domain set to %s.",
		relaysEnabledTag:  "enabled",
		relaysDisabledTag: "disabled",
		relaysModeUpdated: "Link distribution switched to <b>%s</b>.",

		btnAPIKeys:       "API Keys",
		btnAPICreate:     "Create API Key",
		btnAPIEndpoint:   "Change Endpoint",
		btnAPIUsageList:  "Keys & Usage",
		btnAPISetBaseURL: "Set API Domain",
		btnAPIResetURL:   "Reset Domain",
		btnAPISetPrefix:  "Change Route Path",
		btnAPIReveal:     "Show Full Key",
		btnAPIBan:        "Ban API Key",
		btnAPIUnban:      "Unban API Key",
		btnAPIFreeze:     "Freeze Temporarily",
		btnAPIUnfreeze:   "Unfreeze Key",
		btnAPILimits:     "Limits & Quotas",
		btnAPIDelete:     "Delete Key",
		btnWinDaily:      "Daily Limits",
		btnWinWeekly:     "Weekly Limits",
		btnWinMonthly:    "Monthly Limits",
		btnMetricReqs:    "Requests (Rebs)",
		btnMetricFiles:   "File Count",
		btnMetricSpace:   "Storage Space (GB/MB)",

		apiTitle:             "<b>API & Automation Manager</b>",
		apiEndpointLabel:     "Active API Endpoint",
		apiPrefixLabel:       "API Route Path",
		apiKeysCountLabel:    "API Keys",
		apiTotalUsageLabel:   "Total Usage",
		apiEmpty:             "No API keys created yet. Click 'Create API Key' to generate one.",
		apiCreatePrompt:      "Send a label/name for the new API key (e.g. <code>AutoUploader</code> or <code>SitePanel</code>):",
		apiCreatedSuccess:    "<b>New API Key Created</b>\n\n<b>Name:</b> %s\n<b>API Key:</b>\n<code>%s</code>\n\n<b>Direct File Upload Endpoint:</b>\n<code>POST %s/upload</code>\n<b>URL Auto-Ingest Endpoint:</b>\n<code>POST %s/upload-url</code>\n\nAuth Header:\n<code>Authorization: Bearer %s</code>",
		apiEndpointTitle:     "<b>API Endpoint Configuration</b>",
		apiBaseURLPrompt:     "Send the new API base URL (e.g. <code>https://api.example.com</code>):",
		apiPrefixPrompt:      "Send the new API route prefix (e.g. <code>/api/v1</code> or <code>/v2/ingest</code>):",
		apiEndpointUpdated:   "API endpoint updated:\n<code>%s</code>",
		apiEndpointReset:     "API base URL reset to server default.",
		apiEndpointInvalid:   "Invalid API URL or route path.",
		apiStatusActive:      "Active",
		apiStatusFrozen:      "Frozen until %s",
		apiStatusBanned:      "Banned",
		apiKeyNotFound:       "API key not found.",
		apiBannedDone:        "API key permanently banned.",
		apiUnbannedDone:      "API key unbanned.",
		apiFreezeTitle:       "<b>Temporarily Freeze API Key</b>\n\nSelect how long this API key should temporarily expire:",
		apiFreezeCustomPrmpt: "Send custom freeze duration (e.g. <code>30m</code>, <code>6h</code>, <code>2d</code>):",
		apiFrozenDone:        "API key frozen until <code>%s</code>.",
		apiUnfrozenDone:      "Temporary freeze removed; API key is active again.",
		apiLimitsTitle:       "<b>API Key Limits & Quotas</b>\n\nChoose a window to configure Daily, Weekly, or Monthly caps for requests (rebs), uploaded files, and space:",
		apiLimitWinTitle:     "<b>%s Configuration</b>\n\nSelect a metric to update (<code>0</code> = unlimited):",
		apiLimitValPrompt:    "Send the new limit value (e.g. <code>1</code> or <code>100</code> for counts, <code>1GB</code> or <code>500MB</code> for space, or <code>0</code> for unlimited):",
		apiLimitInvalid:      "Invalid limit value.",
		apiLimitUpdated:      "API key quota saved and active.",
		apiDelConfirm:        "Permanently delete API key <b>%s</b> and all its usage counters?",
		apiDeletedDone:       "API key deleted.",

		internalError: "Internal server error. Check service logs.",
	},
}

func getTexts(lang string) texts {
	if t, ok := catalogTexts[lang]; ok {
		return t
	}
	return catalogTexts["fa"]
}

func formatExpiryType(t texts, et store.ExpiryType) string {
	switch et {
	case store.Expiry1H:
		return t.expType1H
	case store.Expiry2H:
		return t.expType2H
	case store.ExpiryCustom:
		return t.expTypeCustom
	case store.ExpiryNever:
		return t.expTypeNever
	default:
		return string(et)
	}
}

func formatExpiresAt(t texts, l store.Link) string {
	if l.ExpiresAt == nil {
		return t.linkNoExpiry
	}
	return l.ExpiresAt.UTC().Format("2006-01-02 15:04:05 UTC")
}

func formatRemaining(lang string, l store.Link, now time.Time) string {
	if l.ExpiresAt == nil {
		return getTexts(lang).linkNoExpiry
	}
	rem := l.ExpiresAt.Sub(now)
	if rem <= 0 {
		if lang == "en" {
			return "expired"
		}
		return "منقضی"
	}
	days := int(rem / (24 * time.Hour))
	hours := int((rem % (24 * time.Hour)) / time.Hour)
	mins := int((rem % time.Hour) / time.Minute)
	secs := int((rem % time.Minute) / time.Second)
	if lang == "en" {
		switch {
		case days > 0:
			return fmt.Sprintf("%dd %dh", days, hours)
		case hours > 0:
			return fmt.Sprintf("%dh %dm", hours, mins)
		case mins > 0:
			return fmt.Sprintf("%dm %ds", mins, secs)
		default:
			return fmt.Sprintf("%ds", secs)
		}
	}
	switch {
	case days > 0:
		return fmt.Sprintf("%d روز و %d ساعت", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d ساعت و %d دقیقه", hours, mins)
	case mins > 0:
		return fmt.Sprintf("%d دقیقه", mins)
	default:
		return fmt.Sprintf("%d ثانیه", secs)
	}
}

func formatUptime(lang string, d time.Duration) string {
	if d < 0 {
		d = 0
	}
	days := int(d / (24 * time.Hour))
	hours := int((d % (24 * time.Hour)) / time.Hour)
	mins := int((d % time.Hour) / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	if lang == "en" {
		switch {
		case days > 0:
			return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
		case hours > 0:
			return fmt.Sprintf("%dh %dm", hours, mins)
		case mins > 0:
			return fmt.Sprintf("%dm %ds", mins, secs)
		default:
			return fmt.Sprintf("%ds", secs)
		}
	}
	switch {
	case days > 0:
		return fmt.Sprintf("%d روز و %d ساعت", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d ساعت و %d دقیقه", hours, mins)
	case mins > 0:
		return fmt.Sprintf("%d دقیقه و %d ثانیه", mins, secs)
	default:
		return fmt.Sprintf("%d ثانیه", secs)
	}
}

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GiB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.2f MiB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1f KiB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatMbps(bytesPerSec float64) string {
	if bytesPerSec <= 0 {
		return "0.0 Mbps"
	}
	return fmt.Sprintf("%.1f Mbps", (bytesPerSec*8.0)/(1000.0*1000.0))
}

func renderProgressBar(lang string, used, max int64) string {
	if max <= 0 {
		return getTexts(lang).settingsOffLabel
	}
	pct := (used * 100) / max
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(pct / 10)
	if filled > 10 {
		filled = 10
	}
	return fmt.Sprintf("[%s%s] %d%%", strings.Repeat("█", filled), strings.Repeat("░", 10-filled), pct)
}

func formatDurationLabel(lang string, sec int) string {
	t := getTexts(lang)
	if sec <= 0 {
		return t.settingsOffLabel
	}
	if lang == "en" {
		if sec%3600 == 0 {
			return fmt.Sprintf("%dh", sec/3600)
		}
		if sec%60 == 0 {
			return fmt.Sprintf("%dm", sec/60)
		}
		return fmt.Sprintf("%ds", sec)
	}
	if sec%3600 == 0 {
		return fmt.Sprintf("%d ساعت", sec/3600)
	}
	if sec%60 == 0 {
		return fmt.Sprintf("%d دقیقه", sec/60)
	}
	return fmt.Sprintf("%d ثانیه", sec)
}

func renderChannelLabel(t texts, ch store.ChannelConfig, hasChannel bool) string {
	if !hasChannel {
		return t.menuChannelUnset
	}
	title := html.EscapeString(ch.Title)
	if title != "" {
		return fmt.Sprintf("%s (<code>%s</code>)", title, config.FormatChannelID(ch.ID))
	}
	return fmt.Sprintf("<code>%s</code>", config.FormatChannelID(ch.ID))
}

func renderVerifiedFileText(lang string, f media.File) string {
	t := getTexts(lang)
	return fmt.Sprintf(
		t.linkVerifiedTitle,
		html.EscapeString(f.FileName),
		formatBytes(f.Size),
		html.EscapeString(f.MIME),
		f.MessageID,
	)
}

func renderIssuedLinkText(lang string, l store.Link, publicBaseURL string) string {
	t := getTexts(lang)
	streamURL := l.StreamURL(publicBaseURL)
	var b strings.Builder
	b.WriteString(t.linkIssuedTitle)
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("<b>%s</b> (%s)\n", html.EscapeString(l.FileName), formatBytes(l.FileSize)))
	b.WriteString(fmt.Sprintf("<code>#%d</code> • <code>%s</code>\n", l.MessageID, html.EscapeString(l.MIME)))
	b.WriteString(fmt.Sprintf("<b>%s:</b> %s\n", t.linkExpiryLabel, html.EscapeString(formatExpiryType(t, l.ExpiryType))))
	b.WriteString(fmt.Sprintf("<b>%s:</b> <code>%s</code>\n\n", t.linkExpiresAtLabel, html.EscapeString(formatExpiresAt(t, l))))
	b.WriteString(fmt.Sprintf("<b>VLC / MX Player:</b>\n<code>%s</code>\n\n", html.EscapeString(streamURL)))
	b.WriteString(t.linkSecurityNotice)
	return b.String()
}
