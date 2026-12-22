// Runs ReplaceDraftResults, ReplacePlayerWeekPoints and InsertTeamInformation against a real, throwaway
// Postgres. Skipped unless CURRYWARE_TEST_POSTGRES=1; see replaceleaguestatvalues_test.go for how to run
// it. The tables are dropped and recreated from ../curryware-fantasy-database (or CURRYWARE_SCHEMA_DIR).
package postgrestests

import (
	"context"
	"curryware-kafka-go-processor/internal/fantasyclasses/draftclasses"
	"curryware-kafka-go-processor/internal/fantasyclasses/leagueclasses"
	"curryware-kafka-go-processor/internal/postgreshandlers"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

// recreateTables drops each table and recreates it from its create_*.sql file.
func recreateTables(t *testing.T, tables map[string]string) *sql.DB {
	t.Helper()
	if os.Getenv("CURRYWARE_TEST_POSTGRES") != "1" {
		t.Skip("set CURRYWARE_TEST_POSTGRES=1 and POSTGRES_* to run against a throwaway Postgres")
	}
	if os.Getenv("POSTGRES_DATABASE") == productionDatabase {
		t.Fatalf("POSTGRES_DATABASE must not be %s", productionDatabase)
	}
	schemaDir := os.Getenv("CURRYWARE_SCHEMA_DIR")
	if schemaDir == "" {
		schemaDir = filepath.Join("..", "..", "..", "..", "curryware-fantasy-database")
	}
	ctx := context.Background()
	db, err := postgreshandlers.GetDB(ctx)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	for table, file := range tables {
		ddl, err := os.ReadFile(filepath.Join(schemaDir, file))
		if err != nil {
			t.Fatalf("reading DDL: %v", err)
		}
		if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS "+table); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, string(ddl)); err != nil {
			t.Fatalf("creating %s: %v", table, err)
		}
	}
	return db
}

func draftTables(t *testing.T) *sql.DB {
	return recreateTables(t, map[string]string{
		"draft_results":           "create_draft_results_table.sql",
		"league_roster_positions": "create_league_roster_positions_table.sql",
	})
}

func str(s string) *string { return &s }
func num(i int) *int       { return &i }

func pick(number, round int, team string, playerId int, name, position string) draftclasses.DraftPick {
	return draftclasses.DraftPick{Pick: number, Round: round, TeamKey: team, PlayerKey: "470.p." + strconv.Itoa(playerId),
		PlayerId: playerId, PlayerName: str(name), PrimaryPosition: str(position), NflTeam: str("Det"),
		HeadshotUrl: str("https://example.com/h.png")}
}

func draft(league int, picks []draftclasses.DraftPick, positions []draftclasses.RosterPosition) draftclasses.DraftResults {
	return draftclasses.DraftResults{GameId: 470, LeagueId: league, DraftStatus: str("postdraft"), Picks: picks,
		RosterPositions: positions}
}

type pickRow struct {
	LeagueId int
	Pick     int
	PlayerId int
	Name     *string
	Position *string
	Cost     *int
}

