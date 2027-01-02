package store

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

func (s *Store) ReadRecentReading(ctx context.Context) (*ArticleSummaryRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		WITH positions AS (
			SELECT id, source_type, json_extract(reading_progress, '$.updatedAt') AS last_read,
				CASE coalesce(json_extract(reading_progress, '$.kind'), source_type)
					WHEN 'scroll' THEN json_extract(reading_progress, '$.progress')
					WHEN 'chapter' THEN json_extract(reading_progress, '$.bookProgress')
					ELSE CASE WHEN source_type = 'pdf' AND NOT (
						json_extract(reading_progress, '$.pageIndex') = 0
						AND json_extract(reading_progress, '$.updatedAt') = created_at
					) THEN (1.0 + json_extract(reading_progress, '$.pageIndex')) / json_extract(reading_progress, '$.pageCount') END
				END AS ratio
			FROM articles WHERE reading_progress IS NOT NULL AND json_valid(reading_progress)
		)
		SELECT id FROM positions
		WHERE ratio > 0 AND ratio < CASE WHEN source_type = 'pdf' THEN 1.0 ELSE 0.99 END
		ORDER BY last_read DESC
		LIMIT 1
	`)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return s.GetArticleSummary(ctx, asString(rows.Values[0][0]))
}

func (s *Store) ListLibraryCatalog(ctx context.Context, input LibraryCatalogListInput) (LibraryCatalogListResult, error) {
	page := input.Page
	if page <= 0 {
		page = 1
	}
	pageSize := input.PageSize
	if pageSize <= 0 {
		pageSize = 12
	}
	if pageSize > 100 {
		pageSize = 100
	}
	sortMode := input.Sort
	if sortMode == "" {
		sortMode = "recent"
	}
	statusFilter := input.Status
	if statusFilter == "" {
		statusFilter = "all"
	}
	query := strings.TrimSpace(input.Query)

	allArticles, err := s.ListAllArticleSummaries(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	allWeRead, err := s.ListWeReadBooks(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	cols, members, err := s.ReadCollectionsAndMembers(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	pins, err := s.ListPins(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}

	itemCounts := LibraryCatalogItemCounts{Weread: len(allWeRead)}
	articleByID := make(map[string]ArticleSummaryRecord, len(allArticles))
	for _, a := range allArticles {
		articleByID[a.ID] = a
		switch a.SourceType {
		case "web":
			itemCounts.Web++
		case "ebook":
			itemCounts.Ebook++
		case "pdf":
			itemCounts.Pdf++
		case "text":
			itemCounts.Text++
		}
	}
	wereadByID := make(map[string]WeReadBookRecord, len(allWeRead))
	for _, b := range allWeRead {
		wereadByID[b.BookID] = b
	}

	pinSet := make(map[string]string, len(pins))
	for _, p := range pins {
		pinSet[p.TargetKind+":"+p.TargetID] = p.PinnedAt
	}

	inAnyCollection := make(map[string]bool)
	membersByCol := make(map[string][]CollectionMember)
	for _, m := range members {
		membersByCol[m.CollectionID] = append(membersByCol[m.CollectionID], m)
		inAnyCollection[m.Member.Kind+":"+m.Member.ID] = true
	}

	// Build candidate entities according to scope.
	var scopeEntities []LibraryCatalogEntity
	switch input.Scope.Kind {
	case "collection":
		for _, m := range membersByCol[input.Scope.CollectionID] {
			if m.Member.Kind == "article" {
				if a, ok := articleByID[m.Member.ID]; ok {
					aCopy := a
					scopeEntities = append(scopeEntities, LibraryCatalogEntity{
						Kind: "item", Source: "article", Article: &aCopy,
						SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
					})
				}
			} else if m.Member.Kind == "weread" {
				if b, ok := wereadByID[m.Member.ID]; ok {
					bCopy := b
					scopeEntities = append(scopeEntities, LibraryCatalogEntity{
						Kind: "item", Source: "weread", Weread: &bCopy,
						SortTime: b.libraryDate(), Pinned: pinSet["weread:"+b.BookID] != "",
					})
				}
			}
		}
	case "picker":
		inThisCol := map[string]bool{}
		for _, m := range membersByCol[input.Scope.CollectionID] {
			inThisCol[m.Member.Kind+":"+m.Member.ID] = true
		}
		for _, a := range allArticles {
			if inThisCol["article:"+a.ID] {
				continue
			}
			aCopy := a
			scopeEntities = append(scopeEntities, LibraryCatalogEntity{
				Kind: "item", Source: "article", Article: &aCopy,
				SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
			})
		}
		for _, b := range allWeRead {
			if inThisCol["weread:"+b.BookID] {
				continue
			}
			bCopy := b
			scopeEntities = append(scopeEntities, LibraryCatalogEntity{
				Kind: "item", Source: "weread", Weread: &bCopy,
				SortTime: b.libraryDate(), Pinned: pinSet["weread:"+b.BookID] != "",
			})
		}
	default: // "library"
		for _, c := range cols {
			cCopy := c
			ms := membersByCol[c.ID]
			coverMembers := make([]LibraryCatalogEntity, 0, 4)
			latest := c.UpdatedAt
			for _, m := range ms {
				if m.AddedAt > latest {
					latest = m.AddedAt
				}
				if len(coverMembers) >= 4 {
					continue
				}
				if m.Member.Kind == "article" {
					if a, ok := articleByID[m.Member.ID]; ok {
						aCopy := a
						coverMembers = append(coverMembers, LibraryCatalogEntity{
							Kind: "item", Source: "article", Article: &aCopy, SortTime: a.UpdatedAt,
						})
					}
				} else if m.Member.Kind == "weread" {
					if b, ok := wereadByID[m.Member.ID]; ok {
						bCopy := b
						coverMembers = append(coverMembers, LibraryCatalogEntity{
							Kind: "item", Source: "weread", Weread: &bCopy, SortTime: b.libraryDate(),
						})
					}
				}
			}
			cnt := len(ms)
			scopeEntities = append(scopeEntities, LibraryCatalogEntity{
				Kind: "col", Collection: &cCopy, CoverMembers: coverMembers, MemberCount: &cnt,
				SortTime: latest, Pinned: pinSet["collection:"+c.ID] != "",
			})
		}
		for _, a := range allArticles {
			if inAnyCollection["article:"+a.ID] && query == "" && statusFilter == "all" && len(input.Types) == 0 {
				continue
			}
			aCopy := a
			scopeEntities = append(scopeEntities, LibraryCatalogEntity{
				Kind: "item", Source: "article", Article: &aCopy,
				SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
			})
		}
		for _, b := range allWeRead {
			if inAnyCollection["weread:"+b.BookID] && query == "" && statusFilter == "all" && len(input.Types) == 0 {
				continue
			}
			bCopy := b
			scopeEntities = append(scopeEntities, LibraryCatalogEntity{
				Kind: "item", Source: "weread", Weread: &bCopy,
				SortTime: b.libraryDate(), Pinned: pinSet["weread:"+b.BookID] != "",
			})
		}
	}

	unfilteredCount := len(scopeEntities)
	typeAllowed := map[string]bool{}
	if len(input.Types) > 0 {
		for _, t := range input.Types {
			typeAllowed[t] = true
		}
	}

	// Optional FTS5 lookup for fast matching when query is non-empty.
	var ftsMatches map[string]bool
	if query != "" && s.objectExists(ctx, "library_catalog_fts") {
		if db, err := s.conn(); err == nil {
			if rows, err := db.Query(ctx, `SELECT kind, id FROM library_catalog_fts WHERE library_catalog_fts MATCH ?`, buildFTSQuery(query)); err == nil && len(rows.Values) > 0 {
				ftsMatches = make(map[string]bool, len(rows.Values))
				for _, r := range rows.Values {
					ftsMatches[asString(r[0])+":"+asString(r[1])] = true
				}
			}
		}
	}

	qLower := strings.ToLower(query)
	filtered := make([]LibraryCatalogEntity, 0, len(scopeEntities))
	for _, e := range scopeEntities {
		if len(typeAllowed) > 0 && !typeAllowed[e.CatalogType()] {
			continue
		}
		if statusFilter != "all" && !entityMatchesStatus(e, statusFilter) {
			continue
		}
		if query != "" && !entityMatchesQuery(e, qLower, ftsMatches) {
			continue
		}
		filtered = append(filtered, e)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		if a.Pinned != b.Pinned {
			return a.Pinned
		}
		switch sortMode {
		case "title":
			return strings.ToLower(a.Title()) < strings.ToLower(b.Title())
		case "progress":
			pa, pb := a.Progress(), b.Progress()
			if pa != pb {
				return pa > pb
			}
			return a.SortTime > b.SortTime
		case "annotations":
			ca, cb := a.Annotations(), b.Annotations()
			if ca != cb {
				return ca > cb
			}
			return a.SortTime > b.SortTime
		default:
			return a.SortTime > b.SortTime
		}
	})

	totalCount := len(filtered)
	start := (page - 1) * pageSize
	if start > totalCount {
		start = totalCount
	}
	end := start + pageSize
	if end > totalCount {
		end = totalCount
	}
	pageSlice := filtered[start:end]
	if pageSlice == nil {
		pageSlice = []LibraryCatalogEntity{}
	}

	return LibraryCatalogListResult{
		Entities:        pageSlice,
		ItemCounts:      itemCounts,
		Page:            page,
		PageSize:        pageSize,
		Query:           query,
		TotalCount:      totalCount,
		UnfilteredCount: unfilteredCount,
	}, nil
}

func (s *Store) QuickSearch(ctx context.Context, query string, limit int) ([]QuickSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []QuickSearchResult{}, nil
	}
	if limit <= 0 {
		limit = 20
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		WITH titles AS (
			SELECT id, source_type AS source, byline, updated_at,
				CASE WHEN source_type = 'ebook' THEN coalesce(nullif(json_extract(ebook_metadata, '$.displayTitle'), ''), title) ELSE title END AS title
			FROM articles
		), notes(article_id, kind, item_id, annotation_id, content, occurred_at) AS (
			SELECT article_id, 'highlight', id, id, json_extract(anchor, '$.exact'), created_at
			FROM annotations WHERE author = 'user'
			UNION ALL
			SELECT a.article_id, 'thought', c.id, a.id, c.content, c.created_at
			FROM comments c JOIN annotations a ON a.id = c.annotation_id
			WHERE c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
			UNION ALL
			SELECT article_id, 'distillation', id, id, distillation_content,
				coalesce(distillation_published_at, distillation_updated_at, updated_at)
			FROM annotations WHERE distillation_status = 'published'
		), synced(book_id, kind, item_id, content, created) AS (
			SELECT book_id, 'highlight', bookmark_id, mark_text, create_time FROM weread_highlights
			UNION ALL
			SELECT book_id, 'thought', review_id, content, create_time FROM weread_thoughts
		), items(source, source_id, title, kind, item_id, annotation_id, content, occurred_at) AS (
			SELECT source, id, title, 'title', id, NULL, title || coalesce(' · ' || byline, ''), updated_at FROM titles
			UNION ALL
			SELECT 'collection', id, name, 'title', id, NULL, name, updated_at FROM collections
			UNION ALL
			SELECT 'weread', book_id, title, 'title', book_id, NULL, title || coalesce(' · ' || author, ''), updated_at FROM weread_books
			UNION ALL
			SELECT t.source, t.id, t.title, n.kind, n.item_id, n.annotation_id, n.content, n.occurred_at
			FROM notes n JOIN titles t ON t.id = n.article_id
			UNION ALL
			SELECT 'weread', b.book_id, b.title, s.kind, s.item_id, NULL, s.content,
				coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
					CASE WHEN created > 10000000000 THEN created / 1000.0 ELSE nullif(created, 0) END, 'unixepoch'), b.updated_at)
			FROM synced s JOIN weread_books b ON b.book_id = s.book_id
		), matches AS (SELECT *, instr(lower(content), lower(?1)) AS pos FROM items)
		SELECT source, source_id, title, kind, item_id, annotation_id, occurred_at,
			CASE WHEN pos > 17 THEN '…' ELSE '' END || substr(content, max(1, pos - 16), length(?1) + 64)
		FROM matches WHERE pos > 0
		ORDER BY kind = 'title' DESC, occurred_at DESC, source, item_id LIMIT ?2
	`, query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]QuickSearchResult, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, QuickSearchResult{
			Source: asString(r[0]), SourceID: asString(r[1]), Title: asString(r[2]),
			Kind: asString(r[3]), ItemID: asString(r[4]), AnnotationID: asStringPtr(r[5]),
			OccurredAt: asString(r[6]), Excerpt: asString(r[7]),
		})
	}
	return out, nil
}

