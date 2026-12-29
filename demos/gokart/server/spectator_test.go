package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
	"github.com/rgsilva/ps2go-demos/demos/gokart/sim/proto"
)

// The spectator page serves the frame the server publishes, the courses'
// plans, and the page itself.
func TestSpectatorServesTheState(t *testing.T) {
	sp := newSpectator()
	s := &server{course: 1, skill: 2, class: 3}
	s.slots = []*slot{{color: 4, gopher: 5, ready: true}}
	sp.publish(s.frame())

	mux := http.NewServeMux()
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		w.Write(sp.latest)
	})
	mux.HandleFunc("/shape/", func(w http.ResponseWriter, r *http.Request) { w.Write(sp.shapes[1]) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var f frame
	resp, err := http.Get(srv.URL + "/frame")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(resp.Body).Decode(&f); err != nil {
		t.Fatal(err)
	}
	if f.State != "lobby" || f.Name != "HILL CLIMB" || f.Class != "200CC" || f.Bots != "HARD" {
		t.Errorf("frame %+v", f)
	}
	if len(f.Slots) != 1 || f.Slots[0].Name != "PLAYER 1" || f.Slots[0].Color != 4 || f.Slots[0].Gopher != 5 || !f.Slots[0].Ready {
		t.Errorf("slots %+v", f.Slots)
	}
	var pts [][2]float32
	resp, err = http.Get(srv.URL + "/shape/1")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(resp.Body).Decode(&pts); err != nil {
		t.Fatal(err)
	}
	if len(pts) != 200 {
		t.Errorf("%d points of the plan", len(pts))
	}
	if !strings.Contains(string(spectatorPage), "EventSource") {
		t.Error("the page does not open the event stream")
	}
}

// In a race the frame carries every kart with its place and progress.
func TestSpectatorFrameOfARace(t *testing.T) {
	s, addr := startServer(t)
	s.page = newSpectator()
	c := dial(t, addr)
	c.send((&proto.Hello{Players: 1}).Encode())
	c.recv(proto.KindWelcome)
	c.send((&proto.Lobby{Ready: true, Colors: [proto.MaxLocal]int{2, -1}, Gophers: [proto.MaxLocal]int{6, -1}, Course: -1, Skill: -1, Class: -1}).Encode())
	c.recv(proto.KindStart)
	var f frame
	deadline := time.Now().Add(2 * time.Second)
	for f.State != "racing" {
		if time.Now().After(deadline) {
			t.Fatalf("no racing frame: %+v", f)
		}
		time.Sleep(20 * time.Millisecond)
		s.page.mu.Lock()
		err := json.Unmarshal(s.page.latest, &f)
		s.page.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(f.Karts) != 5 {
		t.Fatalf("frame %+v", f)
	}
	if f.Karts[4].Gopher != 6 {
		t.Fatalf("human gopher %d", f.Karts[4].Gopher)
	}
	places := map[int]bool{}
	for _, k := range f.Karts {
		places[k.Place] = true
		if k.Progress < 0 || k.Progress >= 1 {
			t.Errorf("%s at %.2f of the way around", k.Name, k.Progress)
		}
	}
	bot := false
	for _, n := range gokart.BotNames {
		if n == f.Karts[0].Name {
			bot = true
		}
	}
	if len(places) != 5 || !strings.HasPrefix(f.Karts[4].Name, "PLAYER") || f.Karts[4].Bot {
		t.Errorf("karts %+v", f.Karts)
	}
	if !bot || !f.Karts[0].Bot {
		t.Errorf("kart 0 is %q, bot %v", f.Karts[0].Name, f.Karts[0].Bot)
	}
}
