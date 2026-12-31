export namespace db {
	
	export class Book {
	    hash: string;
	    title: string;
	    author: string;
	    language: string;
	    description: string;
	    publisher: string;
	    publishedAt: string;
	    identifier: string;
	    subjects: string[];
	    tags: string[];
	    series: string;
	    seriesIndex: string;
	    format: string;
	    fileSize: number;
	    chapterCount: number;
	    totalPages: number;
	    localPath: string;
	    coverUrl: string;
	    hasCover: boolean;
	    hasLocalFile: boolean;
	    cloudSynced: boolean;
	    addedAt: number;
	    lastReadAt: number;
	    progressPercent: number;
	    currentChapter: number;
	    currentCharOffset: number;
	    currentChapterHref: string;
	    currentChapterTitle: string;
	    updatedAt: number;
	    deleted: boolean;
	    collectionIds: string[];
	
	    static createFrom(source: any = {}) {
	        return new Book(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.language = source["language"];
	        this.description = source["description"];
	        this.publisher = source["publisher"];
	        this.publishedAt = source["publishedAt"];
	        this.identifier = source["identifier"];
	        this.subjects = source["subjects"];
	        this.tags = source["tags"];
	        this.series = source["series"];
	        this.seriesIndex = source["seriesIndex"];
	        this.format = source["format"];
	        this.fileSize = source["fileSize"];
	        this.chapterCount = source["chapterCount"];
	        this.totalPages = source["totalPages"];
	        this.localPath = source["localPath"];
	        this.coverUrl = source["coverUrl"];
	        this.hasCover = source["hasCover"];
	        this.hasLocalFile = source["hasLocalFile"];
	        this.cloudSynced = source["cloudSynced"];
	        this.addedAt = source["addedAt"];
	        this.lastReadAt = source["lastReadAt"];
	        this.progressPercent = source["progressPercent"];
	        this.currentChapter = source["currentChapter"];
	        this.currentCharOffset = source["currentCharOffset"];
	        this.currentChapterHref = source["currentChapterHref"];
	        this.currentChapterTitle = source["currentChapterTitle"];
	        this.updatedAt = source["updatedAt"];
	        this.deleted = source["deleted"];
	        this.collectionIds = source["collectionIds"];
	    }
	}
	export class BookMetadataUpdate {
	    hash: string;
	    title: string;
	    author: string;
	    publisher: string;
	    publishedAt: string;
	    language: string;
	    identifier: string;
	    description: string;
	    subjects: string[];
	    tags: string[];
	    series: string;
	    seriesIndex: string;
	
	    static createFrom(source: any = {}) {
	        return new BookMetadataUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.publisher = source["publisher"];
	        this.publishedAt = source["publishedAt"];
	        this.language = source["language"];
	        this.identifier = source["identifier"];
	        this.description = source["description"];
	        this.subjects = source["subjects"];
	        this.tags = source["tags"];
	        this.series = source["series"];
	        this.seriesIndex = source["seriesIndex"];
	    }
	}
	export class Bookmark {
	    id: string;
	    bookHash: string;
	    chapterHref: string;
	    chapterIndex: number;
	    chapterTitle: string;
	    charOffset: number;
	    pageEstimate: number;
	    excerpt: string;
	    createdAt: number;
	    updatedAt: number;
	    deleted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Bookmark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.bookHash = source["bookHash"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterIndex = source["chapterIndex"];
	        this.chapterTitle = source["chapterTitle"];
	        this.charOffset = source["charOffset"];
	        this.pageEstimate = source["pageEstimate"];
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.deleted = source["deleted"];
	    }
	}
	export class Collection {
	    id: string;
	    name: string;
	    sortOrder: number;
	    bookCount: number;
	    createdAt: number;
	    updatedAt: number;
	    deleted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Collection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.sortOrder = source["sortOrder"];
	        this.bookCount = source["bookCount"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.deleted = source["deleted"];
	    }
	}
	export class DeleteBookOptions {
	    hashes: string[];
	    scope: string;
	    deleteReadData: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DeleteBookOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hashes = source["hashes"];
	        this.scope = source["scope"];
	        this.deleteReadData = source["deleteReadData"];
	    }
	}
	export class TextQuote {
	    prefix: string;
	    exact: string;
	    suffix: string;
	
	    static createFrom(source: any = {}) {
	        return new TextQuote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.prefix = source["prefix"];
	        this.exact = source["exact"];
	        this.suffix = source["suffix"];
	    }
	}
	export class Highlight {
	    id: string;
	    bookHash: string;
	    chapterHref: string;
	    chapterIndex: number;
	    startOffset: number;
	    endOffset: number;
	    textQuote: TextQuote;
	    style: string;
	    color: string;
	    note: string;
	    createdAt: number;
	    updatedAt: number;
	    deleted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Highlight(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.bookHash = source["bookHash"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterIndex = source["chapterIndex"];
	        this.startOffset = source["startOffset"];
	        this.endOffset = source["endOffset"];
	        this.textQuote = this.convertValues(source["textQuote"], TextQuote);
	        this.style = source["style"];
	        this.color = source["color"];
	        this.note = source["note"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.deleted = source["deleted"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ListBooksFilter {
	    query: string;
	    collectionId: string;
	    status: string;
	    sortBy: string;
	    sortDir: string;
	
	    static createFrom(source: any = {}) {
	        return new ListBooksFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.query = source["query"];
	        this.collectionId = source["collectionId"];
	        this.status = source["status"];
	        this.sortBy = source["sortBy"];
	        this.sortDir = source["sortDir"];
	    }
	}
	export class ProgressUpdate {
	    bookHash: string;
	    chapterIndex: number;
	    chapterHref: string;
	    chapterTitle: string;
	    charOffset: number;
	    progressPercent: number;
	    textQuote: TextQuote;
	
	    static createFrom(source: any = {}) {
	        return new ProgressUpdate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bookHash = source["bookHash"];
	        this.chapterIndex = source["chapterIndex"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterTitle = source["chapterTitle"];
	        this.charOffset = source["charOffset"];
	        this.progressPercent = source["progressPercent"];
	        this.textQuote = this.convertValues(source["textQuote"], TextQuote);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ReaderSettings {
	    theme: string;
	    fontFamily: string;
	    fontSize: number;
	    fontWeight: number;
	    lineHeight: number;
	    paragraphGap: number;
	    pageMarginX: number;
	    layoutMode: string;
	    sidebarPinned: boolean;
	    libraryView: string;
	    librarySort: string;
	    libraryGroupBy: string;
	    ttsVoice: string;
	    ttsRate: number;
	
	    static createFrom(source: any = {}) {
	        return new ReaderSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.fontFamily = source["fontFamily"];
	        this.fontSize = source["fontSize"];
	        this.fontWeight = source["fontWeight"];
	        this.lineHeight = source["lineHeight"];
	        this.paragraphGap = source["paragraphGap"];
	        this.pageMarginX = source["pageMarginX"];
	        this.layoutMode = source["layoutMode"];
	        this.sidebarPinned = source["sidebarPinned"];
	        this.libraryView = source["libraryView"];
	        this.librarySort = source["librarySort"];
	        this.libraryGroupBy = source["libraryGroupBy"];
	        this.ttsVoice = source["ttsVoice"];
	        this.ttsRate = source["ttsRate"];
	    }
	}
	export class ReadingHistoryEntry {
	    id: number;
	    bookHash: string;
	    chapterIndex: number;
	    chapterHref: string;
	    chapterTitle: string;
	    charOffset: number;
	    pageEstimate: number;
	    excerpt: string;
	    createdAt: number;
	
	    static createFrom(source: any = {}) {
	        return new ReadingHistoryEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.bookHash = source["bookHash"];
	        this.chapterIndex = source["chapterIndex"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterTitle = source["chapterTitle"];
	        this.charOffset = source["charOffset"];
	        this.pageEstimate = source["pageEstimate"];
	        this.excerpt = source["excerpt"];
	        this.createdAt = source["createdAt"];
	    }
	}

}

export namespace epub {
	
	export class TOCItem {
	    id: string;
	    title: string;
	    href: string;
	    anchor?: string;
	    level: number;
	    chapterIndex: number;
	    startPage: number;
	    children?: TOCItem[];
	
	    static createFrom(source: any = {}) {
	        return new TOCItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.href = source["href"];
	        this.anchor = source["anchor"];
	        this.level = source["level"];
	        this.chapterIndex = source["chapterIndex"];
	        this.startPage = source["startPage"];
	        this.children = this.convertValues(source["children"], TOCItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SpineItem {
	    index: number;
	    id: string;
	    href: string;
	    title: string;
	    charCount: number;
	    startPage: number;
	    pageCount: number;
	
	    static createFrom(source: any = {}) {
	        return new SpineItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.index = source["index"];
	        this.id = source["id"];
	        this.href = source["href"];
	        this.title = source["title"];
	        this.charCount = source["charCount"];
	        this.startPage = source["startPage"];
	        this.pageCount = source["pageCount"];
	    }
	}
	export class BookMetadata {
	    hash: string;
	    title: string;
	    author: string;
	    language: string;
	    description: string;
	    publisher: string;
	    publishedAt: string;
	    identifier: string;
	    subjects: string[];
	    series: string;
	    seriesIndex: string;
	    fileSize: number;
	    chapterCount: number;
	    totalPages: number;
	    totalChars: number;
	    opfDir: string;
	    spine: SpineItem[];
	    toc: TOCItem[];
	
	    static createFrom(source: any = {}) {
	        return new BookMetadata(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.language = source["language"];
	        this.description = source["description"];
	        this.publisher = source["publisher"];
	        this.publishedAt = source["publishedAt"];
	        this.identifier = source["identifier"];
	        this.subjects = source["subjects"];
	        this.series = source["series"];
	        this.seriesIndex = source["seriesIndex"];
	        this.fileSize = source["fileSize"];
	        this.chapterCount = source["chapterCount"];
	        this.totalPages = source["totalPages"];
	        this.totalChars = source["totalChars"];
	        this.opfDir = source["opfDir"];
	        this.spine = this.convertValues(source["spine"], SpineItem);
	        this.toc = this.convertValues(source["toc"], TOCItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ChapterContent {
	    bookHash: string;
	    chapterIndex: number;
	    chapterHref: string;
	    chapterTitle: string;
	    basePath: string;
	    bodyHtml: string;
	    plainText: string;
	    charCount: number;
	    startPage: number;
	    pageCount: number;
	    totalPages: number;
	
	    static createFrom(source: any = {}) {
	        return new ChapterContent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bookHash = source["bookHash"];
	        this.chapterIndex = source["chapterIndex"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterTitle = source["chapterTitle"];
	        this.basePath = source["basePath"];
	        this.bodyHtml = source["bodyHtml"];
	        this.plainText = source["plainText"];
	        this.charCount = source["charCount"];
	        this.startPage = source["startPage"];
	        this.pageCount = source["pageCount"];
	        this.totalPages = source["totalPages"];
	    }
	}
	export class SearchHit {
	    chapterIndex: number;
	    chapterHref: string;
	    chapterTitle: string;
	    charOffset: number;
	    prefix: string;
	    match: string;
	    suffix: string;
	    pageEstimate: number;
	
	    static createFrom(source: any = {}) {
	        return new SearchHit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chapterIndex = source["chapterIndex"];
	        this.chapterHref = source["chapterHref"];
	        this.chapterTitle = source["chapterTitle"];
	        this.charOffset = source["charOffset"];
	        this.prefix = source["prefix"];
	        this.match = source["match"];
	        this.suffix = source["suffix"];
	        this.pageEstimate = source["pageEstimate"];
	    }
	}
	

}

export namespace library {
	
	export class ImportResult {
	    book?: db.Book;
	    alreadyExists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.book = this.convertValues(source["book"], db.Book);
	        this.alreadyExists = source["alreadyExists"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class OpenBookPayload {
	    book?: db.Book;
	    metadata?: epub.BookMetadata;
	    chapter?: epub.ChapterContent;
	    bookmarks: db.Bookmark[];
	    highlights: db.Highlight[];
	    history: db.ReadingHistoryEntry[];
	
	    static createFrom(source: any = {}) {
	        return new OpenBookPayload(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.book = this.convertValues(source["book"], db.Book);
	        this.metadata = this.convertValues(source["metadata"], epub.BookMetadata);
	        this.chapter = this.convertValues(source["chapter"], epub.ChapterContent);
	        this.bookmarks = this.convertValues(source["bookmarks"], db.Bookmark);
	        this.highlights = this.convertValues(source["highlights"], db.Highlight);
	        this.history = this.convertValues(source["history"], db.ReadingHistoryEntry);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class BatchImportResponse {
	    imported: library.ImportResult[];
	    errors: string[];
	
	    static createFrom(source: any = {}) {
	        return new BatchImportResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = this.convertValues(source["imported"], library.ImportResult);
	        this.errors = source["errors"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace storage {
	
	export class StorageInfo {
	    dataDir: string;
	    mode: string;
	    exeDir: string;
	    defaultDir: string;
	    booksBytes: number;
	    booksCount: number;
	    coversBytes: number;
	    coversCount: number;
	    databaseBytes: number;
	    totalBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new StorageInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dataDir = source["dataDir"];
	        this.mode = source["mode"];
	        this.exeDir = source["exeDir"];
	        this.defaultDir = source["defaultDir"];
	        this.booksBytes = source["booksBytes"];
	        this.booksCount = source["booksCount"];
	        this.coversBytes = source["coversBytes"];
	        this.coversCount = source["coversCount"];
	        this.databaseBytes = source["databaseBytes"];
	        this.totalBytes = source["totalBytes"];
	    }
	}

}

export namespace syncengine {
	
	export class PairingQRResult {
	    pngDataUri: string;
	    deepLink: string;
	    provider: string;
	    accountEmail: string;
	    includeToken: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PairingQRResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pngDataUri = source["pngDataUri"];
	        this.deepLink = source["deepLink"];
	        this.provider = source["provider"];
	        this.accountEmail = source["accountEmail"];
	        this.includeToken = source["includeToken"];
	    }
	}
	export class ShareLinkResult {
	    url: string;
	    expiresAt: number;
	    provider: string;
	    fileId: string;
	    note?: string;
	
	    static createFrom(source: any = {}) {
	        return new ShareLinkResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.expiresAt = source["expiresAt"];
	        this.provider = source["provider"];
	        this.fileId = source["fileId"];
	        this.note = source["note"];
	    }
	}
	export class SyncReport {
	    uploadedBooks: number;
	    downloadedMeta: number;
	    syncedStates: number;
	    deletedRemote: number;
	    completedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new SyncReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.uploadedBooks = source["uploadedBooks"];
	        this.downloadedMeta = source["downloadedMeta"];
	        this.syncedStates = source["syncedStates"];
	        this.deletedRemote = source["deletedRemote"];
	        this.completedAt = source["completedAt"];
	    }
	}
	export class SyncStatus {
	    connected: boolean;
	    provider: string;
	    accountEmail: string;
	    syncing: boolean;
	    lastSyncAt: number;
	    lastError: string;
	    pendingQueue: number;
	    redirectUri: string;
	    clientId: string;
	    hasClientSecret: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SyncStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.provider = source["provider"];
	        this.accountEmail = source["accountEmail"];
	        this.syncing = source["syncing"];
	        this.lastSyncAt = source["lastSyncAt"];
	        this.lastError = source["lastError"];
	        this.pendingQueue = source["pendingQueue"];
	        this.redirectUri = source["redirectUri"];
	        this.clientId = source["clientId"];
	        this.hasClientSecret = source["hasClientSecret"];
	    }
	}

}

export namespace translate {
	
	export class Result {
	    translatedText: string;
	    detectedLang: string;
	    providerUsed: string;
	    fallback: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.translatedText = source["translatedText"];
	        this.detectedLang = source["detectedLang"];
	        this.providerUsed = source["providerUsed"];
	        this.fallback = source["fallback"];
	    }
	}

}

export namespace tts {
	
	export class PiperVoiceStatus {
	    id: string;
	    name: string;
	    description: string;
	    language: string;
	    gender: string;
	    approxSizeMb: number;
	    installed: boolean;
	    downloading: boolean;
	    progress: number;
	    stage: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new PiperVoiceStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.language = source["language"];
	        this.gender = source["gender"];
	        this.approxSizeMb = source["approxSizeMb"];
	        this.installed = source["installed"];
	        this.downloading = source["downloading"];
	        this.progress = source["progress"];
	        this.stage = source["stage"];
	        this.error = source["error"];
	    }
	}
	export class SynthesizeResult {
	    audioDataUri: string;
	    voiceId: string;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new SynthesizeResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.audioDataUri = source["audioDataUri"];
	        this.voiceId = source["voiceId"];
	        this.engine = source["engine"];
	    }
	}
	export class VoiceInfo {
	    id: string;
	    name: string;
	    language: string;
	    gender: string;
	    engine: string;
	
	    static createFrom(source: any = {}) {
	        return new VoiceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.language = source["language"];
	        this.gender = source["gender"];
	        this.engine = source["engine"];
	    }
	}

}

