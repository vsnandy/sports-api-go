package viewer

import (
	"testing"

	"github.com/vsnandy/sports-api-go/internal/domain"
)

func sid(s string) *string { return &s }

func TestPlayerImage(t *testing.T) {
	cases := []struct {
		name string
		p    domain.Player
		want string
	}{
		{"sleeper id", domain.Player{ID: sid("4046"), Position: "QB"}, "https://sleepercdn.com/content/nfl/players/thumb/4046.jpg"},
		{"DEF uses team logo", domain.Player{ID: sid("PIT"), Position: "DEF", NFLTeam: "PIT"}, "https://sleepercdn.com/images/team_logos/nfl/pit.png"},
		{"DEF falls back to ID", domain.Player{ID: sid("KC"), Position: "DEF"}, "https://sleepercdn.com/images/team_logos/nfl/kc.png"},
		{"unmapped ESPN D/ST", domain.Player{Position: "DEF", NFLTeam: "MIN", PlatformIDs: map[string]string{"espn": "-16016"}}, "https://sleepercdn.com/images/team_logos/nfl/min.png"},
		{"unmapped ESPN player", domain.Player{Position: "RB", PlatformIDs: map[string]string{"espn": "4685720"}}, "https://a.espncdn.com/i/headshots/nfl/players/full/4685720.png"},
		{"hostile ids", domain.Player{ID: sid("1/../2"), Position: "WR", PlatformIDs: map[string]string{"espn": "12 3"}}, ""},
		{"DEF with bad team", domain.Player{Position: "DEF", NFLTeam: "K C"}, ""},
		{"nothing", domain.Player{Position: "WR"}, ""},
	}
	for _, c := range cases {
		if got := playerImage(c.p); got != c.want {
			t.Errorf("%s: playerImage = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{
		"Patrick Mahomes": "PM",
		"A.J. Brown":      "AB",
		"Steelers D/ST":   "SD",
		"Pelé":            "P",
		"  ":              "?",
		"":                "?",
		"ja'marr chase":   "JC",
	} {
		if got := Initials(in); got != want {
			t.Errorf("Initials(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildLeagueViewFlags(t *testing.T) {
	pts := func(v float64) *float64 { return &v }
	lg := domain.League{Teams: []domain.Team{{ID: "1", Name: "A"}, {ID: "2", Name: "B"}}}
	ms := []domain.Matchup{
		{Home: domain.MatchupSide{TeamID: "1", Points: 22, Roster: domain.Roster{
			Starters: []domain.RosterEntry{{Slot: "DEF", Player: domain.Player{ID: sid("PIT"), Name: "Pittsburgh Steelers", Position: "DEF", NFLTeam: "PIT"},
				Points: pts(4), PointsBreakdown: map[string]float64{"sack": 3, "pass_int": -1}}},
			Bench: []domain.RosterEntry{{Slot: "BN", Player: domain.Player{Name: "Rookie Guy", Position: "RB"}}},
		}}, Away: domain.MatchupSide{TeamID: "2", Points: 0}},
		{Home: domain.MatchupSide{TeamID: "1", Points: 10}, Away: domain.MatchupSide{TeamID: "2", Points: 10}},
	}
	v := buildLeagueView(lg, ms, Meta{Week: 3}, 3, liveLinker{})
	m := v.Matchups[0]
	if !m.Home.Leading || m.Away.Leading {
		t.Errorf("22 vs 0: leading = %v/%v, want true/false", m.Home.Leading, m.Away.Leading)
	}
	if tie := v.Matchups[1]; !tie.Home.Leading || !tie.Away.Leading {
		t.Errorf("tie: leading = %v/%v, want both", tie.Home.Leading, tie.Away.Leading)
	}
	def := m.Home.Starters[0]
	if !def.IsDEF || def.Bench || def.Initials != "PS" || def.Image != "https://sleepercdn.com/images/team_logos/nfl/pit.png" {
		t.Errorf("DEF row = %+v", def)
	}
	if !def.Breakdown[0].Gain || def.Breakdown[1].Gain {
		t.Errorf("gain flags = %+v", def.Breakdown)
	}
	if b := m.Home.Bench[0]; !b.Bench || b.Initials != "RG" || b.Image != "" {
		t.Errorf("bench row = %+v", b)
	}
}

func TestOrdinal(t *testing.T) {
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 101: "101st", 111: "111th"} {
		if got := ordinal(n); got != want {
			t.Errorf("ordinal(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestRecordText(t *testing.T) {
	if got := recordText(domain.Record{Wins: 9, Losses: 4}); got != "9-4" {
		t.Errorf("no ties = %q", got)
	}
	if got := recordText(domain.Record{Wins: 9, Losses: 3, Ties: 1}); got != "9-3-1" {
		t.Errorf("ties = %q", got)
	}
}

func TestIsPlayoffWeek(t *testing.T) {
	for _, c := range []struct {
		start, week int
		want        bool
	}{{15, 15, true}, {15, 14, false}, {15, 18, true}, {0, 17, false}} {
		if got := isPlayoffWeek(c.start, c.week); got != c.want {
			t.Errorf("isPlayoffWeek(%d, %d) = %v, want %v", c.start, c.week, got, c.want)
		}
	}
}

func TestBuildLeagueViewStanding(t *testing.T) {
	team := func(mine bool, rank int) domain.Team {
		return domain.Team{ID: "1", Name: "A", Mine: mine, Rank: rank, Record: domain.Record{Wins: 9, Losses: 4}}
	}
	cases := []struct {
		name     string
		lg       domain.League
		week     int
		standing string
		playoffs bool
	}{
		{"mine ranked", domain.League{Teams: []domain.Team{team(true, 3)}, PlayoffStartWeek: 15}, 15, "3rd · 9-4", true},
		{"before playoffs", domain.League{Teams: []domain.Team{team(true, 3)}, PlayoffStartWeek: 15}, 14, "3rd · 9-4", false},
		{"no mine team", domain.League{Teams: []domain.Team{team(false, 3)}, PlayoffStartWeek: 15}, 15, "", true},
		{"rank unknown", domain.League{Teams: []domain.Team{team(true, 0)}}, 15, "", false},
	}
	for _, c := range cases {
		v := buildLeagueView(c.lg, nil, Meta{Week: c.week}, 14, liveLinker{})
		if v.Standing != c.standing || v.Playoffs != c.playoffs || v.CurrentWeek != 14 {
			t.Errorf("%s: standing %q playoffs %v current %d; want %q %v 14", c.name, v.Standing, v.Playoffs, v.CurrentWeek, c.standing, c.playoffs)
		}
	}
}
