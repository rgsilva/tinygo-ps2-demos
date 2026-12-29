package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	gokart "github.com/rgsilva/ps2go-demos/demos/gokart/sim"
)

// The spectator page: the race seen from above in a browser, for the
// audience. The page is served at /, the courses' shapes at /shape/N,
// and the state as server-sent events at /state, a frame every few
// ticks (see spectatorEvery).

//go:embed spectator.html
var spectatorPage []byte

const spectatorEvery = 6 // ticks between frames, ten a second

// A frame is the server's state for the page.
type frame struct {
	State     string      `json:"state"` // lobby, countdown or racing
	Course    int         `json:"course"`
	Name      string      `json:"courseName"`
	Laps      int         `json:"laps"`
	Class     string      `json:"class"`
	Bots      string      `json:"bots"`
	Countdown int         `json:"countdown"` // seconds to the start
	Tick      int         `json:"tick"`
	Slots     []frameSlot `json:"slots"`
	Karts     []frameKart `json:"karts"`
}

type frameSlot struct {
	Name   string `json:"name"`
	Color  int    `json:"color"`
	Gopher int    `json:"gopher"`
	Ready  bool   `json:"ready"`
}

type frameKart struct {
	Name     string  `json:"name"`
	Color    int     `json:"color"`
	Gopher   int     `json:"gopher"`
	Progress float32 `json:"progress"` // 0..1 of the way around the track
	Lane     float32 `json:"lane"`     // road half-widths, positive to the right
	Lap      int     `json:"lap"`
	Place    int     `json:"place"`
	Item     int     `json:"item"`
	Coins    int     `json:"coins"`
	Bot      bool    `json:"bot"`
	Finished bool    `json:"finished"`
}

// A spectator hands the frames to the page's connections.
type spectator struct {
	mu      sync.Mutex
	latest  []byte
	version uint64
	shapes  [][]byte // each course's plan, as JSON
}

func newSpectator() *spectator {
	sp := &spectator{}
	for _, c := range gokart.Courses {
		shape := c.Build().Shape()
		const points = 200
		pts := make([][2]float32, points)
		for i := range pts {
			p := shape[i*len(shape)/points]
			pts[i] = [2]float32{p.X, p.Y}
		}
		b, _ := json.Marshal(pts)
		sp.shapes = append(sp.shapes, b)
	}
	sp.publish(&frame{State: "lobby", Name: gokart.Courses[0].Name, Class: gokart.ClassNames[gokart.ClassNormal],
		Bots: gokart.SkillNames[gokart.SkillNormal], Slots: []frameSlot{}, Karts: []frameKart{}})
	return sp
}

// publish makes f the frame the page gets next.
func (sp *spectator) publish(f *frame) {
	b, err := json.Marshal(f)
	if err != nil {
		return
	}
	sp.mu.Lock()
	sp.latest, sp.version = b, sp.version+1
	sp.mu.Unlock()
}

// serve answers the page's requests on port until the server ends.
func (sp *spectator) serve(port int) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(spectatorPage)
	})
	mux.HandleFunc("/shape/", func(w http.ResponseWriter, r *http.Request) {
		var i int
		if _, err := fmt.Sscanf(r.URL.Path, "/shape/%d", &i); err != nil || i < 0 || i >= len(sp.shapes) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(sp.shapes[i])
	})
	mux.HandleFunc("/state", sp.stream)
	mux.HandleFunc("/frame", func(w http.ResponseWriter, r *http.Request) {
		sp.mu.Lock()
		b := sp.latest
		sp.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	log.Printf("spectator page on http port %d", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), mux); err != nil {
		log.Printf("spectator page: %v", err)
	}
}

// stream sends every new frame as a server-sent event.
func (sp *spectator) stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	var seen uint64
	for {
		sp.mu.Lock()
		b, v := sp.latest, sp.version
		sp.mu.Unlock()
		if v != seen {
			seen = v
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			flusher.Flush()
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(tickEvery * spectatorEvery / 2):
		}
	}
}

// frame is the server's state as the page shows it.
func (s *server) frame() *frame {
	f := &frame{State: "lobby", Course: s.course, Name: gokart.Courses[s.course].Name, Laps: s.laps,
		Class: gokart.ClassNames[s.class], Bots: gokart.SkillNames[s.skill], Tick: s.tick,
		Slots: []frameSlot{}, Karts: []frameKart{}}
	for i, sl := range s.slots {
		f.Slots = append(f.Slots, frameSlot{Name: s.slotName(i), Color: sl.color, Gopher: sl.gopher, Ready: sl.ready})
	}
	if s.countdown > 0 {
		f.State = "countdown"
		f.Countdown = (s.countdown + 59) / 60
	}
	if s.race == nil {
		return f
	}
	f.State = "racing"
	r := s.race
	for i := range r.Karts {
		k := &r.Karts[i]
		name := ""
		if i < len(s.names) {
			name = s.names[i]
		}
		bot := i < s.botKarts
		f.Karts = append(f.Karts, frameKart{Name: name, Color: k.Color, Gopher: k.Gopher, Progress: r.Track.Wrap(k.Pos) / r.Track.Length(),
			Lane: k.X, Lap: k.Lap, Place: r.Position(i), Item: k.Item, Coins: k.Coins, Bot: bot, Finished: r.Finished(i)})
	}
	return f
}
