// Repair requests is a workshop's site: visitors sign in to ask for a repair and follow their own
// requests, and the workshop reads them all.
package main

import (
	"aicoded.dev/framework/app"

	"repair-requests/deps"
	"repair-requests/pages"
)

func main() {
	d := &deps.Deps{}
	app.Main(app.Options{Handler: pages.NewHandler(d), OnStart: d.Start})
}
