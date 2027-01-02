package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func aiReviewDatesFallback(raw string, emit func(string)) {
	var sessions []struct {
		Messages []struct {
			Author    json.RawMessage
			CreatedAt string
		}
	}
	if json.Unmarshal([]byte(raw), &sessions) != nil {
		return
	}
	for _, session := range sessions {
		for _, msg := range session.Messages {
			if string(msg.Author) == `"ai"` {
				emit(msg.CreatedAt)
			}
		}
	}
}

// Fast zero-alloc parser for the canonical [{"messages":[{"author":"ai","createdAt":"..."}]}]
// payload written by reviewAuthors; falls back to encoding/json on escapes or unusual forms.
func scanAIReviewDates(raw string, emit func(string)) {
	if raw == "" {
		return
	}
	if !strings.Contains(raw, `"ai"`) {
		if strings.Contains(raw, `\u`) {
			aiReviewDatesFallback(raw, emit)
		}
		return
	}
	var pending []string
	if !tryScanAIReviewDates(raw, &pending) {
		aiReviewDatesFallback(raw, emit)
		return
	}
	for _, d := range pending {
		emit(d)
	}
}

type fastJSONScanner struct {
	s string
	i int
}

func (j *fastJSONScanner) skipWS() {
	for j.i < len(j.s) {
		switch j.s[j.i] {
		case ' ', '\t', '\n', '\r':
			j.i++
		default:
			return
		}
	}
}

func (j *fastJSONScanner) readString() (string, bool) {
	j.skipWS()
	if j.i >= len(j.s) || j.s[j.i] != '"' {
		return "", false
	}
	j.i++
	start := j.i
	for j.i < len(j.s) {
		c := j.s[j.i]
		if c == '"' {
			val := j.s[start:j.i]
			j.i++
			return val, true
		}
		if c == '\\' || c < 0x20 {
			return "", false
		}
		j.i++
	}
	return "", false
}

func (j *fastJSONScanner) skipString() bool {
	j.skipWS()
	if j.i >= len(j.s) || j.s[j.i] != '"' {
		return false
	}
	j.i++
	for j.i < len(j.s) {
		c := j.s[j.i]
		if c == '"' {
			j.i++
			return true
		}
		if c == '\\' {
			j.i += 2
			if j.i > len(j.s) {
				return false
			}
			continue
		}
		if c < 0x20 {
			return false
		}
		j.i++
	}
	return false
}

func (j *fastJSONScanner) skipValue() bool {
	j.skipWS()
	if j.i >= len(j.s) {
		return false
	}
	switch j.s[j.i] {
	case '"':
		return j.skipString()
	case '{':
		j.i++
		j.skipWS()
		if j.i < len(j.s) && j.s[j.i] == '}' {
			j.i++
			return true
		}
		for {
			if !j.skipString() {
				return false
			}
			j.skipWS()
			if j.i >= len(j.s) || j.s[j.i] != ':' {
				return false
			}
			j.i++
			if !j.skipValue() {
				return false
			}
			j.skipWS()
			if j.i >= len(j.s) {
				return false
			}
			if j.s[j.i] == ',' {
				j.i++
				continue
			}
			if j.s[j.i] == '}' {
				j.i++
				return true
			}
			return false
		}
	case '[':
		j.i++
		j.skipWS()
		if j.i < len(j.s) && j.s[j.i] == ']' {
			j.i++
			return true
		}
		for {
			if !j.skipValue() {
				return false
			}
			j.skipWS()
			if j.i >= len(j.s) {
				return false
			}
			if j.s[j.i] == ',' {
				j.i++
				continue
			}
			if j.s[j.i] == ']' {
				j.i++
				return true
			}
			return false
		}
	case 't':
		if strings.HasPrefix(j.s[j.i:], "true") {
			j.i += 4
			return true
		}
		return false
	case 'f':
		if strings.HasPrefix(j.s[j.i:], "false") {
			j.i += 5
			return true
		}
		return false
	case 'n':
		if strings.HasPrefix(j.s[j.i:], "null") {
			j.i += 4
			return true
		}
		return false
	default:
		start := j.i
		for j.i < len(j.s) {
			c := j.s[j.i]
			if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
				j.i++
			} else {
				break
			}
		}
		return j.i > start
	}
}

