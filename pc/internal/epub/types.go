package epub

// TOCItem represents a single entry in the Table of Contents.
type TOCItem struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Href         string    `json:"href"`
	Anchor       string    `json:"anchor,omitempty"`
	Level        int       `json:"level"`
	ChapterIndex int       `json:"chapterIndex"`
	StartPage    int       `json:"startPage"`
	Children     []TOCItem `json:"children,omitempty"`
}

// SpineItem represents an ordered reading section (chapter) inside the EPUB.
type SpineItem struct {
	Index     int    `json:"index"`
	ID        string `json:"id"`
	Href      string `json:"href"`
	Title     string `json:"title"`
	CharCount int    `json:"charCount"`
	StartPage int    `json:"startPage"`
	PageCount int    `json:"pageCount"`
}

// BookMetadata holds parsed EPUB metadata, spine, TOC, and optional cover bytes.
type BookMetadata struct {
	Hash         string      `json:"hash"`
	Title        string      `json:"title"`
	Author       string      `json:"author"`
	Language     string      `json:"language"`
	Description  string      `json:"description"`
	Publisher    string      `json:"publisher"`
	PublishedAt  string      `json:"publishedAt"`
	Identifier   string      `json:"identifier"`
	Subjects     []string    `json:"subjects"`
	Series       string      `json:"series"`
	SeriesIndex  string      `json:"seriesIndex"`
	FileSize     int64       `json:"fileSize"`
	ChapterCount int         `json:"chapterCount"`
	TotalPages   int         `json:"totalPages"`
	TotalChars   int         `json:"totalChars"`
	OPFDir       string      `json:"opfDir"`
	CoverData    []byte      `json:"-"`
	CoverMime    string      `json:"-"`
	CoverExt     string      `json:"-"`
	Spine        []SpineItem `json:"spine"`
	TOC          []TOCItem   `json:"toc"`
}

// ChapterContent represents the extracted content of a chapter for rendering.
type ChapterContent struct {
	BookHash     string `json:"bookHash"`
	ChapterIndex int    `json:"chapterIndex"`
	ChapterHref  string `json:"chapterHref"`
	ChapterTitle string `json:"chapterTitle"`
	BasePath     string `json:"basePath"`
	BodyHTML     string `json:"bodyHtml"`
	PlainText    string `json:"plainText"`
	CharCount    int    `json:"charCount"`
	StartPage    int    `json:"startPage"`
	PageCount    int    `json:"pageCount"`
	TotalPages   int    `json:"totalPages"`
}

// SearchHit represents a single full-text search match inside a book.
type SearchHit struct {
	ChapterIndex int    `json:"chapterIndex"`
	ChapterHref  string `json:"chapterHref"`
	ChapterTitle string `json:"chapterTitle"`
	CharOffset   int    `json:"charOffset"`
	Prefix       string `json:"prefix"`
	Match        string `json:"match"`
	Suffix       string `json:"suffix"`
	PageEstimate int    `json:"pageEstimate"`
}
