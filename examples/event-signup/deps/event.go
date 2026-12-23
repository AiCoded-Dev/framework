package deps

import "time"

// Event is what visitors sign up for.
type Event struct {
	Name    string
	Summary string
	Place   string
	Address string
	Start   time.Time
	End     time.Time
}

// lisbon is the time zone of the open day, in spring.
var lisbon = time.FixedZone("WEST", 60*60)

// OpenDay is the event of this app, which search engines and sharing previews describe.
var OpenDay = Event{
	Name:    "Spring open day",
	Summary: "Come and see how we work: a morning or an afternoon session at our Lisbon office, free for anyone who signs up.",
	Place:   "Acme Lisbon office",
	Address: "Rua do Exemplo 1, 1100-001 Lisboa, Portugal",
	Start:   time.Date(2027, time.April, 17, 10, 0, 0, 0, lisbon),
	End:     time.Date(2027, time.April, 17, 16, 0, 0, 0, lisbon),
}
