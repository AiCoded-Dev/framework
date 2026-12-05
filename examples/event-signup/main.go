// Event sign-up lets anyone on the internet sign up for the open day, and organisers list who did.
package main

import (
	"aicoded.dev/framework/app"

	"event-signup/deps"
	"event-signup/pages"
)

func main() {
	d := &deps.Deps{}
	app.Main(app.Options{Handler: pages.NewHandler(d), OnStart: d.Start})
}