type DistillationLibraryInput struct {
	Query    string       `json:"query"`
	Page     int          `json:"page"`
	PageSize int          `json:"pageSize"`
	Scope    LibraryScope `json:"scope"`
}

func (s *Store) ListDistillations(ctx context.Context, input DistillationLibraryInput) (DistillationLibraryListResult, error) {
	db, err := s.conn()
	if err != nil {
		return DistillationLibraryListResult{}, err
	}
	query := strings.TrimSpace(input.Query)
	const published = " WHERE an.distillation_status = 'published' AND trim(an.distillation_content) <> ''"
	filter := ""
	var args []any
	switch input.Scope.Kind {
	case "collection":
		filter = " AND an.article_id IN (SELECT member_id FROM collection_members WHERE collection_id = ? AND member_kind = 'article')"
		args = append(args, input.Scope.CollectionID)
	case "sources":
		sources, err := json.Marshal(input.Scope.Sources)
		if err != nil {
			return DistillationLibraryListResult{}, err
		}
		filter = " AND an.article_id IN (SELECT json_extract(value, '$.id') FROM json_each(?) WHERE json_extract(value, '$.kind') = 'article')"
		args = append(args, string(sources))
	}
	if query != "" {
		filter += " AND instr(lower(an.distillation_content), lower(?)) > 0"
		args = append(args, query)
	}
	counts, err := db.Query(ctx, "SELECT count(*), (SELECT count(*) FROM annotations an"+published+") FROM annotations an"+published+filter, args...)
	if err != nil {
		return DistillationLibraryListResult{}, err
	}
	total, unfiltered := int(asInt64(counts.Values[0][0])), int(asInt64(counts.Values[0][1]))
	size := min(input.PageSize, 100)
	if size <= 0 {
		size = 12
	}
	page := max(1, min(input.Page, (total+size-1)/size))
	rows, err := db.Query(ctx, `
		SELECT an.id, an.article_id, a.title, a.byline,
			CASE WHEN a.source_type = 'web' THEN coalesce(nullif(a.canonical_url,''), a.url) END,
			a.source_type, an.anchor, an.distillation_content, an.distillation_published_at,
			coalesce(nullif(an.distillation_updated_at, ''), an.updated_at)
		FROM annotations an JOIN articles a ON a.id = an.article_id`+published+filter+`
		ORDER BY an.distillation_updated_at DESC, an.updated_at DESC, an.id DESC LIMIT ? OFFSET ?
	`, append(args, size, (page-1)*size)...)
	if err != nil {
		return DistillationLibraryListResult{}, err
	}
	items := make([]DistillationLibraryItem, 0, len(rows.Values))
	for _, r := range rows.Values {
		items = append(items, DistillationLibraryItem{
			AnnotationID: asString(r[0]), ArticleID: asString(r[1]), ArticleTitle: asString(r[2]),
			ArticleByline: asString(r[3]), SourceURL: asString(r[4]), SourceType: asString(r[5]),
			AnchorText: extractAnchorExact(asRawJSON(r[6])), Content: asString(r[7]),
			PublishedAt: asString(r[8]), UpdatedAt: asString(r[9]),
		})
	}
	return DistillationLibraryListResult{
		Items: items, Page: page, PageSize: size, Query: query, TotalCount: total, UnfilteredCount: unfiltered,
	}, nil
}

