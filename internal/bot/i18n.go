package bot

import (
	"fmt"
	"html"
	"strings"
	"time"

	"space-stream-bot/internal/config"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
)


// Telegram Premium Custom Emoji IDs for inline buttons (from Emojis.json / Emojis.txt)
const (
	emojiCrown      = "5217822164362739968" // 👑
	emojiLink       = "5271604874419647061" // 🔗
	emojiGlobe      = "5447410659077661506" // 🌐
	emojiBot        = "5906719881960628094" // 🤖
	emojiChart      = "5231200819986047254" // 📊
	emojiGear       = "5341715473882955310" // ⚙️
	emojiCandle     = "5451882707875276247" // 🕯
	emojiBookmark   = "5222444124698853913" // 🔖
	emojiGame       = "5361741454685256344" // 🎮
	emojiRefresh    = "5375338737028841420" // 🔄
	emojiHome       = "5416041192905265756" // 🏠
	emojiCross      = "5210952531676504517" // ❌
	emojiCheck      = "5206607081334906820" // ✔️
	emojiMegaphone  = "5424818078833715060" // 📣
	emojiMonitor    = "5282843764451195532" // 🖥
	emojiRocket     = "5195033767969839232" // 🚀
	emojiGem        = "5427168083074628963" // 💎
	emojiShield     = "5251203410396458957" // 🛡
	emojiEyes       = "5210956306952758910" // 👀
	emojiCurrency   = "5402186569006210455" // 💱
	emojiPlus       = "5397916757333654639" // ➕
	emojiTrash      = "5445267414562389170" // 🗑
	emojiSearch     = "5231012545799666522" // 🔍
	emojiBolt       = "5456140674028019486" // ⚡️
	emojiThought    = "5467538555158943525" // 💭
	emojiPencil     = "5395444784611480792" // ✏️
	emojiChartUp    = "5244837092042750681" // 📈
	emojiLock       = "5296369303661067030" // 🔒
	emojiSnow       = "5449449325434266744" // ❄️
	emojiGreenDot   = "5416081784641168838" // 🟢
	emojiNoEntry    = "5260293700088511294" // ⛔️
	emojiWarn       = "5447644880824181073" // ⚠️
	emojiCalendar   = "5413879192267805083" // 🗓
	emojiHourglass  = "5386367538735104399" // ⌛
	emojiComet      = "5224607267797606837" // ☄️
	emojiProhibit   = "5240241223632954241" // 🚫
	emojiUp         = "5449683594425410231" // 🔼
	emojiDown       = "5447183459602669338" // 🔽
	emojiPlay       = "5264919878082509254" // ▶️
	emojiPin        = "5397782960512444700" // 📌
	emojiInfo       = "5334544901428229844" // ℹ️
	emojiSparkles   = "5325547803936572038" // ✨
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
		unauthorized: "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>دسترسی به این ربات فقط برای مدیران مجاز است.</b>",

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

		menuTitle:        "<tg-emoji emoji-id=\"5217822164362739968\">👑</tg-emoji> <b>اسپیس استریم</b> |「 <b>Licensed by </b><a href=\"https://github.com/evixorg\"><b>EVIX</b></a>~<a href=\"https://github.com/Metixpro\"><b>Meti</b></a> 」",
		menuChannelLabel: "کانال فعلی",
		menuChannelUnset: "هنوز تنظیم نشده",
		menuLinksLabel:   "لینک‌های فعال",
		menuBotsLabel:    "بات‌های استریم",
		menuViewersLabel: "بیننده فعال",
		menuCacheLabel:   "کش دیسک",
		menuDomainLabel:  "دامنه پخش",
		menuHint:         "<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> برای ساخت سریع لینک، پست ویدیو را از کانال فوروارد کنید یا لینک <code>t.me/c/...</code> بفرستید.",
		helpBody:         "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>راهنمای اسپیس استریم</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> با فرستادن لینک <code>t.me/c/...</code>، شماره پیام، یا فوروارد پست از کانال، لینک مستقیم HTTPS برای VLC و MX Player ساخته می‌شود.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> از بخش <code>/bots</code> می‌توانید هر تعداد بات استریم جدید بدون ری‌استارت اضافه کنید.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> از بخش <code>/cache</code> می‌توانید سقف کش دیسک، کش رم و پیش‌خوانی را تنظیم کنید.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> از بخش <code>/api</code> می‌توانید کلید API بسازید، اندپوینت را تغییر دهید و سهمیه روزانه، هفتگی یا ماهانه تعریف کنید.\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>دستورها :</b>\n<code>/start</code> — باز کردن منوی اصلی و مشاهده خلاصه وضعیت سرویس\n<code>/link</code> — ساخت لینک پخش مستقیم (با لینک پیام، شماره پیام یا فوروارد)\n<code>/links</code> — مشاهده لیست، صفحه‌بندی و لغو لینک‌های فعال\n<code>/bots</code> — افزودن/حذف بات استریم، تست دسترسی کانال و تنظیم همزمانی\n<code>/cache</code> — مدیریت کش دیسک (L2)، کش رم (L1)، پیش‌خوانی و پاک‌سازی کش\n<code>/api</code> — پنل اتوماسیون، ساخت کلید API، تنظیم اندپوینت، سهمیه، فریز و مسدودسازی\n<code>/relays</code> — مدیریت ناوگان رله‌های ایران، تست سلامت و توزیع چرخشی (Round-Robin)\n<code>/settings</code> — تنظیم کانال، دامنه/رله، کش لبه، سقف بیننده، مدیران و زبان\n<code>/status</code> — گزارش ترافیک زنده، بیننده‌ها، رم و دیسک، وضعیت بات‌ها و کش\n<code>/channel</code> — انتخاب یا تغییر کانال خصوصی\n<code>/lang</code> — تغییر زبان رابط ربات (فارسی / English)\n<code>/help</code> — نمایش همین راهنما و فهرست کامل دستورها\n<code>/cancel</code> — لغو مرحله و عملیات فعلی",

		langPrompt:  "<tg-emoji emoji-id=\"5402186569006210455\">💱</tg-emoji> <b>زبان رابط ربات را انتخاب کنید :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		langUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>زبان ربات روی فارسی ذخیره شد.</b>",

		channelPrompt:        "<tg-emoji emoji-id=\"5460795800101594035\">🗣️</tg-emoji> <b>یک لینک پیام نمونه از کانال خصوصی بفرستید (یا یک پیام از آن کانال فوروارد کنید) تا دسترسی خواندن بررسی شود.</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>مثال¹ :</b>\n<code>https://t.me/c/1234567890/42</code>\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>مثال² :</b>\n<code>-1001234567890 42</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>بات‌های استریم باید ادمین کانال باشند.</b>",
		channelVerifySuccess: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>کانال خصوصی تأیید و ذخیره شد.</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>کانال :</b> %s\n<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>شناسه :</b> <code>%s</code>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>پیام بررسی‌شده :</b> <code>%d</code>\n<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>بات‌های آماده :</b> %d از %d\n‏ <b>« ════════════════════════ »</b>",
		channelNeedSample:    "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>برای تست دسترسی، علاوه بر شناسه کانال شماره یک پیام نمونه هم لازم است.</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>مثال :</b> <code>https://t.me/c/1234567890/42</code> یا <code>-1001234567890 42</code>",
		channelErrAccess:     "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>بات‌های استریم به این کانال دسترسی ندارند. مطمئن شوید بات در کانال ادمین است.</b>",
		channelErrNoBots:     "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji> <b>الان هیچ بات استریمی به تلگرام وصل نیست. وضعیت سرویس را چک کنید.</b>",
		channelErrMissingMsg: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>پیام نمونه در این کانال پیدا نشد یا پاک شده است. لینک یک پیام موجود را بفرستید.</b>",
		channelErrPublicLink: "<tg-emoji emoji-id=\"5240241223632954241\">🚫</tg-emoji> <b>کانال عمومی پشتیبانی نمی‌شود. فقط لینک کانال خصوصی (<code>t.me/c/...</code>) معتبر است.</b>",
		channelErrInvalid:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>ورودی قابل تشخیص نبود. لینک <code>https://t.me/c/1234567890/42</code> یا <code>-1001234567890 42</code> بفرستید.</b>",

		linkPromptNoChannel:    "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>هنوز کانالی تنظیم نشده است. اول از تنظیمات یا دستور <code>/channel</code> کانال را وصل کنید.</b>",
		linkPrompt:             "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>لینک پیام (</b><code>https://t.me/c/...</code>)، <b>شماره پیام یا خود پست ویدیو را از کانال ارسال کنید :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		linkErrOutsideChannel:  "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>این پیام مال کانال مجاز فعلی نیست.</b>\n<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>کانال فعلی :</b> <code>%s</code>",
		linkErrNotFound:        "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>این پیام پیدا نشد یا از کانال پاک شده است.</b>",
		linkErrNotVideo:        "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>در این پیام فایل ویدیویی وجود ندارد. فقط ویدیو (از جمله MKV و MP4 به‌صورت Document) پشتیبانی می‌شود.</b>",
		linkErrAccess:          "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>بات به کانال خصوصی دسترسی ندارد. ادمین بودن بات استریم را بررسی کنید.</b>",
		linkErrNoBots:          "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji> <b>الان هیچ بات استریمی متصل نیست.</b>",
		linkErrTelegram:        "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>ارتباط با تلگرام خطا داد. چند لحظه دیگر دوباره امتحان کنید.</b>",
		linkErrPublicLink:      "<tg-emoji emoji-id=\"5240241223632954241\">🚫</tg-emoji> <b>لینک کانال عمومی قابل استفاده نیست. از لینک کانال خصوصی <code>t.me/c/...</code> یا شماره پیام استفاده کنید.</b>",
		linkErrInvalidInput:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>متوجه ورودی نشدم. لینک <code>https://t.me/c/...</code>، شماره پیام، یا پست فورواردشده از کانال بفرستید.</b>",
		linkVerifiedTitle:      "<tg-emoji emoji-id=\"5325547803936572038\">✨</tg-emoji> <b>فایل آماده است</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>نام :</b> <code>%s</code>\n<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>حجم :</b> %s\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>فرمت :</b> <code>%s</code>\n<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>پیام :</b> <code>%d</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>اعتبار لینک چقدر باشد؟</b>",
		customDurationPrompt:   "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>مدت اعتبار دلخواه را بفرستید (از ۵ ثانیه تا ۳۶۵ روز) :</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>مثال انگلیسی :</b>\n<code>30s</code> • <code>15m</code> • <code>3h</code> • <code>1h30m</code> • <code>2d</code>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>مثال فارسی :</b>\n<code>۴۵ دقیقه</code> • <code>۳ ساعت</code> • <code>۲ روز</code>",
		customDurationInvalid:  "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>فرمت زمان درست نیست. واحد زمان را مشخص کنید، مثل <code>15m</code>، <code>3h</code>، <code>1h30m</code> یا <code>2d</code>.</b>",
		customDurationTooShort: "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>حداقل مدت مجاز ۵ ثانیه است.</b>",
		customDurationTooLong:  "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>حداکثر مدت مجاز ۳۶۵ روز است. برای لینک همیشگی، «بدون انقضا» را بزنید.</b>",
		pendingExpired:         "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>این انتخاب منقضی شده است. دوباره لینک یا شماره پیام را بفرستید.</b>",
		cancelled:              "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>لغو شد.</b>",
		linkIssuedTitle:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>لینک پخش آماده است</b>",
		linkSecurityNotice:     "<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <i>هر کسی این لینک را داشته باشد، تا زمان انقضا یا لغو می‌تواند همین فایل را پخش کند.</i>",
		linkExpiryLabel:        "اعتبار",
		linkExpiresAtLabel:     "پایان (UTC)",
		linkRemainingLabel:     "باقی‌مانده",
		linkNoExpiry:           "بدون انقضا",
		expType1H:              "۱ ساعت",
		expType2H:              "۲ ساعت",
		expTypeCustom:          "زمان دلخواه",
		expTypeNever:           "بدون انقضا",

		activeLinksEmpty:     "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>هیچ لینک فعالی در حال حاضر وجود ندارد.</b>",
		activeLinksHeader:    "<tg-emoji emoji-id=\"5224450179368767019\">🌎</tg-emoji> ‏<b>لینک‌های فعال</b> | %d مورد — صفحه %d از %d",
		linkRevokedDone:      "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>لینک لغو شد و دیگر پخش نمی‌شود.</b>",
		linkAlreadyRevoked:   "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>این لینک قبلاً لغو شده یا وجود ندارد.</b>",
		revokeAllConfirmText: "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>همه %d لینک فعال لغو شوند؟</b> <i>(درخواست‌های جدید بلافاصله رد می‌شوند.)</i>",
		revokeAllDone:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>%d لینک فعال لغو شدند.</b>",

		settingsTitle:       "<tg-emoji emoji-id=\"5447410659077661506\">🌐</tg-emoji> <b>تنظیمات و شبکه</b>",
		settingsLangLabel:   "زبان",
		settingsAdminsLabel: "مدیران مجاز",
		settingsEdgeLabel:   "کش لبه / CDN",
		settingsLimitLabel:  "سقف بیننده همزمان",
		settingsCustomTag:   "سفارشی / رله",
		settingsDefaultTag:  "پیش‌فرض سرور",
		settingsOffLabel:    "خاموش",
		settingsUnlimLabel:  "نامحدود",

		domainTitle:       "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>دامنه و آدرس پخش</b>",
		domainActiveLabel: "آدرس فعال لینک‌ها",
		domainDefLabel:    "پیش‌فرض سرور",
		domainHint:        "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>اگر سرور رله داخل ایران دارید، آدرس HTTPS آن را اینجا بگذارید تا لینک‌های جدید با همان دامنه ساخته شوند (بدون ری‌استارت).</b>",
		domainPrompt:      "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>آدرس کامل پایه (مثل</b> <code>https://dl.example.ir</code> <b>یا</b> <code>https://example.ir/space</code>) <b>را بفرستید : </b><b><tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji></b>",
		domainUpdated:     "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>دامنه پخش به‌روزرسانی شد :</b>\n<code>%s</code>",
		domainResetDone:   "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>دامنه پخش به آدرس پیش‌فرض سرور برگشت.</b>",
		domainInvalid:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>آدرس معتبر نیست. باید با <code>http://</code> یا <code>https://</code> شروع شود.</b>",

		edgeTitle:    "<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <b>کش لبه / CDN</b>",
		edgeHint:     "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>وقتی روشن باشد، هدر</b> <code>Cache-Control: public</code> <b>تا سقف زمان باقی‌مانده لینک ارسال می‌شود تا سرور کش ایران (Nginx slice / CDN) تکه‌های ویدیو را برای هزاران بیننده کش کند.</b>",
		edgeUpdated:  "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>کش لبه روی %s ذخیره شد.</b>",
		limitTitle:   "<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>سقف بیننده همزمان</b>",
		limitHint:    "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>برای جلوگیری از پر شدن پهنای باند یا رم سرور، می‌توانید سقف اتصال همزمان بگذارید. درخواست‌های اضافی پاسخ</b> <code>503 Retry-After</code> <b>می‌گیرند.</b>",
		limitPrompt:  "<tg-emoji emoji-id=\"5456140674028019486\">⚡️</tg-emoji> <b>عدد سقف بیننده همزمان را بفرستید (یا</b> <code>0</code> = <b>نامحدود) :</b>",
		limitInvalid: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>عدد نامعتبر است. یک عدد صحیح ۰ یا بزرگ‌تر بفرستید.</b>",
		limitUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>سقف بیننده همزمان روی %s ذخیره شد.</b>",

		adminsTitle:        "<tg-emoji emoji-id=\"5431609822288033666\">🤫</tg-emoji> <b>مدیران مجاز</b>",
		adminsPrimaryTag:   "اصلی (کانفیگ سرور)",
		adminsExtraEmpty:   "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <i>هیچ مدیر اضافه‌ای ثبت نشده است.</i>",
		adminsPrompt:       "<tg-emoji emoji-id=\"5427168083074628963\">💎</tg-emoji> <b>شناسه عددی تلگرام کاربر جدید را بفرستید (فقط عدد) :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		adminsInvalidID:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>شناسه باید یک عدد مثبت تلگرام باشد (مثل <code>123456789</code>).</b>",
		adminsAdded:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>کاربر <code>%d</code> به مدیران مجاز اضافه شد.</b>",
		adminsAlreadyAdded: "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>کاربر <code>%d</code> از قبل در لیست مدیران هست.</b>",
		adminsRemoved:      "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>دسترسی کاربر <code>%d</code> برداشته شد.</b>",
		adminsNotFound:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>این شناسه در لیست مدیران اضافه پیدا نشد.</b>",
		adminsCannotDelOwn: "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>مدیران اصلی از فایل تنظیمات سرور خوانده می‌شوند و از اینجا حذف نمی‌شوند.</b>",

		botsTitle:          "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>مدیریت بات‌های استریم</b>",
		botsConfigTag:      "کانفیگ",
		botsDynamicTag:     "افزوده‌شده",
		botsConcLabel:      "همزمانی هر بات",
		botsPrompt:         "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>توکن بات یا چند توکن را بفرستید (با کاما یا خط جدید جدا کنید) :</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <i>پیام شما پس از دریافت بلافاصله از چت پاک می‌شود تا توکن باقی نماند.</i>",
		botsParseInvalid:   "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>فرمت توکن درست نبود. توکن معتبر از @BotFather بفرستید (مثل <code>123456:ABC...</code>).</b>",
		botsAddedItem:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> بات <code>%s</code> وصل و ذخیره شد.",
		botsDuplicateItem:  "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> بات <code>#%d</code> از قبل در استخر هست.",
		botsFailedItem:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> اتصال بات <code>#%d</code> ناموفق بود : %s",
		botsNeedChannelTip: "<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>یادآوری :</b> بات‌های جدید را در کانال خصوصی <b>ادمین</b> کنید تا بتوانند فایل‌ها را بخوانند.",
		botsCheckTitle:     "<tg-emoji emoji-id=\"5444856076954520455\">🧾</tg-emoji> <b>نتیجه تست دسترسی به کانال</b>",
		botsCheckNoChan:    "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>هنوز کانالی تنظیم نشده است. اول از بخش تنظیمات کانال را وصل کنید.</b>",
		botsCheckOK:        "دسترسی دارد",
		botsCheckDenied:    "ادمین کانال نیست",
		botsCheckOffline:   "آفلاین",
		botsConcTitle:      "<tg-emoji emoji-id=\"5224607267797606837\">☄️</tg-emoji> <b>تنظیم همزمانی هر بات</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>هر چه تعداد بالاتر باشد سرعت خواندن از تلگرام بیشتر است (پیش‌فرض : ۲).</b>",
		botsConcUpdated:    "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>همزمانی هر بات روی %d ذخیره شد.</b>",
		botsDelTitle:       "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>حذف بات استریم</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>فقط بات‌هایی که از داخل ربات اضافه شده‌اند قابل حذف‌اند :</b>",
		botsDelEmpty:       "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>هیچ بات افزوده‌شده‌ای برای حذف وجود ندارد.</b>",
		botsDelConfirm:     "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>بات <code>%s</code> قطع و از لیست حذف شود؟</b>",
		botsDeleted:        "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>بات <code>#%d</code> حذف شد.</b>",
		botsProtected:      "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>بات‌های اصلی داخل فایل کانفیگ سرور قابل حذف از اینجا نیستند.</b>",
		botsNotFound:       "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>این بات در لیست استخر پیدا نشد.</b>",

		cacheTitle:            "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>مدیریت کش و حافظه</b>",
		cacheDiskLabel:        "کش دیسک (L2 LRU)",
		cacheRAMLabel:         "کش رم داغ (L1 RAM)",
		cacheReadaheadLabel:   "پیش‌خوانی متوالی",
		cacheFreeSpaceLabel:   "فضای آزاد پارتیشن",
		cacheHitRateLabel:     "نرخ اصابت کش",
		cacheEvictionsLabel:   "حذف خودکار (LRU)",
		cacheDiskTitle:        "<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>سقف کش دیسک (L2)</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>تکه‌های ۱ مگابایتی ویدیو روی دیسک نگه داشته می‌شوند و با پر شدن سقف، قدیمی‌ها خودکار پاک می‌شوند.</b>",
		cacheRAMTitle:         "<tg-emoji emoji-id=\"5431609822288033666\">🤫</tg-emoji> <b>کش رم داغ (L1 RAM)</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>تکه‌های پرتکرار بین تمام بیننده‌ها در رم به اشتراک گذاشته می‌شوند تا دیسک درگیر نشود.</b>",
		cacheReadaheadTitle:   "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>پیش‌خوانی متوالی</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>تعداد بلوک‌های ۱ مگابایتی که هنگام پخش منظم پیشاپیش خوانده می‌شوند.</b>",
		cacheDiskPrompt:       "<tg-emoji emoji-id=\"5462956611033117422\">📀</tg-emoji> <b>حجم جدید کش دیسک را بفرستید، مثلاً <code>5GB</code> یا <code>512MB</code> (یا <code>0</code> برای خاموش) :</b>",
		cacheRAMPrompt:        "<tg-emoji emoji-id=\"5803401351278892713\">💻</tg-emoji> <b>حجم جدید کش رم را بفرستید (حداکثر ۴ گیگ)، مثلاً <code>256MB</code> یا <code>1GB</code> (یا <code>0</code> برای خاموش) :</b>",
		cacheSizeInvalid:      "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>مقدار حجم معتبر نیست. مثالی مثل <code>512MB</code>، <code>10GB</code> یا <code>0</code> بفرستید.</b>",
		cacheDiskTooBig:       "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>فضای دیسک کافی نیست. حداکثر سقف ایمن روی این پارتیشن با حفظ حاشیه امن : %s</b>",
		cacheRAMTooBig:        "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>حداکثر سقف مجاز کش رم 4.00 GiB است.</b>",
		cacheDiskUpdated:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>سقف کش دیسک روی %s تنظیم و ذخیره شد.</b>",
		cacheRAMUpdated:       "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>سقف کش رم روی %s تنظیم و ذخیره شد.</b>",
		cacheReadaheadUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>پیش‌خوانی روی %d بلوک تنظیم و ذخیره شد.</b>",

		statusTitle:       "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>وضعیت زنده سرویس</b>",
		statusUptimeLabel: "مدت روشن‌بودن",
		statusStreamHdr:   "<tg-emoji emoji-id=\"5264919878082509254\">▶️</tg-emoji> <b>استریم زنده</b>",
		statusProcRAMHdr:  "<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>حافظه و دیسک</b>",
		statusBotsHeader:  "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>بات‌های استریم</b>",
		statusBotReady:    "آماده",
		statusBotOffline:  "قطع",
		statusCacheHeader: "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>وضعیت کش</b>",
		statusCacheOff:    "غیرفعال",
		statusLinksHeader: "<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>آمار لینک‌ها</b>",
		cacheClearConfirm: "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>تمام فایل‌های کش ویدیو از دیسک و رم پاک شوند؟ </b><i>(لینک‌های فعال سالم می‌مانند.)</i>",
		cacheCleared:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>کش دیسک و رم پاک‌سازی شد.</b>",

		relaysTitle:       "<tg-emoji emoji-id=\"5195033767969839232\">🚀</tg-emoji> <b>ناوگان رله‌های ایران</b>",
		relaysModeLabel:   "حالت صدور لینک",
		relaysModeSingle:  "تکی (دامنه فعال)",
		relaysModeRR:      "چرخشی بین رله‌های فعال (Round-Robin)",
		relaysEmpty:       "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>هنوز رله‌ای ثبت نشده است. با «افزودن رله» آدرس سرور ایران را ثبت کنید.</b>",
		relaysPrompt:      "<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>آدرس رله یا نام و آدرس را ارسال کنید :</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> مثال¹ :\n<code>https://ir1.example.ir</code>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> مثال² :\n<code>Tehran-1 https://ir1.example.ir</code>\n‏ <b>« ════════════════════════ »</b>",
		relaysInvalid:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>آدرس رله معتبر نیست. باید با <code>http://</code> یا <code>https://</code> شروع شود.</b>",
		relaysAdded:       "<tg-emoji emoji-id=\"5397916757333654639\">➕</tg-emoji> رله <b>%s</b> ثبت شد.\n\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231012545799666522\">🔍</tg-emoji> <b>وضعیت زنده :</b> %s",
		relaysDuplicate:   "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>این آدرس رله از قبل ثبت شده است :</b>\n\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231012545799666522\">🔍</tg-emoji> <b>وضعیت زنده :</b> %s",
		relaysCheckTitle:  "<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>نتیجه تست سلامت ناوگان</b>",
		relaysOriginTag:   "سرور اصلی (Origin)",
		relaysOnline:      "آنلاین (%d ms)",
		relaysOffline:     "آفلاین (%s)",
		relaysRemoved:     "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>رله حذف شد.</b>",
		relaysNotFound:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>رله پیدا نشد.</b>",
		relaysUseDone:     "دامنه فعال پخش روی %s قرار گرفت.",
		relaysEnabledTag:  "فعال",
		relaysDisabledTag: "غیرفعال",
		relaysModeUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>حالت صدور لینک روی %s ذخیره شد.</b>",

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

		apiTitle:             "<tg-emoji emoji-id=\"5361741454685256344\">🎮</tg-emoji> <b>پنل اتوماسیون و مدیریت API</b>",
		apiEndpointLabel:     "اندپوینت فعال API",
		apiPrefixLabel:       "مسیر روت API",
		apiKeysCountLabel:    "کلیدهای API",
		apiTotalUsageLabel:   "مصرف کل",
		apiEmpty:             "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>هنوز هیچ API Key ساخته نشده است. با دکمه «ساخت API Key» اولین کلید را بسازید.</b>",
		apiCreatePrompt:      "<tg-emoji emoji-id=\"5397916757333654639\">➕</tg-emoji> <b>یک نام دلخواه برای این API Key بفرستید (مثلاً <code>AutoUploader</code> یا <code>SitePanel</code>) :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiCreatedSuccess:    "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>API Key جدید ساخته شد</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>نام :</b> %s\n<tg-emoji emoji-id=\"5296369303661067030\">🔒</tg-emoji> <b>کلید API :</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>اندپوینت آپلود خودکار فایل :</b>\n<code>POST %s/upload</code>\n<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>اندپوینت آپلود از لینک (فیلم/زیرنویس) :</b>\n<code>POST %s/upload-url</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <b>هدر احراز هویت :</b>\n<code>Authorization: Bearer %s</code>",
		apiEndpointTitle:     "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>تنظیمات اندپوینت API</b>",
		apiBaseURLPrompt:     "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>دامنه پایه جدید API را بفرستید (مثلاً <code>https://api.example.com</code>) :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiPrefixPrompt:      "<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>مسیر روت جدید API را بفرستید (مثلاً <code>/api/v1</code> یا <code>/v2/ingest</code>) :</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiEndpointUpdated:   "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>اندپوینت API به‌روزرسانی شد :</b>\n<code>%s</code>",
		apiEndpointReset:     "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>دامنه API به آدرس پیش‌فرض سرور بازگشت.</b>",
		apiEndpointInvalid:   "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>آدرس یا مسیر اندپوینت معتبر نیست.</b>",
		apiStatusActive:      "فعال",
		apiStatusFrozen:      "فریز موقت تا %s",
		apiStatusBanned:      "مسدود (Banned)",
		apiKeyNotFound:       "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>API Key پیدا نشد.</b>",
		apiBannedDone:        "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>کلید API مسدود (Ban) شد و بلافاصله از کار افتاد.</b>",
		apiUnbannedDone:      "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>مسدودیت کلید API برداشته شد.</b>",
		apiFreezeTitle:       "<tg-emoji emoji-id=\"5449449325434266744\">❄️</tg-emoji> <b>فریز موقت API Key</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>مدت زمان منقضی شدن موقت کلید را انتخاب کنید :</b>",
		apiFreezeCustomPrmpt: "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>مدت زمان فریز موقت را بفرستید (مثلاً <code>30m</code>، <code>6h</code>، <code>2d</code>) :</b>",
		apiFrozenDone:        "<tg-emoji emoji-id=\"5449449325434266744\">❄️</tg-emoji> <b>کلید API تا <code>%s</code> فریز شد.</b>",
		apiUnfrozenDone:      "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>فریز موقت کلید API لغو شد و کلید دوباره فعال است.</b>",
		apiLimitsTitle:       "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>تنظیم محدودیت‌های API Key</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>بازه زمانی مورد نظر را برای محدود کردن درخواست (Rebs)، تعداد فایل و حجم فضا انتخاب کنید :</b>",
		apiLimitWinTitle:     "<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>محدودیت‌های %s</b>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>گزینه مورد نظر را برای تغییر انتخاب کنید (مقدار <code>0</code> یعنی نامحدود) :</b>",
		apiLimitValPrompt:    "<tg-emoji emoji-id=\"5395444784611480792\">✏️</tg-emoji> <b>مقدار جدید را بفرستید (مثلاً برای تعداد : <code>1</code> یا <code>100</code> — برای فضا : <code>1GB</code> یا <code>500MB</code> — یا <code>0</code> برای نامحدود) :</b>",
		apiLimitInvalid:      "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>مقدار واردشده معتبر نیست.</b>",
		apiLimitUpdated:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>محدودیت کلید API ذخیره و اعمال شد.</b>",
		apiDelConfirm:        "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>کلید %s و تمام آمار مصرف آن برای همیشه حذف شوند؟</b>",
		apiDeletedDone:       "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>کلید API حذف شد.</b>",

		internalError: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>خطای داخلی سرور رخ داد. لاگ سرویس را بررسی کنید.</b>",
	},
	"en": {
		unauthorized: "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>Access to this bot is restricted to authorized admins.</b>",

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
		btnSetDomain:   "Change Address",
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
		btnRelayUse:    "Set Active",
		btnDiskCache:   "Disk Cache Cap",
		btnRAMCache:    "RAM Hot Cache",
		btnReadahead:   "Read-ahead",
		btnClearCache:  "Clear Cache",
		btnCustomValue: "Custom",
		btnDisable:     "Off (0)",
		btnUnlimited:   "Unlimited (0)",
		btnConfirmYes:  "Yes, Proceed",
		btnConfirmNo:   "No, Go Back",
		btnRevoke:      "Revoke",
		btnRevokeAll:   "Revoke All",
		btnPrevPage:    "Prev",
		btnNextPage:    "Next",

		btnExp1H:     "1 Hour",
		btnExp2H:     "2 Hours",
		btnExpCustom: "Custom",
		btnExpNever:  "No Expiry",

		menuTitle:        "<tg-emoji emoji-id=\"5217822164362739968\">👑</tg-emoji> <b>Space Stream</b> |「 <b>Licensed by </b><a href=\"https://github.com/evixorg\"><b>EVIX</b></a>~<a href=\"https://github.com/Metixpro\"><b>Meti</b></a> 」",
		menuChannelLabel: "Current Channel",
		menuChannelUnset: "Not configured yet",
		menuLinksLabel:   "Active Links",
		menuBotsLabel:    "Stream Bots",
		menuViewersLabel: "Active Viewers",
		menuCacheLabel:   "Disk Cache",
		menuDomainLabel:  "Stream Domain",
		menuHint:         "<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> For instant link creation, forward a video post from your channel or send a <code>t.me/c/...</code> link.",
		helpBody:         "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Space Stream Help</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Send a <code>t.me/c/...</code> link, message ID, or forward a channel post to generate a direct HTTPS link for VLC and MX Player.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Use <code>/bots</code> to hot-add or remove any number of stream bots without restarting.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Use <code>/cache</code> to configure Disk LRU cache, RAM hot cache, and sequential read-ahead live.\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Use <code>/api</code> to create API keys, customize the endpoint, and set daily, weekly, or monthly quotas.\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>Commands:</b>\n<code>/start</code> — Open main menu & view live service overview\n<code>/link</code> — Create a direct stream link (via link, ID, or forward)\n<code>/links</code> — Browse, paginate, and revoke active links\n<code>/bots</code> — Add/remove stream bots, test channel access & concurrency\n<code>/cache</code> — Manage disk cache (L2), RAM cache (L1), read-ahead & clear\n<code>/api</code> — Automation panel, API keys, endpoints, quotas, freeze & ban\n<code>/relays</code> — Manage Iran edge relay fleet, health checks & Round-Robin\n<code>/settings</code> — Configure channel, domain/relay, edge cache, viewer limit, admins & language\n<code>/status</code> — Live traffic, viewers, RAM & disk, bot pool & cache metrics\n<code>/channel</code> — Select or switch the private channel\n<code>/lang</code> — Switch bot interface language (فارسی / English)\n<code>/help</code> — Show this help guide and full command list\n<code>/cancel</code> — Cancel the current step and operation",

		langPrompt:  "<tg-emoji emoji-id=\"5402186569006210455\">💱</tg-emoji> <b>Select the bot interface language:</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		langUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Interface language saved as English.</b>",

		channelPrompt:        "<tg-emoji emoji-id=\"5460795800101594035\">🗣️</tg-emoji> <b>Send a sample message link from your private channel (or forward a post from it) to verify read access.</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Example¹:</b>\n<code>https://t.me/c/1234567890/42</code>\n\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Example²:</b>\n<code>-1001234567890 42</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Stream bots must be channel admins.</b>",
		channelVerifySuccess: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Private channel verified and saved.</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>Channel:</b> %s\n<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>ID:</b> <code>%s</code>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Checked Message:</b> <code>%d</code>\n<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>Ready Bots:</b> %d of %d\n<b>« ════════════════════════ »</b>",
		channelNeedSample:    "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>A sample message ID is also required alongside the channel ID to test read access.</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Example:</b> <code>https://t.me/c/1234567890/42</code> or <code>-1001234567890 42</code>",
		channelErrAccess:     "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>Stream bots cannot access this channel. Make sure they are admins of the private channel.</b>",
		channelErrNoBots:     "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji> <b>No stream bots are currently connected to Telegram. Check service status on the server.</b>",
		channelErrMissingMsg: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Sample message not found or has been deleted in this channel. Send an existing message link.</b>",
		channelErrPublicLink: "<tg-emoji emoji-id=\"5240241223632954241\">🚫</tg-emoji> <b>Public channels are not supported. Only private channel links (<code>t.me/c/...</code>) are valid.</b>",
		channelErrInvalid:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Could not recognize input. Send <code>https://t.me/c/1234567890/42</code> or <code>-1001234567890 42</code>.</b>",

		linkPromptNoChannel:    "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>No private channel is configured yet. Connect one via Settings or <code>/channel</code> first.</b>",
		linkPrompt:             "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Send a message link (</b><code>https://t.me/c/...</code><b>), message ID, or forward the video post from your channel:</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		linkErrOutsideChannel:  "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>This message is outside the configured private channel.</b>\n<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>Current Channel:</b> <code>%s</code>",
		linkErrNotFound:        "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Message not found or has been deleted from the channel.</b>",
		linkErrNotVideo:        "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>This message does not contain a video file. Only videos (including MKV and MP4 sent as Documents) are supported.</b>",
		linkErrAccess:          "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>Stream bots cannot access the private channel. Check admin permissions.</b>",
		linkErrNoBots:          "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji> <b>No stream bots are currently connected.</b>",
		linkErrTelegram:        "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>Telegram request failed. Please try again in a moment.</b>",
		linkErrPublicLink:      "<tg-emoji emoji-id=\"5240241223632954241\">🚫</tg-emoji> <b>Public channel links cannot be used. Send a private <code>t.me/c/...</code> link or message ID.</b>",
		linkErrInvalidInput:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Could not recognize input. Send a <code>https://t.me/c/...</code> link, numeric message ID, or forward a channel post.</b>",
		linkVerifiedTitle:      "<tg-emoji emoji-id=\"5325547803936572038\">✨</tg-emoji> <b>File is ready</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Name:</b> <code>%s</code>\n<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>Size:</b> %s\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>Format:</b> <code>%s</code>\n<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>Message:</b> <code>%d</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>How long should this link stay valid?</b>",
		customDurationPrompt:   "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>Send a custom validity duration (5 seconds to 365 days):</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Examples:</b>\n<code>30s</code> • <code>15m</code> • <code>3h</code> • <code>1h30m</code> • <code>2d</code>",
		customDurationInvalid:  "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid duration format. Include a time unit such as <code>15m</code>, <code>3h</code>, <code>1h30m</code>, or <code>2d</code>.</b>",
		customDurationTooShort: "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Minimum allowed duration is 5 seconds.</b>",
		customDurationTooLong:  "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Maximum allowed duration is 365 days. Choose “No Expiry” for a permanent link.</b>",
		pendingExpired:         "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>This selection has expired. Send the link or message ID again.</b>",
		cancelled:              "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Cancelled.</b>",
		linkIssuedTitle:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Stream link ready</b>",
		linkSecurityNotice:     "<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <i>Anyone with this link can stream this file until it expires or is revoked.</i>",
		linkExpiryLabel:        "Validity",
		linkExpiresAtLabel:     "Expires (UTC)",
		linkRemainingLabel:     "Remaining",
		linkNoExpiry:           "No expiry",
		expType1H:              "1 Hour",
		expType2H:              "2 Hours",
		expTypeCustom:          "Custom",
		expTypeNever:           "No expiry",

		activeLinksEmpty:     "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>There are no active links right now.</b>",
		activeLinksHeader:    "<tg-emoji emoji-id=\"5224450179368767019\">🌎</tg-emoji> <b>Active Links</b> | %d total — Page %d of %d",
		linkRevokedDone:      "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>Link revoked. Playback is blocked immediately.</b>",
		linkAlreadyRevoked:   "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>This link was already revoked or does not exist.</b>",
		revokeAllConfirmText: "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>Revoke all %d active links?</b> <i>(New playback requests will be rejected immediately.)</i>",
		revokeAllDone:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Revoked %d active links.</b>",

		settingsTitle:       "<tg-emoji emoji-id=\"5447410659077661506\">🌐</tg-emoji> <b>Settings & Network</b>",
		settingsLangLabel:   "Language",
		settingsAdminsLabel: "Authorized Admins",
		settingsEdgeLabel:   "Edge / CDN Cache",
		settingsLimitLabel:  "Max Concurrent Viewers",
		settingsCustomTag:   "Custom / Relay",
		settingsDefaultTag:  "Server Default",
		settingsOffLabel:    "Off",
		settingsUnlimLabel:  "Unlimited",

		domainTitle:       "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>Stream Domain & Base URL</b>",
		domainActiveLabel: "Active Base URL",
		domainDefLabel:    "Server Default",
		domainHint:        "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>If you have an Iran relay server, set its HTTPS URL here so newly issued links use that domain immediately (no restart needed).</b>",
		domainPrompt:      "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Send the full base URL (e.g.</b> <code>https://dl.example.ir</code> <b>or</b> <code>https://example.ir/space</code><b>):</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		domainUpdated:     "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Stream domain updated:</b>\n<code>%s</code>",
		domainResetDone:   "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Stream domain reset to server default.</b>",
		domainInvalid:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid URL. Must start with <code>http://</code> or <code>https://</code>.</b>",

		edgeTitle:    "<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <b>Edge / CDN Cache</b>",
		edgeHint:     "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>When enabled, responses send</b> <code>Cache-Control: public</code> <b>clamped to link expiry so an Iran edge proxy (Nginx slice / CDN) can cache chunks for thousands of viewers.</b>",
		edgeUpdated:  "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Edge cache saved as %s.</b>",
		limitTitle:   "<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>Max Concurrent Viewers</b>",
		limitHint:    "<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Cap simultaneous HTTP streams to protect server bandwidth and RAM. Excess requests receive</b> <code>503 Retry-After</code><b>.</b>",
		limitPrompt:  "<tg-emoji emoji-id=\"5456140674028019486\">⚡️</tg-emoji> <b>Send max concurrent viewer count (or</b> <code>0</code> = <b>Unlimited):</b>",
		limitInvalid: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid number. Send a non-negative integer.</b>",
		limitUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Max concurrent viewers saved as %s.</b>",

		adminsTitle:        "<tg-emoji emoji-id=\"5431609822288033666\">🤫</tg-emoji> <b>Authorized Admins</b>",
		adminsPrimaryTag:   "Primary (Server Config)",
		adminsExtraEmpty:   "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <i>No additional admins added yet.</i>",
		adminsPrompt:       "<tg-emoji emoji-id=\"5427168083074628963\">💎</tg-emoji> <b>Send the numeric Telegram user ID to authorize (digits only):</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		adminsInvalidID:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>User ID must be a positive number (e.g. <code>123456789</code>).</b>",
		adminsAdded:        "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>User <code>%d</code> added to authorized admins.</b>",
		adminsAlreadyAdded: "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>User <code>%d</code> is already in the admin list.</b>",
		adminsRemoved:      "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>Removed access for user <code>%d</code>.</b>",
		adminsNotFound:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>User ID not found in additional admins.</b>",
		adminsCannotDelOwn: "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>Primary admins are loaded from server config and cannot be removed here.</b>",

		botsTitle:          "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>Stream Bots Pool</b>",
		botsConfigTag:      "Config",
		botsDynamicTag:     "Added",
		botsConcLabel:      "Concurrency per Bot",
		botsPrompt:         "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>Send one or more bot tokens (comma or newline separated):</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <i>Your message will be deleted immediately so tokens never remain in chat history.</i>",
		botsParseInvalid:   "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid bot token format. Send valid tokens from @BotFather (e.g. <code>123456:ABC...</code>).</b>",
		botsAddedItem:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> Bot <code>%s</code> connected and saved.",
		botsDuplicateItem:  "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> Bot <code>#%d</code> is already in the pool.",
		botsFailedItem:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> Failed to connect bot <code>#%d</code>: %s",
		botsNeedChannelTip: "<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Reminder:</b> Make sure new bots are added as <b>Admins</b> in your private channel so they can read files.",
		botsCheckTitle:     "<tg-emoji emoji-id=\"5444856076954520455\">🧾</tg-emoji> <b>Channel Access Check</b>",
		botsCheckNoChan:    "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>No private channel is configured yet. Connect a channel in Settings first.</b>",
		botsCheckOK:        "Accessible",
		botsCheckDenied:    "Not Channel Admin",
		botsCheckOffline:   "Offline",
		botsConcTitle:      "<tg-emoji emoji-id=\"5224607267797606837\">☄️</tg-emoji> <b>Per-Bot Concurrency</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>Higher values fetch more parallel MTProto blocks per bot (Default: 2).</b>",
		botsConcUpdated:    "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Per-bot concurrency saved as %d.</b>",
		botsDelTitle:       "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>Remove Stream Bot</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>Only dynamically added bots can be removed here:</b>",
		botsDelEmpty:       "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>No dynamically added bots exist to remove.</b>",
		botsDelConfirm:     "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>Disconnect and remove bot <code>%s</code> from the pool?</b>",
		botsDeleted:        "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>Stream bot <code>#%d</code> removed.</b>",
		botsProtected:      "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>Primary stream bots from server config cannot be removed here.</b>",
		botsNotFound:       "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Stream bot not found in pool.</b>",

		cacheTitle:            "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>Cache & Memory Manager</b>",
		cacheDiskLabel:        "Disk Cache (L2 LRU)",
		cacheRAMLabel:         "Hot RAM Cache (L1 RAM)",
		cacheReadaheadLabel:   "Sequential Read-ahead",
		cacheFreeSpaceLabel:   "Partition Free Space",
		cacheHitRateLabel:     "Cache Hit Ratio",
		cacheEvictionsLabel:   "Auto Evictions (LRU)",
		cacheDiskTitle:        "<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>Disk Cache Cap (L2)</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>1 MiB video blocks are stored on disk and the oldest blocks are evicted automatically when full.</b>",
		cacheRAMTitle:         "<tg-emoji emoji-id=\"5431609822288033666\">🤫</tg-emoji> <b>RAM Hot Cache (L1 RAM)</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Hot blocks are shared in RAM across all concurrent viewers with zero disk reads.</b>",
		cacheReadaheadTitle:   "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>Sequential Read-ahead</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> <b>Number of 1 MiB blocks prefetched ahead during steady sequential playback.</b>",
		cacheDiskPrompt:       "<tg-emoji emoji-id=\"5462956611033117422\">📀</tg-emoji> <b>Send new disk cache size, e.g. <code>5GB</code> or <code>512MB</code> (or <code>0</code> to disable):</b>",
		cacheRAMPrompt:        "<tg-emoji emoji-id=\"5803401351278892713\">💻</tg-emoji> <b>Send new RAM cache size (max 4 GiB), e.g. <code>256MB</code> or <code>1GB</code> (or <code>0</code> to disable):</b>",
		cacheSizeInvalid:      "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid size format. Send e.g. <code>512MB</code>, <code>10GB</code>, or <code>0</code>.</b>",
		cacheDiskTooBig:       "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Not enough free disk space. Max safe limit leaving partition headroom: %s</b>",
		cacheRAMTooBig:        "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Maximum allowed RAM cache is 4.00 GiB.</b>",
		cacheDiskUpdated:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Disk cache cap set and saved to %s.</b>",
		cacheRAMUpdated:       "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>RAM cache cap set and saved to %s.</b>",
		cacheReadaheadUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Read-ahead set and saved to %d blocks.</b>",

		statusTitle:       "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>Live Service Status</b>",
		statusUptimeLabel: "Uptime",
		statusStreamHdr:   "<tg-emoji emoji-id=\"5264919878082509254\">▶️</tg-emoji> <b>Live Streaming</b>",
		statusProcRAMHdr:  "<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>Memory & Disk</b>",
		statusBotsHeader:  "<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>Stream Bots</b>",
		statusBotReady:    "Ready",
		statusBotOffline:  "Offline",
		statusCacheHeader: "<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>Cache Status</b>",
		statusCacheOff:    "Disabled",
		statusLinksHeader: "<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>Link Stats</b>",
		cacheClearConfirm: "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>Clear all cached video blocks from disk and RAM?</b> <i>(Active links stay working.)</i>",
		cacheCleared:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Disk and RAM caches cleared.</b>",

		relaysTitle:       "<tg-emoji emoji-id=\"5195033767969839232\">🚀</tg-emoji> <b>Iran Edge Relays Fleet</b>",
		relaysModeLabel:   "Link Distribution",
		relaysModeSingle:  "Single (Active Domain)",
		relaysModeRR:      "Round-Robin across Enabled Relays",
		relaysEmpty:       "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>No relays registered yet. Tap “Add Relay” to add an Iran edge relay URL.</b>",
		relaysPrompt:      "<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>Send relay URL or name + URL:</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Example¹:\n<code>https://ir1.example.ir</code>\n<tg-emoji emoji-id=\"5422439311196834318\">💡</tg-emoji> Example²:\n<code>Tehran-1 https://ir1.example.ir</code>\n<b>« ════════════════════════ »</b>",
		relaysInvalid:     "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid relay URL. Must start with <code>http://</code> or <code>https://</code>.</b>",
		relaysAdded:       "<tg-emoji emoji-id=\"5397916757333654639\">➕</tg-emoji> Relay <b>%s</b> saved.\n\n<code>%s</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231012545799666522\">🔍</tg-emoji> <b>Live Probe:</b> %s",
		relaysDuplicate:   "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>Relay URL is already registered:</b>\n\n<code>%s</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231012545799666522\">🔍</tg-emoji> <b>Live Probe:</b> %s",
		relaysCheckTitle:  "<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>Fleet Health Check</b>",
		relaysOriginTag:   "Origin Server",
		relaysOnline:      "online (%d ms)",
		relaysOffline:     "offline (%s)",
		relaysRemoved:     "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>Relay removed.</b>",
		relaysNotFound:    "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Relay not found.</b>",
		relaysUseDone:     "Active stream domain set to %s.",
		relaysEnabledTag:  "Enabled",
		relaysDisabledTag: "Disabled",
		relaysModeUpdated: "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>Link distribution set to %s.</b>",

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
		btnWinDaily:      "Daily",
		btnWinWeekly:     "Weekly",
		btnWinMonthly:    "Monthly",
		btnMetricReqs:    "Requests (Reqs)",
		btnMetricFiles:   "File Count",
		btnMetricSpace:   "Storage Space (GB/MB)",

		apiTitle:             "<tg-emoji emoji-id=\"5361741454685256344\">🎮</tg-emoji> <b>API & Automation Manager</b>",
		apiEndpointLabel:     "Active API Endpoint",
		apiPrefixLabel:       "API Route Path",
		apiKeysCountLabel:    "API Keys",
		apiTotalUsageLabel:   "Total Usage",
		apiEmpty:             "<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>No API keys created yet. Tap “Create API Key” to generate your first key.</b>",
		apiCreatePrompt:      "<tg-emoji emoji-id=\"5397916757333654639\">➕</tg-emoji> <b>Send a label/name for this API Key (e.g. <code>AutoUploader</code> or <code>SitePanel</code>):</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiCreatedSuccess:    "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>New API Key Created</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>Name:</b> %s\n<tg-emoji emoji-id=\"5296369303661067030\">🔒</tg-emoji> <b>API Key:</b>\n<code>%s</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>Direct File Upload Endpoint:</b>\n<code>POST %s/upload</code>\n<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>URL Auto-Ingest Endpoint (Movie/Sub):</b>\n<code>POST %s/upload-url</code>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <b>Auth Header:</b>\n<code>Authorization: Bearer %s</code>",
		apiEndpointTitle:     "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>API Endpoint Configuration</b>",
		apiBaseURLPrompt:     "<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>Send the new API base domain (e.g. <code>https://api.example.com</code>):</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiPrefixPrompt:      "<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>Send the new API route path (e.g. <code>/api/v1</code> or <code>/v2/ingest</code>):</b> <tg-emoji emoji-id=\"5406745015365943482\">⬇️</tg-emoji>",
		apiEndpointUpdated:   "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>API endpoint updated:</b>\n<code>%s</code>",
		apiEndpointReset:     "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>API base URL reset to server default.</b>",
		apiEndpointInvalid:   "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid API URL or route path.</b>",
		apiStatusActive:      "Active",
		apiStatusFrozen:      "Frozen until %s",
		apiStatusBanned:      "Banned",
		apiKeyNotFound:       "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>API key not found.</b>",
		apiBannedDone:        "<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>API key permanently banned and disabled.</b>",
		apiUnbannedDone:      "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>API key unbanned.</b>",
		apiFreezeTitle:       "<tg-emoji emoji-id=\"5449449325434266744\">❄️</tg-emoji> <b>Temporary API Key Freeze</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>Select how long to temporarily pause this API key:</b>",
		apiFreezeCustomPrmpt: "<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>Send custom freeze duration (e.g. <code>30m</code>, <code>6h</code>, <code>2d</code>):</b>",
		apiFrozenDone:        "<tg-emoji emoji-id=\"5449449325434266744\">❄️</tg-emoji> <b>API key frozen until <code>%s</code>.</b>",
		apiUnfrozenDone:      "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>Temporary freeze cleared; API key is active again.</b>",
		apiLimitsTitle:       "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji> <b>API Key Limits & Quotas</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>Choose a time window to configure caps for Requests, File Count, and Storage Space:</b>",
		apiLimitWinTitle:     "<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>%s Limits</b>\n<b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>Select a metric to update (<code>0</code> = Unlimited):</b>",
		apiLimitValPrompt:    "<tg-emoji emoji-id=\"5395444784611480792\">✏️</tg-emoji> <b>Send the new limit value (counts: <code>1</code> or <code>100</code> — space: <code>1GB</code> or <code>500MB</code> — or <code>0</code> for unlimited):</b>",
		apiLimitInvalid:      "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Invalid limit value.</b>",
		apiLimitUpdated:      "<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>API key quota saved and active.</b>",
		apiDelConfirm:        "<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>Permanently delete API key <code>%s</code> and all its usage stats?</b>",
		apiDeletedDone:       "<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>API key deleted.</b>",

		internalError: "<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>Internal server error occurred. Check service logs.</b>",
	},
}