func tryScanAIReviewDates(raw string, out *[]string) bool {
	j := fastJSONScanner{s: raw}
	j.skipWS()
	if j.i >= len(j.s) || j.s[j.i] != '[' {
		return false
	}
	j.i++
	j.skipWS()
	if j.i < len(j.s) && j.s[j.i] == ']' {
		j.i++
		j.skipWS()
		return j.i == len(j.s)
	}
	for {
		j.skipWS()
		if j.i >= len(j.s) || j.s[j.i] != '{' {
			return false
		}
		j.i++
		j.skipWS()
		if j.i < len(j.s) && j.s[j.i] == '}' {
			j.i++
		} else {
			for {
				key, ok := j.readString()
				if !ok {
					return false
				}
				j.skipWS()
				if j.i >= len(j.s) || j.s[j.i] != ':' {
					return false
				}
				j.i++
				if key == "messages" {
					if !j.scanMessages(out) {
						return false
					}
				} else if strings.EqualFold(key, "messages") {
					return false
				} else if !j.skipValue() {
					return false
				}
				j.skipWS()
				if j.i >= len(j.s) {
					return false
				}
				if j.s[j.i] == ',' {
					j.i++
					continue
				}
				if j.s[j.i] == '}' {
					j.i++
					break
				}
				return false
			}
		}
		j.skipWS()
		if j.i >= len(j.s) {
			return false
		}
		if j.s[j.i] == ',' {
			j.i++
			continue
		}
		if j.s[j.i] == ']' {
			j.i++
			j.skipWS()
			return j.i == len(j.s)
		}
		return false
	}
}

func (j *fastJSONScanner) scanMessages(out *[]string) bool {
	j.skipWS()
	if j.i >= len(j.s) {
		return false
	}
	if strings.HasPrefix(j.s[j.i:], "null") {
		j.i += 4
		return true
	}
	if j.s[j.i] != '[' {
		return false
	}
	j.i++
	j.skipWS()
	if j.i < len(j.s) && j.s[j.i] == ']' {
		j.i++
		return true
	}
	for {
		j.skipWS()
		if j.i >= len(j.s) || j.s[j.i] != '{' {
			return false
		}
		j.i++
		isAI := false
		createdAt := ""
		j.skipWS()
		if j.i < len(j.s) && j.s[j.i] == '}' {
			j.i++
		} else {
			for {
				key, ok := j.readString()
				if !ok {
					return false
				}
				j.skipWS()
				if j.i >= len(j.s) || j.s[j.i] != ':' {
					return false
				}
				j.i++
				j.skipWS()
				switch key {
				case "author":
					if j.i < len(j.s) && j.s[j.i] == '"' {
						v, ok := j.readString()
						if !ok {
							return false
						}
						isAI = v == "ai"
					} else {
						isAI = false
						if !j.skipValue() {
							return false
						}
					}
				case "createdAt":
					if j.i < len(j.s) && j.s[j.i] == '"' {
						v, ok := j.readString()
						if !ok {
							return false
						}
						createdAt = v
					} else if !j.skipValue() {
						return false
					}
				default:
					if strings.EqualFold(key, "author") || strings.EqualFold(key, "createdAt") {
						return false
					}
					if !j.skipValue() {
						return false
					}
				}
				j.skipWS()
				if j.i >= len(j.s) {
					return false
				}
				if j.s[j.i] == ',' {
					j.i++
					continue
				}
				if j.s[j.i] == '}' {
					j.i++
					break
				}
				return false
			}
		}
		if isAI {
			*out = append(*out, createdAt)
		}
		j.skipWS()
		if j.i >= len(j.s) {
			return false
		}
		if j.s[j.i] == ',' {
			j.i++
			continue
		}
		if j.s[j.i] == ']' {
			j.i++
			return true
		}
		return false
	}
}

