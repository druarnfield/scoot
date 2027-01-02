//go:build !windows

package main

import "errors"

// cpuUsed is for Windows, where SSAS is.
func cpuUsed(string) (float64, error) {
	return 0, errors.New("SSAS runs on Windows alone")
}

// kernelUsed is for Windows too.
func kernelUsed(string) (float64, error) {
	return 0, errors.New("SSAS runs on Windows alone")
}
