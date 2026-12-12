import { sql } from 'drizzle-orm';
import type { QuickSearchResult } from '../../ipc-contract';
import type { StoreDatabase } from '../store/store-db';
import { articleDisplayTitleSql } from './library-catalog-repository';

export function searchLibrary(database: StoreDatabase, query: string) {
  const term = query.trim();
  if (!term) return [];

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
    ), entries(source, sourceId, title, kind, itemId, annotationId, content, occurredAt) as (
      select source_type, id, ${articleDisplayTitleSql()}, 'title', id, null,
             ${articleDisplayTitleSql()} || coalesce(' · ' || byline, ''), updated_at from articles
      union all
      select 'collection', id, name, 'title', id, null, name, updated_at from collections
      union all
      select 'weread', book_id, title, 'title', book_id, null,
             title || coalesce(' · ' || author, ''), updated_at from weread_books
      union all
      select source_type, articles.id, ${articleDisplayTitleSql()}, kind, item_id, annotation_id,
             content, occurred_at from notes join articles on articles.id = notes.article_id
      union all
      select 'weread', b.book_id, b.title, kind, item_id, null, content,
             coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
               case when created > 10000000000 then created / 1000.0 else nullif(created, 0) end,
               'unixepoch'), b.updated_at)
      from synced join weread_books b on b.book_id = synced.book_id
    ), matches as (
      select *, instr(lower(content), lower(${term})) as pos from entries
    )
    select source, sourceId, title, kind, itemId, annotationId, occurredAt,
           case when pos > 17 then '…' else '' end ||
           substr(content, max(1, pos - 16), length(${term}) + 64) as excerpt
    from matches where pos > 0
    order by kind = 'title' desc, occurredAt desc, source, itemId
    limit 50
  `);
}