func (s *Store) readArticleCounts(ctx context.Context, articleID string) (ArticleCounts, error) {
	all, err := s.readArticleCountsForIDs(ctx, []string{articleID})
	return all[articleID], err
}

func (s *Store) readAllArticleCounts(ctx context.Context) (map[string]ArticleCounts, error) {
	return s.articleCounts(ctx, nil)
}

func (s *Store) readArticleCountsForIDs(ctx context.Context, articleIDs []string) (map[string]ArticleCounts, error) {
	if len(articleIDs) == 0 {
		return map[string]ArticleCounts{}, nil
	}
	return s.articleCounts(ctx, articleIDs)
}

func (s *Store) readAnnotationCountsByArticle(ctx context.Context) (map[string]int, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT article_id, count(*) FROM annotations GROUP BY article_id`)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows.Values))
	for _, row := range rows.Values {
		out[asString(row[0])] = int(asInt64(row[1]))
	}
	return out, nil
}

func (s *Store) articleCounts(ctx context.Context, articleIDs []string) (map[string]ArticleCounts, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	out := map[string]ArticleCounts{}
	runChunk := func(filter string, args []any) error {
		rows, err := db.Query(ctx, `SELECT a.article_id, count(*), count(*) FILTER (WHERE distillation_status='published')
			FROM annotations a`+filter+` GROUP BY a.article_id`, args...)
		if err != nil {
			return err
		}
		for _, row := range rows.Values {
			out[asString(row[0])] = ArticleCounts{AnnotationCount: int(asInt64(row[1])), DistillationCount: int(asInt64(row[2]))}
		}
		rows, err = db.Query(ctx, `SELECT a.article_id, count(*) FILTER (WHERE coalesce(c.reply_to, '') = ''),
			count(*)-count(DISTINCT CASE WHEN c.author=a.author AND c.created_at=a.created_at THEN a.id END),
			count(*) FILTER (WHERE c.author='ai')
			FROM annotations a JOIN comments c ON c.annotation_id=a.id`+filter+` GROUP BY a.article_id`, args...)
		if err != nil {
			return err
		}
		for _, row := range rows.Values {
			id := asString(row[0])
			c := out[id]
			c.ThoughtCount, c.DiscussionCommentCount, c.AICommentCount = int(asInt64(row[1])), int(asInt64(row[2])), int(asInt64(row[3]))
			out[id] = c
		}
		rows, err = db.Query(ctx, `SELECT a.article_id, group_concat(a.distillation_review_sessions, char(31))
			FROM annotations a`+filter+` AND a.distillation_review_sessions IS NOT NULL GROUP BY a.article_id`, args...)
		if err != nil {
			return err
		}
		for _, row := range rows.Values {
			id := asString(row[0])
			c := out[id]
			for _, blob := range strings.Split(asString(row[1]), "\x1f") {
				scanAIReviewDates(blob, func(string) { c.AICommentCount++ })
			}
			out[id] = c
		}
		return nil
	}
	if len(articleIDs) == 0 {
		if err := runChunk(" WHERE 1", nil); err != nil {
			return nil, err
		}
		return out, nil
	}
	if len(articleIDs) == 1 {
		if err := runChunk(" WHERE a.article_id = ?", []any{articleIDs[0]}); err != nil {
			return nil, err
		}
		return out, nil
	}
	const chunkSize = 500
	for start := 0; start < len(articleIDs); start += chunkSize {
		chunk := articleIDs[start:min(start+chunkSize, len(articleIDs))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if err := runChunk(" WHERE a.article_id IN ("+sqlPlaceholders(len(chunk))+")", args); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func emptyActivityDates() *ArticleActivityDates {
	return &ArticleActivityDates{Annotations: []string{}, Thoughts: []string{}, DiscussionComments: []string{}, AIComments: []string{}, Distillations: []string{}}
}

func splitGroupedDates(v any) []string {
	if v == nil {
		return []string{}
	}
	return strings.Split(asString(v), "\x1f")
}

func subtractPrimaryDates(all, excluded []string) []string {
	if len(excluded) == 0 {
		return all
	}
	if len(all) <= len(excluded) {
		return []string{}
	}
	drop := make(map[string]int, len(excluded))
	for _, ts := range excluded {
		drop[ts]++
	}
	out := make([]string, 0, len(all)-len(excluded))
	for _, ts := range all {
		if drop[ts] > 0 {
			drop[ts]--
			continue
		}
		out = append(out, ts)
	}
	return out
}

func (s *Store) activityDates(ctx context.Context) (map[string]*ArticleActivityDates, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	dates := map[string]*ArticleActivityDates{}
	primaryExcluded := map[string][]string{}
	// Using EXISTS against comments_stats_idx avoids window sorting over all comments
	// while still excluding exactly one primary thought comment per annotation.
	rows, err := db.Query(ctx, `
		SELECT a.article_id,
		       group_concat(a.created_at, char(31)),
		       group_concat(CASE WHEN a.distillation_status = 'published' THEN
		           coalesce(nullif(a.distillation_published_at,''),nullif(a.distillation_updated_at,''),nullif(a.updated_at,''),a.created_at)
		       END, char(31)),
		       group_concat(CASE WHEN EXISTS (
		           SELECT 1 FROM comments c
		           WHERE c.annotation_id = a.id AND c.created_at = a.created_at AND c.author = a.author
		       ) THEN a.created_at END, char(31))
		FROM annotations a
		GROUP BY a.article_id
	`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		id := asString(row[0])
		dates[id] = &ArticleActivityDates{
			Annotations:        splitGroupedDates(row[1]),
			Thoughts:           []string{},
			DiscussionComments: []string{},
			AIComments:         []string{},
			Distillations:      splitGroupedDates(row[2]),
		}
		if row[3] != nil {
			primaryExcluded[id] = splitGroupedDates(row[3])
		}
	}
	rows, err = db.Query(ctx, `
		SELECT a.article_id, group_concat(a.distillation_review_sessions, char(31))
		FROM annotations a
		WHERE a.distillation_review_sessions IS NOT NULL
		GROUP BY a.article_id
	`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		d := dates[asString(row[0])]
		if d == nil {
			continue
		}
		for _, blob := range strings.Split(asString(row[1]), "\x1f") {
			scanAIReviewDates(blob, func(ts string) {
				d.AIComments = append(d.AIComments, ts)
			})
		}
	}
	rows, err = db.Query(ctx, `
		SELECT a.article_id,
		       group_concat(CASE WHEN coalesce(c.reply_to, '') = '' THEN c.created_at END, char(31)),
		       group_concat(CASE WHEN c.author = 'ai' THEN c.created_at END, char(31)),
		       group_concat(c.created_at, char(31))
		FROM annotations a
		JOIN comments c ON c.annotation_id = a.id
		GROUP BY a.article_id
	`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		id := asString(row[0])
		d := dates[id]
		if d == nil {
			continue
		}
		if row[1] != nil {
			d.Thoughts = splitGroupedDates(row[1])
		}
		if row[2] != nil {
			d.AIComments = append(d.AIComments, splitGroupedDates(row[2])...)
		}
		if row[3] != nil {
			d.DiscussionComments = subtractPrimaryDates(splitGroupedDates(row[3]), primaryExcluded[id])
		}
	}
	return dates, nil
}

func (s *Store) ReadStatsSummaries(ctx context.Context) ([]ArticleStatsRecord, error) {
	summaries, err := s.listArticleMetadata(ctx, ` ORDER BY a.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	dates, err := s.activityDates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ArticleStatsRecord, 0, len(summaries))
	for _, sm := range summaries {
		d := dates[sm.ID]
		if d == nil {
			d = emptyActivityDates()
		}
		sm.Counts = ArticleCounts{
			AnnotationCount:        len(d.Annotations),
			ThoughtCount:           len(d.Thoughts),
			DiscussionCommentCount: len(d.DiscussionComments),
			AICommentCount:         len(d.AIComments),
			DistillationCount:      len(d.Distillations),
		}
		out = append(out, ArticleStatsRecord{ArticleSummaryRecord: sm, ActivityDates: *d})
	}
	return out, nil
}

