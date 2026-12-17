//go:build !windows

package app

func watchFloatDismiss(regions func() []uintptr, done <-chan struct{}, dismiss func()) {}
