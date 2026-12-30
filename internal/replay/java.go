package replay

import (
	"context"
	"encoding/json"
	"time"

	"allstack/internal/javacheck"
)

// The API host does not launch the JVM. An offline non-root container sees
// only Main.java and returns observations, never the rule or a verdict.
func (d Docker) runJava(ctx context.Context, job Job) Outcome {
	probe, err := javacheck.Probe()
	if err != nil {
		return Infrastructure()
	}
	src := job.Files[javacheck.Source]
	record := javacheck.Transcript{State: javacheck.Missing}
	if len(src) > 0 && len(src) <= javacheck.MaxBytes {
		var rule struct {
			Cases []struct {
				TimeoutMS int `json:"timeoutMs"`
			}
		}
		if json.Unmarshal(job.Rule, &rule) != nil || len(rule.Cases) != 1 {
			return Infrastructure()
		}
		timeout := time.Duration(rule.Cases[0].TimeoutMS) * time.Millisecond
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		timed, stop := context.WithTimeout(ctx, timeout)
		defer stop()
		input := Job{JavaProbe: probe, Files: map[string][]byte{javacheck.Source: src}}
		raw, err := d.run(timed, "none", JavaImage, "java-cost", input, 48<<10)
		if err != nil || json.Unmarshal(raw, &record) != nil {
			return Infrastructure()
		}
	}
	return javaResult(job, probe, record)
}

func javaResult(job Job, probe int, record javacheck.Transcript) Outcome {
	switch record.State {
	case javacheck.Complete:
		if len(record.Lines) != len(javacheck.Arguments(probe)) {
			return Infrastructure()
		}
	case javacheck.Missing, javacheck.Runtime, javacheck.Compile, javacheck.TooLong, javacheck.Deadline:
	default:
		return Infrastructure()
	}
	if msg := javacheck.Grade(probe, record); msg != "" {
		status := "assertion_failed"
		if record.State == javacheck.Deadline {
			status = "timeout"
		}
		return Outcome{State: Failed, Message: msg, Cases: []Case{{ID: javacheck.CaseID, Status: status}}}
	}
	return Confirm(job, Outcome{State: Passed, Cases: []Case{{ID: javacheck.CaseID, Status: Passed}}})
}