func (s *Store) ReadStatsSnapshot(ctx context.Context) (ReadingStatsSnapshot, error) {
	return s.statsAt(ctx, time.Now())
}

type localBucketPlanner struct {
	cutoffStr string
	prefixLen int
	loc       *time.Location
	cache     map[string]string
}

func newLocalBucketPlanner(now time.Time, days int) *localBucketPlanner {
	y, m, d := now.Date()
	todayMidnight := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	windowStart := todayMidnight.AddDate(0, 0, 1-days)
	prefixLen := 13
	for cur := windowStart.AddDate(0, 0, -2); !cur.After(todayMidnight.AddDate(0, 0, 2)); cur = cur.Add(24 * time.Hour) {
		if _, off := cur.Zone(); off%3600 != 0 {
			prefixLen = 16
			break
		}
	}
	return &localBucketPlanner{
		cutoffStr: windowStart.Add(-48 * time.Hour).UTC().Format(time.DateOnly),
		prefixLen: prefixLen,
		loc:       now.Location(),
		cache:     make(map[string]string, 256),
	}
}

// Group UTC timestamps by hour (or minute for fractional-hour timezones) in SQL so
// SQLite avoids calling unixepoch/date per row while Go applies exact local TZ/DST rules.
func (p *localBucketPlanner) sqlExpr(col string) string {
	return fmt.Sprintf("CASE WHEN %s >= '%s' THEN CASE WHEN substr(%s, -1) = 'Z' AND length(%s) >= 19 AND substr(%s, 11, 1) = 'T' THEN substr(%s, 1, %d) ELSE %s END ELSE '' END",
		col, p.cutoffStr, col, col, col, col, p.prefixLen, col)
}