type uiFmt struct {
	sep               string
	menuSep           string
	menuViewersSep    string
	colon             string
	linkItemPrefix    string
	linkItemSuffix    string
	linkItemColon     string
	linkLabel         string
	botPoolLineFmt    string
	statusBotLineFmt  string
	cacheHitsFmt      string
	blocksFmt         string
	edgeStatusFmt     string
	limitStatusPrefix string
	relayStatusWord   string
	statusViewersFmt  string
	statusSpeedLbl    string
	statusServedLbl   string
	statusRejectedLbl string
	statusTgErrorsLbl string
	statusDiskFreeFmt string
	statusDiskLineFmt string
	statusRAMLineFmt  string
	statusHitRateLbl  string
	statusActiveLbl   string
	statusExpiredLbl  string
	statusRevokedLbl  string
	statusTotalLbl    string
	apiRevealTitle    string
	apiTotalLbl       string
	apiActiveLbl      string
	apiFrozenLbl      string
	apiBannedLbl      string
	apiUsageFmt       string
	apiRowStatusLbl   string
	apiRowTodayFmt    string
	apiDetailTitleFmt string
	apiQuotasHdr      string
	apiDailyLbl       string
	apiWeeklyLbl      string
	apiMonthlyLbl     string
	apiQuotaLineFmt   string
	apiAllTimeFmt     string
}

