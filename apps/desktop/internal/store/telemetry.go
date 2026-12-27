package store

import (
	"context"
	"strings"
)

const defaultTelemetryStateID = "default"

type TelemetryState struct {
	InstallID        string
	LastHeartbeatDay string
}

func (s *Store) ReadTelemetryEnabled(ctx context.Context) (bool, error) {
	db, err := s.conn()
	if err != nil {
		return false, err
	}
	if !s.objectExists(ctx, "app_settings") {
		return true, nil
	}
	rows, err := db.Query(ctx, `SELECT telemetry_enabled FROM app_settings LIMIT 1`)
	if err != nil || len(rows.Values) == 0 {
		return true, err
	}
	if rows.Values[0][0] == nil {
		return true, nil
	}
	return asBool(rows.Values[0][0]), nil
}

func (s *Store) ReadTelemetryState(ctx context.Context) (TelemetryState, error) {
	db, err := s.conn()
	if err != nil {
		return TelemetryState{}, err
	}
	if !s.objectExists(ctx, "telemetry_state") {
		return TelemetryState{}, nil
	}
	rows, err := db.Query(ctx, `SELECT install_id, coalesce(last_heartbeat_day, '') FROM telemetry_state LIMIT 1`)
	if err != nil || len(rows.Values) == 0 {
		return TelemetryState{}, err
	}
	return TelemetryState{
		InstallID:        strings.TrimSpace(asString(rows.Values[0][0])),
		LastHeartbeatDay: strings.TrimSpace(asString(rows.Values[0][1])),
	}, nil
}

func (s *Store) UpsertTelemetryState(ctx context.Context, state TelemetryState) error {
	if s.readOnly || strings.TrimSpace(state.InstallID) == "" {
		return nil
	}
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "telemetry_state") {
		return err
	}
	now := NowISO()
	_, err = db.Execute(ctx, `
		INSERT INTO telemetry_state (id, install_id, last_heartbeat_day, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			install_id = excluded.install_id,
			last_heartbeat_day = excluded.last_heartbeat_day,
			updated_at = excluded.updated_at
	`, defaultTelemetryStateID, strings.TrimSpace(state.InstallID), nullString(strings.TrimSpace(state.LastHeartbeatDay)), now)
	return err
}
