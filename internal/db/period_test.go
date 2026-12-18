package db_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestListenActivityOptsToTimes(t *testing.T) {

	// default range
	// opts := db.ListenActivityOpts{}
	// t1, t2 := db.ListenActivityOptsToTimes(opts)
	// t.Logf("%s to %s", t1, t2)
	// assert.WithinDuration(t, bod(time.Now().Add(-11*24*time.Hour)), t1, 5*time.Second)
	// assert.WithinDuration(t, eod(time.Now()), t2, 5*time.Second)
}

func TestPeriodUnset(t *testing.T) {
	var p db.Period
	require.True(t, p.IsZero())
}