func (p *localBucketPlanner) sqlWindowExpr(col string) string {
	return fmt.Sprintf("CASE WHEN substr(%s, -1) = 'Z' AND length(%s) >= 19 AND substr(%s, 11, 1) = 'T' THEN substr(%s, 1, %d) ELSE %s END",
		col, col, col, col, p.prefixLen, col)
}

func (p *localBucketPlanner) localDate(bucket string) string {
	if bucket == "" {
		return ""
	}
	if d, ok := p.cache[bucket]; ok {
		return d
	}
	var (
		t   time.Time
		err error
	)
	switch len(bucket) {
	case 13:
		t, err = time.Parse("2006-01-02T15", bucket)
	case 16:
		t, err = time.Parse("2006-01-02T15:04", bucket)
	default:
		t, err = time.Parse(time.RFC3339Nano, bucket)
	}
	var res string
	if err == nil {
		res = t.In(p.loc).Format(time.DateOnly)
	}
	p.cache[bucket] = res
	return res
}

func (p *localBucketPlanner) localDateFromTimestamp(ts string) string {
	if ts < p.cutoffStr {
		return ""
	}
	if len(ts) >= 19 && ts[len(ts)-1] == 'Z' && ts[10] == 'T' {
		return p.localDate(ts[:p.prefixLen])
	}
	return p.localDate(ts)
}

