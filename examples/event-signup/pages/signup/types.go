package signup

import "time"

// EventData is the open day as structured data, a schema.org Event, which search engines read.
type EventData struct {
	Context     string    `json:"@context"`
	Type        string    `json:"@type"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	StartDate   time.Time `json:"startDate"`
	EndDate     time.Time `json:"endDate"`
	URL         string    `json:"url"`
	Location    Place     `json:"location"`
}

// Place is where the open day is.
type Place struct {
	Type    string `json:"@type"`
	Name    string `json:"name"`
	Address string `json:"address"`
}
