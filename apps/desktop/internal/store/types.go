package store

import "encoding/json"

type UserProfile struct {
	ID              string `json:"id"`
	Nickname        string `json:"nickname"`
	Username        string `json:"username"`
	Avatar          string `json:"avatar"`
	AnnotationColor string `json:"annotationColor"`
	UpdatedAt       string `json:"updatedAt"`
}

type SelectionActionShortcuts struct {
	Copy       string `json:"copy"`
	Annotate   string `json:"annotate"`
	Ask        string `json:"ask"`
	ReaderChat string `json:"readerChat"`
}

type LibraryContentSourcePreference struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

type ResolvedAppSettings struct {
	UILanguage                         string                           `json:"uiLanguage"`
	ThemeID                            string                           `json:"themeId"`
	SoundEffectsEnabled                bool                             `json:"soundEffectsEnabled"`
	SoundEffectsVolume                 float64                          `json:"soundEffectsVolume"`
	AppLockEnabled                     bool                             `json:"appLockEnabled"`
	AppLockLocked                      bool                             `json:"appLockLocked"`
	AppLockLockOnStartup               bool                             `json:"appLockLockOnStartup"`
	AppLockShortcut                    *string                          `json:"appLockShortcut,omitempty"`
	LibraryPageSize                    *int                             `json:"libraryPageSize,omitempty"`
	LibraryContentSources              []LibraryContentSourcePreference `json:"libraryContentSources"`
	DefaultProviderID                  *string                          `json:"defaultProviderId,omitempty"`
	ReadingAssistantProviderID         *string                          `json:"readingAssistantProviderId,omitempty"`
	ReviewAssistantProviderID          *string                          `json:"reviewAssistantProviderId,omitempty"`
	BilingualTranslationProviderID     *string                          `json:"bilingualTranslationProviderId,omitempty"`
	BilingualTranslationTargetLanguage string                           `json:"bilingualTranslationTargetLanguage"`
	BilingualTranslationStyle          string                           `json:"bilingualTranslationStyle"`
	BilingualTranslationAiContextAware bool                             `json:"bilingualTranslationAiContextAware"`
	MessageSendShortcut                string                           `json:"messageSendShortcut"`
	SelectionActionShortcuts           SelectionActionShortcuts         `json:"selectionActionShortcuts"`
	SaveArticleImages                  bool                             `json:"saveArticleImages"`
	ReadingMemoryRemoteConsent         bool                             `json:"readingMemoryRemoteConsent"`
	TelemetryEnabled                   bool                             `json:"telemetryEnabled"`
	DeveloperModeEnabled               bool                             `json:"developerModeEnabled"`
	LogRetentionDays                   int                              `json:"logRetentionDays"`
	OnboardingCompletedAt              *string                          `json:"onboardingCompletedAt,omitempty"`
	LastSeenVersion                    *string                          `json:"lastSeenVersion,omitempty"`
}

type LlmProvider struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	PresetID        string   `json:"presetId,omitempty"`
	Logo            string   `json:"logo,omitempty"`
	BaseURL         string   `json:"baseUrl"`
	APIKey          string   `json:"apiKey"`
	HasAPIKey       bool     `json:"hasApiKey"`
	APIKeyRef       string   `json:"-"`
	ModelName       string   `json:"modelName"`
	ModelNames      []string `json:"modelNames,omitempty"`
	ModelInputMode  string   `json:"modelInputMode,omitempty"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	CreatedAt       string   `json:"createdAt"`
	UpdatedAt       string   `json:"updatedAt"`
}

type Agent struct {
	ID                string  `json:"id"`
	Kind              string  `json:"kind"`
	PresetID          string  `json:"presetId,omitempty"`
	Enabled           bool    `json:"enabled"`
	ProviderID        string  `json:"providerId"`
	Nickname          string  `json:"nickname"`
	Username          string  `json:"username"`
	Avatar            string  `json:"avatar"`
	AnnotationColor   string  `json:"annotationColor"`
	AnnotationDensity string  `json:"annotationDensity"`
	Temperature       float64 `json:"temperature"`
	Soul              string  `json:"soul"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

type ContentRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type Collection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Desc      string `json:"desc,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

type CollectionMember struct {
	CollectionID string     `json:"collectionId"`
	Member       ContentRef `json:"member"`
	AddedAt      string     `json:"addedAt"`
}

type CollectionWithMembers struct {
	Collection
	Members []CollectionMember `json:"members"`
}

type LibraryPin struct {
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	PinnedAt   string `json:"pinnedAt"`
}

type ArticleCounts struct {
	AnnotationCount        int `json:"annotationCount"`
	ThoughtCount           int `json:"thoughtCount"`
	DiscussionCommentCount int `json:"discussionCommentCount"`
	AICommentCount         int `json:"aiCommentCount"`
	DistillationCount      int `json:"distillationCount"`
}

type AnnotationAuthorRef struct {
	Kind            string `json:"kind"`
	AgentID         string `json:"agentId,omitempty"`
	UserID          string `json:"userId,omitempty"`
	Username        string `json:"username"`
	Nickname        string `json:"nickname,omitempty"`
	Avatar          string `json:"avatar,omitempty"`
	AnnotationColor string `json:"annotationColor,omitempty"`
}

type CommentRecord struct {
	ID                string              `json:"id"`
	Author            AnnotationAuthorRef `json:"author"`
	Content           string              `json:"content"`
	CreatedAt         string              `json:"createdAt"`
	ReplyTo           string              `json:"replyTo,omitempty"`
	ReadingIntent     string              `json:"readingIntent,omitempty"`
	ReviewLabel       string              `json:"reviewLabel,omitempty"`
	Pending           bool                `json:"pending,omitempty"`
	AssistantProgress json.RawMessage     `json:"assistantProgress,omitempty"`
}

type AnnotationDistillation struct {
	Status         string          `json:"status"`
	Content        string          `json:"content"`
	PublishedAt    string          `json:"publishedAt,omitempty"`
	UpdatedAt      string          `json:"updatedAt,omitempty"`
	ReviewSessions json.RawMessage `json:"reviewSessions,omitempty"`
}

type AnnotationRecord struct {
	ID             string                  `json:"id"`
	Anchor         json.RawMessage         `json:"anchor"`
	Author         AnnotationAuthorRef     `json:"author"`
	AnnotationType string                  `json:"annotationType,omitempty"`
	MoveType       string                  `json:"moveType,omitempty"`
	WhyHere        string                  `json:"whyHere,omitempty"`
	EvidenceUsed   json.RawMessage         `json:"evidenceUsed,omitempty"`
	Confidence     string                  `json:"confidence,omitempty"`
	ShouldShow     *bool                   `json:"shouldShow,omitempty"`
	Color          string                  `json:"color"`
	ReadingIntent  string                  `json:"readingIntent,omitempty"`
	Comments       []CommentRecord         `json:"comments"`
	Distillation   *AnnotationDistillation `json:"distillation,omitempty"`
	CreatedAt      string                  `json:"createdAt"`
	UpdatedAt      string                  `json:"updatedAt"`
}

type EbookSummary struct {
	Metadata json.RawMessage `json:"metadata"`
}

type EbookFull struct {
	Metadata json.RawMessage `json:"metadata"`
	Chapters json.RawMessage `json:"chapters"`
	Index    json.RawMessage `json:"index,omitempty"`
}

type PdfPayload struct {
	Metadata json.RawMessage `json:"metadata"`
}

type ArticleSummaryRecord struct {
	ID              string          `json:"id"`
	URL             string          `json:"url"`
	CanonicalURL    string          `json:"canonicalUrl"`
	SourceType      string          `json:"sourceType"`
	Title           string          `json:"title"`
	Byline          string          `json:"byline,omitempty"`
	Excerpt         string          `json:"excerpt,omitempty"`
	SiteName        string          `json:"siteName,omitempty"`
	SiteIconURL     string          `json:"siteIconUrl,omitempty"`
	LeadImageURL    string          `json:"leadImageUrl,omitempty"`
	ThemeColor      string          `json:"themeColor,omitempty"`
	ContentHash     string          `json:"contentHash"`
	ReadingProgress json.RawMessage `json:"readingProgress,omitempty"`
	Counts          ArticleCounts   `json:"counts"`
	Ebook           *EbookSummary   `json:"ebook,omitempty"`
	Pdf             *PdfPayload     `json:"pdf,omitempty"`
	Text            json.RawMessage `json:"text,omitempty"`
	CreatedAt       string          `json:"createdAt"`
	UpdatedAt       string          `json:"updatedAt"`
}

type ReaderChatMessage struct {
	ID                string          `json:"id"`
	Role              string          `json:"role"`
	Content           string          `json:"content"`
	AssistantID       string          `json:"assistantId,omitempty"`
	AssistantProgress json.RawMessage `json:"assistantProgress,omitempty"`
	Context           json.RawMessage `json:"context,omitempty"`
	CreatedAt         string          `json:"createdAt"`
}
type ReaderChatSession struct {
	ID        string              `json:"id"`
	ArticleID string              `json:"articleId"`
	Title     string              `json:"title,omitempty"`
	CreatedAt string              `json:"createdAt"`
	UpdatedAt string              `json:"updatedAt"`
	Messages  []ReaderChatMessage `json:"messages"`
}
type ReaderChatState struct {
	ArticleID           string              `json:"articleId"`
	ActiveSessionID     string              `json:"activeSessionId"`
	SelectedAssistantID string              `json:"selectedAssistantId,omitempty"`
	Sessions            []ReaderChatSession `json:"sessions"`
	CreatedAt           string              `json:"createdAt"`
	UpdatedAt           string              `json:"updatedAt"`
}

type ArticleRecord struct {
	ID                 string             `json:"id"`
	URL                string             `json:"url"`
	CanonicalURL       string             `json:"canonicalUrl"`
	SourceType         string             `json:"sourceType"`
	Title              string             `json:"title"`
	Byline             string             `json:"byline,omitempty"`
	Excerpt            string             `json:"excerpt,omitempty"`
	SiteName           string             `json:"siteName,omitempty"`
	SiteIconURL        string             `json:"siteIconUrl,omitempty"`
	LeadImageURL       string             `json:"leadImageUrl,omitempty"`
	ThemeColor         string             `json:"themeColor,omitempty"`
	ContentHTML        string             `json:"contentHtml,omitempty"`
	ContentHash        string             `json:"contentHash"`
	ReadingProgress    json.RawMessage    `json:"readingProgress,omitempty"`
	Annotations        []AnnotationRecord `json:"annotations"`
	FocusCoReadingPlan json.RawMessage    `json:"focusCoReadingPlan,omitempty"`
	ReaderChatState    json.RawMessage    `json:"readerChatState,omitempty"`
	Ebook              *EbookFull         `json:"ebook,omitempty"`
	Pdf                *PdfPayload        `json:"pdf,omitempty"`
	Text               json.RawMessage    `json:"text,omitempty"`
	CreatedAt          string             `json:"createdAt"`
	UpdatedAt          string             `json:"updatedAt"`
}

type DesktopStore struct {
	User              UserProfile            `json:"user"`
	Settings          ResolvedAppSettings    `json:"settings"`
	Providers         []LlmProvider          `json:"providers"`
	Agents            []Agent                `json:"agents"`
	Articles          []ArticleSummaryRecord `json:"articles"`
	Collections       []Collection           `json:"collections"`
	CollectionMembers []CollectionMember     `json:"collectionMembers"`
	Pins              []LibraryPin           `json:"pins"`
}

type WeReadSettings struct {
	Configured bool   `json:"configured"`
	OpenMethod string `json:"openMethod"`
	SyncMode   string `json:"syncMode,omitempty"`
	Status     string `json:"status,omitempty"`
	LastSyncAt string `json:"lastSyncAt,omitempty"`
	LastTestAt string `json:"lastTestAt,omitempty"`
	Message    string `json:"message,omitempty"`
}

type WeReadBookRecord struct {
	BookID               string `json:"bookId"`
	Title                string `json:"title"`
	Author               string `json:"author,omitempty"`
	Cover                string `json:"cover,omitempty"`
	Intro                string `json:"intro,omitempty"`
	ReviewCount          int    `json:"reviewCount"`
	NoteCount            int    `json:"noteCount"`
	BookmarkCount        int    `json:"bookmarkCount"`
	ReadingProgress      int    `json:"readingProgress"`
	MarkedStatus         *int   `json:"markedStatus,omitempty"`
	Sort                 *int   `json:"sort,omitempty"`
	CurrentChapterUID    *int   `json:"currentChapterUid,omitempty"`
	CurrentChapterOffset *int   `json:"currentChapterOffset,omitempty"`
	ReadingTime          *int   `json:"readingTime,omitempty"`
	RecordReadingTime    *int   `json:"recordReadingTime,omitempty"`
	LastReadAt           *int64 `json:"lastReadAt,omitempty"`
	SyncedAt             string `json:"syncedAt,omitempty"`
	UpdatedAt            string `json:"updatedAt"`
}

type WeReadChapterRecord struct {
	BookID     string `json:"bookId"`
	ChapterUID int    `json:"chapterUid"`
	ChapterIdx int    `json:"chapterIdx"`
	Title      string `json:"title"`
	Level      int    `json:"level"`
	WordCount  *int   `json:"wordCount,omitempty"`
}

type WeReadHighlightRecord struct {
	BookmarkID string `json:"bookmarkId"`
	BookID     string `json:"bookId"`
	ChapterUID int    `json:"chapterUid"`
	ChapterIdx *int   `json:"chapterIdx,omitempty"`
	Range      string `json:"range,omitempty"`
	MarkText   string `json:"markText"`
	ColorStyle *int   `json:"colorStyle,omitempty"`
	CreateTime int64  `json:"createTime"`
}

type WeReadThoughtRecord struct {
	ReviewID    string          `json:"reviewId"`
	BookID      string          `json:"bookId"`
	UserVID     *int64          `json:"userVid,omitempty"`
	Author      json.RawMessage `json:"author,omitempty"`
	ChapterUID  *int            `json:"chapterUid,omitempty"`
	ChapterIdx  *int            `json:"chapterIdx,omitempty"`
	ChapterName string          `json:"chapterName,omitempty"`
	Range       string          `json:"range,omitempty"`
	Abstract    string          `json:"abstract,omitempty"`
	Content     string          `json:"content"`
	CreateTime  int64           `json:"createTime"`
}

type WeReadBookDetail struct {
	Book       WeReadBookRecord        `json:"book"`
	Chapters   []WeReadChapterRecord   `json:"chapters"`
	Highlights []WeReadHighlightRecord `json:"highlights"`
	Thoughts   []WeReadThoughtRecord   `json:"thoughts"`
}

type WeReadState struct {
	Settings WeReadSettings     `json:"settings"`
	Books    []WeReadBookRecord `json:"books"`
}

type LibraryScope struct {
	Kind         string       `json:"kind"` // library | collection | sources
	CollectionID string       `json:"collectionId,omitempty"`
	Sources      []ContentRef `json:"sources,omitempty"`
}

type LibraryCatalogScope struct {
	Kind         string `json:"kind"`
	CollectionID string `json:"collectionId,omitempty"`
}

type LibraryCatalogListInput struct {
	Scope    LibraryCatalogScope `json:"scope"`
	Types    []string            `json:"types,omitempty"`
	Query    string              `json:"query,omitempty"`
	Sort     string              `json:"sort,omitempty"`
	Status   string              `json:"status,omitempty"`
	Page     int                 `json:"page,omitempty"`
	PageSize int                 `json:"pageSize,omitempty"`
}

type LibraryCatalogItemCounts struct {
	Web    int `json:"web"`
	Ebook  int `json:"ebook"`
	Pdf    int `json:"pdf"`
	Text   int `json:"text"`
	Weread int `json:"weread"`
}

type LibraryCatalogEntity struct {
	Kind         string                 `json:"kind"`
	Source       string                 `json:"source,omitempty"`
	Article      *ArticleSummaryRecord  `json:"article,omitempty"`
	Weread       *WeReadBookRecord      `json:"weread,omitempty"`
	Collection   *Collection            `json:"collection,omitempty"`
	CoverMembers []LibraryCatalogEntity `json:"-"`
	MemberCount  *int                   `json:"memberCount,omitempty"`
	SortTime     string                 `json:"sortTime"`
	Pinned       bool                   `json:"pinned"`
}

func (e LibraryCatalogEntity) MarshalJSON() ([]byte, error) {
	if e.Kind == "col" {
		members := e.CoverMembers
		if members == nil {
			members = []LibraryCatalogEntity{}
		}
		cnt := 0
		if e.MemberCount != nil {
			cnt = *e.MemberCount
		}
		return json.Marshal(struct {
			Kind         string                 `json:"kind"`
			Collection   *Collection            `json:"collection"`
			CoverMembers []LibraryCatalogEntity `json:"coverMembers"`
			MemberCount  int                    `json:"memberCount"`
			SortTime     string                 `json:"sortTime"`
			Pinned       bool                   `json:"pinned"`
		}{
			Kind:         "col",
			Collection:   e.Collection,
			CoverMembers: members,
			MemberCount:  cnt,
			SortTime:     e.SortTime,
			Pinned:       e.Pinned,
		})
	}
	return json.Marshal(struct {
		Kind     string                `json:"kind"`
		Source   string                `json:"source"`
		Article  *ArticleSummaryRecord `json:"article,omitempty"`
		Weread   *WeReadBookRecord     `json:"weread,omitempty"`
		SortTime string                `json:"sortTime"`
		Pinned   bool                  `json:"pinned"`
	}{
		Kind:     "item",
		Source:   e.Source,
		Article:  e.Article,
		Weread:   e.Weread,
		SortTime: e.SortTime,
		Pinned:   e.Pinned,
	})
}

type LibraryCatalogListResult struct {
	Entities        []LibraryCatalogEntity   `json:"entities"`
	ItemCounts      LibraryCatalogItemCounts `json:"itemCounts"`
	Page            int                      `json:"page"`
	PageSize        int                      `json:"pageSize"`
	Query           string                   `json:"query"`
	TotalCount      int                      `json:"totalCount"`
	UnfilteredCount int                      `json:"unfilteredCount"`
}

type QuickSearchResult struct {
	Source       string  `json:"source"`
	SourceID     string  `json:"sourceId"`
	Title        string  `json:"title"`
	Kind         string  `json:"kind"`
	ItemID       string  `json:"itemId"`
	AnnotationID *string `json:"annotationId"`
	Excerpt      string  `json:"excerpt"`
	OccurredAt   string  `json:"occurredAt"`
}

type DistillationLibraryItem struct {
	AnnotationID  string `json:"annotationId"`
	ArticleID     string `json:"articleId"`
	ArticleTitle  string `json:"articleTitle"`
	ArticleByline string `json:"articleByline,omitempty"`
	SourceURL     string `json:"sourceUrl,omitempty"`
	SourceType    string `json:"sourceType"`
	AnchorText    string `json:"anchorText"`
	Content       string `json:"content"`
	PublishedAt   string `json:"publishedAt,omitempty"`
	UpdatedAt     string `json:"updatedAt"`
}

type DistillationLibraryListResult struct {
	Items           []DistillationLibraryItem `json:"items"`
	Page            int                       `json:"page"`
	PageSize        int                       `json:"pageSize"`
	Query           string                    `json:"query"`
	TotalCount      int                       `json:"totalCount"`
	UnfilteredCount int                       `json:"unfilteredCount"`
}

type ReadingStatsPeriod struct {
	Articles      int `json:"articles"`
	Annotations   int `json:"annotations"`
	Thoughts      int `json:"thoughts"`
	Comments      int `json:"comments"`
	AIComments    int `json:"aiComments"`
	Distillations int `json:"distillations"`
}

type ReadingStats struct {
	Today ReadingStatsPeriod `json:"today"`
	Week  ReadingStatsPeriod `json:"week"`
	Total ReadingStatsPeriod `json:"total"`
}

type ReadingActivityDay struct {
	ReadingStatsPeriod
	Date  string `json:"date"`
	Label string `json:"label"`
	Score int    `json:"score"`
	Level int    `json:"level"`
}

type ReadingStatsSnapshot struct {
	Stats             ReadingStats         `json:"stats"`
	ActivityDays      []ReadingActivityDay `json:"activityDays"`
	ActivityStartDate string               `json:"activityStartDate"`
}

type ArticleActivityDates struct {
	Annotations        []string `json:"annotations"`
	Thoughts           []string `json:"thoughts"`
	DiscussionComments []string `json:"discussionComments"`
	AIComments         []string `json:"aiComments"`
	Distillations      []string `json:"distillations"`
}

type ArticleStatsRecord struct {
	ArticleSummaryRecord
	ActivityDates ArticleActivityDates `json:"activityDates"`
}

type ArticleTranslationSegment struct {
	ID             string `json:"id"`
	TranslationID  string `json:"translationId"`
	SourceBlockID  string `json:"sourceBlockId"`
	SourceTextHash string `json:"sourceTextHash"`
	SourceText     string `json:"sourceText"`
	TranslatedText string `json:"translatedText,omitempty"`
	Status         string `json:"status"`
	Error          string `json:"error,omitempty"`
	Order          int    `json:"order"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

type ArticleTranslation struct {
	ID                string                      `json:"id"`
	ArticleID         string                      `json:"articleId"`
	SourceID          string                      `json:"sourceId"`
	SourceContentHash string                      `json:"sourceContentHash"`
	TargetLanguage    string                      `json:"targetLanguage"`
	PromptVersion     int                         `json:"promptVersion"`
	ProviderID        string                      `json:"providerId,omitempty"`
	ProviderName      string                      `json:"providerName,omitempty"`
	ModelName         string                      `json:"modelName,omitempty"`
	Status            string                      `json:"status"`
	Error             string                      `json:"error,omitempty"`
	Segments          []ArticleTranslationSegment `json:"segments"`
	CreatedAt         string                      `json:"createdAt"`
	UpdatedAt         string                      `json:"updatedAt"`
}
