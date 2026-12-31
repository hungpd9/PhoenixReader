package db

// TextQuote stores W3C Web Annotation context for engine-independent anchors.
type TextQuote struct {
	Prefix string `json:"prefix"`
	Exact  string `json:"exact"`
	Suffix string `json:"suffix"`
}

// Book represents a book entry in the local library.
type Book struct {
	Hash                string   `json:"hash"`
	Title               string   `json:"title"`
	Author              string   `json:"author"`
	Language            string   `json:"language"`
	Description         string   `json:"description"`
	Publisher           string   `json:"publisher"`
	PublishedAt         string   `json:"publishedAt"`
	Identifier          string   `json:"identifier"`
	Subjects            []string `json:"subjects"`
	Tags                []string `json:"tags"`
	Series              string   `json:"series"`
	SeriesIndex         string   `json:"seriesIndex"`
	Format              string   `json:"format"`
	FileSize            int64    `json:"fileSize"`
	ChapterCount        int      `json:"chapterCount"`
	TotalPages          int      `json:"totalPages"`
	LocalPath           string   `json:"localPath"`
	CoverURL            string   `json:"coverUrl"`
	HasCover            bool     `json:"hasCover"`
	HasLocalFile        bool     `json:"hasLocalFile"`
	CloudSynced         bool     `json:"cloudSynced"`
	AddedAt             int64    `json:"addedAt"`
	LastReadAt          int64    `json:"lastReadAt"`
	ProgressPercent     float64  `json:"progressPercent"`
	CurrentChapter      int      `json:"currentChapter"`
	CurrentCharOffset   int      `json:"currentCharOffset"`
	CurrentChapterHref  string   `json:"currentChapterHref"`
	CurrentChapterTitle string   `json:"currentChapterTitle"`
	UpdatedAt           int64    `json:"updatedAt"`
	Deleted             bool     `json:"deleted"`
	CollectionIDs       []string `json:"collectionIds"`
}

// ListBooksFilter defines search, group, status, and sort criteria for library queries.
type ListBooksFilter struct {
	Query        string `json:"query"`
	CollectionID string `json:"collectionId"`
	Status       string `json:"status"` // "", "unread", "reading", "finished"
	SortBy       string `json:"sortBy"` // "activity" (default), "last_read", "added_at", "title", "author", "progress"
	SortDir      string `json:"sortDir"` // "desc" (default), "asc"
}

// Collection represents a user-defined bookshelf/group.
type Collection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	BookCount int    `json:"bookCount"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Deleted   bool   `json:"deleted"`
}

// ProgressUpdate updates a book's reading location and progress percentage.
type ProgressUpdate struct {
	BookHash        string    `json:"bookHash"`
	ChapterIndex    int       `json:"chapterIndex"`
	ChapterHref     string    `json:"chapterHref"`
	ChapterTitle    string    `json:"chapterTitle"`
	CharOffset      int       `json:"charOffset"`
	ProgressPercent float64   `json:"progressPercent"`
	TextQuote       TextQuote `json:"textQuote"`
}

// Highlight represents a text highlight and optional note inside a book.
type Highlight struct {
	ID           string    `json:"id"`
	BookHash     string    `json:"bookHash"`
	ChapterHref  string    `json:"chapterHref"`
	ChapterIndex int       `json:"chapterIndex"`
	StartOffset  int       `json:"startOffset"`
	EndOffset    int       `json:"endOffset"`
	TextQuote    TextQuote `json:"textQuote"`
	Style        string    `json:"style"` // "highlight", "underline", "squiggly"
	Color        string    `json:"color"` // "red", "yellow", "green", "blue", "purple"
	Note         string    `json:"note"`
	CreatedAt    int64     `json:"createdAt"`
	UpdatedAt    int64     `json:"updatedAt"`
	Deleted      bool      `json:"deleted"`
}

// Bookmark represents a saved reading bookmark inside a book.
type Bookmark struct {
	ID           string `json:"id"`
	BookHash     string `json:"bookHash"`
	ChapterHref  string `json:"chapterHref"`
	ChapterIndex int    `json:"chapterIndex"`
	ChapterTitle string `json:"chapterTitle"`
	CharOffset   int    `json:"charOffset"`
	PageEstimate int    `json:"pageEstimate"`
	Excerpt      string `json:"excerpt"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
	Deleted      bool   `json:"deleted"`
}

