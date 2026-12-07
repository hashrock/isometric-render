//go:build e2e

package main

// Built with -tags e2e, the app can be driven and captured from outside
// through MYGO_AUTOMATION=<socket> (see scripts/e2e.sh).
import _ "github.com/egoist/mygo/plugins/automation"
