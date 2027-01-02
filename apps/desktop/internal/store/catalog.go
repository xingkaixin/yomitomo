package store

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

func ftsTrigramQuery(q string) string {
	return `"` + strings.ReplaceAll(q, `"`, `""`) + `"`
}

func canPrefilterRawJSON(q string) bool {
	for _, r := range q {
		if r < 0x20 || r == '"' || r == '\\' || r == '<' || r == '>' || r == '&' || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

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

type catalogSortable struct {
	entity      LibraryCatalogEntity
	titleLower  string
	progress    float64
	annotations int
}

func (s *Store) readArticleSourceCounts(ctx context.Context) (LibraryCatalogItemCounts, int, error) {
	var counts LibraryCatalogItemCounts
	if !s.objectExists(ctx, "articles") {
		return counts, 0, nil
	}
	db, err := s.conn()
	if err != nil {
		return counts, 0, err
	}
	rows, err := db.Query(ctx, `SELECT source_type, count(*) FROM articles GROUP BY source_type`)
	if err != nil {
		return counts, 0, err
	}
	total := 0
	for _, r := range rows.Values {
		n := int(asInt64(r[1]))
		total += n
		switch asString(r[0]) {
		case "", "web":
			counts.Web += n
		case "ebook":
			counts.Ebook += n
		case "pdf":
			counts.Pdf += n
		case "text":
			counts.Text += n
		}
	}
	return counts, total, nil
}

func (s *Store) countExistingArticles(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 || !s.objectExists(ctx, "articles") {
		return 0, nil
	}
	db, err := s.conn()
	if err != nil {
		return 0, err
	}
	total := 0
	const chunkSize = 500
	for start := 0; start < len(ids); start += chunkSize {
		chunk := ids[start:min(start+chunkSize, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := db.Query(ctx, `SELECT count(*) FROM articles WHERE id IN (`+sqlPlaceholders(len(chunk))+`)`, args...)
		if err != nil {
			return 0, err
		}
		if len(rows.Values) > 0 {
			total += int(asInt64(rows.Values[0][0]))
		}
	}
	return total, nil
}

func (s *Store) hydrateCatalogPage(
	ctx context.Context,
	pageSlice []LibraryCatalogEntity,
	membersByCol map[string][]CollectionMember,
	knownArticles map[string]ArticleSummaryRecord,
	wereadByID map[string]WeReadBookRecord,
) error {
	if len(pageSlice) == 0 {
		return nil
	}
	var missingMemberIDs []string
	seenMissing := map[string]bool{}
	for i := range pageSlice {
		if pageSlice[i].Kind != "col" || pageSlice[i].Collection == nil {
			continue
		}
		ms := membersByCol[pageSlice[i].Collection.ID]
		need := 4
		for _, m := range ms {
			if need <= 0 {
				break
			}
			if m.Member.Kind == "weread" {
				if _, ok := wereadByID[m.Member.ID]; ok {
					need--
				}
				continue
			}
			if m.Member.Kind == "article" {
				if _, ok := knownArticles[m.Member.ID]; ok {
					need--
					continue
				}
				if !seenMissing[m.Member.ID] {
					seenMissing[m.Member.ID] = true
					missingMemberIDs = append(missingMemberIDs, m.Member.ID)
				}
				need--
			}
		}
	}
	if len(missingMemberIDs) > 0 {
		fetched, err := s.listArticleMetadataByIDs(ctx, missingMemberIDs)
		if err != nil {
			return err
		}
		if knownArticles == nil {
			knownArticles = fetched
		} else {
			for k, v := range fetched {
				knownArticles[k] = v
			}
		}
	}
	var fallbackIDs []string
	for i := range pageSlice {
		if pageSlice[i].Kind != "col" || pageSlice[i].Collection == nil {
			continue
		}
		ms := membersByCol[pageSlice[i].Collection.ID]
		valid := 0
		for _, m := range ms {
			if m.Member.Kind == "article" {
				if _, ok := knownArticles[m.Member.ID]; ok {
					valid++
				}
			} else if m.Member.Kind == "weread" {
				if _, ok := wereadByID[m.Member.ID]; ok {
					valid++
				}
			}
		}
		if valid < 4 && len(ms) > 4 {
			for _, m := range ms {
				if m.Member.Kind == "article" {
					if _, ok := knownArticles[m.Member.ID]; !ok && !seenMissing[m.Member.ID] {
						seenMissing[m.Member.ID] = true
						fallbackIDs = append(fallbackIDs, m.Member.ID)
					}
				}
			}
		}
	}
	if len(fallbackIDs) > 0 {
		fetched, err := s.listArticleMetadataByIDs(ctx, fallbackIDs)
		if err != nil {
			return err
		}
		if knownArticles == nil {
			knownArticles = fetched
		} else {
			for k, v := range fetched {
				knownArticles[k] = v
			}
		}
	}
	for i := range pageSlice {
		if pageSlice[i].Kind != "col" || pageSlice[i].Collection == nil {
			continue
		}
		ms := membersByCol[pageSlice[i].Collection.ID]
		coverMembers := make([]LibraryCatalogEntity, 0, 4)
		for _, m := range ms {
			if len(coverMembers) >= 4 {
				break
			}
			if m.Member.Kind == "article" {
				if a, ok := knownArticles[m.Member.ID]; ok {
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
		pageSlice[i].CoverMembers = coverMembers
	}

	seenIDs := map[string]bool{}
	var pageArticleIDs []string
	collectID := func(a *ArticleSummaryRecord) {
		if a != nil && !seenIDs[a.ID] {
			seenIDs[a.ID] = true
			pageArticleIDs = append(pageArticleIDs, a.ID)
		}
	}
	for i := range pageSlice {
		collectID(pageSlice[i].Article)
		for j := range pageSlice[i].CoverMembers {
			collectID(pageSlice[i].CoverMembers[j].Article)
		}
	}
	if len(pageArticleIDs) == 0 {
		return nil
	}
	covers, err := s.readArticleCovers(ctx, pageArticleIDs)
	if err != nil {
		return err
	}
	counts, err := s.readArticleCountsForIDs(ctx, pageArticleIDs)
	if err != nil {
		return err
	}
	apply := func(a *ArticleSummaryRecord) {
		if a == nil {
			return
		}
		a.LeadImageURL = covers[a.ID]
		a.Counts = counts[a.ID]
	}
	for i := range pageSlice {
		apply(pageSlice[i].Article)
		for j := range pageSlice[i].CoverMembers {
			apply(pageSlice[i].CoverMembers[j].Article)
		}
	}
	return nil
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

	itemCounts, totalArticles, err := s.readArticleSourceCounts(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	allWeRead, err := s.ListWeReadBooks(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	itemCounts.Weread = len(allWeRead)

	cols, members, err := s.ReadCollectionsAndMembers(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}
	pins, err := s.ListPins(ctx)
	if err != nil {
		return LibraryCatalogListResult{}, err
	}

	wereadByID := make(map[string]WeReadBookRecord, len(allWeRead))
	for _, b := range allWeRead {
		wereadByID[b.BookID] = b
	}
	pinSet := make(map[string]string, len(pins))
	for _, p := range pins {
		pinSet[p.TargetKind+":"+p.TargetID] = p.PinnedAt
	}
	inAnyCollection := make(map[string]bool, len(members))
	membersByCol := make(map[string][]CollectionMember, len(cols))
	colArticleIDSet := make(map[string]bool)
	var colArticleIDs []string
	for _, m := range members {
		membersByCol[m.CollectionID] = append(membersByCol[m.CollectionID], m)
		inAnyCollection[m.Member.Kind+":"+m.Member.ID] = true
		if m.Member.Kind == "article" && !colArticleIDSet[m.Member.ID] {
			colArticleIDSet[m.Member.ID] = true
			colArticleIDs = append(colArticleIDs, m.Member.ID)
		}
	}

	makeColEntity := func(c Collection) LibraryCatalogEntity {
		cCopy := c
		ms := membersByCol[c.ID]
		latest := c.UpdatedAt
		for _, m := range ms {
			if m.AddedAt > latest {
				latest = m.AddedAt
			}
		}
		cnt := len(ms)
		return LibraryCatalogEntity{
			Kind: "col", Collection: &cCopy, MemberCount: &cnt,
			SortTime: latest, Pinned: pinSet["collection:"+c.ID] != "",
		}
	}

	// Default unfiltered recent library browse uses articles_updated_at_idx Top-K
	// instead of loading all articles into memory.
	if (input.Scope.Kind == "" || input.Scope.Kind == "library") && query == "" && statusFilter == "all" && len(input.Types) == 0 && sortMode == "recent" {
		validColArts, err := s.countExistingArticles(ctx, colArticleIDs)
		if err != nil {
			return LibraryCatalogListResult{}, err
		}
		standaloneWeRead := make([]WeReadBookRecord, 0, len(allWeRead))
		for _, b := range allWeRead {
			if !inAnyCollection["weread:"+b.BookID] {
				standaloneWeRead = append(standaloneWeRead, b)
			}
		}
		totalCount := len(cols) + (totalArticles - validColArts) + len(standaloneWeRead)
		start := (page - 1) * pageSize
		if start > totalCount {
			start = totalCount
		}
		end := min(start+pageSize, totalCount)
		if start >= end {
			return LibraryCatalogListResult{
				Entities:        []LibraryCatalogEntity{},
				ItemCounts:      itemCounts,
				Page:            page,
				PageSize:        pageSize,
				Query:           query,
				TotalCount:      totalCount,
				UnfilteredCount: totalCount,
			}, nil
		}

		var pinnedStandaloneIDs []string
		for _, p := range pins {
			if p.TargetKind == "article" && !inAnyCollection["article:"+p.TargetID] {
				pinnedStandaloneIDs = append(pinnedStandaloneIDs, p.TargetID)
			}
		}
		var pinnedArticles []ArticleSummaryRecord
		if len(pinnedStandaloneIDs) > 0 {
			args := make([]any, len(pinnedStandaloneIDs))
			for i, id := range pinnedStandaloneIDs {
				args[i] = id
			}
			pinnedArticles, err = s.listArticleMetadata(ctx, ` WHERE a.id IN (`+sqlPlaceholders(len(pinnedStandaloneIDs))+`) ORDER BY a.updated_at DESC`, args...)
			if err != nil {
				return LibraryCatalogListResult{}, err
			}
		}

		topUnpinned, err := s.listArticleMetadata(ctx, `
			WHERE NOT EXISTS (SELECT 1 FROM collection_members m WHERE m.member_kind = 'article' AND m.member_id = a.id)
			  AND NOT EXISTS (SELECT 1 FROM library_pins p WHERE p.target_kind = 'article' AND p.target_id = a.id)
			ORDER BY a.updated_at DESC
			LIMIT ?
		`, end)
		if err != nil {
			return LibraryCatalogListResult{}, err
		}

		candidates := make([]LibraryCatalogEntity, 0, len(cols)+len(pinnedArticles)+len(topUnpinned)+len(standaloneWeRead))
		for _, c := range cols {
			candidates = append(candidates, makeColEntity(c))
		}
		for _, a := range pinnedArticles {
			aCopy := a
			candidates = append(candidates, LibraryCatalogEntity{
				Kind: "item", Source: "article", Article: &aCopy, SortTime: a.UpdatedAt, Pinned: true,
			})
		}
		for _, a := range topUnpinned {
			aCopy := a
			candidates = append(candidates, LibraryCatalogEntity{
				Kind: "item", Source: "article", Article: &aCopy, SortTime: a.UpdatedAt, Pinned: false,
			})
		}
		for _, b := range standaloneWeRead {
			bCopy := b
			candidates = append(candidates, LibraryCatalogEntity{
				Kind: "item", Source: "weread", Weread: &bCopy,
				SortTime: b.libraryDate(), Pinned: pinSet["weread:"+b.BookID] != "",
			})
		}

		sort.SliceStable(candidates, func(i, j int) bool {
			if candidates[i].Pinned != candidates[j].Pinned {
				return candidates[i].Pinned
			}
			return candidates[i].SortTime > candidates[j].SortTime
		})

		pageEnd := min(end, len(candidates))
		pageStart := min(start, pageEnd)
		pageSlice := append([]LibraryCatalogEntity(nil), candidates[pageStart:pageEnd]...)
		if err := s.hydrateCatalogPage(ctx, pageSlice, membersByCol, nil, wereadByID); err != nil {
			return LibraryCatalogListResult{}, err
		}
		return LibraryCatalogListResult{
			Entities:        pageSlice,
			ItemCounts:      itemCounts,
			Page:            page,
			PageSize:        pageSize,
			Query:           query,
			TotalCount:      totalCount,
			UnfilteredCount: totalCount,
		}, nil
	}

	typeAllowed := map[string]bool{}
	var allowedArticleTypes []string
	if len(input.Types) > 0 {
		for _, t := range input.Types {
			typeAllowed[t] = true
			if t == "web" || t == "ebook" || t == "pdf" || t == "text" {
				allowedArticleTypes = append(allowedArticleTypes, t)
			}
		}
	}
	needArticles := len(typeAllowed) == 0 || len(allowedArticleTypes) > 0
	needWeRead := len(typeAllowed) == 0 || typeAllowed["weread"]
	needCols := statusFilter == "all" && (len(typeAllowed) == 0 || typeAllowed["collection"])

	var ftsMatches map[string]bool
	var ftsArticleIDs []string
	useFTSArticlePrefilter := false
	if query != "" && s.objectExists(ctx, "library_catalog_fts") {
		if db, err := s.conn(); err == nil {
			ftsMatches = make(map[string]bool)
			seenArt := map[string]bool{}
			if rows, err := db.Query(ctx, `SELECT kind, id FROM library_catalog_fts WHERE library_catalog_fts MATCH ?`, buildFTSQuery(query)); err == nil {
				for _, r := range rows.Values {
					kind, id := asString(r[0]), asString(r[1])
					ftsMatches[kind+":"+id] = true
					if kind == "article" && !seenArt[id] {
						seenArt[id] = true
						ftsArticleIDs = append(ftsArticleIDs, id)
					}
				}
			}
			if utf8.RuneCountInString(query) >= 3 {
				if len(strings.Fields(query)) == 1 {
					useFTSArticlePrefilter = len(ftsArticleIDs) <= 400
				} else if rows, err := db.Query(ctx, `SELECT kind, id FROM library_catalog_fts WHERE library_catalog_fts MATCH ?`, ftsTrigramQuery(query)); err == nil {
					for _, r := range rows.Values {
						if asString(r[0]) == "article" {
							id := asString(r[1])
							if !seenArt[id] {
								seenArt[id] = true
								ftsArticleIDs = append(ftsArticleIDs, id)
							}
						}
					}
					useFTSArticlePrefilter = len(ftsArticleIDs) <= 400
				}
			}
			if len(ftsMatches) == 0 {
				ftsMatches = nil
			}
		}
	}

	var annCounts map[string]int
	needAnnCounts := statusFilter == "annotated" || sortMode == "annotations"
	if needAnnCounts && needArticles {
		annCounts, err = s.readAnnotationCountsByArticle(ctx)
		if err != nil {
			return LibraryCatalogListResult{}, err
		}
	}

	buildTypeSQL := func(col string) (string, []any) {
		if len(typeAllowed) == 0 || len(allowedArticleTypes) == 4 {
			return "", nil
		}
		args := make([]any, 0, len(allowedArticleTypes))
		var clauses []string
		for _, t := range allowedArticleTypes {
			if t == "web" {
				clauses = append(clauses, "coalesce(nullif("+col+", ''), 'web') = 'web'")
			} else {
				clauses = append(clauses, col+" = ?")
				args = append(args, t)
			}
		}
		return "(" + strings.Join(clauses, " OR ") + ")", args
	}

	var (
		scopeEntities   []LibraryCatalogEntity
		unfilteredCount int
		knownArticles   map[string]ArticleSummaryRecord
	)
	switch input.Scope.Kind {
	case "collection":
		ms := membersByCol[input.Scope.CollectionID]
		artIDs := make([]string, 0, len(ms))
		for _, m := range ms {
			if m.Member.Kind == "article" {
				artIDs = append(artIDs, m.Member.ID)
			}
		}
		knownArticles, err = s.listArticleMetadataByIDs(ctx, artIDs)
		if err != nil {
			return LibraryCatalogListResult{}, err
		}
		for _, m := range ms {
			if m.Member.Kind == "article" {
				if a, ok := knownArticles[m.Member.ID]; ok {
					unfilteredCount++
					if !needArticles {
						continue
					}
					if annCounts != nil {
						a.Counts.AnnotationCount = annCounts[a.ID]
					}
					aCopy := a
					scopeEntities = append(scopeEntities, LibraryCatalogEntity{
						Kind: "item", Source: "article", Article: &aCopy,
						SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
					})
				}
			} else if m.Member.Kind == "weread" {
				if b, ok := wereadByID[m.Member.ID]; ok {
					unfilteredCount++
					if !needWeRead {
						continue
					}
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
		var colArtIDs []string
		wereadInCol := 0
		for _, m := range membersByCol[input.Scope.CollectionID] {
			key := m.Member.Kind + ":" + m.Member.ID
			if inThisCol[key] {
				continue
			}
			inThisCol[key] = true
			if m.Member.Kind == "article" {
				colArtIDs = append(colArtIDs, m.Member.ID)
			} else if m.Member.Kind == "weread" {
				if _, ok := wereadByID[m.Member.ID]; ok {
					wereadInCol++
				}
			}
		}
		validInCol, err := s.countExistingArticles(ctx, colArtIDs)
		if err != nil {
			return LibraryCatalogListResult{}, err
		}
		unfilteredCount = (totalArticles - validInCol) + (len(allWeRead) - wereadInCol)

		if needArticles {
			var conds []string
			var args []any
			conds = append(conds, `NOT EXISTS (SELECT 1 FROM collection_members m WHERE m.collection_id = ? AND m.member_kind = 'article' AND m.member_id = a.id)`)
			args = append(args, input.Scope.CollectionID)
			if tc, targs := buildTypeSQL("a.source_type"); tc != "" {
				conds = append(conds, tc)
				args = append(args, targs...)
			}
			if useFTSArticlePrefilter {
				if len(ftsArticleIDs) > 0 {
					conds = append(conds, `(a.id IN (`+sqlPlaceholders(len(ftsArticleIDs))+`) OR a.source_type = 'ebook')`)
					for _, id := range ftsArticleIDs {
						args = append(args, id)
					}
				} else {
					conds = append(conds, `a.source_type = 'ebook'`)
				}
			}
			arts, err := s.listArticleMetadata(ctx, ` WHERE `+strings.Join(conds, " AND ")+` ORDER BY a.updated_at DESC`, args...)
			if err != nil {
				return LibraryCatalogListResult{}, err
			}
			for _, a := range arts {
				if annCounts != nil {
					a.Counts.AnnotationCount = annCounts[a.ID]
				}
				aCopy := a
				scopeEntities = append(scopeEntities, LibraryCatalogEntity{
					Kind: "item", Source: "article", Article: &aCopy,
					SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
				})
			}
		}
		if needWeRead {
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
		}
	default: // "library"
		unfilteredMode := query == "" && statusFilter == "all" && len(input.Types) == 0
		if unfilteredMode {
			validColArts, err := s.countExistingArticles(ctx, colArticleIDs)
			if err != nil {
				return LibraryCatalogListResult{}, err
			}
			standaloneWRCount := 0
			for _, b := range allWeRead {
				if !inAnyCollection["weread:"+b.BookID] {
					standaloneWRCount++
				}
			}
			unfilteredCount = len(cols) + (totalArticles - validColArts) + standaloneWRCount
		} else {
			unfilteredCount = len(cols) + totalArticles + len(allWeRead)
		}

		if needCols {
			for _, c := range cols {
				scopeEntities = append(scopeEntities, makeColEntity(c))
			}
		}
		if needArticles {
			var conds []string
			var args []any
			if unfilteredMode {
				conds = append(conds, `NOT EXISTS (SELECT 1 FROM collection_members m WHERE m.member_kind = 'article' AND m.member_id = a.id)`)
			}
			if tc, targs := buildTypeSQL("a.source_type"); tc != "" {
				conds = append(conds, tc)
				args = append(args, targs...)
			}
			if useFTSArticlePrefilter {
				if len(ftsArticleIDs) > 0 {
					conds = append(conds, `(a.id IN (`+sqlPlaceholders(len(ftsArticleIDs))+`) OR a.source_type = 'ebook')`)
					for _, id := range ftsArticleIDs {
						args = append(args, id)
					}
				} else {
					conds = append(conds, `a.source_type = 'ebook'`)
				}
			}
			suffix := ` ORDER BY a.updated_at DESC`
			if len(conds) > 0 {
				suffix = ` WHERE ` + strings.Join(conds, " AND ") + suffix
			}
			arts, err := s.listArticleMetadata(ctx, suffix, args...)
			if err != nil {
				return LibraryCatalogListResult{}, err
			}
			for _, a := range arts {
				if annCounts != nil {
					a.Counts.AnnotationCount = annCounts[a.ID]
				}
				aCopy := a
				scopeEntities = append(scopeEntities, LibraryCatalogEntity{
					Kind: "item", Source: "article", Article: &aCopy,
					SortTime: a.UpdatedAt, Pinned: pinSet["article:"+a.ID] != "",
				})
			}
		}
		if needWeRead {
			for _, b := range allWeRead {
				if unfilteredMode && inAnyCollection["weread:"+b.BookID] {
					continue
				}
				bCopy := b
				scopeEntities = append(scopeEntities, LibraryCatalogEntity{
					Kind: "item", Source: "weread", Weread: &bCopy,
					SortTime: b.libraryDate(), Pinned: pinSet["weread:"+b.BookID] != "",
				})
			}
		}
	}

	qLower := strings.ToLower(query)
	filtered := make([]catalogSortable, 0, len(scopeEntities))
	for _, e := range scopeEntities {
		if len(typeAllowed) > 0 && !typeAllowed[e.CatalogType()] {
			continue
		}
		var prog float64
		hasProg := false
		if statusFilter != "all" {
			if e.Kind == "col" {
				continue
			}
			if statusFilter == "annotated" {
				if e.Annotations() <= 0 {
					continue
				}
			} else {
				prog = e.Progress()
				hasProg = true
				if !progressMatchesStatus(e.Source, prog, statusFilter) {
					continue
				}
			}
		}
		if query != "" && !entityMatchesQuery(e, qLower, ftsMatches) {
			continue
		}
		item := catalogSortable{entity: e}
		switch sortMode {
		case "title":
			item.titleLower = strings.ToLower(e.Title())
		case "progress":
			if hasProg {
				item.progress = prog
			} else {
				item.progress = e.Progress()
			}
		case "annotations":
			item.annotations = e.Annotations()
		}
		filtered = append(filtered, item)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		a, b := &filtered[i], &filtered[j]
		if a.entity.Pinned != b.entity.Pinned {
			return a.entity.Pinned
		}
		switch sortMode {
		case "title":
			return a.titleLower < b.titleLower
		case "progress":
			if a.progress != b.progress {
				return a.progress > b.progress
			}
			return a.entity.SortTime > b.entity.SortTime
		case "annotations":
			if a.annotations != b.annotations {
				return a.annotations > b.annotations
			}
			return a.entity.SortTime > b.entity.SortTime
		default:
			return a.entity.SortTime > b.entity.SortTime
		}
	})

	totalCount := len(filtered)
	start := (page - 1) * pageSize
	if start > totalCount {
		start = totalCount
	}
	end := min(start+pageSize, totalCount)
	pageSlice := make([]LibraryCatalogEntity, 0, end-start)
	for i := start; i < end; i++ {
		pageSlice = append(pageSlice, filtered[i].entity)
	}
	if err := s.hydrateCatalogPage(ctx, pageSlice, membersByCol, knownArticles, wereadByID); err != nil {
		return LibraryCatalogListResult{}, err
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

func (s *Store) evidenceFTSCoverage(ctx context.Context) (bool, string) {
	if !s.objectExists(ctx, "reading_memory_evidence_fts") ||
		!s.objectExists(ctx, "reading_memory_evidence_entries") ||
		!s.objectExists(ctx, "reading_memory_evidence_receipts") {
		return false, ""
	}
	db, err := s.conn()
	if err != nil {
		return false, ""
	}
	rows, err := db.Query(ctx, `
		SELECT
			(SELECT count(*) FROM annotations),
			(SELECT count(*) FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread'),
			(SELECT coalesce(max(projected_at), '') FROM reading_memory_evidence_receipts)
	`)
	if err != nil || len(rows.Values) == 0 {
		return false, ""
	}
	annCount := asInt64(rows.Values[0][0])
	recCount := asInt64(rows.Values[0][1])
	maxProj := asString(rows.Values[0][2])
	if annCount == 0 {
		return true, maxProj
	}
	if recCount < annCount || maxProj == "" {
		return false, ""
	}
	return true, maxProj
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

	useFTS := utf8.RuneCountInString(query) >= 3
	ftsQ := ftsTrigramQuery(query)
	hasMiddleDot := strings.Contains(query, "·")
	hasCatalogFTS := useFTS && s.objectExists(ctx, "library_catalog_fts")
	hasDistillFTS := useFTS && s.objectExists(ctx, "distillation_library_fts")
	useEvidenceFTS, maxProj := false, ""
	if useFTS {
		useEvidenceFTS, maxProj = s.evidenceFTSCoverage(ctx)
	}

	const titleExpr = `CASE WHEN a.source_type = 'ebook' THEN coalesce(nullif(json_extract(a.ebook_metadata, '$.displayTitle'), ''), a.title) ELSE a.title END`

	var ctes []string
	var branches []string
	if hasCatalogFTS {
		ctes = append(ctes, `fts_cat(kind, id) AS MATERIALIZED (
			SELECT kind, id FROM library_catalog_fts WHERE library_catalog_fts MATCH ?3
		)`)
	}
	if hasDistillFTS {
		ctes = append(ctes, `fts_dist(annotation_id) AS MATERIALIZED (
			SELECT annotation_id FROM distillation_library_fts WHERE distillation_library_fts MATCH ?3
		)`)
	}
	if useEvidenceFTS {
		ctes = append(ctes, `fts_ev(target_id, asset_type, source_comment_id) AS MATERIALIZED (
			SELECT e.target_id, e.asset_type, e.source_comment_id
			FROM reading_memory_evidence_fts f
			JOIN reading_memory_evidence_entries e ON e.id = f.entry_id
			WHERE reading_memory_evidence_fts MATCH ?3
		)`)
	}
	if hasCatalogFTS && !hasMiddleDot {
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, 'title', a.id, NULL,
				`+titleExpr+` || coalesce(' · ' || a.byline, ''), a.updated_at
			FROM fts_cat f
			CROSS JOIN articles a ON a.id = f.id
			WHERE f.kind = 'article'
				AND instr(lower(`+titleExpr+` || coalesce(' · ' || a.byline, '')), lower(?1)) > 0`)
	} else {
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, 'title', a.id, NULL,
				`+titleExpr+` || coalesce(' · ' || a.byline, ''), a.updated_at
			FROM articles a
			WHERE instr(lower(`+titleExpr+` || coalesce(' · ' || a.byline, '')), lower(?1)) > 0`)
	}

	if hasCatalogFTS {
		branches = append(branches, `
			SELECT 'collection', c.id, c.name, 'title', c.id, NULL, c.name, c.updated_at
			FROM fts_cat f
			CROSS JOIN collections c ON c.id = f.id
			WHERE f.kind = 'collection'
				AND instr(lower(c.name), lower(?1)) > 0`)
	} else {
		branches = append(branches, `
			SELECT 'collection', c.id, c.name, 'title', c.id, NULL, c.name, c.updated_at
			FROM collections c
			WHERE instr(lower(c.name), lower(?1)) > 0`)
	}

	if hasCatalogFTS && !hasMiddleDot {
		branches = append(branches, `
			SELECT 'weread', b.book_id, b.title, 'title', b.book_id, NULL,
				b.title || coalesce(' · ' || b.author, ''), b.updated_at
			FROM fts_cat f
			CROSS JOIN weread_books b ON b.book_id = f.id
			WHERE f.kind = 'weread'
				AND instr(lower(b.title || coalesce(' · ' || b.author, '')), lower(?1)) > 0`)
	} else {
		branches = append(branches, `
			SELECT 'weread', b.book_id, b.title, 'title', b.book_id, NULL,
				b.title || coalesce(' · ' || b.author, ''), b.updated_at
			FROM weread_books b
			WHERE instr(lower(b.title || coalesce(' · ' || b.author, '')), lower(?1)) > 0`)
	}

	if hasDistillFTS {
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, 'distillation', an.id, an.id, an.distillation_content,
				coalesce(an.distillation_published_at, an.distillation_updated_at, an.updated_at)
			FROM fts_dist f
			CROSS JOIN annotations an ON an.id = f.annotation_id
			CROSS JOIN articles a ON a.id = an.article_id
			WHERE an.distillation_status = 'published'
				AND instr(lower(an.distillation_content), lower(?1)) > 0`)
	} else {
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, 'distillation', an.id, an.id, an.distillation_content,
				coalesce(an.distillation_published_at, an.distillation_updated_at, an.updated_at)
			FROM annotations an
			JOIN articles a ON a.id = an.article_id
			WHERE an.distillation_status = 'published'
				AND instr(lower(an.distillation_content), lower(?1)) > 0`)
	}

	anchorPrefilter := ""
	if canPrefilterRawJSON(query) {
		anchorPrefilter = " AND instr(lower(an.anchor), lower(?1)) > 0"
	}
	if useEvidenceFTS {
		ctes = append(ctes, `recent_anns(id, article_id, author, anchor, created_at) AS MATERIALIZED (
			SELECT id, article_id, author, anchor, created_at FROM annotations WHERE updated_at > ?4
		)`)
		// Combine FTS hits with any freshly mutated annotations, queued projection jobs,
		// and comments whose projection text was superseded by a 'changed' review.
		evNotes := []string{
			`SELECT an.article_id, 'highlight', an.id, an.id, json_extract(an.anchor, '$.exact'), an.created_at
			 FROM fts_ev f
			 CROSS JOIN annotations an ON an.id = f.target_id
			 WHERE f.asset_type = 'annotation'
			   AND an.author = 'user'` + anchorPrefilter + `
			   AND instr(lower(json_extract(an.anchor, '$.exact')), lower(?1)) > 0`,
			`SELECT an.article_id, 'thought', c.id, an.id, c.content, c.created_at
			 FROM fts_ev f
			 CROSS JOIN comments c ON c.id = f.source_comment_id
			 CROSS JOIN annotations an ON an.id = c.annotation_id
			 WHERE f.asset_type = 'comment'
			   AND c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
			   AND instr(lower(c.content), lower(?1)) > 0`,
			`SELECT an.article_id, 'highlight', an.id, an.id, json_extract(an.anchor, '$.exact'), an.created_at
			 FROM recent_anns an
			 WHERE an.author = 'user'` + anchorPrefilter + `
			   AND instr(lower(json_extract(an.anchor, '$.exact')), lower(?1)) > 0`,
			`SELECT an.article_id, 'thought', c.id, an.id, c.content, c.created_at
			 FROM recent_anns an
			 CROSS JOIN comments c ON c.annotation_id = an.id
			 WHERE c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
			   AND instr(lower(c.content), lower(?1)) > 0`,
		}
		if s.objectExists(ctx, "reading_memory_projection_jobs") {
			evNotes = append(evNotes,
				`SELECT an.article_id, 'highlight', an.id, an.id, json_extract(an.anchor, '$.exact'), an.created_at
				 FROM reading_memory_projection_jobs j
				 CROSS JOIN annotations an ON an.id = j.target_id
				 WHERE j.target_type = 'annotation_thread' AND an.author = 'user'`+anchorPrefilter+`
				   AND instr(lower(json_extract(an.anchor, '$.exact')), lower(?1)) > 0`,
				`SELECT an.article_id, 'thought', c.id, an.id, c.content, c.created_at
				 FROM reading_memory_projection_jobs j
				 CROSS JOIN annotations an ON an.id = j.target_id
				 CROSS JOIN comments c ON c.annotation_id = an.id
				 WHERE j.target_type = 'annotation_thread'
				   AND c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
				   AND instr(lower(c.content), lower(?1)) > 0`,
			)
		}
		if s.objectExists(ctx, "reading_memory_reviews") {
			evNotes = append(evNotes,
				`SELECT an.article_id, 'thought', c.id, an.id, c.content, c.created_at
				 FROM reading_memory_reviews rv
				 CROSS JOIN comments c ON c.id = rv.asset_id
				 CROSS JOIN annotations an ON an.id = c.annotation_id
				 WHERE rv.asset_type = 'comment' AND rv.decision = 'changed'
				   AND c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
				   AND instr(lower(c.content), lower(?1)) > 0`,
			)
		}
		ctes = append(ctes, `ev_notes(article_id, kind, item_id, annotation_id, content, occurred_at) AS MATERIALIZED (
			`+strings.Join(evNotes, "\nUNION\n")+`
		)`)
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, n.kind, n.item_id, n.annotation_id, n.content, n.occurred_at
			FROM ev_notes n
			CROSS JOIN articles a ON a.id = n.article_id`)
	} else {
		branches = append(branches, `
			SELECT a.source_type, a.id, `+titleExpr+`, 'highlight', an.id, an.id,
				json_extract(an.anchor, '$.exact'), an.created_at
			FROM annotations an
			JOIN articles a ON a.id = an.article_id
			WHERE an.author = 'user'`+anchorPrefilter+`
				AND instr(lower(json_extract(an.anchor, '$.exact')), lower(?1)) > 0`,
			`SELECT a.source_type, a.id, `+titleExpr+`, 'thought', c.id, an.id, c.content, c.created_at
			FROM comments c
			JOIN annotations an ON an.id = c.annotation_id
			JOIN articles a ON a.id = an.article_id
			WHERE c.author = 'user' AND c.reply_to IS NULL AND coalesce(c.pending, 0) = 0
				AND instr(lower(c.content), lower(?1)) > 0`,
		)
	}

	branches = append(branches, `
		SELECT 'weread', b.book_id, b.title, 'highlight', h.bookmark_id, NULL, h.mark_text,
			coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
				CASE WHEN h.create_time > 10000000000 THEN h.create_time / 1000.0 ELSE nullif(h.create_time, 0) END, 'unixepoch'), b.updated_at)
		FROM weread_highlights h
		JOIN weread_books b ON b.book_id = h.book_id
		WHERE instr(lower(h.mark_text), lower(?1)) > 0`,
		`SELECT 'weread', b.book_id, b.title, 'thought', t.review_id, NULL, t.content,
			coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
				CASE WHEN t.create_time > 10000000000 THEN t.create_time / 1000.0 ELSE nullif(t.create_time, 0) END, 'unixepoch'), b.updated_at)
		FROM weread_thoughts t
		JOIN weread_books b ON b.book_id = t.book_id
		WHERE instr(lower(t.content), lower(?1)) > 0`,
	)

	ctes = append(ctes,
		`items(source, source_id, title, kind, item_id, annotation_id, content, occurred_at) AS (
			`+strings.Join(branches, "\nUNION ALL\n")+`
		)`,
		`matches AS (
			SELECT *, instr(lower(content), lower(?1)) AS pos FROM items
		)`,
	)
	sqlQuery := `WITH ` + strings.Join(ctes, ",\n") + `
		SELECT source, source_id, title, kind, item_id, annotation_id, occurred_at,
			CASE WHEN pos > 17 THEN '…' ELSE '' END || substr(content, max(1, pos - 16), length(?1) + 64)
		FROM matches WHERE pos > 0
		ORDER BY kind = 'title' DESC, occurred_at DESC, source, item_id LIMIT ?2
	`
	args := []any{query, limit}
	if hasCatalogFTS || hasDistillFTS || useEvidenceFTS {
		args = append(args, ftsQ)
		if useEvidenceFTS {
			args = append(args, maxProj)
		}
	}
	rows, err := db.Query(ctx, sqlQuery, args...)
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
		if utf8.RuneCountInString(query) >= 3 && s.objectExists(ctx, "distillation_library_fts") {
			filter += " AND an.id IN (SELECT annotation_id FROM distillation_library_fts WHERE distillation_library_fts MATCH ?) AND instr(lower(an.distillation_content), lower(?)) > 0"
			args = append(args, ftsTrigramQuery(query), query)
		} else {
			filter += " AND instr(lower(an.distillation_content), lower(?)) > 0"
			args = append(args, query)
		}
	}
	var total, unfiltered int
	if filter == "" {
		counts, err := db.Query(ctx, "SELECT count(*) FROM annotations an"+published)
		if err != nil {
			return DistillationLibraryListResult{}, err
		}
		total = int(asInt64(counts.Values[0][0]))
		unfiltered = total
	} else {
		counts, err := db.Query(ctx, "SELECT count(*), (SELECT count(*) FROM annotations an"+published+") FROM annotations an"+published+filter, args...)
		if err != nil {
			return DistillationLibraryListResult{}, err
		}
		total, unfiltered = int(asInt64(counts.Values[0][0])), int(asInt64(counts.Values[0][1]))
	}
	size := min(input.PageSize, 100)
	if size <= 0 {
		size = 12
	}
	page := max(1, min(input.Page, (total+size-1)/size))
	if total == 0 {
		return DistillationLibraryListResult{
			Items: []DistillationLibraryItem{}, Page: page, PageSize: size, Query: query, TotalCount: 0, UnfilteredCount: unfiltered,
		}, nil
	}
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

func progressMatchesStatus(source string, prog float64, status string) bool {
	complete := 0.99
	if source == "pdf" {
		complete = 1
	}
	switch status {
	case "unread":
		return prog <= 0
	case "reading":
		return prog > 0 && prog < complete
	case "completed":
		return prog >= complete
	default:
		return true
	}
}

func entityMatchesStatus(e LibraryCatalogEntity, status string) bool {
	if e.Kind == "col" {
		return false
	}
	if status == "annotated" {
		return e.Annotations() > 0
	}
	return progressMatchesStatus(e.Source, e.Progress(), status)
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
