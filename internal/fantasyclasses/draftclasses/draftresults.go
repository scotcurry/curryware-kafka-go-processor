package draftclasses

// DraftResults is a DraftResultsTopic message: a league's whole draft and its lineup slots, as serialized
// by the Yahoo API's DraftResultsModel (LoadDraftResults), e.g.
// {"GameId":470,"LeagueId":523652,"DraftStatus":"postdraft","Picks":[...],"RosterPositions":[...]}.
type DraftResults struct {
	GameId          int              `json:"GameId"`
	LeagueId        int              `json:"LeagueId"`
	DraftStatus     *string          `json:"DraftStatus"`
	Picks           []DraftPick      `json:"Picks"`
	RosterPositions []RosterPosition `json:"RosterPositions"`
}

// DraftPick is one pick. Cost is the auction price, null in a snake draft.
type DraftPick struct {
	Pick            int     `json:"Pick"`
	Round           int     `json:"Round"`
	TeamKey         string  `json:"TeamKey"`
	PlayerKey       string  `json:"PlayerKey"`
	PlayerId        int     `json:"PlayerId"`
	PlayerName      *string `json:"PlayerName"`
	PrimaryPosition *string `json:"PrimaryPosition"`
	NflTeam         *string `json:"NflTeam"`
	HeadshotUrl     *string `json:"HeadshotUrl"`
	Cost            *int    `json:"Cost"`
}

// RosterPosition is one lineup slot, e.g. {"Position":"W/R/T","PositionType":"O","Count":1,
// "IsStartingPosition":true}. PositionType is null for BN and IR.
type RosterPosition struct {
	Position           string  `json:"Position"`
	PositionType       *string `json:"PositionType"`
	Count              int     `json:"Count"`
	IsStartingPosition bool    `json:"IsStartingPosition"`
}

// PlayerWeekPoints is a PlayerWeekPointsTopic message: Yahoo-scored points for one week of one league, for
// every drafted player and the league's replacement pool, as serialized by the Yahoo API's
// PlayerWeekPointsModel (LoadPlayerWeekPoints), e.g. {"GameId":470,"LeagueId":523652,"Week":15,
// "Players":[{"PlayerId":40059,"Points":30.20,"PlayerName":"Jahmyr Gibbs","PrimaryPosition":"RB"}]}.
type PlayerWeekPoints struct {
	GameId   int            `json:"GameId"`
	LeagueId int            `json:"LeagueId"`
	Week     int            `json:"Week"`
	Players  []PlayerPoints `json:"Players"`
}

// PlayerPoints is one player's fantasy points for the week under the league's scoring. The name and
// position place undrafted pool players, who have no draft_results row.
type PlayerPoints struct {
	PlayerId        int     `json:"PlayerId"`
	Points          float64 `json:"Points"`
	PlayerName      *string `json:"PlayerName"`
	PrimaryPosition *string `json:"PrimaryPosition"`
}
