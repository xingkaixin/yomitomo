package store

import (
	"context"
	"encoding/json"
	"time"
)

func aiReviewDates(value any) []string {
	var sessions []struct {
		Messages []struct {
			Author    json.RawMessage
			CreatedAt string
		}
	}
	if value == nil || json.Unmarshal(asRawJSON(value), &sessions) != nil {
		return nil
	}
	var dates []string
	for _, session := range sessions {
		for _, msg := range session.Messages {
			if string(msg.Author) == `"ai"` {
				dates = append(dates, msg.CreatedAt)
			}
		}
	}
	return dates
}

func (s *Store) readArticleCounts(ctx context.Context, articleID string) (ArticleCounts, error) {
	all, err := s.articleCounts(ctx, articleID)
	return all[articleID], err
}

func (s *Store) readAllArticleCounts(ctx context.Context) (map[string]ArticleCounts, error) {
	return s.articleCounts(ctx, "")
}

func (s *Store) articleCounts(ctx context.Context, articleID string) (map[string]ArticleCounts, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	filter := " WHERE 1"
	var args []any
	if articleID != "" {
		filter = " WHERE a.article_id = ?"
		args = append(args, articleID)
	}
	out := map[string]ArticleCounts{}
	rows, err := db.Query(ctx, `SELECT a.article_id, count(*), count(*) FILTER (WHERE distillation_status='published')
   FROM annotations a`+filter+" GROUP BY a.article_id", args...)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		out[asString(row[0])] = ArticleCounts{AnnotationCount: int(asInt64(row[1])), DistillationCount: int(asInt64(row[2]))}
	}
	rows, err = db.Query(ctx, `SELECT a.article_id, count(*) FILTER (WHERE c.reply_to IS NULL),
  count(*)-count(DISTINCT CASE WHEN c.author=a.author AND c.created_at=a.created_at THEN a.id END),
  count(*) FILTER (WHERE c.author='ai')
  FROM comments c JOIN annotations a ON a.id=c.annotation_id`+filter+" GROUP BY a.article_id", args...)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		id := asString(row[0])
		c := out[id]
		c.ThoughtCount, c.DiscussionCommentCount, c.AICommentCount = int(asInt64(row[1])), int(asInt64(row[2])), int(asInt64(row[3]))
		out[id] = c
	}
	rows, err = db.Query(ctx, `SELECT a.article_id, a.distillation_review_sessions FROM annotations a`+filter+" AND distillation_review_sessions IS NOT NULL", args...)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		id := asString(row[0])
		c := out[id]
		c.AICommentCount += len(aiReviewDates(row[1]))
		out[id] = c
	}
	return out, nil
}

func emptyActivityDates() *ArticleActivityDates {
	return &ArticleActivityDates{Annotations: []string{}, Thoughts: []string{}, DiscussionComments: []string{}, AIComments: []string{}, Distillations: []string{}}
}

func (s *Store) activityDates(ctx context.Context) (map[string]*ArticleActivityDates, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	dates := map[string]*ArticleActivityDates{}
	rows, err := db.Query(ctx, `SELECT article_id,created_at,distillation_status,
  coalesce(nullif(distillation_published_at,''),nullif(distillation_updated_at,''),nullif(updated_at,''),created_at),
  distillation_review_sessions FROM annotations`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows.Values {
		id := asString(row[0])
		d := dates[id]
		if d == nil {
			d = emptyActivityDates()
			dates[id] = d
		}
		d.Annotations = append(d.Annotations, asString(row[1]))
		if asString(row[2]) == "published" {
			d.Distillations = append(d.Distillations, asString(row[3]))
		}
		d.AIComments = append(d.AIComments, aiReviewDates(row[4])...)
	}
	rows, err = db.Query(ctx, `SELECT a.article_id,c.author,c.reply_to,c.created_at,a.id,c.author=a.author AND c.created_at=a.created_at
  FROM comments c JOIN annotations a ON a.id=c.annotation_id`)
	if err != nil {
		return nil, err
	}
	primary := map[string]bool{}
	for _, row := range rows.Values {
		d := dates[asString(row[0])]
		if d == nil {
			continue
		}
		created := asString(row[3])
		if asString(row[2]) == "" {
			d.Thoughts = append(d.Thoughts, created)
		}
		if asString(row[1]) == "ai" {
			d.AIComments = append(d.AIComments, created)
		}
		// The first comment created with a highlight is the original thought, not a discussion reply.
		id := asString(row[4])
		if asBool(row[5]) && !primary[id] {
			primary[id] = true
			continue
		}
		d.DiscussionComments = append(d.DiscussionComments, created)
	}
	return dates, nil
}

func (s *Store) ReadStatsSummaries(ctx context.Context) ([]ArticleStatsRecord, error) {
	summaries, err := s.ListAllArticleSummaries(ctx)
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
		out = append(out, ArticleStatsRecord{ArticleSummaryRecord: sm, ActivityDates: *d})
	}
	return out, nil
}

func (s *Store) ReadStatsSnapshot(ctx context.Context) (ReadingStatsSnapshot, error) {
	return s.statsAt(ctx, time.Now())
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
	localDate := func(value string) string {
		t, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return ""
		}
		return t.In(now.Location()).Format(time.DateOnly)
	}
	record := func(date string, increment func(*ReadingStatsPeriod)) {
		increment(&snap.Stats.Total)
		if date >= monday {
			increment(&snap.Stats.Week)
		}
		if date >= today {
			increment(&snap.Stats.Today)
		}
		if day := cells[date]; day != nil {
			increment(&day.ReadingStatsPeriod)
		}
	}
	db, err := s.conn()
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	rows, err := db.Query(ctx, "SELECT created_at,updated_at FROM articles")
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	for _, r := range rows.Values {
		created, updated := localDate(asString(r[0])), localDate(asString(r[1]))
		for _, date := range []string{created, updated} {
			if date != "" && (snap.ActivityStartDate == "" || date < snap.ActivityStartDate) {
				snap.ActivityStartDate = date
			}
		}
		record(updated, func(p *ReadingStatsPeriod) { p.Articles++ })
	}
	if snap.ActivityStartDate == "" {
		snap.ActivityStartDate = today
	}
	dates, err := s.activityDates(ctx)
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	for _, d := range dates {
		for _, ts := range d.Annotations {
			record(localDate(ts), func(p *ReadingStatsPeriod) { p.Annotations++ })
		}
		for _, ts := range d.Thoughts {
			record(localDate(ts), func(p *ReadingStatsPeriod) { p.Thoughts++ })
		}
		for _, ts := range d.DiscussionComments {
			record(localDate(ts), func(p *ReadingStatsPeriod) { p.Comments++ })
		}
		for _, ts := range d.AIComments {
			record(localDate(ts), func(p *ReadingStatsPeriod) { p.AIComments++ })
		}
		for _, ts := range d.Distillations {
			record(localDate(ts), func(p *ReadingStatsPeriod) { p.Distillations++ })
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
