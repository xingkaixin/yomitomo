package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
)

func (s *Store) ReadWeReadSettings(ctx context.Context) (WeReadSettings, string, error) {
	db, err := s.conn()
	if err != nil {
		return WeReadSettings{OpenMethod: "deeplink", SyncMode: "manual", Status: "idle"}, "", err
	}
	if !s.objectExists(ctx, "weread_accounts") {
		return WeReadSettings{OpenMethod: "deeplink", SyncMode: "manual", Status: "idle"}, "", nil
	}
	rows, err := db.Query(ctx, `
		SELECT coalesce(api_key_ref,''), open_method, sync_mode, status,
		       coalesce(message,''), coalesce(last_sync_at,''), coalesce(last_test_at,'')
		FROM weread_accounts LIMIT 1
	`)
	if err != nil || len(rows.Values) == 0 {
		return WeReadSettings{OpenMethod: "deeplink", SyncMode: "manual", Status: "idle"}, "", err
	}
	r := rows.Values[0]
	keyRef := asString(r[0])
	openMethod := asString(r[1])
	if openMethod == "" {
		openMethod = "deeplink"
	}
	syncMode := asString(r[2])
	if syncMode == "" {
		syncMode = "manual"
	}
	status := asString(r[3])
	if status == "" {
		status = "idle"
	}
	return WeReadSettings{
		Configured: keyRef != "",
		OpenMethod: openMethod,
		SyncMode:   syncMode,
		Status:     status,
		Message:    asString(r[4]),
		LastSyncAt: asString(r[5]),
		LastTestAt: asString(r[6]),
	}, keyRef, nil
}

func (s *Store) SaveWeReadAccount(ctx context.Context, keyRef, openMethod, syncMode, status, message, lastSyncAt, lastTestAt string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	if openMethod == "" {
		openMethod = "deeplink"
	}
	if syncMode == "" {
		syncMode = "manual"
	}
	if status == "" {
		status = "idle"
	}
	now := NowISO()
	_, err = db.Execute(ctx, `
		INSERT INTO weread_accounts (id, api_key_ref, open_method, sync_mode, skill_version, status, message, last_sync_at, last_test_at, updated_at)
		VALUES ('default', ?, ?, ?, '1.0.5', ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			api_key_ref = excluded.api_key_ref,
			open_method = excluded.open_method,
			sync_mode = excluded.sync_mode,
			status = excluded.status,
			message = excluded.message,
			last_sync_at = excluded.last_sync_at,
			last_test_at = excluded.last_test_at,
			updated_at = excluded.updated_at
	`, nullString(keyRef), openMethod, syncMode, status, nullString(message), nullString(lastSyncAt), nullString(lastTestAt), now)
	return err
}

func (s *Store) ListWeReadBooks(ctx context.Context) ([]WeReadBookRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "weread_books") {
		return []WeReadBookRecord{}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT book_id, title, coalesce(author,''), coalesce(cover,''), coalesce(intro,''),
		       review_count, note_count, bookmark_count, reading_progress,
		       marked_status, sort, current_chapter_uid, current_chapter_offset,
		       reading_time, record_reading_time, last_read_at, coalesce(synced_at,''), updated_at
		FROM weread_books ORDER BY coalesce(last_read_at, 0) DESC, updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	out := make([]WeReadBookRecord, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, scanWeReadBook(r))
	}
	return out, nil
}

func scanWeReadBook(r []any) WeReadBookRecord {
	return WeReadBookRecord{
		BookID:               asString(r[0]),
		Title:                asString(r[1]),
		Author:               asString(r[2]),
		Cover:                asString(r[3]),
		Intro:                asString(r[4]),
		ReviewCount:          int(asInt64(r[5])),
		NoteCount:            int(asInt64(r[6])),
		BookmarkCount:        int(asInt64(r[7])),
		ReadingProgress:      int(asInt64(r[8])),
		MarkedStatus:         asIntPtr(r[9]),
		Sort:                 asIntPtr(r[10]),
		CurrentChapterUID:    asIntPtr(r[11]),
		CurrentChapterOffset: asIntPtr(r[12]),
		ReadingTime:          asIntPtr(r[13]),
		RecordReadingTime:    asIntPtr(r[14]),
		LastReadAt:           asInt64Ptr(r[15]),
		SyncedAt:             asString(r[16]),
		UpdatedAt:            asString(r[17]),
	}
}

