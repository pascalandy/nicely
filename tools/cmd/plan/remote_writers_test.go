package main

// remoteWriters lists commands whose user write is a remote API mutation.
// They have no local file publication for CompetingWriter to guard.
var remoteWriters = map[string]string{
	"eagle": "describe",
}
