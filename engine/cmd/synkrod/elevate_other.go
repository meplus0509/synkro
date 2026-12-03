//go:build !windows

package main

func elevateAtStart(dir string) bool { return false }