func (s *Store) ReadWeReadState(ctx context.Context) (WeReadState, error) {
	settings, _, err := s.ReadWeReadSettings(ctx)
	if err != nil {
		return WeReadState{}, err
	}
	books, err := s.ListWeReadBooks(ctx)
	if err != nil {
		return WeReadState{}, err
	}
	return WeReadState{Settings: settings, Books: books}, nil
}

func (s *Store) GetWeReadBookDetail(ctx context.Context, bookID string) (*WeReadBookDetail, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "weread_books") {
		return nil, nil
	}
	rows, err := db.Query(ctx, `
		SELECT book_id, title, coalesce(author,''), coalesce(cover,''), coalesce(intro,''),
		       review_count, note_count, bookmark_count, reading_progress,
		       marked_status, sort, current_chapter_uid, current_chapter_offset,
		       reading_time, record_reading_time, last_read_at, coalesce(synced_at,''), updated_at
		FROM weread_books WHERE book_id = ? LIMIT 1
	`, bookID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	detail := &WeReadBookDetail{
		Book:       scanWeReadBook(rows.Values[0]),
		Chapters:   []WeReadChapterRecord{},
		Highlights: []WeReadHighlightRecord{},
		Thoughts:   []WeReadThoughtRecord{},
	}
	if s.objectExists(ctx, "weread_chapters") {
		if rows, err := db.Query(ctx, `SELECT book_id, chapter_uid, chapter_idx, title, level, word_count FROM weread_chapters WHERE book_id = ? ORDER BY chapter_idx ASC`, bookID); err == nil {
			for _, r := range rows.Values {
				detail.Chapters = append(detail.Chapters, WeReadChapterRecord{
					BookID:     asString(r[0]),
					ChapterUID: int(asInt64(r[1])),
					ChapterIdx: int(asInt64(r[2])),
					Title:      asString(r[3]),
					Level:      int(asInt64(r[4])),
					WordCount:  asIntPtr(r[5]),
				})
			}
		}
	}
	if s.objectExists(ctx, "weread_highlights") {
		if rows, err := db.Query(ctx, `SELECT bookmark_id, book_id, chapter_uid, chapter_idx, coalesce(range,''), mark_text, color_style, create_time FROM weread_highlights WHERE book_id = ? ORDER BY chapter_uid ASC, create_time ASC`, bookID); err == nil {
			for _, r := range rows.Values {
				detail.Highlights = append(detail.Highlights, WeReadHighlightRecord{
					BookmarkID: asString(r[0]),
					BookID:     asString(r[1]),
					ChapterUID: int(asInt64(r[2])),
					ChapterIdx: asIntPtr(r[3]),
					Range:      asString(r[4]),
					MarkText:   asString(r[5]),
					ColorStyle: asIntPtr(r[6]),
					CreateTime: asInt64(r[7]),
				})
			}
		}
	}
	if s.objectExists(ctx, "weread_thoughts") {
		if rows, err := db.Query(ctx, `SELECT review_id, book_id, user_vid, author, chapter_uid, chapter_idx, coalesce(chapter_name,''), coalesce(range,''), coalesce(abstract,''), content, create_time FROM weread_thoughts WHERE book_id = ? ORDER BY create_time ASC`, bookID); err == nil {
			for _, r := range rows.Values {
				detail.Thoughts = append(detail.Thoughts, WeReadThoughtRecord{
					ReviewID:    asString(r[0]),
					BookID:      asString(r[1]),
					UserVID:     asInt64Ptr(r[2]),
					Author:      asRawJSON(r[3]),
					ChapterUID:  asIntPtr(r[4]),
					ChapterIdx:  asIntPtr(r[5]),
					ChapterName: asString(r[6]),
					Range:       asString(r[7]),
					Abstract:    asString(r[8]),
					Content:     asString(r[9]),
					CreateTime:  asInt64(r[10]),
				})
			}
		}
	}
	return detail, nil
}

