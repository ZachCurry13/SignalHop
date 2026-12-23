package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const boardJSON = `{"events":[
 {"status":{"type":{"state":"in","shortDetail":"3rd 4:12"}},"competitions":[{"competitors":[
  {"homeAway":"home","score":"17","team":{"name":"Bears","location":"Chicago","abbreviation":"CHI","shortDisplayName":"Bears"}},
  {"homeAway":"away","score":"21","team":{"name":"Vikings","location":"Minnesota","abbreviation":"MIN","shortDisplayName":"Vikings"}}]}]},
 {"status":{"type":{"state":"pre","shortDetail":"8:20 PM"}},"competitions":[{"competitors":[
  {"homeAway":"home","score":"0","team":{"name":"Packers","location":"Green Bay","abbreviation":"GB","shortDisplayName":"Packers"}},
  {"homeAway":"away","score":"0","team":{"name":"Lions","location":"Detroit","abbreviation":"DET","shortDisplayName":"Lions"}}]}]}]}`

func TestScore(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/football/nfl/scoreboard" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(boardJSON))
	}))
	defer srv.Close()
	old := scoreBase
	scoreBase = srv.URL + "/"
	defer func() { scoreBase = old }()
	s := show{Title: "NFL Football", EpisodeTitle: "Minnesota Vikings at Chicago Bears"}
	if leagueOf(show{Title: "Women's College Basketball"}) != "basketball/womens-college-basketball" {
		t.Error("a women's game would show a men's score")
	}
	if leagueOf(s) != "football/nfl" || leagueOf(show{Title: "College Football"}) != "football/college-football" {
		t.Fatal("league")
	}
	b, err := (&scores{at: map[string]time.Time{}, board: map[string]*espnBoard{}}).get(context.Background(), "football/nfl")
	if err != nil {
		t.Fatal(err)
	}
	sc, ok := findGame(b, s)
	if !ok || sc.Away.Team != "MIN" || sc.Away.Score != "21" || sc.Home.Score != "17" || sc.Clock != "3rd 4:12" {
		t.Fatalf("game: %+v %v", sc, ok)
	}
	if _, ok := findGame(b, show{Title: "NFL Football", EpisodeTitle: "Jets at Bills"}); ok {
		t.Fatal("matched a game that is not on")
	}
}
