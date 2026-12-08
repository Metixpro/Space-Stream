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

		menuTitle:        "<b>Space Stream</b>",
		menuChannelLabel: "Channel",
		menuChannelUnset: "Not set",
		menuLinksLabel:   "Active links",
		menuBotsLabel:    "Stream bots",
		menuViewersLabel: "Active viewers",
		menuCacheLabel:   "Disk cache",
		menuDomainLabel:  "Stream base",
		menuHint:         "Send a <code>t.me/c/...</code> link, a message ID, or forward a channel video post here.",
		helpBody:         "<b>Space Stream Help</b>\n\n• Send a <code>t.me/c/...</code> link, message ID, or forward a channel post to generate a direct HTTPS URL for VLC and MX Player.\n• Use <code>/bots</code> to hot-add or remove stream bots without restarting.\n• Use <code>/cache</code> to resize Disk LRU and L1 RAM caches or adjust read-ahead live.\n• Use <code>/api</code> to create API keys, configure endpoints, and set daily/weekly/monthly quotas.\n\n<b>Commands:</b>\n<code>/start</code> — Open main menu & overview\n<code>/link</code> — Create stream link\n<code>/links</code> — Manage & revoke active links\n<code>/bots</code> — Manage stream bot pool & concurrency\n<code>/cache</code> — Resize disk cache, RAM cache & read-ahead\n<code>/api</code> — API keys, endpoints, quotas, freeze & ban controls\n<code>/relays</code> — Iran edge relays fleet, health checks & Round-Robin\n<code>/settings</code> — Channel, relay domain, edge cache, viewer limit, admins\n<code>/status</code> — Live bandwidth, viewers, bots, and cache metrics\n<code>/channel</code> — Set or switch private channel\n<code>/lang</code> — Switch bot interface language (FA/EN)\n<code>/help</code> — Show this help message\n<code>/cancel</code> — Cancel current step",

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
		domainPrompt:      "Send the new base URL (e.g. <code>https://dl.example.ir</code> or <code>https://example.ir/space</code>):",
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
	if lang == "en" {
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
	b.WriteString(t.linkIssuedTitle + "\n‏ <b>« ════════════════════════ »</b>\n")
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>%s</b> (%s)\n", html.EscapeString(l.FileName), formatBytes(l.FileSize)))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <code>#%d</code> • <code>%s</code>\n", l.MessageID, html.EscapeString(l.MIME)))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5386367538735104399\">⌛</tg-emoji> <b>%s :</b> %s\n", t.linkExpiryLabel, html.EscapeString(formatExpiryType(t, l.ExpiryType))))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>%s :</b> <code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n", t.linkExpiresAtLabel, html.EscapeString(formatExpiresAt(t, l))))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5264919878082509254\">▶️</tg-emoji> <b>VLC / MX Player :</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n", html.EscapeString(streamURL)))
	b.WriteString(t.linkSecurityNotice)
	return b.String()
}
