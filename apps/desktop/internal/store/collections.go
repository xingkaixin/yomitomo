package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
)

func (s *Store) ReadCollectionsAndMembers(ctx context.Context) ([]Collection, []CollectionMember, error) {
	db, err := s.conn()
	if err != nil {
		return nil, nil, err
	}
	if !s.objectExists(ctx, "collections") {
		return []Collection{}, []CollectionMember{}, nil
	}
	cRows, err := db.Query(ctx, `SELECT id, name, coalesce(desc,''), created_at, updated_at FROM collections ORDER BY updated_at DESC`)
	if err != nil {
		return nil, nil, err
	}
	cols := make([]Collection, 0, len(cRows.Values))
	for _, r := range cRows.Values {
		cols = append(cols, Collection{
			ID:        asString(r[0]),
			Name:      asString(r[1]),
			Desc:      asString(r[2]),
			CreatedAt: asString(r[3]),
			UpdatedAt: asString(r[4]),
		})
	}
	members := []CollectionMember{}
	if s.objectExists(ctx, "collection_members") {
		mRows, err := db.Query(ctx, `SELECT collection_id, member_kind, member_id, added_at FROM collection_members ORDER BY added_at ASC`)
		if err != nil {
			return nil, nil, err
		}
		members = make([]CollectionMember, 0, len(mRows.Values))
		for _, r := range mRows.Values {
			members = append(members, CollectionMember{
				CollectionID: asString(r[0]),
				Member:       ContentRef{Kind: asString(r[1]), ID: asString(r[2])},
				AddedAt:      asString(r[3]),
			})
		}
	}
	return cols, members, nil
}

func (s *Store) ListCollectionsWithMembers(ctx context.Context) ([]CollectionWithMembers, error) {
	cols, members, err := s.ReadCollectionsAndMembers(ctx)
	if err != nil {
		return nil, err
	}
	byCol := make(map[string][]CollectionMember, len(cols))
	for _, m := range members {
		byCol[m.CollectionID] = append(byCol[m.CollectionID], m)
	}
	out := make([]CollectionWithMembers, 0, len(cols))
	for _, c := range cols {
		ms := byCol[c.ID]
		if ms == nil {
			ms = []CollectionMember{}
		}
		out = append(out, CollectionWithMembers{Collection: c, Members: ms})
	}
	return out, nil
}

