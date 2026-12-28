package main

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestHideLine(t *testing.T) {
	const main, kid, other = "main", "kid", "other"
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for name, x := range map[string]struct {
		hide, state string
		main        ccFile // how the session looks when it is hidden
		happens     func(c *claudeReader)
		want        []string // the lines after that
		hidden      int
	}{
		"nothing happens": {main, "wait", ccFile{finished: true, last: ago(time.Minute)}, func(*claudeReader) {},
			[]string{other}, 1},
		"an idle session gets a new task": {main, "wait", ccFile{finished: true, last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].finished, c.files[main].last = false, now
		}, []string{main, kid, other}, 0},
		"an idle session has answered in between": {main, "wait", ccFile{finished: true, last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].last = now
		}, []string{main, kid, other}, 0},
		"a working session takes its next step": {main, "work", ccFile{last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].last = now
		}, []string{other}, 1},
		"a working session is done": {main, "work", ccFile{last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].finished, c.files[main].last = true, now
		}, []string{main, kid, other}, 0},
		"a working session asks something": {main, "work", ccFile{last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].tool, c.files[main].last = "AskUserQuestion", now
		}, []string{main, kid, other}, 0},
		"a question stays unanswered": {main, "ask", ccFile{tool: "AskUserQuestion", last: ago(time.Minute)}, func(*claudeReader) {},
			[]string{other}, 1},
		"a second question": {main, "ask", ccFile{tool: "AskUserQuestion", last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[main].last = now
		}, []string{main, kid, other}, 0},
		"only a subagent": {kid, "done", ccFile{last: ago(time.Minute)}, func(*claudeReader) {}, []string{main, other}, 1},
		"a subagent goes on": {kid, "done", ccFile{last: ago(time.Minute)}, func(c *claudeReader) {
			c.files[kid].finished, c.files[kid].last = false, now
		}, []string{main, kid, other}, 0},
		"the screen is behind": {main, "wait", ccFile{last: ago(time.Minute)}, func(*claudeReader) {}, []string{main, kid, other}, 0},
		"unknown line":         {"x", "wait", ccFile{last: ago(time.Minute)}, func(*claudeReader) {}, []string{main, kid, other}, 0},
	} {
		c := newClaude("x")
		x.main.session = main
		c.files[main] = &x.main
		c.files[kid] = &ccFile{session: main, agent: true, finished: true, last: ago(2 * time.Minute)}
		c.files[other] = &ccFile{session: other, finished: true, last: ago(10 * time.Minute)}
		if ok := c.hide(lineKey(x.hide), x.state, now); ok != (name != "the screen is behind" && name != "unknown line") {
			t.Errorf("%s: hidden is %v", name, ok)
		}
		x.happens(c)
		names := map[string]string{lineKey(main): main, lineKey(kid): kid, lineKey(other): other}
		list := func() (got []string) {
			rows, _, _ := c.live(now)
			for _, r := range rows {
				got = append(got, names[r.Key])
			}
			return
		}
		for range 2 { // the second time nothing new has happened
			if got := list(); !slices.Equal(got, x.want) || len(c.hidden) != x.hidden {
				t.Errorf("%s: %q with %d hidden, want %q with %d", name, got, len(c.hidden), x.want, x.hidden)
			}
		}
		c.showHidden()
		if got := list(); len(got) != 3 {
			t.Errorf("%s: %q after showing everything", name, got)
		}
	}
}

// A subagent that was hidden while it worked does not come back only to say that it is done.
func TestHiddenSubagentFinishes(t *testing.T) {
	now := time.Now()
	c := newClaude("x")
	c.files["m"] = &ccFile{session: "m", last: now}
	k := &ccFile{session: "m", agent: true, last: now}
	c.files["k"] = k
	if !c.hide(lineKey("k"), "work", now) {
		t.Fatal("not hidden")
	}
	for _, x := range []struct {
		finished bool
		at       time.Duration
		want     int
	}{{false, 1, 1}, {true, 2, 1}, {true, 2, 1}, {false, 3, 2}} {
		k.finished, k.last = x.finished, now.Add(x.at*time.Second)
		if rows, _, _ := c.live(now.Add(x.at * time.Second)); len(rows) != x.want {
			t.Errorf("%+v: %d lines", x, len(rows))
		}
	}
}

// The phone may hide lines, but a website may not.
func TestHideFromScreen(t *testing.T) {
	a, _, _ := localApp(t)
	c := a.sampler.claude
	c.files["m"] = &ccFile{session: "m", finished: true, last: time.Now()}
	h := newServer(a.displayRoutes()).Handler
	for _, x := range []struct {
		path, header string
		code, hidden int
	}{
		{"/hide/" + lineKey("m") + "?state=wait", "", http.StatusForbidden, 0},
		{"/hide/" + lineKey("m") + "?state=work", "1", http.StatusConflict, 0},
		{"/hide/..%2F?state=wait", "1", http.StatusConflict, 0},
		{"/hide/" + lineKey("m") + "?state=wait", "1", http.StatusNoContent, 1},
		{"/show", "", http.StatusForbidden, 1},
		{"/show", "1", http.StatusNoContent, 0},
	} {
		if got := ask(h, "POST", "localhost:8765", x.path, x.header).Code; got != x.code || len(c.hidden) != x.hidden {
			t.Errorf("%s: %d with %d hidden", x.path, got, len(c.hidden))
		}
	}
}
