export type Me = {
	id: string;
	username: string;
	avatarUrl: string;
	version: string;
};

export type Agent = {
	id: number;
	clientName: string;
	canWrite: boolean;
	createdAt: string;
	lastUsedAt: string | null;
};

export type AgentsPage = {
	url: string;
	agents: Agent[];
};

export type GuildSummary = {
	id: string;
	name: string;
	iconUrl: string;
};

export type Guild = {
	id: string;
	name: string;
	icon: string;
	modLogChannelId: string;
	modRoleId: string;
	adminRoleId: string;
	welcomeChannelId: string;
	welcomeMessage: string;
	leaveChannelId: string;
	leaveMessage: string;
	autoroleId: string;
	prefix: string;
	welcomeEnabled: boolean;
	firecallEnabled: boolean;
	announcementsEnabled: boolean;
	reactionsEnabled: boolean;
	purgeEnabled: boolean;
	threadCleanupEnabled: boolean;
	updatedAt: string;
};

export type Counts = {
	scheduledAnnouncements: number;
	activeEscalations: number;
	pendingGate: number;
	cases: number;
	openTickets: number;
};

export type Channel = { id: string; name: string; type: number };

export type ChannelPurge = {
	channelId: string;
	preset: string;
	cron: string;
	intervalSeconds: number;
	state: 'paused' | 'scheduled' | 'running' | 'missing';
	nextRunAt?: string | null;
	upcoming: string[];
	lastRunAt?: string | null;
	removed: number;
	skipped: number;
	error: string;
};
export type MessageLifetime = {
	channelId: string;
	preset: string;
	lifetimeSeconds: number;
	state: 'paused' | 'active' | 'missing';
	lastSweepAt?: string | null;
	removed: number;
	error: string;
};
export type SelfDestruct = {
	channelId: string;
	preset: string;
	lifetimeSeconds: number;
	state: 'paused' | 'active' | 'missing';
	backlogAt?: string | null;
	waiting: number;
	removed: number;
	error: string;
};
export type ThreadAction = 'archive' | 'close' | 'delete';
export type ThreadCleanup = {
	channelId: string;
	action: ThreadAction;
	idle: string;
	idleSeconds: number;
	idleLabel: string;
	state: 'paused' | 'active' | 'missing';
	nextSweepAt: string;
	lastSweepAt?: string | null;
	handled: number;
	error: string;
};
export type ThreadCleanupPage = { enabled: boolean; channels: Channel[]; rules: ThreadCleanup[] };
export type Role = { id: string; name: string; position: number; managed: boolean };

export type Gate = {
	guildId: string;
	active: boolean;
	enabled: boolean;
	requiredRoleId: string;
	deadlineSeconds: number;
	warnBeforeSeconds: number;
	minAge: number;
	kickReason: string;
	dmMessage: string;
	logChannelId: string;
	reviewChannelId: string;
	exemptRoleIds: string[];
	assignRoleIds: string[];
	unassignRoleIds: string[];
	emoji: string;
	channelId: string;
	messageId: string;
	questions: string[];
};

export type Automod = {
	guildId: string;
	enabled: boolean;
	blockInvites: boolean;
	blockSpam: boolean;
	mentionLimit: number;
	capsPercent: number;
	capsMinLength: number;
	badWords: string[];
	action: string;
	timeoutSeconds: number;
	ignoredChannelIds: string[];
	ignoredRoleIds: string[];
	aiEnabled: boolean;
	ignoredAiCategories: string[];
};

export type LogConfig = {
	guildId: string;
	enabled: boolean;
	channelId: string;
	messageDelete: boolean;
	messageEdit: boolean;
	memberJoin: boolean;
	memberLeave: boolean;
	memberBan: boolean;
};

export type EscalationRole = {
	guildId: string;
	roleId: string;
	tier: string;
	maxDurationSeconds: number;
};

export type ConfessionConfig = {
	guildId: string;
	enabled: boolean;
};

export type ConfessionRoom = {
	id: number;
	guildId: string;
	name: string;
	reviewChannelId: string;
	channelId: string;
	logChannelId: string;
};

export type TicketChannel = {
	id: number;
	name: string;
	purpose: string;
	enabled: boolean;
	categoryId: string;
	supportRoleId: string;
	logChannelId: string;
};

export type TicketConfig = {
	guildId: string;
	enabled: boolean;
	panelChannelId: string;
	panelTitle: string;
	panelBody: string;
	channels: TicketChannel[];
};

export type Ticket = {
	id: number;
	number: number;
	openerId: string;
	openerName: string;
	subject: string;
	body: string;
	status: string;
	channelId: string;
	claimerId: string;
	claimerName: string;
	closedById: string;
	closedByName: string;
	closeReason: string;
	transcript: string;
	channelName: string;
	channelPurpose: string;
	createdAt: string;
	closedAt?: string;
};

export type Starboard = {
	guildId: string;
	enabled: boolean;
	channelId: string;
	emoji: string;
	threshold: number;
	selfStar: boolean;
	nsfw: boolean;
	ignoredChannelIds: string[];
};