func (s *Store) CreateCollection(ctx context.Context, name, desc string, initialMembers []ContentRef) (Collection, []CollectionMember, error) {
	if s.readOnly {
		return Collection{}, nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return Collection{}, nil, err
	}
	now := NowISO()
	col := Collection{
		ID:        RandomID("col"),
		Name:      strings.TrimSpace(name),
		Desc:      strings.TrimSpace(desc),
		CreatedAt: now,
		UpdatedAt: now,
	}
	added := make([]CollectionMember, 0, len(initialMembers))
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(
			`INSERT INTO collections (id, name, desc, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			col.ID, col.Name, nullString(col.Desc), col.CreatedAt, col.UpdatedAt,
		); err != nil {
			return err
		}
		for _, m := range initialMembers {
			if m.Kind == "" || m.ID == "" {
				continue
			}
			if _, err := tx.Execute(
				`INSERT OR IGNORE INTO collection_members (collection_id, member_kind, member_id, added_at) VALUES (?, ?, ?, ?)`,
				col.ID, m.Kind, m.ID, now,
			); err != nil {
				return err
			}
			added = append(added, CollectionMember{CollectionID: col.ID, Member: m, AddedAt: now})
		}
		return nil
	})
	return col, added, err
}

func (s *Store) RenameCollection(ctx context.Context, id, name string, desc *string) (Collection, error) {
	if s.readOnly {
		return Collection{}, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return Collection{}, err
	}
	now := NowISO()
	if desc != nil {
		_, err = db.Execute(ctx, `UPDATE collections SET name = ?, desc = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(name), nullString(strings.TrimSpace(*desc)), now, id)
	} else {
		_, err = db.Execute(ctx, `UPDATE collections SET name = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(name), now, id)
	}
	if err != nil {
		return Collection{}, err
	}
	rows, err := db.Query(ctx, `SELECT id, name, coalesce(desc,''), created_at, updated_at FROM collections WHERE id = ?`, id)
	if err != nil || len(rows.Values) == 0 {
		return Collection{}, fmt.Errorf("collection not found: %s", id)
	}
	r := rows.Values[0]
	return Collection{
		ID:        asString(r[0]),
		Name:      asString(r[1]),
		Desc:      asString(r[2]),
		CreatedAt: asString(r[3]),
		UpdatedAt: asString(r[4]),
	}, nil
}

func (s *Store) DeleteCollection(ctx context.Context, id string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		_, _ = tx.Execute(`DELETE FROM library_pins WHERE target_kind = 'collection' AND target_id = ?`, id)
		_, err := tx.Execute(`DELETE FROM collections WHERE id = ?`, id)
		return err
	})
}

func (s *Store) AddCollectionMembers(ctx context.Context, collectionID string, refs []ContentRef) ([]CollectionMember, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		for _, m := range refs {
			if m.Kind == "" || m.ID == "" {
				continue
			}
			if _, err := tx.Execute(
				`INSERT OR IGNORE INTO collection_members (collection_id, member_kind, member_id, added_at) VALUES (?, ?, ?, ?)`,
				collectionID, m.Kind, m.ID, now,
			); err != nil {
				return err
			}
		}
		_, err := tx.Execute(`UPDATE collections SET updated_at = ? WHERE id = ?`, now, collectionID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.listMembersOfCollection(ctx, collectionID)
}

func (s *Store) RemoveCollectionMember(ctx context.Context, collectionID string, ref ContentRef) ([]CollectionMember, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(
			`DELETE FROM collection_members WHERE collection_id = ? AND member_kind = ? AND member_id = ?`,
			collectionID, ref.Kind, ref.ID,
		); err != nil {
			return err
		}
		_, err := tx.Execute(`UPDATE collections SET updated_at = ? WHERE id = ?`, now, collectionID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.listMembersOfCollection(ctx, collectionID)
}

func (s *Store) listMembersOfCollection(ctx context.Context, collectionID string) ([]CollectionMember, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT collection_id, member_kind, member_id, added_at FROM collection_members WHERE collection_id = ? ORDER BY added_at ASC`, collectionID)
	if err != nil {
		return nil, err
	}
	out := make([]CollectionMember, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, CollectionMember{
			CollectionID: asString(r[0]),
			Member:       ContentRef{Kind: asString(r[1]), ID: asString(r[2])},
			AddedAt:      asString(r[3]),
		})
	}
	return out, nil
}

func (s *Store) ListPins(ctx context.Context) ([]LibraryPin, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "library_pins") {
		return []LibraryPin{}, nil
	}
	rows, err := db.Query(ctx, `SELECT target_kind, target_id, pinned_at FROM library_pins ORDER BY pinned_at DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]LibraryPin, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, LibraryPin{
			TargetKind: asString(r[0]),
			TargetID:   asString(r[1]),
			PinnedAt:   asString(r[2]),
		})
	}
	return out, nil
}

func (s *Store) SetPin(ctx context.Context, kind, targetID string, pinned bool) (LibraryPin, error) {
	if s.readOnly {
		return LibraryPin{}, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return LibraryPin{}, err
	}
	if targetID == "" || (kind != "article" && kind != "weread" && kind != "collection") {
		return LibraryPin{}, fmt.Errorf("invalid pin target")
	}
	pin := LibraryPin{TargetKind: kind, TargetID: targetID, PinnedAt: NowISO()}
	if pinned {
		_, err = db.Execute(
			ctx,
			`INSERT INTO library_pins (target_kind, target_id, pinned_at) VALUES (?, ?, ?) ON CONFLICT(target_kind, target_id) DO UPDATE SET pinned_at = excluded.pinned_at`,
			pin.TargetKind, pin.TargetID, pin.PinnedAt,
		)
	} else {
		_, err = db.Execute(ctx, `DELETE FROM library_pins WHERE target_kind = ? AND target_id = ?`, pin.TargetKind, pin.TargetID)
	}
	return pin, err
}