func (s *Store) UpsertWeReadBooks(ctx context.Context, books []WeReadBookRecord) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	now := NowISO()
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		for _, b := range books {
			upd := b.UpdatedAt
			if upd == "" {
				upd = now
			}
			_, err := tx.Execute(`
				INSERT INTO weread_books (
					book_id, title, author, cover, intro, review_count, note_count, bookmark_count,
					reading_progress, marked_status, sort, current_chapter_uid, current_chapter_offset,
					reading_time, record_reading_time, last_read_at, synced_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(book_id) DO UPDATE SET
					title = excluded.title, author = excluded.author, cover = excluded.cover,
					intro = excluded.intro, review_count = excluded.review_count,
					note_count = excluded.note_count, bookmark_count = excluded.bookmark_count,
					reading_progress = excluded.reading_progress, marked_status = excluded.marked_status,
					sort = excluded.sort, current_chapter_uid = excluded.current_chapter_uid,
					current_chapter_offset = excluded.current_chapter_offset,
					reading_time = excluded.reading_time, record_reading_time = excluded.record_reading_time,
					last_read_at = excluded.last_read_at, synced_at = excluded.synced_at, updated_at = excluded.updated_at
			`, b.BookID, b.Title, nullString(b.Author), nullString(b.Cover), nullString(b.Intro),
				b.ReviewCount, b.NoteCount, b.BookmarkCount, b.ReadingProgress,
				nullIntPtr(b.MarkedStatus), nullIntPtr(b.Sort), nullIntPtr(b.CurrentChapterUID),
				nullIntPtr(b.CurrentChapterOffset), nullIntPtr(b.ReadingTime), nullIntPtr(b.RecordReadingTime),
				nullInt64Ptr(b.LastReadAt), nullString(b.SyncedAt), upd)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func requireWeReadAccount(tx *sqlite.Tx, ref string) error {
	rows, err := tx.Query("SELECT 1 FROM weread_accounts WHERE id='default' AND api_key_ref=?", ref)
	if err != nil {
		return err
	}
	if len(rows.Values) == 0 {
		return fmt.Errorf("WEREAD_CREDENTIAL_CHANGED")
	}
	return nil
}

func (s *Store) SaveWeReadLibrarySnapshot(ctx context.Context, details []WeReadBookDetail, authoritativeBookIDs []string, apiKeyRef string) (WeReadState, error) {
	if s.readOnly {
		return WeReadState{}, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return WeReadState{}, err
	}
	authSet := make(map[string]bool, len(authoritativeBookIDs))
	for _, id := range authoritativeBookIDs {
		if id != "" {
			authSet[id] = true
		}
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if err := requireWeReadAccount(tx, apiKeyRef); err != nil {
			return err
		}
		for _, d := range details {
			if !authSet[d.Book.BookID] {
				return fmt.Errorf("WEREAD_SYNC_SNAPSHOT_INCONSISTENT_DETAILS")
			}
			if err := upsertWeReadBookDetailTx(tx, d, now); err != nil {
				return err
			}
		}
		// Remove stale books absent from authoritativeBookIDs plus collection/pin references.
		if rows, qErr := tx.Query(`SELECT book_id FROM weread_books`); qErr == nil {
			for _, r := range rows.Values {
				bid := asString(r[0])
				if bid != "" && !authSet[bid] {
					if err := removeWeReadBookTx(tx, bid); err != nil {
						return err
					}
				}
			}
		}
		_, err := tx.Execute(`
			UPDATE weread_accounts SET status = 'connected', message = NULL, last_sync_at = ?, updated_at = ?
			WHERE id = 'default'
		`, now, now)
		return err
	})
	if err != nil {
		return WeReadState{}, err
	}
	return s.ReadWeReadState(ctx)
}