export type LevelReward = {
	level: number;
	roleId: string;
};

export type LevelSettings = {
	guildId: string;
	enabled: boolean;
	xpMin: number;
	xpMax: number;
	rateCount: number;
	rateSeconds: number;
	voiceXp: boolean;
	announce: string;
	announceChannelId: string;
	message: string;
	announceMinLevel: number;
	announceMultiple: number;
	rewardOnly: boolean;
	replaceRewards: boolean;
	ignoredChannelIds: string[];
	ignoredRoleIds: string[];
	rewards: LevelReward[];
	backupAt?: string;
};

export type LevelStanding = {
	userId: string;
	userName: string;
	xp: number;
	level: number;
	rank: number;
};

export type LevelEvent = {
	userId: string;
	userName: string;
	level: number;
	createdAt: string;
};

export type GuildEmoji = {
	id: string;
	name: string;
	animated: boolean;
};

export type Bundle = {
	guild: Guild;
	counts: Counts;
	nextKick: string | null;
	channels: Channel[];
	categories: Channel[];
	roles: Role[];
	emojis: GuildEmoji[];
	gate: Gate;
	automod: Automod;
	automodAi: boolean;
	logging: LogConfig;
	escalationRoles: EscalationRole[];
	starboard: Starboard;
	levels: LevelSettings;
	confessions: ConfessionConfig;
	confessionRooms: ConfessionRoom[];
	tickets: TicketConfig;
	birthdays: BirthdayConfig;
	channelLocks: ChannelLockConfig;
	mutes: MuteConfig;
	releaseNotes: ReleaseNoteConfig;
	managerRoleIds: string[];
	manageServer: boolean;
};

export type ModCase = {
	id: number;
	caseNumber: number;
	action: string;
	targetId: string;
	targetName: string;
	moderatorName: string;
	reason: string;
	createdAt: string;
};

export type Announcement = {
	id: number;
	channelId: string;
	authorName: string;
	title: string;
	body: string;
	pingRoleId: string;
	scheduledAt?: string;
	sentAt?: string;
	status: string;
	error?: string;
	createdAt: string;
};

export type AnnouncementTemplate = {
	id: number;
	name: string;
	title: string;
	body: string;
	updatedAt: string;
};

export type Escalation = {
	id: number;
	userId: string;
	userName: string;
	roleId: string;
	tier: string;
	grantedByName: string;
	reason: string;
	expiresAt: string;
	status: string;
};

export type GateMember = {
	userId: string;
	userName: string;
	joinedAt: string;
	deadlineAt: string;
	status: string;
};

export type GateApplication = GateMember & {
	answers: { question: string; answer: string }[] | null;
	postFound: boolean;
};

export type ReactionRole = {
	id: number;
	setId: number;
	emoji: string;
	roleId: string;
};

export type ReactionSet = {
	id: number;
	channelId: string;
	messageId: string;
	body: string;
	embed: boolean;
	embedTitle: string;
	embedColor: number;
	allowRoleIds: string[];
	blockRoleIds: string[];
	roles: ReactionRole[];
};

export type CustomCommand = {
	name: string;
	response: string;
	kind: string;
	roleIds: string[];
	/** Running timers this command started with remind or every. */
	timers?: number;
};

export type BotProfile = {
	nick: string;
	username: string;
	avatarUrl: string;
	defaultAvatarUrl: string;
	customAvatar: boolean;
};

export type MemberHit = {
	id: string;
	username: string;
	displayName: string;
};

export type BirthdayConfig = {
	guildId: string;
	enabled: boolean;
	channelId: string;
	message: string;
	timezone: string;
};

export type ChannelLockConfig = {
	guildId: string;
	enabled: boolean;
	allowedRoleIds: string[];
	archiveCategoryId: string;
};

export type MuteConfig = {
	guildId: string;
	enabled: boolean;
	roleId: string;
};

export type ReleaseNoteConfig = {
	guildId: string;
	enabled: boolean;
	channelId: string;
	roleId: string;
};

export type BirthdayEntry = {
	guildId: string;
	userId: string;
	userName: string;
	month: number;
	day: number;
	birthYear?: number | null;
	lastNotifiedYear: number;
	updatedAt: string;
};

export type AssistantModel = {
	id: string;
	label: string;
	contextTokens: number;
};

export type AssistantInfo = {
	enabled: boolean;
	models: AssistantModel[];
	systemTokens: number;
};

export type AssistantUsage = {
	promptTokens: number;
	completionTokens: number;
	contextTokens: number;
	spentTokens: number;
};

export type ScriptCheck = {
	ok: boolean;
	problems: string[];
};

export type AssistantMessage = {
	role: 'user' | 'assistant';
	content: string;
	script?: string;
	check?: ScriptCheck;
	repaired?: boolean;
	compacted?: boolean;
};

export type AssistantReply = {
	content: string;
	script?: string;
	check?: ScriptCheck;
	repaired: boolean;
	usage: AssistantUsage;
};

export type ScriptDiagnosis = {
	check: ScriptCheck;
	run: { ok: boolean; error?: string; effects: string[] };
	args: string;
};
