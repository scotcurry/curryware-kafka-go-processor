package postgreshandlers

import (
	"context"
	"curryware-kafka-go-processor/internal/fantasyclasses/leagueclasses"
	logger "curryware-kafka-go-processor/internal/logging"
	"strconv"
)

// InsertTeamInformation adds the league's teams. A team that is already stored keeps its row, except
// is_owned_by_current_login, which is set from the message: the teams loaded before the column existed
// get the flag the next time the league's teams are published (the Yahoo API's LoadDraftResults does).
func InsertTeamInformation(ctx context.Context, teamInfo []leagueclasses.TeamInformation) int {
	sqlStatement := `INSERT INTO all_team_information (league_key, team_key, team_id, team_name, team_logo,
                         previous_season_team_rank, number_of_moves, number_of_trades, draft_position, draft_grade, 
                         draft_recap_url, manager_nicknames, manager_felo_score, is_owned_by_current_login)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
				ON CONFLICT (team_key) DO UPDATE SET is_owned_by_current_login = EXCLUDED.is_owned_by_current_login`

	for counter := 0; counter < len(teamInfo); counter++ {
		leagueKey := teamInfo[counter].LeagueKey
		teamKey := teamInfo[counter].TeamKey
		teamId := teamInfo[counter].TeamID
		teamName := teamInfo[counter].TeamName
		teamUrl := teamInfo[counter].TeamLogo
		previousSeasonTeamRank := teamInfo[counter].PreviousSeasonTeamRank
		numberOfMoves := teamInfo[counter].NumberOfMoves
		numberOfTrades := teamInfo[counter].NumberOfTrades
		draftRecapURL := teamInfo[counter].DraftRecapURL
		draftPosition := teamInfo[counter].DraftPosition
		draftGrade := teamInfo[counter].DraftGrade
		managerNickname := teamInfo[counter].ManagerNicknames
		managerFeloScore := teamInfo[counter].ManagerFeloScore
		isOwnedByCurrentLogin := teamInfo[counter].IsOwnedByCurrentLogin

		count, err := ExecStatement(ctx, sqlStatement, leagueKey, teamKey, teamId, teamName, teamUrl, previousSeasonTeamRank,
			numberOfMoves, numberOfTrades, draftPosition, draftGrade, draftRecapURL, managerNickname, managerFeloScore, isOwnedByCurrentLogin)
		if err != nil {
			logger.LogError(ctx, "Error inserting team information record", "error", err.Error(), "team_key", teamKey)
			continue
		}
		logger.LogInfo(ctx, "Rows affected", "count", strconv.Itoa(int(count)))
	}
	logger.LogInfo(ctx, "Done inserting team information records", "total_records", strconv.Itoa(len(teamInfo)))
	return len(teamInfo)
}