var catalogFmt = map[string]uiFmt{
	"fa": {
		sep:               "‏ <b>« ════════════════════════ »</b>",
		menuSep:           "‏<b> 《 ═══════════════════════ 》</b>",
		menuViewersSep:    "‏<b> 《 ═══════════════════════</b> <b>》</b>",
		colon:             " :",
		linkItemPrefix:    "‏ <tg-emoji emoji-id=\"5271837459783638319\">↔️</tg-emoji> ⌝",
		linkItemSuffix:    "⌞",
		linkItemColon:     " :",
		linkLabel:         "لینک",
		botPoolLineFmt:    "%s <code>%s</code> (%s) — <b>%s</b> | فعال : %d | خواندن : %d (%s) | Flood : %d",
		statusBotLineFmt:  "%s <code>%s</code> — %s | خواندن : %d (%s) | Flood : %d",
		cacheHitsFmt:      "<b> (رم :</b> %d، <b>دیسک :</b> %d، <b>خواندن از تلگرام :</b> %d)",
		blocksFmt:         "%d بلوک",
		edgeStatusFmt:     "وضعیت %s",
		limitStatusPrefix: "‏\n",
		relayStatusWord:   "وضعیت",
		statusViewersFmt:  "<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>بیننده‌ها : </b>%d فعال (<b>اوج</b> %d، سقف %s)",
		statusSpeedLbl:    "سرعت خروجی",
		statusServedLbl:   "ارسال‌شده",
		statusRejectedLbl: "<b>ردشده</b> (<code>503</code>) <b>: </b>",
		statusTgErrorsLbl: "خطای تلگرام",
		statusDiskFreeFmt: "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>فضای آزاد دیسک :</b> %s <b>از</b> %s",
		statusDiskLineFmt: "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>دیسک : </b>%s / %s (%d بلوک) %s",
		statusRAMLineFmt:  "<tg-emoji emoji-id=\"5323442290708985472\">©</tg-emoji> <b>رم :</b> %s / %s (%d بلوک)",
		statusHitRateLbl:  "نرخ اصابت",
		statusActiveLbl:   "فعال",
		statusExpiredLbl:  "منقضی",
		statusRevokedLbl:  "لغوشده",
		statusTotalLbl:    "کل",
		apiRevealTitle:    "کلید کامل API",
		apiTotalLbl:       "کل",
		apiActiveLbl:      "فعال",
		apiFrozenLbl:      "فریز",
		apiBannedLbl:      "مسدود",
		apiUsageFmt:       "%d درخواست (Rebs) • %d فایل • %s",
		apiRowStatusLbl:   "وضعیت",
		apiRowTodayFmt:    "<b>امروز :</b> %d درخواست، %d فایل، %s | <b>کل :</b> %d درخواست، %s",
		apiDetailTitleFmt: "کلید API : %s",
		apiQuotasHdr:      "مصرف و محدودیت‌ها (مصرف‌شده / سقف مجاز)",
		apiDailyLbl:       "روزانه",
		apiWeeklyLbl:      "هفتگی",
		apiMonthlyLbl:     "ماهانه",
		apiQuotaLineFmt:   "درخواست %s | فایل %s | فضا %s",
		apiAllTimeFmt:     "<b>کل مصرف :</b> %d درخواست | %d فایل | %s",
	},
	"en": {
		sep:               "<b>« ════════════════════════ »</b>",
		menuSep:           "<b>《 ═══════════════════════ 》</b>",
		menuViewersSep:    "<b>《 ═══════════════════════ 》</b>",
		colon:             ":",
		linkItemPrefix:    "<tg-emoji emoji-id=\"5271837459783638319\">↔️</tg-emoji> ⌜",
		linkItemSuffix:    "⌟",
		linkItemColon:     ":",
		linkLabel:         "Link",
		botPoolLineFmt:    "%s <code>%s</code> (%s) — <b>%s</b> | Active: %d | Reads: %d (%s) | Floods: %d",
		statusBotLineFmt:  "%s <code>%s</code> — %s | Reads: %d (%s) | Floods: %d",
		cacheHitsFmt:      "<b>(RAM:</b> %d, <b>Disk:</b> %d, <b>Telegram Reads:</b> %d)",
		blocksFmt:         "%d blocks",
		edgeStatusFmt:     "%s Status",
		limitStatusPrefix: "",
		relayStatusWord:   "Status",
		statusViewersFmt:  "<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>Viewers:</b> %d active (peak %d, cap %s)",
		statusSpeedLbl:    "Output Speed",
		statusServedLbl:   "Served",
		statusRejectedLbl: "<b>Rejected</b> (<code>503</code>)<b>:</b> ",
		statusTgErrorsLbl: "Telegram Errors",
		statusDiskFreeFmt: "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>Disk Free:</b> %s <b>of</b> %s",
		statusDiskLineFmt: "<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>Disk:</b> %s / %s (%d blocks) %s",
		statusRAMLineFmt:  "<tg-emoji emoji-id=\"5323442290708985472\">©</tg-emoji> <b>RAM:</b> %s / %s (%d blocks)",
		statusHitRateLbl:  "Hit Ratio",
		statusActiveLbl:   "Active",
		statusExpiredLbl:  "Expired",
		statusRevokedLbl:  "Revoked",
		statusTotalLbl:    "Total",
		apiRevealTitle:    "Full API Key",
		apiTotalLbl:       "Total",
		apiActiveLbl:      "Active",
		apiFrozenLbl:      "Frozen",
		apiBannedLbl:      "Banned",
		apiUsageFmt:       "%d requests • %d files • %s",
		apiRowStatusLbl:   "Status",
		apiRowTodayFmt:    "<b>Today:</b> %d reqs, %d files, %s | <b>Total:</b> %d reqs, %s",
		apiDetailTitleFmt: "API Key: %s",
		apiQuotasHdr:      "Usage & Quotas (Used / Limit)",
		apiDailyLbl:       "Daily",
		apiWeeklyLbl:      "Weekly",
		apiMonthlyLbl:     "Monthly",
		apiQuotaLineFmt:   "Reqs %s | Files %s | Space %s",
		apiAllTimeFmt:     "<b>All-Time Usage:</b> %d reqs | %d files | %s",
	},
}

func getFmt(lang string) uiFmt {
	if f, ok := catalogFmt[lang]; ok {
		return f
	}
	return catalogFmt["fa"]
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
	f := getFmt(lang)
	streamURL := l.StreamURL(publicBaseURL)
	var b strings.Builder
	b.WriteString(t.linkIssuedTitle + "\n" + f.sep + "\n")
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>%s</b> (%s)\n", html.EscapeString(l.FileName), formatBytes(l.FileSize)))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <code>#%d</code> • <code>%s</code>\n", l.MessageID, html.EscapeString(l.MIME)))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>%s%s</b> %s\n", t.linkExpiryLabel, f.colon, html.EscapeString(formatExpiryType(t, l.ExpiryType))))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>%s%s</b> <code>%s</code>\n%s\n", t.linkExpiresAtLabel, f.colon, html.EscapeString(formatExpiresAt(t, l)), f.sep))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5264919878082509254\">▶️</tg-emoji> <b>VLC / MX Player%s</b>\n<code>%s</code>\n%s\n", f.colon, html.EscapeString(streamURL), f.sep))
	b.WriteString(t.linkSecurityNotice)
	return b.String()
}