func (e LibraryCatalogEntity) CatalogType() string {
	if e.Kind == "col" {
		return "collection"
	}
	if e.Source == "weread" {
		return "weread"
	}
	if e.Article != nil {
		return e.Article.SourceType
	}
	return "web"
}

func (e LibraryCatalogEntity) Title() string {
	if e.Collection != nil {
		return e.Collection.Name
	}
	if e.Weread != nil {
		return e.Weread.Title
	}
	if e.Article != nil {
		return e.Article.DisplayTitle()
	}
	return ""
}

func (e LibraryCatalogEntity) Progress() float64 {
	if e.Weread != nil {
		return float64(e.Weread.ReadingProgress) / 100.0
	}
	if e.Article != nil && len(e.Article.ReadingProgress) > 0 {
		var p struct {
			Kind         string  `json:"kind"`
			Progress     float64 `json:"progress"`
			BookProgress float64 `json:"bookProgress"`
			PageIndex    float64 `json:"pageIndex"`
			PageCount    float64 `json:"pageCount"`
			UpdatedAt    string  `json:"updatedAt"`
		}
		if json.Unmarshal(e.Article.ReadingProgress, &p) == nil {
			switch p.Kind {
			case "scroll":
				return p.Progress
			case "chapter":
				return p.BookProgress
			case "page", "":
				if p.PageIndex == 0 && p.UpdatedAt == e.Article.CreatedAt {
					return 0
				}
				if p.PageCount > 0 {
					return (p.PageIndex + 1) / p.PageCount
				}
			}
		}
	}
	return 0
}

