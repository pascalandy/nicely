package main

import (
	"flag"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"testing/synctest"
)

// Only the doctor timeout cases run the ncly subprocess on a simulated
// clock. Re-enter TestScripts to get a testing.T for synctest.
func runDoctorClock(m *testing.M) {
	// Start Go's signal handling outside the bubble. Its system thread
	// cannot synchronize with channels created inside synctest.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE, syscall.SIGTERM, os.Interrupt)
	if err := flag.Set("test.run", "^TestScripts$"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func doctorClock() bool {
	return filepath.Base(os.Args[0]) == "ncly" && os.Getenv("NCLY_TEST_DOCTOR_CLOCK") == "1"
}

func testDoctorClock(t *testing.T) {
	synctest.Test(t, func(*testing.T) { testNcly() })
}

// testNcly runs ncly with a short cleanup and the test keychain.
func testNcly() {
	shortCleanup()
	useTestKeychain()
	main()
}
