// A relay between a client and an SSAS server, for ticket #573: it listens
// on a local port, forwards each connection to the server, counts the bytes
// each way and, with -dir, writes them as they passed.
//
//	conn-N.c2s.bin, conn-N.s2c.bin  every byte of connection N, each way
//	conn-N.log                      each chunk: nanoseconds since the relay
//	                                began, the direction, the length
//	totals.jsonl                    a line a connection, when it has closed
//
// It reads nothing of what it carries.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type totals struct {
	Conn      int     `json:"conn"`
	Opened    float64 `json:"opened_s"`
	Closed    float64 `json:"closed_s"`
	ToServer  int64   `json:"to_server_bytes"`
	ToClient  int64   `json:"to_client_bytes"`
	ChunksOut int64   `json:"to_server_chunks"`
	ChunksIn  int64   `json:"to_client_chunks"`
	// Which side closed first: "client", "server", or how it broke.
	First string `json:"closed_first"`
}

func main() {
	listen := flag.String("listen", "127.0.0.1:23830", "where the relay listens")
	to := flag.String("to", "127.0.0.1:2383", "the server")
	dir := flag.String("dir", "", "where the bytes are written; they are only counted without it")
	totalsFile := flag.String("totals", "totals.jsonl", "where a line a connection is written, without -dir")
	flag.Parse()
	if *dir != "" {
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	l, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	started := time.Now()
	var mu sync.Mutex
	var n atomic.Int64
	for {
		client, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			t := totals{Conn: int(n.Add(1)), Opened: time.Since(started).Seconds()}
			defer client.Close()
			server, err := net.Dial("tcp", *to)
			if err != nil {
				log.Print(err)
				return
			}
			defer server.Close()
			var chunks *bufio.Writer
			var logMu sync.Mutex
			open := func(suffix string) *os.File {
				if *dir == "" {
					return nil
				}
				f, err := os.Create(filepath.Join(*dir, fmt.Sprintf("conn-%d.%s", t.Conn, suffix)))
				if err != nil {
					log.Fatal(err)
				}
				return f
			}
			c2s, s2c, logFile := open("c2s.bin"), open("s2c.bin"), open("log")
			if logFile != nil {
				chunks = bufio.NewWriter(logFile)
			}
			var first sync.Once
			pump := func(from, into net.Conn, keep *os.File, direction, who string, bytes, count *int64) {
				buf := make([]byte, 256<<10)
				for {
					k, err := from.Read(buf)
					if k > 0 {
						*bytes += int64(k)
						*count++
						if keep != nil {
							if _, err := keep.Write(buf[:k]); err != nil {
								log.Fatal(err)
							}
							logMu.Lock()
							fmt.Fprintf(chunks, "%d %s %d\n", time.Since(started).Nanoseconds(), direction, k)
							logMu.Unlock()
						}
						if _, err := into.Write(buf[:k]); err != nil {
							first.Do(func() { t.First = "writing " + direction + ": " + err.Error() })
							break
						}
					}
					if err != nil {
						first.Do(func() {
							t.First = who
							if err != io.EOF {
								t.First = who + ": " + err.Error()
							}
						})
						break
					}
				}
				// Half-close, so that what the other side still sends is carried.
				if tcp, ok := into.(*net.TCPConn); ok {
					_ = tcp.CloseWrite()
				}
			}
			var wg sync.WaitGroup
			wg.Add(2)
			go func() { defer wg.Done(); pump(client, server, c2s, "c2s", "client", &t.ToServer, &t.ChunksOut) }()
			go func() { defer wg.Done(); pump(server, client, s2c, "s2c", "server", &t.ToClient, &t.ChunksIn) }()
			wg.Wait()
			t.Closed = time.Since(started).Seconds()
			if chunks != nil {
				_ = chunks.Flush()
			}
			for _, f := range []*os.File{c2s, s2c, logFile} {
				if f != nil {
					_ = f.Close()
				}
			}
			line, _ := json.Marshal(t)
			mu.Lock()
			defer mu.Unlock()
			name := *totalsFile
			if *dir != "" {
				name = filepath.Join(*dir, "totals.jsonl")
			}
			out, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Fprintln(out, string(line))
			_ = out.Close()
		}()
	}
}
