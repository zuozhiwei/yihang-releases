//go:build portable

package main

import _ "embed"

// The packaging script places these assets beside the Go source in a private
// staging directory. They are never part of the WebView's frontend filesystem.
//
//go:embed catalog.db
var portableCatalog string

//go:embed runner.zip
var portableRunner string

//go:embed runner-id
var portableRunnerID string

//go:embed api-endpoint
var portableEndpoint string

func init() {
	portable = &portableBundle{
		catalog: portableCatalog, runner: portableRunner, runnerID: portableRunnerID, endpoint: portableEndpoint,
	}
}