func (b WeReadBookRecord) libraryDate() string {
	if b.LastReadAt == nil || *b.LastReadAt <= 0 {
		return b.UpdatedAt
	}
	seconds := *b.LastReadAt
	if seconds >= 1_000_000_000_000 {
		seconds /= 1000
	}
	return time.Unix(seconds, 0).UTC().Format("2006-01-02T15:04:05.000Z")
}

func (e LibraryCatalogEntity) Annotations() int {
	if e.Weread != nil {
		return e.Weread.NoteCount
	}
	if e.Article != nil {
		return e.Article.Counts.AnnotationCount
	}
	return 0
}

func entityMatchesStatus(e LibraryCatalogEntity, status string) bool {
	if e.Kind == "col" {
		return false
	}
	prog := e.Progress()
	complete := 0.99
	if e.Source == "pdf" {
		complete = 1
	}
	switch status {
	case "unread":
		return prog <= 0
	case "reading":
		return prog > 0 && prog < complete
	case "completed":
		return prog >= complete
	case "annotated":
		return e.Annotations() > 0
	default:
		return true
	}
}

func entityMatchesQuery(e LibraryCatalogEntity, qLower string, fts map[string]bool) bool {
	if fts != nil {
		switch {
		case e.Collection != nil && fts["collection:"+e.Collection.ID]:
			return true
		case e.Article != nil && fts["article:"+e.Article.ID]:
			return true
		case e.Weread != nil && fts["weread:"+e.Weread.BookID]:
			return true
		}
	}
	if e.Collection != nil {
		return strings.Contains(strings.ToLower(e.Collection.Name), qLower) ||
			strings.Contains(strings.ToLower(e.Collection.Desc), qLower)
	}
	if e.Weread != nil {
		return strings.Contains(strings.ToLower(e.Weread.Title), qLower) ||
			strings.Contains(strings.ToLower(e.Weread.Author), qLower)
	}
	if e.Article != nil {
		return strings.Contains(strings.ToLower(e.Article.Title), qLower) ||
			e.Article.Ebook != nil && strings.Contains(strings.ToLower(e.Article.DisplayTitle()), qLower) ||
			strings.Contains(strings.ToLower(e.Article.Byline), qLower) ||
			strings.Contains(strings.ToLower(e.Article.Excerpt), qLower) ||
			strings.Contains(strings.ToLower(e.Article.SiteName), qLower)
	}
	return false
}

func extractAnchorExact(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var a struct {
		Exact string `json:"exact"`
		Quote string `json:"quote"`
	}
	if json.Unmarshal(raw, &a) == nil {
		if a.Exact != "" {
			return a.Exact
		}
		return a.Quote
	}
	return ""
}
