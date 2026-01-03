package config

import (
	"slices"
	"testing"
)

// isExcludedSwitch - original implementation using switch
func isExcludedSwitch(flag string) bool {
	switch flag {
	case "config", "help", "name", "change-set":
		return true
	default:
		return false
	}
}

// isExcludedSlices - new implementation using slices.Contains
func isExcludedSlices(flag string) bool {
	return slices.Contains([]string{"config", "help", "name", "change-set"}, flag)
}

// isExcludedSlicesPreallocated - optimized version with preallocated slice
var excludedFlags = []string{"config", "help", "name", "change-set"}

func isExcludedSlicesPreallocated(flag string) bool {
	return slices.Contains(excludedFlags, flag)
}

// Benchmark for switch version - excluded flag
func BenchmarkIsExcludedSwitch_Excluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSwitch("config")
	}
}

// Benchmark for slices.Contains version - excluded flag
func BenchmarkIsExcludedSlices_Excluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlices("config")
	}
}

// Benchmark for preallocated slices version - excluded flag
func BenchmarkIsExcludedSlicesPreallocated_Excluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlicesPreallocated("config")
	}
}

// Benchmark for switch version - non-excluded flag
func BenchmarkIsExcludedSwitch_NotExcluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSwitch("dsn")
	}
}

// Benchmark for slices.Contains version - non-excluded flag
func BenchmarkIsExcludedSlices_NotExcluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlices("dsn")
	}
}

// Benchmark for preallocated slices version - non-excluded flag
func BenchmarkIsExcludedSlicesPreallocated_NotExcluded(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlicesPreallocated("dsn")
	}
}

// Benchmark for switch version - last element
func BenchmarkIsExcludedSwitch_LastElement(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSwitch("change-set")
	}
}

// Benchmark for slices.Contains version - last element
func BenchmarkIsExcludedSlices_LastElement(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlices("change-set")
	}
}

// Benchmark for preallocated slices version - last element
func BenchmarkIsExcludedSlicesPreallocated_LastElement(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = isExcludedSlicesPreallocated("change-set")
	}
}

// Benchmark with realistic mixed workload
func BenchmarkIsExcludedSwitch_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "strategy", "change-set", "migrations"}
	for i := 0; i < b.N; i++ {
		for _, flag := range flags {
			_ = isExcludedSwitch(flag)
		}
	}
}

func BenchmarkIsExcludedSlices_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "strategy", "change-set", "migrations"}
	for i := 0; i < b.N; i++ {
		for _, flag := range flags {
			_ = isExcludedSlices(flag)
		}
	}
}

func BenchmarkIsExcludedSlicesPreallocated_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "strategy", "change-set", "migrations"}
	for i := 0; i < b.N; i++ {
		for _, flag := range flags {
			_ = isExcludedSlicesPreallocated(flag)
		}
	}
}