func (s *Store) statsAt(ctx context.Context, now time.Time) (ReadingStatsSnapshot, error) {
	const days = 70
	today := now.Format(time.DateOnly)
	monday := now.AddDate(0, 0, -(int(now.Weekday())+6)%7).Format(time.DateOnly)
	snap := ReadingStatsSnapshot{ActivityDays: make([]ReadingActivityDay, days)}
	cells := map[string]*ReadingActivityDay{}
	for i := range days {
		date := now.AddDate(0, 0, i+1-days)
		key := date.Format(time.DateOnly)
		snap.ActivityDays[i] = ReadingActivityDay{Date: key, Label: date.Format("1/2")}
		cells[key] = &snap.ActivityDays[i]
	}
	addWindow := func(date string, n int, increment func(*ReadingStatsPeriod, int)) {
		if n == 0 || date == "" {
			return
		}
		if date >= monday {
			increment(&snap.Stats.Week, n)
		}
		if date >= today {
			increment(&snap.Stats.Today, n)
		}
		if day := cells[date]; day != nil {
			increment(&day.ReadingStatsPeriod, n)
		}
	}
	addCount := func(date string, n int, increment func(*ReadingStatsPeriod, int)) {
		if n == 0 {
			return
		}
		increment(&snap.Stats.Total, n)
		addWindow(date, n, increment)
	}
	db, err := s.conn()
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	planner := newLocalBucketPlanner(now, days)

	rows, err := db.Query(ctx, `
		SELECT `+planner.sqlExpr("updated_at")+` AS d,
		       count(*),
		       min(CASE WHEN substr(created_at, -1) = 'Z' AND substr(created_at, 11, 1) = 'T' THEN created_at END),
		       min(CASE WHEN substr(updated_at, -1) = 'Z' AND substr(updated_at, 11, 1) = 'T' THEN updated_at END),
		       min(CASE WHEN substr(created_at, -1) <> 'Z' AND instr(created_at, 'T') > 0 AND (instr(substr(created_at, 12), '+') > 0 OR instr(substr(created_at, 12), '-') > 0) THEN unixepoch(created_at) END),
		       min(CASE WHEN substr(updated_at, -1) <> 'Z' AND instr(updated_at, 'T') > 0 AND (instr(substr(updated_at, 12), '+') > 0 OR instr(substr(updated_at, 12), '-') > 0) THEN unixepoch(updated_at) END)
		FROM articles
		GROUP BY d
	`)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	considerStart := func(date string) {
		if date != "" && (snap.ActivityStartDate == "" || date < snap.ActivityStartDate) {
			snap.ActivityStartDate = date
		}
	}
	for _, r := range rows.Values {
		addCount(planner.localDate(asString(r[0])), int(asInt64(r[1])), func(p *ReadingStatsPeriod, n int) { p.Articles += n })
		for _, idx := range []int{2, 3} {
			if raw := asString(r[idx]); raw != "" {
				if t, parseErr := time.Parse(time.RFC3339Nano, raw); parseErr == nil {
					considerStart(t.In(now.Location()).Format(time.DateOnly))
				}
			}
		}
		for _, idx := range []int{4, 5} {
			if ep := asInt64Ptr(r[idx]); ep != nil {
				considerStart(time.Unix(*ep, 0).In(now.Location()).Format(time.DateOnly))
			}
		}
	}
	if snap.ActivityStartDate == "" {
		snap.ActivityStartDate = today
	}

	rows, err = db.Query(ctx, `
		SELECT
			(SELECT count(*) FROM annotations),
			c.total_cnt,
			c.thought_cnt,
			c.ai_cnt,
			(SELECT count(*) FROM annotations a WHERE EXISTS (
				SELECT 1 FROM comments cm
				WHERE cm.annotation_id = a.id AND cm.created_at = a.created_at AND cm.author = a.author
			))
		FROM (
			SELECT count(*) AS total_cnt,
			       count(*) FILTER (WHERE coalesce(reply_to, '') = '') AS thought_cnt,
			       count(*) FILTER (WHERE author = 'ai') AS ai_cnt
			FROM comments
		) c
	`)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	if len(rows.Values) > 0 {
		r := rows.Values[0]
		totalComments := int(asInt64(r[1]))
		primaryThoughts := int(asInt64(r[4]))
		snap.Stats.Total.Annotations = int(asInt64(r[0]))
		snap.Stats.Total.Thoughts = int(asInt64(r[2]))
		snap.Stats.Total.Comments = totalComments - primaryThoughts
		snap.Stats.Total.AIComments = int(asInt64(r[3]))
	}

	primaryWindowByDate := map[string]int{}
	rows, err = db.Query(ctx, `
		SELECT `+planner.sqlWindowExpr("a.created_at")+` AS d,
		       count(*),
		       count(*) FILTER (WHERE EXISTS (
		           SELECT 1 FROM comments cm
		           WHERE cm.annotation_id = a.id AND cm.created_at = a.created_at AND cm.author = a.author
		       ))
		FROM annotations a
		WHERE a.created_at >= ?
		GROUP BY d
	`, planner.cutoffStr)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	for _, r := range rows.Values {
		d := planner.localDate(asString(r[0]))
		addWindow(d, int(asInt64(r[1])), func(p *ReadingStatsPeriod, n int) { p.Annotations += n })
		if prim := int(asInt64(r[2])); prim > 0 && d != "" {
			primaryWindowByDate[d] += prim
		}
	}

	distDate := "coalesce(nullif(distillation_published_at,''),nullif(distillation_updated_at,''),nullif(updated_at,''),created_at)"
	rows, err = db.Query(ctx, `SELECT `+planner.sqlExpr(distDate)+` AS d, count(*) FROM annotations WHERE distillation_status = 'published' GROUP BY d`)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	for _, r := range rows.Values {
		addCount(planner.localDate(asString(r[0])), int(asInt64(r[1])), func(p *ReadingStatsPeriod, n int) { p.Distillations += n })
	}

	rows, err = db.Query(ctx, `
		SELECT `+planner.sqlWindowExpr("c.created_at")+` AS d,
		       count(*),
		       count(*) FILTER (WHERE coalesce(c.reply_to, '') = ''),
		       count(*) FILTER (WHERE c.author = 'ai')
		FROM comments c
		WHERE c.created_at >= ?
		GROUP BY d
	`, planner.cutoffStr)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	for _, r := range rows.Values {
		d := planner.localDate(asString(r[0]))
		addWindow(d, int(asInt64(r[2])), func(p *ReadingStatsPeriod, n int) { p.Thoughts += n })
		addWindow(d, int(asInt64(r[1])), func(p *ReadingStatsPeriod, n int) { p.Comments += n })
		addWindow(d, int(asInt64(r[3])), func(p *ReadingStatsPeriod, n int) { p.AIComments += n })
	}
	for d, prim := range primaryWindowByDate {
		addWindow(d, -prim, func(p *ReadingStatsPeriod, n int) { p.Comments += n })
	}

	// Single group_concat row avoids per-row FFI overhead and SQLite json_each virtual table cost.
	rows, err = db.Query(ctx, `
		SELECT group_concat(a.distillation_review_sessions, char(31))
		FROM annotations a
		WHERE a.distillation_review_sessions IS NOT NULL
	`)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	if len(rows.Values) > 0 && rows.Values[0][0] != nil {
		for _, blob := range strings.Split(asString(rows.Values[0][0]), "\x1f") {
			scanAIReviewDates(blob, func(ts string) {
				addCount(planner.localDateFromTimestamp(ts), 1, func(p *ReadingStatsPeriod, n int) { p.AIComments += n })
			})
		}
	}

	maxScore := 0
	for _, d := range cells {
		d.Score = d.Articles + d.Annotations + d.Comments + d.Distillations
		maxScore = max(maxScore, d.Score)
	}
	if maxScore > 0 {
		for _, d := range cells {
			d.Level = (d.Score*4 + maxScore - 1) / maxScore
		}
	}
	return snap, nil
}
