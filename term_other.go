//go:build !(darwin || linux)

package main

// ttyWidth is not supported here; termWidth falls back to $COLUMNS.
func ttyWidth() int { return 0 }
