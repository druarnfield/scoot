package main

import (
	"errors"
	"strconv"
)

// Row is one synthetic row: 12 VARCHAR, 10 DOUBLE, 4 BIGINT, 2 TIMESTAMP (unix micros), 2 BOOLEAN.
// Bit c of Null set means column c (in table order) is NULL.
type Row struct {
	S    [12]string
	F    [10]float64
	I    [4]int64
	T    [2]int64
	B    [2]bool
	Null uint32
}

const (
	nS, nF, nI, nT, nB = 12, 10, 4, 2, 2
	nCols              = 30
	baseMicros         = 1_700_000_000_000_000
)

var pool = func() []string {
	p := make([]string, 4000)
	for i := range p {
		p[i] = "val-" + strconv.Itoa(i*7919%100000) + "-x"[:1+i%2]
	}
	return p
}()

func mix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// gen fills r with row i. Cheap: no allocation except the two unique-string columns.
func gen(i int, r *Row) {
	h := mix(uint64(i))
	r.Null = 0
	for c := 0; c < nCols; c++ {
		if mix(h+uint64(c)*31)%20 == 0 { // ~5% NULL
			r.Null |= 1 << c
		}
	}
	for c := 0; c < 10; c++ { // pooled strings, many repeats
		r.S[c] = pool[mix(h+uint64(c))%uint64(len(pool)/(1+c*50))]
	}
	r.S[10] = "id-" + strconv.Itoa(i) // unique
	r.S[11] = "k" + strconv.FormatUint(h%1_000_000_000_000, 36)
	for c := range r.F {
		r.F[c] = float64(mix(h+uint64(100+c))%1_000_000) / 100
	}
	for c := range r.I {
		r.I[c] = int64(mix(h+uint64(200+c)) % 1_000_000)
	}
	for c := range r.T {
		r.T[c] = baseMicros + int64(i)*1000 + int64(c)
	}
	r.B[0] = h&1 == 0
	r.B[1] = h&2 == 0
}

func (r *Row) null(c int) bool { return r.Null&(1<<c) != 0 }

// payload approximates the bytes a row carries: string bytes plus 8 per number/timestamp, 1 per bool.
func (r *Row) payload() int {
	n := nF*8 + nI*8 + nT*8 + nB
	for _, s := range r.S {
		n += len(s)
	}
	return n
}

var errInjected = errors.New("injected failure")

const createSQL = `CREATE TABLE t (s0 VARCHAR,s1 VARCHAR,s2 VARCHAR,s3 VARCHAR,s4 VARCHAR,s5 VARCHAR,s6 VARCHAR,s7 VARCHAR,s8 VARCHAR,s9 VARCHAR,s10 VARCHAR,s11 VARCHAR,
f0 DOUBLE,f1 DOUBLE,f2 DOUBLE,f3 DOUBLE,f4 DOUBLE,f5 DOUBLE,f6 DOUBLE,f7 DOUBLE,f8 DOUBLE,f9 DOUBLE,
i0 BIGINT,i1 BIGINT,i2 BIGINT,i3 BIGINT, t0 TIMESTAMP,t1 TIMESTAMP, b0 BOOLEAN,b1 BOOLEAN)`
