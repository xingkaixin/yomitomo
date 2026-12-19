import { sql } from 'drizzle-orm';
import type { QuickSearchResult } from '../../ipc-contract';
import type { StoreDatabase } from '../store/store-db';
import { articleDisplayTitleSql } from './library-catalog-repository';

export function searchLibrary(database: StoreDatabase, query: string) {
  const term = query.trim();
  if (!term) return [];

  // Reviews and memory projections can supersede a judgment. Search its saved text directly.
  return database.all<QuickSearchResult>(buildSearchLibraryQuery(term));
}

export function buildSearchLibraryQuery(term: string) {
  // SQLite's trigram tokenizer requires at least three Unicode characters.
  if (Array.from(term).length >= 3) {
    const phrase = `"${term.replaceAll('"', '""')}"`;
    return sql`
      with candidates(bucket, item_id) as materialized (
        select distinct bucket, item_id
        from quick_search_fts
        where quick_search_fts match ${phrase}
      ), notes(article_id, kind, item_id, annotation_id, content, occurred_at) as (
        select a.article_id, 'highlight', a.id, a.id, json_extract(a.anchor, '$.exact'), a.created_at
        from candidates f
        cross join annotations a on a.id = f.item_id
        where f.bucket = 'highlight' and a.author = 'user'
        union all
        select a.article_id, 'thought', c.id, a.id, c.content, c.created_at
        from candidates f
        cross join comments c on c.id = f.item_id
        join annotations a on a.id = c.annotation_id
        where f.bucket = 'thought' and c.author = 'user' and c.reply_to is null and coalesce(c.pending, 0) = 0
        union all
        select a.article_id, 'distillation', a.id, a.id, a.distillation_content,
               coalesce(a.distillation_published_at, a.distillation_updated_at, a.updated_at)
        from candidates f
        cross join annotations a on a.id = f.item_id
        where f.bucket = 'distillation' and a.distillation_status = 'published'
      ), synced(book_id, kind, item_id, content, created) as (
        select h.book_id, 'highlight', h.bookmark_id, h.mark_text, h.create_time
        from candidates f
        cross join weread_highlights h on h.bookmark_id = f.item_id
        where f.bucket = 'weread_highlight'
        union all
        select t.book_id, 'thought', t.review_id, t.content, t.create_time
        from candidates f
        cross join weread_thoughts t on t.review_id = f.item_id
        where f.bucket = 'weread_thought'
      ), entries(source, sourceId, title, kind, itemId, annotationId, content, occurredAt) as (
        select articles.source_type, articles.id, ${articleDisplayTitleSql()}, 'title', articles.id, null,
               ${articleDisplayTitleSql()} || coalesce(' · ' || articles.byline, ''), articles.updated_at
        from candidates f
        cross join articles on articles.id = f.item_id
        where f.bucket = 'article'
        union all
        select 'collection', c.id, c.name, 'title', c.id, null, c.name, c.updated_at
        from candidates f
        cross join collections c on c.id = f.item_id
        where f.bucket = 'collection'
        union all
        select 'weread', b.book_id, b.title, 'title', b.book_id, null,
               b.title || coalesce(' · ' || b.author, ''), b.updated_at
        from candidates f
        cross join weread_books b on b.book_id = f.item_id
        where f.bucket = 'weread_book'
        union all
        select articles.source_type, articles.id, ${articleDisplayTitleSql()}, notes.kind, notes.item_id, notes.annotation_id,
               notes.content, notes.occurred_at
        from notes join articles on articles.id = notes.article_id
        union all
        select 'weread', b.book_id, b.title, synced.kind, synced.item_id, null, synced.content,
               coalesce(strftime('%Y-%m-%dT%H:%M:%fZ',
                 case when synced.created > 10000000000 then synced.created / 1000.0 else nullif(synced.created, 0) end,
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
    `;
  }

  return sql`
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
  `;
}
