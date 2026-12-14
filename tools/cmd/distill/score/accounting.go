package score

import (
	"fmt"
	"math"
)

type Profile struct{ Model, Effort string }

type Session struct {
	ID string
	Profile
	Events []Event
}

// Each event contains exclusive usage. Reads lists separate events in the requesting session.
// A delegated read names its caller. Its ID occurs in exactly one caller list.
type Event struct {
	ID, Source, Currency, Reason, Caller string
	Reads                                []string
	Usage
}

type Usage struct{ Millis, InputTokens, OutputTokens, Micros *int64 }

type Total struct {
	*Usage
	Sources, Missing map[string]string
}

type Accounting struct {
	Total Total
	Roles map[string]Total
}

func (a *Accounting) add(role string, e Event) error {
	if a.Roles == nil {
		a.Roles = map[string]Total{}
	}
	r := a.Roles[role]
	for _, total := range []*Total{&a.Total, &r} {
		if total.Usage == nil {
			total.Usage = &Usage{new(int64), new(int64), new(int64), new(int64)}
			total.Missing = map[string]string{}
			total.Sources = map[string]string{}
		}
		total.Sources[e.ID] = e.Source
		var err error
		sum := func(dst, v *int64) *int64 {
			switch {
			case v == nil:
				if !present(e.Reason) {
					err = fmt.Errorf("%s: explain unavailable usage", e.ID)
				}
				total.Missing[e.ID] = e.Reason
				return nil
			case *v < 0 || dst != nil && *v > math.MaxInt64-*dst:
				err = fmt.Errorf("%s: invalid or overflowing usage", e.ID)
			case dst != nil:
				*dst += *v
			}
			return dst
		}
		total.Millis = sum(total.Millis, e.Millis)
		total.InputTokens = sum(total.InputTokens, e.InputTokens)
		total.OutputTokens = sum(total.OutputTokens, e.OutputTokens)
		total.Micros = sum(total.Micros, e.Micros)
		if err != nil {
			return err
		}
	}
	a.Roles[role] = r
	return nil
}

type identity struct {
	role    string
	profile Profile
}

type ledger struct {
	events   map[string]string
	sessions map[string]identity
	report   *Report
}

func (l ledger) record(t *Trial, role string, s Session) error {
	current := identity{role, s.Profile}
	prior, seen := l.sessions[s.ID]
	if !present(s.ID, s.Model, s.Effort) || len(s.Events) == 0 || seen && (role != "coordination" || prior != current) {
		return fmt.Errorf("missing or reused %s session, profile or usage", role)
	}
	l.sessions[s.ID] = current
	t.Profiles[s.ID] = s.Profile
	reads := map[string]string{}
	for _, e := range s.Events {
		if !present(e.ID, e.Source) || l.events[e.ID] != "" || e.Currency != l.report.Currency {
			return fmt.Errorf("%s: missing, duplicate or incompatible event", e.ID)
		}
		l.events[e.ID] = s.ID
		for _, id := range e.Reads {
			if reads[id] != "" || e.Caller != "" {
				return fmt.Errorf("duplicate or nested read %s", id)
			}
			reads[id] = e.ID
		}
		if err := t.add(role, e); err != nil {
			return err
		}
		if err := l.report.add(role, e); err != nil {
			return err
		}
	}
	for _, e := range s.Events {
		if reads[e.ID] != e.Caller {
			return fmt.Errorf("conflicting caller for %s", e.ID)
		}
		delete(reads, e.ID)
	}
	if len(reads) != 0 {
		return fmt.Errorf("missing delegated read for %s", s.ID)
	}
	return nil
}
