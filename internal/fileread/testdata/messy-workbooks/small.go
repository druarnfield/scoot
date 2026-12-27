package main

import (
	"math"
	"strconv"
	"strings"
)

func abs(v float64) float64    { return math.Abs(v) }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
func itoa(n int) string        { return strconv.Itoa(n) }
func lower(s string) string    { return strings.ToLower(s) }
