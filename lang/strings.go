package lang

type Strings struct {
	Pong        string
	PongLatency string

	MetaUsage string

	GroupOnly string
	SudoOnly  string

	SetPrefixUsage   string
	SetPrefixUpdated string
	SaveFailed       string

	SetSudoUsage  string
	DelSudoUsage  string
	SudoAdded     string
	SudoRemoved   string
	SudoNotFound  string
	SudoList      string
	SudoListEmpty string
	UnknownAction string

	SetModeUsage   string
	ModePublicSet  string
	ModePrivateSet string

	EnableCmdUsage  string
	DisableCmdUsage string
	CmdEnabled      string
	CmdDisabledOK   string
	CmdIsDisabled   string
	CmdNotFound     string

	BanUsage      string
	DelBanUsage   string
	UserBanned    string
	UserUnbanned  string
	UserNotBanned string
	BanList       string
	BanListEmpty  string

	GCDisabledSet     string
	GCEnabledSet      string
	GCAlreadyDisabled string
	GCAlreadyEnabled  string

	LangCurrent string
	LangSet     string
	LangUnknown string
	LangUsage   string

	MenuGreeting string

	UserNotFound    string
	GroupInfoFailed string
	UserResolveFail string
	BotNotAdmin     string
	SenderNotAdmin  string

	PromoteUsage        string
	PromoteAlreadyAdmin string
	PromoteOK           string
	DemoteUsage         string
	DemoteNotAdmin      string
	DemoteSuperAdmin    string
	DemoteOK            string

	KickUsage      string
	KickSuperAdmin string
	KickOK         string
	KickAllStart   string
	KickAllDone    string

	MuteUsage      string
	MuteAlready    string
	MuteOK         string
	UnmuteUsage    string
	UnmuteNotMuted string
	UnmuteOK       string

	MessagesEmpty  string
	MessagesHeader string
	ActiveHeader   string
	ActiveEmpty    string
	InactiveHeader string
	InactiveEmpty  string

	WarnUsage   string
	WarnText    string
	WarnKicked  string
	WarnBlocked string

	AntilinkUsage      string
	AntilinkStatus     string
	AntilinkOff        string
	AntilinkOn         string
	AntilinkSetUsage   string
	AntilinkUnknownAct string
	AntilinkNotify     string
	AntilinkSet        string

	AntiwordUsage       string
	AntiwordEmpty       string
	AntiwordList        string
	AntiwordAddUsage    string
	AntiwordAdded       string
	AntiwordRemoveUsage string
	AntiwordRemoved     string

	AFKEnabled    string
	AFKOff        string
	AFKNotActive  string
	AFKSetUsage   string
	AFKDefaultMsg string
	AFKAutoReply  string

	AntispamUsage   string
	AntispamStatus  string
	AntispamOn      string
	AntispamOff     string
	AntispamAllowed string
	AntispamWarn    string

	ShhUsage    string
	ShhAlready  string
	ShhOK       string
	ShhOffUsage string
	ShhNotShhed string
	ShhOffOK    string

	BlockUsage   string
	BlockOK      string
	UnblockUsage string
	UnblockOK    string

	NewGCUsage        string
	NewGCNameTooLong  string
	NewGCCreating     string
	NewGCSettingDesc  string
	NewGCFetchingIcon string
	NewGCFetchingLink string
	NewGCFailed       string
	NewGCDone         string
	NewGCDefaultDesc  string

	FilterNone     string
	FilterList     string
	FilterSetUsage string
	FilterSet      string
	FilterDelUsage string
	FilterDeleted  string
	FilterNotFound string

	AntistatusOn     string
	AntistatusOff    string
	AntistatusNotify string

	AddUsage                  string
	AddWarn                   string
	AddFailed                 string
	AddOK                     string
	RevokeOK                  string
	GinfoUsage                string
	GinfoInvalidLink          string
	GinfoDetails              string
	CommonUsage               string
	CommonNone                string
	CommonKickOK              string
	TagUsage                  string
	GppNoReply                string
	GppUpdated                string
	GppFailed                 string
	ResetUsage                string
	ResetAll                  string
	ResetOne                  string
	AntieditUsage             string
	AntieditInvalidJID        string
	AntieditDestJID           string
	AntieditDestSudo          string
	AntieditDestChat          string
	AntieditScopePM           string
	AntieditScopeGM           string
	AntieditScopeNoPM         string
	AntieditScopeNoGM         string
	AntieditDisabled          string
	AntieditEdited            string
	AntifakeExample           string
	AntifakeStatus            string
	AntifakeNot               string
	AntifakeWhitelistMode     string
	AntifakeBlacklistMode     string
	AntifakeAllowPrompt       string
	AntifakeDisallowPrompt    string
	AntifakeConflictWhitelist string
	AntifakeConflictBlacklist string
	AntifakeWhitelistOK       string
	AntifakeBlacklistOK       string
	AntifakeRemovePrompt      string
	AntifakeRemoved           string
	AntifakeCleared           string
	AntigmUsage               string
	AntigmAction              string
	AntigmEnabled             string
	AntigmDisabled            string
	AntigmFilter              string
	AntigmIgnorePrompt        string
	AntigmWarnReason          string
	AntigmKicked              string

	AntcallAlreadyOn  string
	AntcallOn         string
	AntcallAlreadyOff string
	AntcallOff        string
	AntcallStatus     string

	OnlineAlready  string
	OnlineOn       string
	OfflineAlready string
	OnlineOff      string
	OnlineStatus   string

	StatusEnabled    string
	StatusSkip       string
	StatusOnly       string
	StatusDisabled   string
	StatusNoDL       string
	StatusReset      string
	StatusFwdTo      string
	StatusAlreadyOn  string
	StatusOn         string
	StatusAlreadyOff string
	StatusOff        string
	StatusInfo       string

	ReadAlreadyOn  string
	ReadOn         string
	ReadAlreadyOff string
	ReadOff        string
	ReadStatus     string

	AntiDelAlreadyOn string
	AntiDelOn        string
	AntiDelOff       string
	AntiDelStatus    string

	StickerNoReply string
	StickerFailed  string

	SetVarUsage   string
	SetVarInvalid string
	SetVarOK      string
	GetVarFailed  string
	DelVarUsage   string
	DelVarOK      string

	VVUsage       string
	VVFailed      string
	VVUnsupported string

	WhoisNotFound string
	WhoisFailed   string
	WhoisCaption  string

	InviteLink   string
	InviteFailed string

	MediaNotFound string
	DlUsage       string
	DlFailed      string
	DlNoFile      string
	IgUsage       string

	DelUsage string

	PinOK       string
	PinFailed   string
	UnpinOK     string
	UnpinFailed string

	MsgPinOK       string
	MsgPinFailed   string
	MsgUnpinOK     string
	MsgUnpinFailed string

	ArchiveOK       string
	ArchiveFailed   string
	UnarchiveOK     string
	UnarchiveFailed string

	StarUsage    string
	StarOK       string
	StarFailed   string
	UnstarUsage  string
	UnstarOK     string
	UnstarFailed string

	LeaveOK string

	ClearOK     string
	ClearFailed string

	ReportUsage    string
	ReportDone     string
	ReportDoneNoID string
	ReportFailed   string

	MediaNoReply    string
	MediaProcessing string
	MediaFailed     string
	TrimUsage       string

	PluginRemoveUsage string
	PluginNotFound    string
	PluginRemoveFail  string
	PluginRemoved     string
	PluginManager     string
	PluginFetching    string
	PluginFetchFail   string
	PluginURLFail     string
	PluginRejected    string
	PluginSaveFail    string
	PluginSaved       string
	PluginBuildFail   string
	PluginBinaryFail  string
	PluginDone        string
	PluginDirFail     string
	PluginNone        string
	PluginList        string

	ChCreateUsage          string
	ChCreating             string
	ChCreateOK             string
	ChCreateFailed         string
	AntiModOn              string
	AntiModOff             string
	AntiModStatus          string
	AntiModDemote          string
	AntiModPromote         string
	PdmOn                  string
	PdmOff                 string
	PdmStatus              string
	CaptionUsage           string
	CaptionUnsupported     string
	ForwardUsage           string
	ForwardNoTarget        string
	ForwardDone            string
	ForwardFailed          string
	CompressUsage          string
	CompressReplyVideo     string
	CompressDownloadFailed string
	CompressProgress       string
	CompressFailed         string
	CompressTempFailed     string
	CompressTempWriteFail  string
	CompressOpenFailed     string
	CompressUploadFailed   string
	DlDownloading          string
	DlTempDirFailed        string
	DlStatFailed           string
	DlOpenFailed           string
	DlDocUploadFailed      string
	DlAudioUploadFailed    string
	DlVideoUploadFailed    string
	GreetEnabled           string
	GreetDisabled          string
	GreetStatus            string
	GreetSetUsage          string
	GreetSetOK             string
	GreetUsage             string
	AntipornWarnText       string
	AntipornOn             string
	AntipornOff            string
	AntipornStatus         string
	AntipornNoCreds        string
	UploadUsage            string
	UploadFetchFailed      string
	UploadHTTPFailed       string
	UploadReadFailed       string
	UploadFailed           string
	TgUsage                string
	TgStopMsg              string
	TgNoToken              string
	TgNoPackName           string
	TgFetchFailed          string
	TgReadFailed           string
	TgInvalidPack          string
	TgEmptyPack            string
	TgFoundSending         string
	TgResultLine           string
	TgSkippedLine          string
	TgStoppedLine          string
	JoinUsage              string
	JoinNoCode             string
	JoinFailed             string
	JoinOK                 string
	UpdateNoSource         string
	UpdateChecking         string
	UpdateCheckFail        string
	UpdateUpToDate         string
	UpdateAvailable        string
	UpdateUsage            string
	UpdateStarting         string
	UpdateAlready          string
	UpdateDone             string
	UpdateBinaryFail       string

	RemindUsage       string
	RemindBadDuration string
	RemindSet         string
	RemindFired       string
	RemindListEmpty   string
	RemindList        string
	RemindDelUsage    string
	RemindDelOK       string
	RemindDelNotFound string

	PollUsage   string
	PollTooFew  string
	PollTooMany string
	PollFailed  string

	NoteUsage     string
	NoteSaved     string
	NoteNotFound  string
	NoteEmpty     string
	NoteList      string
	NoteDeleted   string
	NoteSaveUsage string
	NoteBadName   string

	TriviaUsage          string
	TriviaAlreadyRunning string
	TriviaQuestion       string
	TriviaCorrect        string
	TriviaTimeout        string
	TriviaScoreEmpty     string
	TriviaScoreList      string

	WeatherUsage    string
	WeatherNotFound string
	WeatherFailed   string
	WeatherResult   string

	CalcUsage       string
	CalcResult      string
	CalcError       string
	CoinResult      string
	DiceUsage       string
	DiceResult      string
	EightBallResult string
	TruthResult     string
	DareResult      string
	CurrencyUsage   string
	CurrencyResult  string
	CurrencyFailed  string
	DefineUsage     string
	DefineNotFound  string
	DefineFailed    string
	DefineResult    string
	ShortUsage      string
	ShortFailed     string
	ShortResult     string

	BudgetUsage        string
	BudgetBadAmount    string
	BudgetIncomeAdded  string
	BudgetExpenseAdded string
	BudgetSummary      string
	BudgetEmpty        string
	BudgetBadMonth     string
	BudgetDelUsage     string
	BudgetDeleted      string
	BudgetDelNotFound  string

	CustomCmdUsage     string
	CustomCmdBadName   string
	CustomCmdShadow    string
	CustomCmdSaved     string
	CustomCmdGetUsage  string
	CustomCmdNotFound  string
	CustomCmdDeleted   string
	CustomCmdListEmpty string
	CustomCmdList      string

	WCGUsage          string
	WCGAlreadyRunning string
	WCGStarted        string
	WCGNoGame         string
	WCGInvalid        string
	WCGStopped        string
	WCGScoreEmpty     string
	WCGScoreList      string

	TTTUsage          string
	TTTNoMention      string
	TTTSelfChallenge  string
	TTTBotChallenge   string
	TTTAlreadyRunning string
	TTTStarted        string
	TTTNotYourTurn    string
	TTTInvalidMove    string
	TTTBoard          string
	TTTWin            string
	TTTDraw           string
	TTTStopped        string
	TTTNoGame         string

	VoteUsage          string
	VoteTooFew         string
	VoteTooMany        string
	VoteStarted        string
	VoteNoActive       string
	VoteResult         string
	AliveCard          string
	FancyUsage         string
	FancyInvalid       string
	ReactUsage         string
	ReactFailed        string
	CreactUsage        string
	CreactFailed       string
	IsonUsage          string
	IsonNotExist       string
	IsonExist          string
	IsonPrivacy        string
	IsonFailed         string
	SetStatusUsage     string
	SetStatusSent      string
	ScStatusUsage      string
	ScStatusScheduled  string
	ScStatusList       string
	ScStatusListEmpty  string
	ScStatusDeleted    string
	ScStatusNotFound   string
	RebootStarting     string
	RebootUnavailable  string
	ZushiUsage         string
	ZushiAllowed       string
	ZushiDuplicates    string
	ZushiInvalid       string
	YamiEmpty          string
	OpeUsage           string
	OpeRemoved         string
	OpeAllRemoved      string
	OpeNotFound        string
	NRNotAllowed       string
	AllVarEmpty        string
	WhoisGroupCaption  string
	WRGStarted         string
	WRGNext            string
	WRGInvalid         string
	WRGUsage           string
	TTSUsage           string
	TTSFailed          string
	TrtUsage           string
	TrtFailed          string
	RotateUsage        string
	PhotoUsage         string
	ReverseUsage       string
	CutUsage           string
	PageUsage          string
	PageAdded          string
	PdfUsage           string
	PdfEmpty           string
	MergeUsage         string
	MergeAdded         string
	MergeEmpty         string
	MergeMerging       string
	BassUsage          string
	TrebleUsage        string
	QrUsage            string
	QrNoImage          string
	QrNotFound         string
	QrFailed           string
	ApkUsage           string
	ApkNoResult        string
	ApkListHint        string
	ApkFailed          string
	ApkNoVariant       string
	ApkTooBig          string
	ImgUsage           string
	ImgNoResult        string
	ImgDownloading     string
	ImgSendFailed      string
	SpotifyUsage       string
	SpotifyNoCreds     string
	SpotifyNotFound    string
	SpotifyFailed      string
	SpotifyDownloading string
	SpotifyPlaylist    string
	SsUsage            string
	SsUnavailable      string
	SsFailed           string
	RmbgNoKey          string
	RmbgUsage          string
	RmbgFailed         string
	MovieUsage         string
	MovieNoKey         string
	MovieNotFound      string
	MovieFailed        string
	NewsFailed         string
	NewsEmpty          string
	NewsHeader         string
	SaveDone           string
	SaveMsgFailed      string
	CircleUsage        string
	TakeUsage          string
	Mp4Usage           string
}