func storedPicks(t *testing.T, db *sql.DB) []pickRow {
	t.Helper()
	rows, err := db.Query(`SELECT league_id, pick, player_id, player_name, primary_position, cost
		FROM draft_results ORDER BY league_id, pick`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []pickRow
	for rows.Next() {
		var r pickRow
		if err := rows.Scan(&r.LeagueId, &r.Pick, &r.PlayerId, &r.Name, &r.Position, &r.Cost); err != nil {
			t.Fatal(err)
		}
		result = append(result, r)
	}
	return result
}

type positionRow struct {
	LeagueId int
	Position string
	Type     *string
	Count    int
	Starting bool
}

func storedPositions(t *testing.T, db *sql.DB) []positionRow {
	t.Helper()
	rows, err := db.Query(`SELECT league_id, position, position_type, position_count, is_starting_position
		FROM league_roster_positions ORDER BY league_id, position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []positionRow
	for rows.Next() {
		var r positionRow
		if err := rows.Scan(&r.LeagueId, &r.Position, &r.Type, &r.Count, &r.Starting); err != nil {
			t.Fatal(err)
		}
		result = append(result, r)
	}
	return result
}

func TestReplaceDraftResultsStoresPicksAndPositions(t *testing.T) {
	db := draftTables(t)
	auction := pick(2, 1, "470.l.523652.t.8", 100026, "Seahawks", "DEF")
	auction.Cost = num(4)

	count, err := postgreshandlers.ReplaceDraftResults(context.Background(), draft(523652,
		[]draftclasses.DraftPick{pick(1, 1, "470.l.523652.t.6", 40059, "Jahmyr Gibbs", "RB"), auction},
		[]draftclasses.RosterPosition{{Position: "W/R", PositionType: str("O"), Count: 1, IsStartingPosition: true},
			{Position: "BN", Count: 7}}))
	if err != nil || count != 2 {
		t.Fatalf("got count=%d err=%v", count, err)
	}

	wantPicks := []pickRow{{523652, 1, 40059, str("Jahmyr Gibbs"), str("RB"), nil},
		{523652, 2, 100026, str("Seahawks"), str("DEF"), num(4)}}
	if got := storedPicks(t, db); !reflect.DeepEqual(got, wantPicks) {
		t.Errorf("got %+v, want %+v", got, wantPicks)
	}
	wantPositions := []positionRow{{523652, "BN", nil, 7, false}, {523652, "W/R", str("O"), 1, true}}
	if got := storedPositions(t, db); !reflect.DeepEqual(got, wantPositions) {
		t.Errorf("got %+v, want %+v", got, wantPositions)
	}
}

func TestReplaceDraftResultsReplacesOnlyItsLeague(t *testing.T) {
	db := draftTables(t)
	ctx := context.Background()
	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(523652,
		[]draftclasses.DraftPick{pick(1, 1, "470.l.523652.t.6", 40059, "Old Pick", "RB"),
			pick(2, 1, "470.l.523652.t.8", 40055, "Dropped Pick", "RB")},
		[]draftclasses.RosterPosition{{Position: "IR", Count: 1}})); err != nil {
		t.Fatal(err)
	}
	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(838859,
		[]draftclasses.DraftPick{pick(1, 1, "470.l.838859.t.1", 30121, "Other League", "WR")}, nil)); err != nil {
		t.Fatal(err)
	}

	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(523652,
		[]draftclasses.DraftPick{pick(1, 1, "470.l.523652.t.6", 40059, "New Name", "RB")},
		[]draftclasses.RosterPosition{{Position: "BN", Count: 7}})); err != nil {
		t.Fatal(err)
	}

	wantPicks := []pickRow{{523652, 1, 40059, str("New Name"), str("RB"), nil},
		{838859, 1, 30121, str("Other League"), str("WR"), nil}}
	if got := storedPicks(t, db); !reflect.DeepEqual(got, wantPicks) {
		t.Errorf("got %+v, want %+v", got, wantPicks)
	}
	wantPositions := []positionRow{{523652, "BN", nil, 7, false}}
	if got := storedPositions(t, db); !reflect.DeepEqual(got, wantPositions) {
		t.Errorf("got %+v, want %+v", got, wantPositions)
	}
}

func TestReplaceDraftResultsWithABadMessageKeepsTheDraft(t *testing.T) {
	db := draftTables(t)
	ctx := context.Background()
	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(523652,
		[]draftclasses.DraftPick{pick(1, 1, "470.l.523652.t.6", 40059, "Kept", "RB")}, nil)); err != nil {
		t.Fatal(err)
	}

	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(523652, nil, nil)); err == nil {
		t.Error("expected an error for a draft with no picks")
	}
	missingPlayer := pick(1, 1, "470.l.523652.t.6", 40059, "Bad", "RB")
	missingPlayer.PlayerId = 0
	if _, err := postgreshandlers.ReplaceDraftResults(ctx, draft(523652,
		[]draftclasses.DraftPick{missingPlayer}, nil)); err == nil {
		t.Error("expected an error for a pick with no player id")
	}

	want := []pickRow{{523652, 1, 40059, str("Kept"), str("RB"), nil}}
	if got := storedPicks(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

type pointsRow struct {
	LeagueId int
	PlayerId int
	Week     int
	Points   string
}

func storedPoints(t *testing.T, db *sql.DB) []pointsRow {
	t.Helper()
	rows, err := db.Query(`SELECT league_id, player_id, week, points::text FROM yahoo_player_week_points
		ORDER BY league_id, week, player_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []pointsRow
	for rows.Next() {
		var r pointsRow
		if err := rows.Scan(&r.LeagueId, &r.PlayerId, &r.Week, &r.Points); err != nil {
			t.Fatal(err)
		}
		result = append(result, r)
	}
	return result
}

func weekPoints(league, week int, players ...draftclasses.PlayerPoints) draftclasses.PlayerWeekPoints {
	return draftclasses.PlayerWeekPoints{GameId: 470, LeagueId: league, Week: week, Players: players}
}

func TestReplacePlayerWeekPointsReplacesOnlyThatWeek(t *testing.T) {
	db := recreateTables(t, map[string]string{"yahoo_player_week_points": "create_yahoo_player_week_points_table.sql"})
	ctx := context.Background()
	for _, message := range []draftclasses.PlayerWeekPoints{
		weekPoints(523652, 14, draftclasses.PlayerPoints{PlayerId: 40059, Points: 12.4}),
		weekPoints(523652, 15, draftclasses.PlayerPoints{PlayerId: 40059, Points: 30.2},
			draftclasses.PlayerPoints{PlayerId: 41499, Points: 2}),
		weekPoints(838859, 15, draftclasses.PlayerPoints{PlayerId: 40059, Points: 30.2}),
	} {
		if _, err := postgreshandlers.ReplacePlayerWeekPoints(ctx, message); err != nil {
			t.Fatal(err)
		}
	}

	// A stat correction for week 15; 41499 is no longer drafted.
	count, err := postgreshandlers.ReplacePlayerWeekPoints(ctx, weekPoints(523652, 15,
		draftclasses.PlayerPoints{PlayerId: 40059, Points: 31.25}, draftclasses.PlayerPoints{PlayerId: 100026, Points: -3}))
	if err != nil || count != 2 {
		t.Fatalf("got count=%d err=%v", count, err)
	}

	want := []pointsRow{{523652, 40059, 14, "12.40"}, {523652, 40059, 15, "31.25"}, {523652, 100026, 15, "-3.00"},
		{838859, 40059, 15, "30.20"}}
	if got := storedPoints(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestReplacePlayerWeekPointsWithNoPlayersKeepsTheWeek(t *testing.T) {
	db := recreateTables(t, map[string]string{"yahoo_player_week_points": "create_yahoo_player_week_points_table.sql"})
	ctx := context.Background()
	if _, err := postgreshandlers.ReplacePlayerWeekPoints(ctx, weekPoints(523652, 15,
		draftclasses.PlayerPoints{PlayerId: 40059, Points: 30.2})); err != nil {
		t.Fatal(err)
	}

	if _, err := postgreshandlers.ReplacePlayerWeekPoints(ctx, weekPoints(523652, 15)); err == nil {
		t.Error("expected an error for a week with no players")
	}
	if _, err := postgreshandlers.ReplacePlayerWeekPoints(ctx, weekPoints(523652, 0,
		draftclasses.PlayerPoints{PlayerId: 40059, Points: 1})); err == nil {
		t.Error("expected an error for week 0")
	}

	want := []pointsRow{{523652, 40059, 15, "30.20"}}
	if got := storedPoints(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestReplacePlayerWeekPointsStoresNameAndPosition(t *testing.T) {
	db := recreateTables(t, map[string]string{"yahoo_player_week_points": "create_yahoo_player_week_points_table.sql"})
	name, position := "Cam Little", "K"
	if _, err := postgreshandlers.ReplacePlayerWeekPoints(context.Background(), weekPoints(523652, 15,
		draftclasses.PlayerPoints{PlayerId: 41499, Points: 9, PlayerName: &name, PrimaryPosition: &position},
		draftclasses.PlayerPoints{PlayerId: 40059, Points: 30.2})); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Query(`SELECT player_id, coalesce(player_name, ''), coalesce(primary_position, '')
		FROM yahoo_player_week_points ORDER BY player_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id int
		var storedName, storedPosition string
		if err := rows.Scan(&id, &storedName, &storedPosition); err != nil {
			t.Fatal(err)
		}
		got = append(got, strconv.Itoa(id)+"|"+storedName+"|"+storedPosition)
	}
	if want := []string{"40059||", "41499|Cam Little|K"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInsertTeamInformationStoresTheOwnedFlag(t *testing.T) {
	db := recreateTables(t, map[string]string{"all_team_information": "create_all_team_information.sql"})
	owned := true
	// Teams stored before the column existed: no flag, and a name the next message no longer has.
	postgreshandlers.InsertTeamInformation(context.Background(), []leagueclasses.TeamInformation{
		{LeagueKey: "470.l.523652", TeamKey: "470.l.523652.t.10", TeamID: 10, TeamName: "Old Name", TeamLogo: "b"},
	})

	postgreshandlers.InsertTeamInformation(context.Background(), []leagueclasses.TeamInformation{
		{LeagueKey: "470.l.523652", TeamKey: "470.l.523652.t.1", TeamID: 1, TeamName: "Other", TeamLogo: "a"},
		{LeagueKey: "470.l.523652", TeamKey: "470.l.523652.t.10", TeamID: 10, TeamName: "Mine", TeamLogo: "b",
			IsOwnedByCurrentLogin: &owned},
	})

	rows, err := db.Query(`SELECT team_id, team_name, is_owned_by_current_login FROM all_team_information
		ORDER BY team_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var teamId int
		var teamName string
		var ownedFlag sql.NullBool
		if err := rows.Scan(&teamId, &teamName, &ownedFlag); err != nil {
			t.Fatal(err)
		}
		value := "null"
		if ownedFlag.Valid {
			value = map[bool]string{true: "true", false: "false"}[ownedFlag.Bool]
		}
		got = append(got, strconv.Itoa(teamId)+" "+teamName+"="+value)
	}
	// The stored team keeps its other columns, as before: only the flag is updated.
	if want := []string{"1 Other=null", "10 Old Name=true"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
