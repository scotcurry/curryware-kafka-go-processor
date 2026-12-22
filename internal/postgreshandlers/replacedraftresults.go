package postgreshandlers

import (
	"context"
	"curryware-kafka-go-processor/internal/fantasyclasses/draftclasses"
	logger "curryware-kafka-go-processor/internal/logging"
	"fmt"
)

// ReplaceDraftResults replaces a league's draft_results and league_roster_positions rows with a
// DraftResultsTopic message. The message holds the whole draft, so the league's old rows are deleted
// first and a pick Yahoo no longer lists doesn't linger. It all runs in one transaction, so the Java
// API's draft analysis never sees half a draft, and a bad message (no picks, or a pick missing an id)
// keeps the previous rows. Returns the number of picks written.
func ReplaceDraftResults(ctx context.Context, draft draftclasses.DraftResults) (int, error) {
	if draft.GameId <= 0 || draft.LeagueId <= 0 {
		return 0, fmt.Errorf("draft results have a missing id: game_id=%d league_id=%d", draft.GameId, draft.LeagueId)
	}
	if len(draft.Picks) == 0 {
		return 0, fmt.Errorf("draft results for %d.l.%d have no picks", draft.GameId, draft.LeagueId)
	}
	for _, pick := range draft.Picks {
		if pick.Pick <= 0 || pick.Round <= 0 || pick.PlayerId <= 0 || pick.TeamKey == "" || pick.PlayerKey == "" {
			return 0, fmt.Errorf("draft pick %d of %d.l.%d is missing a field: %+v", pick.Pick, draft.GameId, draft.LeagueId, pick)
		}
	}
	for _, position := range draft.RosterPositions {
		if position.Position == "" {
			return 0, fmt.Errorf("a roster position of %d.l.%d has no name", draft.GameId, draft.LeagueId)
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

	for _, table := range []string{"draft_results", "league_roster_positions"} {
		deleted, err := tx.ExecContext(ctx,
			"DELETE FROM "+table+" WHERE game_id = $1 AND league_id = $2", draft.GameId, draft.LeagueId)
		if err != nil {
			return 0, fmt.Errorf("deleting %d.l.%d rows from %s: %w", draft.GameId, draft.LeagueId, table, err)
		}
		deletedCount, _ := deleted.RowsAffected()
		logger.LogInfo(ctx, "Deleted league draft rows", "table", table, "game_id", draft.GameId,
			"league_id", draft.LeagueId, "count", deletedCount)
	}

	// ON CONFLICT keeps the last row if a message repeats a pick or a position.
	for _, pick := range draft.Picks {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO draft_results (game_id, league_id, pick, round, team_key, player_key, player_id,
			     player_name, primary_position, nfl_team, headshot_url, cost)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			 ON CONFLICT (game_id, league_id, pick) DO UPDATE SET round = EXCLUDED.round,
			     team_key = EXCLUDED.team_key, player_key = EXCLUDED.player_key, player_id = EXCLUDED.player_id,
			     player_name = EXCLUDED.player_name, primary_position = EXCLUDED.primary_position,
			     nfl_team = EXCLUDED.nfl_team, headshot_url = EXCLUDED.headshot_url, cost = EXCLUDED.cost,
			     loaded_at = now()`,
			draft.GameId, draft.LeagueId, pick.Pick, pick.Round, pick.TeamKey, pick.PlayerKey, pick.PlayerId,
			pick.PlayerName, pick.PrimaryPosition, pick.NflTeam, pick.HeadshotUrl, pick.Cost)
		if err != nil {
			return 0, fmt.Errorf("inserting %d.l.%d pick %d: %w", draft.GameId, draft.LeagueId, pick.Pick, err)
		}
	}
	for _, position := range draft.RosterPositions {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO league_roster_positions (game_id, league_id, position, position_type, position_count,
			     is_starting_position)
			 VALUES ($1, $2, $3, $4, $5, $6)
			 ON CONFLICT (game_id, league_id, position) DO UPDATE SET position_type = EXCLUDED.position_type,
			     position_count = EXCLUDED.position_count, is_starting_position = EXCLUDED.is_starting_position,
			     loaded_at = now()`,
			draft.GameId, draft.LeagueId, position.Position, position.PositionType, position.Count,
			position.IsStartingPosition)
		if err != nil {
			return 0, fmt.Errorf("inserting %d.l.%d roster position %s: %w", draft.GameId, draft.LeagueId, position.Position, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	logger.LogInfo(ctx, "Replaced league draft results", "game_id", draft.GameId, "league_id", draft.LeagueId,
		"picks", len(draft.Picks), "roster_positions", len(draft.RosterPositions))
	return len(draft.Picks), nil
}
