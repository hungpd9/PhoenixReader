package syncengine

import (
	"PhoenixReader/internal/db"
)

// MergeLibrary merges local and remote library.json structures deterministically without data loss.
func MergeLibrary(local, remote *CloudLibrary) *CloudLibrary {
	now := db.NowMillis()
	out := &CloudLibrary{
		SchemaVersion: 1,
		UpdatedAt:     now,
		Books:         make(map[string]CloudBook),
	}

	// 1. Merge Collections by ID (latest UpdatedAt wins, respecting tombstone Deleted)
	colMap := make(map[string]CloudCollection)
	if local != nil {
		for _, c := range local.Collections {
			colMap[c.ID] = c
		}
	}
	if remote != nil {
		for _, rc := range remote.Collections {
			if lc, ok := colMap[rc.ID]; !ok || rc.UpdatedAt > lc.UpdatedAt {
				colMap[rc.ID] = rc
			}
		}
	}
	out.Collections = make([]CloudCollection, 0, len(colMap))
	for _, c := range colMap {
		out.Collections = append(out.Collections, c)
	}

	// 2. Merge Books by SHA-256 Hash
	if local != nil {
		for h, b := range local.Books {
			out.Books[h] = b
		}
	}
	if remote != nil {
		for h, rb := range remote.Books {
			lb, exists := out.Books[h]
			if !exists {
				out.Books[h] = rb
				continue
			}
			merged := lb
			if rb.UpdatedAt > lb.UpdatedAt {
				merged = rb
			}
			// Preserve earliest AddedAt and latest LastReadAt across devices
			if lb.AddedAt > 0 && (rb.AddedAt == 0 || lb.AddedAt < rb.AddedAt) {
				merged.AddedAt = lb.AddedAt
			} else if rb.AddedAt > 0 {
				merged.AddedAt = rb.AddedAt
			}
			if lb.LastReadAt > merged.LastReadAt {
				merged.LastReadAt = lb.LastReadAt
				merged.ProgressPercent = lb.ProgressPercent
			} else if rb.LastReadAt > merged.LastReadAt {
				merged.LastReadAt = rb.LastReadAt
				merged.ProgressPercent = rb.ProgressPercent
			}
			if lb.HasCover && !merged.HasCover {
				merged.HasCover = true
				merged.CoverExt = lb.CoverExt
			}
			if rb.HasCover && !merged.HasCover {
				merged.HasCover = true
				merged.CoverExt = rb.CoverExt
			}
			out.Books[h] = merged
		}
	}

	return out
}

// MergeBookState merges local and remote state/{hash}.json (progress, highlights, bookmarks).
func MergeBookState(local, remote *CloudBookState) *CloudBookState {
	hash := ""
	if local != nil && local.BookHash != "" {
		hash = local.BookHash
	} else if remote != nil {
		hash = remote.BookHash
	}

	out := &CloudBookState{
		SchemaVersion: 1,
		BookHash:      hash,
		UpdatedAt:     db.NowMillis(),
	}

	// 1. Merge reading progress (latest UpdatedAt wins)
	switch {
	case local != nil && local.Progress != nil && remote != nil && remote.Progress != nil:
		if remote.Progress.UpdatedAt > local.Progress.UpdatedAt {
			cp := *remote.Progress
			out.Progress = &cp
		} else {
			cp := *local.Progress
			out.Progress = &cp
		}
	case local != nil && local.Progress != nil:
		cp := *local.Progress
		out.Progress = &cp
	case remote != nil && remote.Progress != nil:
		cp := *remote.Progress
		out.Progress = &cp
	}

	// 2. Merge Highlights by ID (latest UpdatedAt wins, respecting tombstone Deleted)
	hlMap := make(map[string]db.Highlight)
	if local != nil {
		for _, h := range local.Highlights {
			hlMap[h.ID] = h
		}
	}
	if remote != nil {
		for _, rh := range remote.Highlights {
			if lh, ok := hlMap[rh.ID]; !ok || rh.UpdatedAt > lh.UpdatedAt {
				hlMap[rh.ID] = rh
			}
		}
	}
	out.Highlights = make([]db.Highlight, 0, len(hlMap))
	for _, h := range hlMap {
		out.Highlights = append(out.Highlights, h)
	}

	// 3. Merge Bookmarks by ID (latest UpdatedAt wins, respecting tombstone Deleted)
	bmMap := make(map[string]db.Bookmark)
	if local != nil {
		for _, b := range local.Bookmarks {
			bmMap[b.ID] = b
		}
	}
	if remote != nil {
		for _, rb := range remote.Bookmarks {
			if lb, ok := bmMap[rb.ID]; !ok || rb.UpdatedAt > lb.UpdatedAt {
				bmMap[rb.ID] = rb
			}
		}
	}
	out.Bookmarks = make([]db.Bookmark, 0, len(bmMap))
	for _, b := range bmMap {
		out.Bookmarks = append(out.Bookmarks, b)
	}

	return out
}