// BookMetadataUpdate carries user-editable metadata fields for a book.
type BookMetadataUpdate struct {
	Hash        string   `json:"hash"`
	Title       string   `json:"title"`
	Author      string   `json:"author"`
	Publisher   string   `json:"publisher"`
	PublishedAt string   `json:"publishedAt"`
	Language    string   `json:"language"`
	Identifier  string   `json:"identifier"`
	Description string   `json:"description"`
	Subjects    []string `json:"subjects"`
	Tags        []string `json:"tags"`
	Series      string   `json:"series"`
	SeriesIndex string   `json:"seriesIndex"`
}

// DeleteBookOptions configures granular deletion (local vs cloud, keep vs wipe reading data).
type DeleteBookOptions struct {
	Hashes         []string `json:"hashes"`
	Scope          string   `json:"scope"`          // "local" or "local_and_cloud"
	DeleteReadData bool     `json:"deleteReadData"` // true also removes notes, highlights, bookmarks, history
}

// SyncQueueItem represents a pending background cloud synchronization task.
type SyncQueueItem struct {
	ID        int64  `json:"id"`
	BookHash  string `json:"bookHash"`
	Action    string `json:"action"` // "push_book", "push_state", "push_library", "delete_book_cloud", "delete_state_cloud"
	CreatedAt int64  `json:"createdAt"`
	Attempts  int    `json:"attempts"`
	LastError string `json:"lastError"`
}
type ReadingHistoryEntry struct {
	ID           int64  `json:"id"`
	BookHash     string `json:"bookHash"`
	ChapterIndex int    `json:"chapterIndex"`
	ChapterHref  string `json:"chapterHref"`
	ChapterTitle string `json:"chapterTitle"`
	CharOffset   int    `json:"charOffset"`
	PageEstimate int    `json:"pageEstimate"`
	Excerpt      string `json:"excerpt"`
	CreatedAt    int64  `json:"createdAt"`
}

// ReaderSettings holds persistent user reading and UI preferences.
type ReaderSettings struct {
	Theme          string  `json:"theme"`          // "dark", "light", "sepia", "oled"
	FontFamily     string  `json:"fontFamily"`     // "inter", "be-vietnam", "system"
	FontSize       int     `json:"fontSize"`       // px (14..28)
	FontWeight     int     `json:"fontWeight"`     // 400..600
	LineHeight     float64 `json:"lineHeight"`     // 1.4..2.2
	ParagraphGap   int     `json:"paragraphGap"`   // px (8..28)
	PageMarginX    int     `json:"pageMarginX"`    // px (24..96)
	LayoutMode     string  `json:"layoutMode"`     // "two-col", "one-col", "scroll"
	SidebarPinned  bool    `json:"sidebarPinned"`
	LibraryView    string  `json:"libraryView"`    // "grid", "list"
	LibrarySort    string  `json:"librarySort"`    // "activity", "last_read", "added_at", "title", "author", "progress"
	LibraryGroupBy string  `json:"libraryGroupBy"` // "none", "status", "author"
	TTSVoice       string  `json:"ttsVoice"`       // preferred voice ID ("" = auto by book language)
	TTSRate        float64 `json:"ttsRate"`        // preferred playback rate (0.75..2.0)
}

// DefaultReaderSettings returns clean defaults matching the dark sans-serif aesthetic.
func DefaultReaderSettings() ReaderSettings {
	return ReaderSettings{
		Theme:          "dark",
		FontFamily:     "inter",
		FontSize:       18,
		FontWeight:     400,
		LineHeight:     1.72,
		ParagraphGap:   14,
		PageMarginX:    48,
		LayoutMode:     "two-col",
		SidebarPinned:  true,
		LibraryView:    "grid",
		LibrarySort:    "activity",
		LibraryGroupBy: "none",
		TTSVoice:       "",
		TTSRate:        1.0,
	}
}
