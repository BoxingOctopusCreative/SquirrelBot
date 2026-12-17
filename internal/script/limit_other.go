//go:build !linux

package script

// limitWorkerMemory has no hard limit off Linux. Production runs on Linux; elsewhere the
// worker still keeps a runaway script out of the bot's own process.
func limitWorkerMemory(headroom uint64) {}
