//go:build !windows

package main

func metrics() (cpu, total, used uint64) { return 0, 4096, 0 }
func procMB(int) uint64                  { return 0 }
