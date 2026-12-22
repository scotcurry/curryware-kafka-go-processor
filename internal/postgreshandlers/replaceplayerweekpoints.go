package postgreshandlers

import (
	"context"
	"curryware-kafka-go-processor/internal/fantasyclasses/draftclasses"
	logger "curryware-kafka-go-processor/internal/logging"
	"fmt"
)

// ReplacePlayerWeekPoints replaces a league's yahoo_player_week_points rows for one week with a
// PlayerWeekPointsTopic message, which holds every drafted player's points for that week. Deleting the
// week first means a stat correction or a reload simply overwrites it. One transaction, so the Java
// API's draft analysis never sees a half-loaded week, and a bad message (no players, or a missing id)
// keeps the previous rows. Other weeks and leagues are untouched. Returns the rows written.
func ReplacePlayerWeekPoints(ctx context.Context, weekPoints draftclasses.PlayerWeekPoints) (int, error) {
	if weekPoints.GameId <= 0 || weekPoints.LeagueId <= 0 || weekPoints.Week <= 0 {
		return 0, fmt.Errorf("player week points have a missing id: game_id=%d league_id=%d week=%d",
			weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week)
	}
	if len(weekPoints.Players) == 0 {
		return 0, fmt.Errorf("player week points for %d.l.%d week %d have no players",
			weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week)
	}
	for _, player := range weekPoints.Players {
		if player.PlayerId <= 0 {
			return 0, fmt.Errorf("player week points for %d.l.%d week %d have a player with no id",
				weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week)
		}
	}

	db, err := GetDB(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// A no-op once the transaction is committed.
	defer func() { _ = tx.Rollback() }()

	deleted, err := tx.ExecContext(ctx,
		`DELETE FROM yahoo_player_week_points WHERE game_id = $1 AND league_id = $2 AND week = $3`,
		weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week)
	if err != nil {
		return 0, fmt.Errorf("deleting %d.l.%d week %d points: %w", weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week, err)
	}
	deletedCount, _ := deleted.RowsAffected()

	// ON CONFLICT keeps the last value if a message repeats a player.
	for _, player := range weekPoints.Players {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO yahoo_player_week_points (game_id, league_id, player_id, week, points, player_name,
			     primary_position)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (game_id, league_id, player_id, week) DO UPDATE SET points = EXCLUDED.points,
			     player_name = EXCLUDED.player_name, primary_position = EXCLUDED.primary_position,
			     loaded_at = now()`,
			weekPoints.GameId, weekPoints.LeagueId, player.PlayerId, weekPoints.Week, player.Points,
			player.PlayerName, player.PrimaryPosition)
		if err != nil {
			return 0, fmt.Errorf("inserting %d.l.%d week %d points for player %d: %w",
				weekPoints.GameId, weekPoints.LeagueId, weekPoints.Week, player.PlayerId, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	logger.LogInfo(ctx, "Replaced player week points", "game_id", weekPoints.GameId, "league_id", weekPoints.LeagueId,
		"week", weekPoints.Week, "deleted", deletedCount, "count", len(weekPoints.Players))
	return len(weekPoints.Players), nil
}
