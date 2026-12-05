// Command owner is an app whose code compares the viewer's Subject, sometimes before it checks
// Authenticated().
package main

import (
	"aicoded.dev/framework/app"

	_ "owner/bad"
	_ "owner/good"
)

func main() {
	app.Main(app.Options{})
}
