package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFilters(t *testing.T) {
	loc := time.FixedZone("x", 0)
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, loc) // a Thursday
	at := func(day, hour int) int64 { return time.Date(2026, 12, 10+day, hour, 0, 0, 0, loc).Unix() }
	f, err := parseFilters(`{"words":["Cooking","x"],"days":[2,3,9],"fromHour":17,"toHour":24,"kinds":[]}`)
	if err != nil || len(f.Words) != 1 || f.Words[0] != "cooking" || len(f.Days) != 2 {
		t.Fatalf("parse: %+v %v", f, err)
	}
	cases := []struct {
		p    program
		want bool
	}{
		{program{show: show{Title: "Cooking with Pat"}, Start: at(2, 18)}, true},
		{program{show: show{Title: "Cooking with Pat"}, Start: at(2, 10)}, false}, // morning
		{program{show: show{Title: "Cooking with Pat"}, Start: at(1, 18)}, false}, // wrong day
		{program{show: show{Title: "News", Synopsis: "and some cooking"}, Start: at(3, 20)}, true},
	}
	for i, c := range cases {
		if got := f.matches("2.1", c.p, now, 0); got != c.want {
			t.Errorf("case %d: got %v", i, got)
		}
	}
	if f, _ := parseFilters(`{"fromHour":20,"toHour":5}`); f.ToHour != 0 || !f.empty() {
		t.Error("a backwards time range must be dropped")
	}
	if _, err := parseFilters("not json"); err == nil {
		t.Error("junk must be refused")
	}
}

func TestTonightPicks(t *testing.T) {
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.Local) // fixed: "tonight" depends on the hour
	all := map[string][]program{"2.1": {{show: show{Title: "A"}, Start: now.Add(4 * time.Hour).Unix(), End: now.Add(5 * time.Hour).Unix()}}}
	list := tonightShows(all, []string{"2.1", "9.9"}, now)
	if len(list) != 1 {
		t.Fatalf("want 1 show, got %d", len(list))
	}
	picks := parsePicks(`{"picks":[{"n":0,"why":"good"},{"n":0},{"n":7,"why":"made up"}]}`, list)
	if len(picks) != 1 || picks[0].Title != "A" || picks[0].Channel != "2.1" {
		t.Errorf("only real, distinct shows may be picked: %+v", picks)
	}
}

// fakeOllama answers like Ollama: model "good" answers the test questions right, "bad" does not.
func fakeOllama(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"bad","size":1000},{"name":"good","size":2000},{"name":"huge","size":9000000000}]}`)
		case "/api/generate":
			var req struct{ Model, Prompt string }
			json.NewDecoder(r.Body).Decode(&req)
			ans := `{"words":["x"]}`
			if req.Model == "huge" {
				t.Error("a model too big for the GPU was tested")
			}
			if req.Model == "good" {
				switch {
				case strings.Contains(req.Prompt, "cooking"):
					ans = `{"words":["cooking"],"days":[2,3]}`
				case strings.Contains(req.Prompt, "movies"):
					ans = `{"kinds":["Movies"],"fromHour":17,"toHour":24}`
				default:
					ans = `{"kinds":["News"],"days":[1],"fromHour":5,"toHour":12}`
				}
			}
			json.NewEncoder(w).Encode(map[string]string{"response": ans})
		default:
			io.WriteString(w, "Ollama is running")
		}
	}))
}

func TestPickModel(t *testing.T) {
	srv := fakeOllama(t)
	defer srv.Close()
	st := openStore(ramDir(t))
	st.update(func(s *settings) { s.AI = aiConf{Guide: true, Ollama: srv.URL} })
	a := newAI(st, &guide{})
	if !isOllama(context.Background(), srv.URL) {
		t.Fatal("probe did not recognize Ollama")
	}
	a.pickModel()
	if got := st.get().AI.Model; got != "good" {
		t.Fatalf("picked %q; note: %s", got, a.pickNote.Load())
	}
}

func TestTranscribe(t *testing.T) {
	const srt = "1\n00:00:01,000 --> 00:00:02,500\nHello there\n\n2\n00:01:00.000 --> 00:01:01,000\nBye\n"
	for _, path := range []string{"/inference", "/v1/audio/transcriptions"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path {
				http.NotFound(w, r)
				return
			}
			if f, _, err := r.FormFile("file"); err != nil {
				t.Error("no sound file sent")
			} else {
				f.Close()
			}
			io.WriteString(w, srt)
		}))
		wav := filepath.Join(ramDir(t), "s.wav")
		os.WriteFile(wav, silentWAV(1600), 0o600)
		a := newAI(openStore(ramDir(t)), &guide{})
		b, err := a.transcribe(context.Background(), srv.URL, wav, 5*time.Second)
		srv.Close()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		cues := parseSRT(string(b))
		if len(cues) != 2 || cues[0].S != 1 || cues[0].E != 2.5 || cues[1].S != 60 || cues[1].T != "Bye" {
			t.Errorf("%s: cues %+v", path, cues)
		}
	}
}

func TestTidy(t *testing.T) {
	kinds := []string{"Comedy", "Kids", "Movies", "News"}
	f := filters{Words: []string{"movies", "tonight", "kid", "pirates"}, Kinds: []string{"Westerns"}, Days: []int{0}, FromHour: 17, ToHour: 24}.tidy("pirate movies for kids", kinds)
	if strings.Join(f.Words, ",") != "pirates" || strings.Join(f.Kinds, ",") != "Movies,Kids" {
		t.Errorf("words %v kinds %v", f.Words, f.Kinds)
	}
	if f.Days != nil || f.ToHour != 0 {
		t.Error("a day and time the question never named must be dropped")
	}
	g := filters{Days: []int{1}, FromHour: 5, ToHour: 12}.tidy("news tomorrow morning", kinds)
	if len(g.Days) != 1 || g.ToHour != 12 {
		t.Error("a day and time the question named must stay")
	}
}

func TestDaysIn(t *testing.T) {
	thu := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	for q, want := range map[string]string{"westerns this weekend": "2,3", "news tomorrow": "1", "movies tonight": "0", "monday night football": "4", "cooking": "9"} {
		got := daysIn(q, thu, []int{9})
		var s []string
		for _, d := range got {
			s = append(s, strconv.Itoa(d))
		}
		if strings.Join(s, ",") != want {
			t.Errorf("%q: got %v, want %s", q, got, want)
		}
	}
}
