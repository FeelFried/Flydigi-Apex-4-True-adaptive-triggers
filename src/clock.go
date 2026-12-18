//go:build !windows

package main

import "time"

var clock0 = time.Now()

// mono — точные часы от запуска программы.
func mono() time.Duration { return time.Since(clock0) }
