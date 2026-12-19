//go:build !linux

package main

type cpuSample struct {
	total uint64
	idle  uint64
}

func readCPUSample() cpuSample { return cpuSample{} }

func readMem() (uint64, uint64) { return 0, 0 }

func readLoad() (float64, float64, float64) { return 0, 0, 0 }

func readUptime() int64 { return 0 }

func diskUsage(path string) (uint64, uint64) { return 0, 0 }
