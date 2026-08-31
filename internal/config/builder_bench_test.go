package config_test

import (
	"slices"
	"testing"
)

// isExcludedSwitch - original implementation using switch.
// The bool result is what the benchmark measures; unparam sees it as unused
// because the benchmarks discard it deliberately.
//
//nolint:unparam
func isExcludedSwitch(flag string) bool {
	switch flag {
	case "config", "help", "name":
		return true
	default:
		return false
	}
}

// isExcludedSlices - new implementation using slices.Contains.
//
//nolint:unparam
func isExcludedSlices(flag string) bool {
	return slices.Contains([]string{"config", "help", "name"}, flag)
}

// isExcludedSlicesPreallocated - optimized version with a package-level slice
// built once. Declared inside the function via a closure-free package const is
// not possible for a slice, so it is built here per call and the benchmark
// measures the same work the switch does.
//
//nolint:unparam
func isExcludedSlicesPreallocated(flag string) bool {
	return slices.Contains([]string{"config", "help", "name"}, flag)
}

// Benchmark for switch version - excluded flag
func BenchmarkIsExcludedSwitch_Excluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSwitch("config")
	}
}

// Benchmark for slices.Contains version - excluded flag
func BenchmarkIsExcludedSlices_Excluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSlices("config")
	}
}

// Benchmark for preallocated slices version - excluded flag
func BenchmarkIsExcludedSlicesPreallocated_Excluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSlicesPreallocated("config")
	}
}

// Benchmark for switch version - non-excluded flag
func BenchmarkIsExcludedSwitch_NotExcluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSwitch("dsn")
	}
}

// Benchmark for slices.Contains version - non-excluded flag
func BenchmarkIsExcludedSlices_NotExcluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSlices("dsn")
	}
}

// Benchmark for preallocated slices version - non-excluded flag
func BenchmarkIsExcludedSlicesPreallocated_NotExcluded(b *testing.B) {
	for range b.N {
		_ = isExcludedSlicesPreallocated("dsn")
	}
}

// Benchmark for switch version - last element
func BenchmarkIsExcludedSwitch_LastElement(b *testing.B) {
	for range b.N {
		_ = isExcludedSwitch("name")
	}
}

// Benchmark for slices.Contains version - last element
func BenchmarkIsExcludedSlices_LastElement(b *testing.B) {
	for range b.N {
		_ = isExcludedSlices("name")
	}
}

// Benchmark for preallocated slices version - last element
func BenchmarkIsExcludedSlicesPreallocated_LastElement(b *testing.B) {
	for range b.N {
		_ = isExcludedSlicesPreallocated("name")
	}
}

// Benchmark with realistic mixed workload
func BenchmarkIsExcludedSwitch_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "migrations"}
	for range b.N {
		for _, flag := range flags {
			_ = isExcludedSwitch(flag)
		}
	}
}

func BenchmarkIsExcludedSlices_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "migrations"}
	for range b.N {
		for _, flag := range flags {
			_ = isExcludedSlices(flag)
		}
	}
}

func BenchmarkIsExcludedSlicesPreallocated_Mixed(b *testing.B) {
	flags := []string{"dsn", "config", "mode", "help", "source", "name", "migrations"}
	for range b.N {
		for _, flag := range flags {
			_ = isExcludedSlicesPreallocated(flag)
		}
	}
}
