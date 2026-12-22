package drafttests

import (
	"curryware-kafka-go-processor/internal/fantasyclasses/draftclasses"
	"curryware-kafka-go-processor/internal/fantasyclasses/leagueclasses"
	"curryware-kafka-go-processor/internal/jsonhandlers"
	"encoding/base64"
	"testing"
)

// The exact shapes the Yahoo API serializes (System.Text.Json) for DraftResultsTopic and
// PlayerWeekPointsTopic; its DraftParserTests.KafkaMessages_SerializeWithTheFieldNamesTheGoProcessorReads
// pins the same strings on the .NET side.
const draftResultsJson = `{"GameId":470,"LeagueId":523652,"DraftStatus":"postdraft","Picks":[{"Pick":1,"Round":1,` +
	`"TeamKey":"470.l.523652.t.6","PlayerKey":"470.p.40059","PlayerId":40059,"PlayerName":null,` +
	`"PrimaryPosition":null,"NflTeam":null,"HeadshotUrl":null,"Cost":null}],"RosterPositions":` +
	`[{"Position":"BN","PositionType":null,"Count":7,"IsStartingPosition":false}]}`

const playerWeekPointsJson = `{"GameId":470,"LeagueId":523652,"Week":15,"Players":[{"PlayerId":40059,"Points":30.20,` +
	`"PlayerName":"Jahmyr Gibbs","PrimaryPosition":"RB"}]}`

func encode(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestParseDraftResults(t *testing.T) {
	draft, err := jsonhandlers.ParseJSON[draftclasses.DraftResults](encode(draftResultsJson))
	if err != nil {
		t.Fatalf("Error parsing JSON: %v", err)
	}
	if draft.GameId != 470 || draft.LeagueId != 523652 || draft.DraftStatus == nil || *draft.DraftStatus != "postdraft" {
		t.Errorf("Unexpected draft header: %+v", draft)
	}
	if len(draft.Picks) != 1 {
		t.Fatalf("Expected 1 pick, got %d", len(draft.Picks))
	}
	pick := draft.Picks[0]
	if pick.Pick != 1 || pick.Round != 1 || pick.TeamKey != "470.l.523652.t.6" || pick.PlayerKey != "470.p.40059" ||
		pick.PlayerId != 40059 {
		t.Errorf("Unexpected pick: %+v", pick)
	}
	if pick.PlayerName != nil || pick.Cost != nil {
		t.Errorf("Expected null name and cost, got %v and %v", pick.PlayerName, pick.Cost)
	}
	if len(draft.RosterPositions) != 1 {
		t.Fatalf("Expected 1 roster position, got %d", len(draft.RosterPositions))
	}
	position := draft.RosterPositions[0]
	if position.Position != "BN" || position.PositionType != nil || position.Count != 7 || position.IsStartingPosition {
		t.Errorf("Unexpected roster position: %+v", position)
	}
}

func TestParseDraftResultsWithPlayerAndCost(t *testing.T) {
	json := `{"GameId":470,"LeagueId":838859,"Picks":[{"Pick":3,"Round":1,"TeamKey":"470.l.838859.t.2",` +
		`"PlayerKey":"470.p.100026","PlayerId":100026,"PlayerName":"Seahawks","PrimaryPosition":"DEF",` +
		`"NflTeam":"Sea","HeadshotUrl":"https://example.com/sea.png","Cost":4}],"RosterPositions":[]}`

	draft, err := jsonhandlers.ParseJSON[draftclasses.DraftResults](encode(json))
	if err != nil {
		t.Fatalf("Error parsing JSON: %v", err)
	}
	pick := draft.Picks[0]
	if pick.PlayerName == nil || *pick.PlayerName != "Seahawks" || *pick.PrimaryPosition != "DEF" || *pick.NflTeam != "Sea" {
		t.Errorf("Unexpected player fields: %+v", pick)
	}
	if pick.Cost == nil || *pick.Cost != 4 {
		t.Errorf("Expected cost 4, got %v", pick.Cost)
	}
	if draft.DraftStatus != nil {
		t.Errorf("Expected no draft status, got %v", *draft.DraftStatus)
	}
}

func TestParsePlayerWeekPoints(t *testing.T) {
	weekPoints, err := jsonhandlers.ParseJSON[draftclasses.PlayerWeekPoints](encode(playerWeekPointsJson))
	if err != nil {
		t.Fatalf("Error parsing JSON: %v", err)
	}
	if weekPoints.GameId != 470 || weekPoints.LeagueId != 523652 || weekPoints.Week != 15 {
		t.Errorf("Unexpected header: %+v", weekPoints)
	}
	if len(weekPoints.Players) != 1 || weekPoints.Players[0].PlayerId != 40059 || weekPoints.Players[0].Points != 30.20 {
		t.Errorf("Unexpected players: %+v", weekPoints.Players)
	}
	if player := weekPoints.Players[0]; player.PlayerName == nil || *player.PlayerName != "Jahmyr Gibbs" ||
		player.PrimaryPosition == nil || *player.PrimaryPosition != "RB" {
		t.Errorf("Unexpected name or position: %+v", player)
	}
}

func TestParseTeamInformationOwnedFlag(t *testing.T) {
	json := `[{"LeagueKey":"470.l.523652","TeamKey":"470.l.523652.t.1","TeamId":1,"TeamName":"Other",` +
		`"IsOwnedByCurrentLogin":null},{"LeagueKey":"470.l.523652","TeamKey":"470.l.523652.t.10","TeamId":10,` +
		`"TeamName":"Mine","IsOwnedByCurrentLogin":true}]`

	teams, err := jsonhandlers.ParseJSON[[]leagueclasses.TeamInformation](encode(json))
	if err != nil {
		t.Fatalf("Error parsing JSON: %v", err)
	}
	if teams[0].IsOwnedByCurrentLogin != nil {
		t.Errorf("Expected a null owned flag, got %v", *teams[0].IsOwnedByCurrentLogin)
	}
	if teams[1].IsOwnedByCurrentLogin == nil || !*teams[1].IsOwnedByCurrentLogin {
		t.Errorf("Expected the owned flag to be true, got %v", teams[1].IsOwnedByCurrentLogin)
	}
}