func (s *Store) SaveWeReadBookDetail(ctx context.Context, detail WeReadBookDetail, apiKeyRef string) (*WeReadBookDetail, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	hasNotes := len(detail.Highlights)+len(detail.Thoughts) > 0
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if err := requireWeReadAccount(tx, apiKeyRef); err != nil {
			return err
		}
		if !hasNotes {
			return removeWeReadBookTx(tx, detail.Book.BookID)
		}
		return upsertWeReadBookDetailTx(tx, detail, now)
	})
	if err != nil {
		return nil, err
	}
	if !hasNotes {
		return nil, nil
	}
	return s.GetWeReadBookDetail(ctx, detail.Book.BookID)
}

func upsertWeReadBookDetailTx(tx *sqlite.Tx, d WeReadBookDetail, now string) error {
	b := d.Book
	upd := b.UpdatedAt
	if upd == "" {
		upd = now
	}
	if _, err := tx.Execute(`
		INSERT INTO weread_books (
			book_id, title, author, cover, intro, review_count, note_count, bookmark_count,
			reading_progress, marked_status, sort, current_chapter_uid, current_chapter_offset,
			reading_time, record_reading_time, last_read_at, synced_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(book_id) DO UPDATE SET
			title = excluded.title, author = excluded.author, cover = excluded.cover,
			intro = excluded.intro, review_count = excluded.review_count,
			note_count = excluded.note_count, bookmark_count = excluded.bookmark_count,
			reading_progress = excluded.reading_progress, marked_status = excluded.marked_status,
			sort = excluded.sort, current_chapter_uid = excluded.current_chapter_uid,
			current_chapter_offset = excluded.current_chapter_offset,
			reading_time = excluded.reading_time, record_reading_time = excluded.record_reading_time,
			last_read_at = excluded.last_read_at, synced_at = excluded.synced_at, updated_at = excluded.updated_at
	`, b.BookID, b.Title, nullString(b.Author), nullString(b.Cover), nullString(b.Intro),
		b.ReviewCount, b.NoteCount, b.BookmarkCount, b.ReadingProgress,
		nullIntPtr(b.MarkedStatus), nullIntPtr(b.Sort), nullIntPtr(b.CurrentChapterUID),
		nullIntPtr(b.CurrentChapterOffset), nullIntPtr(b.ReadingTime), nullIntPtr(b.RecordReadingTime),
		nullInt64Ptr(b.LastReadAt), nullString(b.SyncedAt), upd); err != nil {
		return err
	}
	_, _ = tx.Execute(`DELETE FROM weread_chapters WHERE book_id = ?`, b.BookID)
	_, _ = tx.Execute(`DELETE FROM weread_highlights WHERE book_id = ?`, b.BookID)
	_, _ = tx.Execute(`DELETE FROM weread_thoughts WHERE book_id = ?`, b.BookID)
	for _, ch := range d.Chapters {
		if _, err := tx.Execute(`
			INSERT INTO weread_chapters (book_id, chapter_uid, chapter_idx, title, level, word_count)
			VALUES (?, ?, ?, ?, ?, ?)
		`, b.BookID, ch.ChapterUID, ch.ChapterIdx, ch.Title, ch.Level, nullIntPtr(ch.WordCount)); err != nil {
			return err
		}
	}
	for _, hl := range d.Highlights {
		if _, err := tx.Execute(`
			INSERT OR REPLACE INTO weread_highlights (bookmark_id, book_id, chapter_uid, chapter_idx, range, mark_text, color_style, create_time)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`, hl.BookmarkID, b.BookID, hl.ChapterUID, nullIntPtr(hl.ChapterIdx), nullString(hl.Range), hl.MarkText, nullIntPtr(hl.ColorStyle), hl.CreateTime); err != nil {
			return err
		}
	}
	for _, th := range d.Thoughts {
		if _, err := tx.Execute(`
			INSERT OR REPLACE INTO weread_thoughts (review_id, book_id, user_vid, author, chapter_uid, chapter_idx, chapter_name, range, abstract, content, create_time)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, th.ReviewID, b.BookID, nullInt64Ptr(th.UserVID), nullRawJSON(th.Author), nullIntPtr(th.ChapterUID), nullIntPtr(th.ChapterIdx),
			nullString(th.ChapterName), nullString(th.Range), nullString(th.Abstract), th.Content, th.CreateTime); err != nil {
			return err
		}
	}
	return nil
}

func removeWeReadBookTx(tx *sqlite.Tx, bookID string) error {
	_, _ = tx.Execute(`DELETE FROM collection_members WHERE member_kind = 'weread' AND member_id = ?`, bookID)
	_, _ = tx.Execute(`DELETE FROM library_pins WHERE target_kind = 'weread' AND target_id = ?`, bookID)
	_, _ = tx.Execute(`DELETE FROM weread_chapters WHERE book_id = ?`, bookID)
	_, _ = tx.Execute(`DELETE FROM weread_highlights WHERE book_id = ?`, bookID)
	_, _ = tx.Execute(`DELETE FROM weread_thoughts WHERE book_id = ?`, bookID)
	_, err := tx.Execute(`DELETE FROM weread_books WHERE book_id = ?`, bookID)
	return err
}

func (s *Store) SaveWeReadReadingStats(ctx context.Context, mode string, periodStart int64, sourceBaseTime *int64, payload json.RawMessage) (json.RawMessage, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	id := fmt.Sprintf("%s:%d", mode, periodStart)
	_, err = db.Execute(ctx, `
		INSERT INTO weread_reading_stats (id, mode, period_start, source_base_time, payload, fetched_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			source_base_time = excluded.source_base_time,
			payload = excluded.payload,
			fetched_at = excluded.fetched_at,
			updated_at = excluded.updated_at
	`, id, mode, periodStart, nullInt64Ptr(sourceBaseTime), string(payload), now, now)
	if err != nil {
		return nil, err
	}
	return s.ReadWeReadReadingStats(ctx)
}

func (s *Store) ReadWeReadReadingStats(ctx context.Context) (json.RawMessage, error) {
	db, err := s.conn()
	if err != nil {
		return json.RawMessage(`{"snapshots":[]}`), err
	}
	if !s.objectExists(ctx, "weread_reading_stats") {
		return json.RawMessage(`{"snapshots":[]}`), nil
	}
	rows, err := db.Query(ctx, `SELECT id, mode, period_start, source_base_time, payload, fetched_at FROM weread_reading_stats ORDER BY fetched_at DESC`)
	if err != nil {
		return json.RawMessage(`{"snapshots":[]}`), nil
	}
	type snap struct {
		ID             string          `json:"id"`
		Mode           string          `json:"mode"`
		PeriodStart    int64           `json:"periodStart"`
		SourceBaseTime *int64          `json:"sourceBaseTime,omitempty"`
		Data           json.RawMessage `json:"data"`
		FetchedAt      string          `json:"fetchedAt"`
	}
	snaps := make([]snap, 0, len(rows.Values))
	for _, r := range rows.Values {
		data := asRawJSON(r[4])
		if len(data) == 0 {
			continue
		}
		snaps = append(snaps, snap{
			ID:             asString(r[0]),
			Mode:           asString(r[1]),
			PeriodStart:    asInt64(r[2]),
			SourceBaseTime: asInt64Ptr(r[3]),
			Data:           data,
			FetchedAt:      asString(r[5]),
		})
	}
	b, _ := json.Marshal(map[string]any{"snapshots": snaps})
	return b, nil
}
