package paynow

import (
	"errors"
	"fmt"
	"strconv"
	"time"
)

const (
	// flakeEpochMillis is 2022-02-22T22:22:22Z, the origin of Flake IDs.
	flakeEpochMillis   = 1645568542000
	flakeTimestampBits = 22
)

// ErrInvalidFlakeID means a string is not a PayNow Flake ID.
var ErrInvalidFlakeID = errors.New("paynow: invalid flake ID")

// FlakeTime returns the creation time encoded in a Flake ID.
func FlakeTime(id string) (time.Time, error) {
	n, err := strconv.ParseInt(id, 10, 64)

	if err != nil || n < 0 {
		return time.Time{}, fmt.Errorf("%w: %q", ErrInvalidFlakeID, id)
	}

	return time.UnixMilli(n>>flakeTimestampBits + flakeEpochMillis).UTC(), nil
}
