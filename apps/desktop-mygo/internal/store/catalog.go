package store

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

func (s *Store) ReadRecentReading(ctx context.Context) (*ArticleSummaryRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT id FROM articles
		WHERE reading_progress IS NOT NULL
		  AND (
		    (json_extract(reading_progress, '$.kind') = 'scroll' AND coalesce(json_extract(reading_progress, '$.progress'), 0) > 0 AND coalesce(json_extract(reading_progress, '$.progress'), 0) < 0.99)
		    OR (json_extract(reading_progress, '$.kind') = 'chapter' AND coalesce(json_extract(reading_progress, '$.bookProgress'), 0) > 0 AND coalesce(json_extract(reading_progress, '$.bookProgress'), 0) < 0.99)
		    OR (json_extract(reading_progress, '$.kind') = 'page' AND coalesce(json_extract(reading_progress, '$.pageCount'), 0) > 0 AND (coalesce(json_extract(reading_progress, '$.pageIndex'), 0) + 1.0) / json_extract(reading_progress, '$.pageCount') < 0.99)
		  )
		ORDER BY json_extract(reading_progress, '$.updatedAt') DESC
		LIMIT 1
	`)
	if err != nil || len(rows.Values) == 0 {
		return nil, nil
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
						SortTime: b.UpdatedAt, Pinned: pinSet["weread:"+b.BookID] != "",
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
				SortTime: b.UpdatedAt, Pinned: pinSet["weread:"+b.BookID] != "",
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
							Kind: "item", Source: "weread", Weread: &bCopy, SortTime: b.UpdatedAt,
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
				SortTime: b.UpdatedAt, Pinned: pinSet["weread:"+b.BookID] != "",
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
		if len(typeAllowed) > 0 && !typeAllowed[entityCatalogType(e)] {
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
			return strings.ToLower(entityTitle(a)) < strings.ToLower(entityTitle(b))
		case "progress":
			pa, pb := entityProgress(a), entityProgress(b)
			if pa != pb {
				return pa > pb
			}
			return a.SortTime > b.SortTime
		case "annotations":
			ca, cb := entityAnnotations(a), entityAnnotations(b)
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
	like := "%" + query + "%"
	out := make([]QuickSearchResult, 0, limit)

	// 1. Matching article titles
	rows, err := db.Query(ctx, `
		SELECT id, source_type, title, coalesce(excerpt,''), updated_at
		FROM articles
		WHERE title LIKE ? OR coalesce(byline,'') LIKE ? OR coalesce(excerpt,'') LIKE ?
		ORDER BY updated_at DESC LIMIT ?
	`, like, like, like, limit)
	if err == nil {
		for _, r := range rows.Values {
			id := asString(r[0])
			out = append(out, QuickSearchResult{
				Source: asString(r[1]), SourceID: id, Title: asString(r[2]),
				Kind: "title", ItemID: id, AnnotationID: nil,
				Excerpt: asString(r[3]), OccurredAt: asString(r[4]),
			})
		}
	}

	// 2. Matching annotations / highlights & distillations
	if len(out) < limit {
		annRows, err := db.Query(ctx, `
			SELECT an.id, an.article_id, a.source_type, a.title, an.anchor, coalesce(an.distillation_content,''), an.updated_at
			FROM annotations an
			INNER JOIN articles a ON a.id = an.article_id
			WHERE an.anchor LIKE ? OR coalesce(an.distillation_content,'') LIKE ?
			ORDER BY an.updated_at DESC LIMIT ?
		`, like, like, limit-len(out))
		if err == nil {
			for _, r := range annRows.Values {
				annID := asString(r[0])
				dist := asString(r[5])
				kind := "highlight"
				excerpt := extractAnchorExact(asRawJSON(r[4]))
				if dist != "" && strings.Contains(strings.ToLower(dist), strings.ToLower(query)) {
					kind = "distillation"
					excerpt = dist
				}
				out = append(out, QuickSearchResult{
					Source: asString(r[2]), SourceID: asString(r[1]), Title: asString(r[3]),
					Kind: kind, ItemID: annID, AnnotationID: &annID,
					Excerpt: excerpt, OccurredAt: asString(r[6]),
				})
			}
		}
	}

	// 3. Matching comments / thoughts
	if len(out) < limit {
		cmtRows, err := db.Query(ctx, `
			SELECT c.id, c.annotation_id, an.article_id, a.source_type, a.title, c.content, c.created_at
			FROM comments c
			INNER JOIN annotations an ON an.id = c.annotation_id
			INNER JOIN articles a ON a.id = an.article_id
			WHERE c.content LIKE ?
			ORDER BY c.created_at DESC LIMIT ?
		`, like, limit-len(out))
		if err == nil {
			for _, r := range cmtRows.Values {
				annID := asString(r[1])
				out = append(out, QuickSearchResult{
					Source: asString(r[3]), SourceID: asString(r[2]), Title: asString(r[4]),
					Kind: "thought", ItemID: asString(r[0]), AnnotationID: &annID,
					Excerpt: asString(r[5]), OccurredAt: asString(r[6]),
				})
			}
		}
	}

	// 4. Matching WeRead books
	if len(out) < limit && s.objectExists(ctx, "weread_books") {
		wrRows, err := db.Query(ctx, `
			SELECT book_id, title, coalesce(intro,''), updated_at
			FROM weread_books WHERE title LIKE ? OR coalesce(author,'') LIKE ?
			ORDER BY updated_at DESC LIMIT ?
		`, like, like, limit-len(out))
		if err == nil {
			for _, r := range wrRows.Values {
				id := asString(r[0])
				out = append(out, QuickSearchResult{
					Source: "weread", SourceID: id, Title: asString(r[1]),
					Kind: "title", ItemID: id, AnnotationID: nil,
					Excerpt: asString(r[2]), OccurredAt: asString(r[3]),
				})
			}
		}
	}

	return out, nil
}

func (s *Store) ListDistillations(ctx context.Context, query string, page, pageSize int) (DistillationLibraryListResult, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	db, err := s.conn()
	if err != nil {
		return DistillationLibraryListResult{}, err
	}
	rows, err := db.Query(ctx, `
		SELECT an.id, an.article_id, a.title, coalesce(a.byline,''), a.url, a.source_type,
		       an.anchor, coalesce(an.distillation_content,''), coalesce(an.distillation_published_at,''),
		       coalesce(an.distillation_updated_at, an.updated_at)
		FROM annotations an
		INNER JOIN articles a ON a.id = an.article_id
		WHERE an.distillation_status = 'published'
		ORDER BY coalesce(an.distillation_updated_at, an.updated_at) DESC
	`)
	if err != nil {
		return DistillationLibraryListResult{}, err
	}
	all := make([]DistillationLibraryItem, 0, len(rows.Values))
	for _, r := range rows.Values {
		all = append(all, DistillationLibraryItem{
			AnnotationID:  asString(r[0]),
			ArticleID:     asString(r[1]),
			ArticleTitle:  asString(r[2]),
			ArticleByline: asString(r[3]),
			SourceURL:     asString(r[4]),
			SourceType:    asString(r[5]),
			AnchorText:    extractAnchorExact(asRawJSON(r[6])),
			Content:       asString(r[7]),
			PublishedAt:   asString(r[8]),
			UpdatedAt:     asString(r[9]),
		})
	}
	unfiltered := len(all)
	q := strings.ToLower(strings.TrimSpace(query))
	filtered := all
	if q != "" {
		filtered = make([]DistillationLibraryItem, 0, len(all))
		for _, it := range all {
			if strings.Contains(strings.ToLower(it.ArticleTitle), q) ||
				strings.Contains(strings.ToLower(it.AnchorText), q) ||
				strings.Contains(strings.ToLower(it.Content), q) {
				filtered = append(filtered, it)
			}
		}
	}
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := filtered[start:end]
	if items == nil {
		items = []DistillationLibraryItem{}
	}
	return DistillationLibraryListResult{
		Items: items, Page: page, PageSize: pageSize, Query: strings.TrimSpace(query),
		TotalCount: total, UnfilteredCount: unfiltered,
	}, nil
}

func entityCatalogType(e LibraryCatalogEntity) string {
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

func entityTitle(e LibraryCatalogEntity) string {
	if e.Collection != nil {
		return e.Collection.Name
	}
	if e.Weread != nil {
		return e.Weread.Title
	}
	if e.Article != nil {
		return e.Article.Title
	}
	return ""
}

func entityProgress(e LibraryCatalogEntity) float64 {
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
		}
		if json.Unmarshal(e.Article.ReadingProgress, &p) == nil {
			switch p.Kind {
			case "scroll":
				return p.Progress
			case "chapter":
				return p.BookProgress
			case "page":
				if p.PageCount > 0 {
					return (p.PageIndex + 1) / p.PageCount
				}
			}
		}
	}
	return 0
}

func entityAnnotations(e LibraryCatalogEntity) int {
	if e.Weread != nil {
		return e.Weread.BookmarkCount + e.Weread.NoteCount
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
	prog := entityProgress(e)
	switch status {
	case "unread":
		return prog <= 0
	case "reading":
		return prog > 0 && prog < 0.99
	case "completed":
		return prog >= 0.99
	case "annotated":
		return entityAnnotations(e) > 0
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
