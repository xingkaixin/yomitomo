import { sql } from 'drizzle-orm';
import type { QuickSearchResult } from '../../ipc-contract';
import type { StoreDatabase } from '../store/store-db';
import { articleDisplayTitleSql } from './library-catalog-repository';

export function searchLibrary(database: StoreDatabase, query: string) {
  const term = query.trim();
  if (!term) return [];

  const limit = 50;
  const matchPosition = sql`instr(lower(content), lower(${term}))`;
  const resultOrder = sql`occurredAt desc, source, itemId`;

  // Reviews and memory projections can supersede a judgment. Search its saved text directly.
  return database.all<QuickSearchResult>(sql`
    with notes(article_id, kind, item_id, annotation_id, content, occurred_at) as (
      select article_id, 'highlight', id, id, json_extract(anchor, '$.exact'), created_at
      from annotations where author = 'user'
      union all
      select a.article_id, 'thought', c.id, a.id, c.content, c.created_at
      from comments c join annotations a on a.id = c.annotation_id
      where c.author = 'user' and c.reply_to is null and coalesce(c.pending, 0) = 0
      union all
      select article_id, 'distillation', id, id, distillation_content,
             coalesce(distillation_published_at, distillation_updated_at, updated_at)
      from annotations where distillation_status = 'published'
    ), synced(book_id, kind, item_id, content, created) as (
      select book_id, 'highlight', bookmark_id, mark_text, create_time from weread_highlights
      union all
      select book_id, 'thought', review_id, content, create_time from weread_thoughts
    ), title_matches as materialized (
      -- Filtering each source lets SQLite merge the updated_at indexes and stop early.
      select source_type as source, id as sourceId, ${articleDisplayTitleSql()} as title,
             'title' as kind, id as itemId, null as annotationId,
             ${articleDisplayTitleSql()} || coalesce(' · ' || byline, '') as content,
             updated_at as occurredAt
      from articles where ${matchPosition} > 0
      union all
      select 'collection', id, name, 'title', id, null, name as content, updated_at
      from collections where ${matchPosition} > 0
      union all
      select 'weread', book_id, title, 'title', book_id, null,
             title || coalesce(' · ' || author, '') as content, updated_at
      from weread_books where ${matchPosition} > 0
      order by ${resultOrder}
      limit ${limit}
    ), note_matches as (
      select source_type as source, articles.id as sourceId, ${articleDisplayTitleSql()} as title,
             kind, item_id as itemId, annotation_id as annotationId, content, occurred_at as occurredAt
      from notes join articles on articles.id = notes.article_id
      where ${matchPosition} > 0
      union all
      select 'weread', b.book_id, b.title, kind, item_id, null, content,
             coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
               case when created > 10000000000 then created / 1000.0 else nullif(created, 0) end,
               'unixepoch'), b.updated_at)
      from synced join weread_books b on b.book_id = synced.book_id
      where ${matchPosition} > 0
      order by ${resultOrder}
      limit ${limit} - (select count(*) from title_matches)
    ), matches as (
      select *, ${matchPosition} as pos from title_matches
      union all
      select *, ${matchPosition} as pos from note_matches
    )
    select source, sourceId, title, kind, itemId, annotationId, occurredAt,
           case when pos > 17 then '…' else '' end ||
           substr(content, max(1, pos - 16), length(${term}) + 64) as excerpt
    from matches
    order by kind = 'title' desc, ${resultOrder}
  `);
}
