package main

import (
	"net/url"
	"slices"
	"strings"

	"github.com/gomodule/redigo/redis"
)

const founderLimit = 20

var (
	readElection   = script("founder_page", "authority")
	changeElection = script("founder_vote", "authority", "revoke", "modlog")
)

type founderElection struct {
	Members                   []string
	Round, Serial, Expires    int64
	Candidate                 string
	Removal                   bool
	Accepted, Proposed, Voted bool
}

func (e *founderElection) Eligible() int {
	if e.Removal {
		return len(e.Members) - 1
	}
	return len(e.Members)
}

func (e *founderElection) Required() int { return (2*e.Eligible() + 2) / 3 }
func (e *founderElection) Full() bool    { return len(e.Members) >= founderLimit }

// The marker is specific to this election and never supplied by a form.
// The ballot can reject a second vote without keeping a voter-to-choice map.
func (q *request) founderMarker(round string) string {
	return "v:" + q.sign("founder-vote", num(q.User.Serial), round)
}

func (p *page) founderPage(args url.Values) error {
	c := p.primary.Get()
	rows, err := redis.Values(readElection.Do(c, p.prefix, p.viewer(), p.Now))
	c.Close()
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return missing()
	}
	e := &founderElection{}
	if _, err := redis.Scan(rows, &e.Members, &e.Round, &e.Candidate, &e.Serial,
		&e.Expires, &e.Accepted, &e.Proposed, &e.Removal); err != nil {
		return err
	}
	p.View, p.Title, p.Election = "founders", "Site founders", e
	if !p.User.Mod {
		p.Title = "Your founder nomination"
		return nil
	}
	if args.Has("resign") {
		if len(e.Members) < 2 {
			return bad("Appoint another founder before stepping down.")
		}
		p.Mode, p.Title = "resign", "Step down as a site founder?"
		return nil
	}
	if e.Candidate != "" {
		if e.Removal {
			p.Title = "Founder removal vote"
			if e.Candidate == p.viewer() {
				return nil
			}
		}
		e.Voted, err = redis.Bool(p.do("HEXISTS", p.prefix+"founder-election", p.founderMarker(num(e.Round))))
		return err
	}
	if !args.Has("name") {
		if name := args.Get("elected"); slices.Contains(e.Members, name) {
			p.Message = name + " is now a site founder."
		} else if args.Has("removed") {
			p.Message = "The founder was removed."
		} else if args.Has("closed") {
			p.Message = "Vote closed. The founder list is unchanged."
		}
		return nil
	}
	name := strings.ToLower(strings.TrimSpace(args.Get("name")))
	if !username.MatchString(name) || name == p.viewer() {
		return bad("Choose another member.")
	}
	e.Removal = args.Has("remove")
	if e.Removal {
		if len(e.Members) < 3 || !slices.Contains(e.Members, name) {
			return bad("Removal requires at least three current founders.")
		}
		p.Title = "Propose removing a founder"
	} else if e.Full() {
		return bad("The site founder list is full.")
	}
	p.Profile, err = p.lookup(name)
	if err != nil {
		return err
	}
	if p.Profile.Founder != e.Removal || p.Profile.Serial == 0 {
		return bad("Check the member’s current role and try again.")
	}
	e.Candidate, e.Serial = name, p.Profile.Serial
	return nil
}

func (q *request) founderAction(f url.Values) error {
	op, name, round := f.Get("action"), f.Get("name"), f.Get("round")
	if !username.MatchString(name) || number(f.Get("serial")) <= 0 || !f.Has("round") {
		return bad("Invalid founder action.")
	}
	if !q.User.accepts(strings.TrimSpace(f.Get("key"))) {
		return bad("Incorrect access key.")
	}
	if op == "resign" && strings.TrimSpace(f.Get("confirm")) != q.viewer() {
		return bad("Type your username to confirm that you want to step down.")
	}
	// The nomination opens the next round. In a one-person electorate it
	// also records the founder's approval under that round's marker.
	markerRound := round
	if op == "nominate" {
		markerRound = num(number(round) + 1)
	}
	result, err := q.run(changeElection, op, q.Now, q.viewer(), q.User.keyHash, name,
		f.Get("serial"), round, q.founderMarker(markerRound))
	if err != nil {
		return err
	}
	if result == "resigned" || (result == "elected" && op == "accept") {
		// All former sessions were revoked. This POST proved possession
		// of the access key, so issue a fresh session on this device only.
		if err := q.startSession(q.User); err != nil {
			return err
		}
	}
	switch result {
	case "elected":
		return q.redirect("/founders?elected=" + name)
	case "removed":
		return q.redirect("/founders?removed=1")
	case "resigned":
		return q.redirect("/account?saved=resigned")
	case "closed":
		if op == "decline" || op == "accept" {
			return q.redirect("/account?saved=nomination-closed")
		}
		return q.redirect("/founders?closed=1")
	}
	return q.redirect("/founders")
}
