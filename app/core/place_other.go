//go:build !darwin && !windows && (!linux || android)

package core

func systemPlace() string { return "" } // Android tells it, see NetworkIs
