// The reference reader: an SSAS statement read as the older tool read one.
// The MSOLAP provider through ADODB.Connection over COM, a connection of its
// own, the binary protocol format, the recordset fetched as text 25,000 rows
// at a time and written to a tab-separated file through a 4 MiB buffer, with
// a collection of the Go heap every 100,000 rows. It logs in as the account
// the process runs as. Windows only, and for the measurement alone (#548).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	timeout        = 299 // seconds: the connect and command timeouts
	adClipString   = 2
	rowsAFetch     = 25_000
	collectEvery   = 100_000
	bufferSize     = 4 << 20
	comAlreadyUp   = 1 // S_FALSE
	protocolXML    = "XML"
	protocolBinary = "Binary"
)

type result struct {
	Reader   string  `json:"reader"`
	Variant  string  `json:"variant"`
	Rows     int64   `json:"rows"`
	Columns  int     `json:"columns"`
	OutBytes int64   `json:"out_bytes"`
	Connect  float64 `json:"connect_s"`
	FirstRow float64 `json:"first_row_s"` // Execute: until the recordset is there
	Fetch    float64 `json:"fetch_s"`     // in GetString
	Write    float64 `json:"write_s"`     // in the file's writer, the sync included
	Total    float64 `json:"total_s"`
	Provider string  `json:"provider"`
	Server   string  `json:"server_version"`
	Procs    int     `json:"gomaxprocs"`
	procStat
}

func main() {
	server := flag.String("server", "localhost", "the Data Source")
	database := flag.String("database", "", "the Initial Catalog")
	statementFile := flag.String("statement", "", "the file of the statement")
	out := flag.String("out", "", "the tab-separated file; with none the text is fetched and dropped")
	format := flag.String("format", protocolBinary, "the Protocol Format")
	extra := flag.String("extra", "", "more of the connection string")
	variant := flag.String("variant", "as the older tool", "what this read is called in the result")
	jsonOut := flag.String("json", "", "the file the result is written to")
	flag.Parse()

	// The result is written when the last row has landed and before the
	// recordset and the connection are let go: on the client of #550 the
	// provider sometimes ends the process as they are.
	written := func(res result) {
		res.Reader, res.Variant, res.Procs = "reference", *variant, runtime.GOMAXPROCS(0)
		res.procStat = readProcStat()
		b, _ := json.Marshal(res)
		if *jsonOut != "" {
			if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
				fmt.Fprintln(os.Stderr, "reference:", err)
				os.Exit(1)
			}
		}
		fmt.Println(string(b))
	}
	if _, err := read(*server, *database, *statementFile, *out, *format, *extra, written); err != nil {
		fmt.Fprintln(os.Stderr, "reference:", err)
		os.Exit(1)
	}
}

func read(server, database, statementFile, out, format, extra string, written func(result)) (res result, err error) {
	statement, err := os.ReadFile(statementFile)
	if err != nil {
		return res, err
	}
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if oleErr, ok := err.(*ole.OleError); !ok || (oleErr.Code() != ole.S_OK && oleErr.Code() != comAlreadyUp) {
			return res, fmt.Errorf("COM: %w", err)
		}
	}
	defer ole.CoUninitialize()

	started := time.Now()
	connStr := fmt.Sprintf("Provider=MSOLAP;Data Source=%s;Initial Catalog=%s;Connect Timeout=%d;Protocol Format=%s;Integrated Security=SSPI;%s",
		server, database, timeout, format, extra)
	unknown, err := oleutil.CreateObject("ADODB.Connection")
	if err != nil {
		return res, fmt.Errorf("ADODB.Connection: %w", err)
	}
	conn, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		unknown.Release()
		return res, err
	}
	defer func() {
		oleutil.CallMethod(conn, "Close")
		conn.Release()
	}()
	oleutil.PutProperty(conn, "CommandTimeout", timeout)
	if _, err := oleutil.CallMethod(conn, "Open", connStr); err != nil {
		return res, fmt.Errorf("open: %w", err)
	}
	res.Connect = time.Since(started).Seconds()
	res.Provider, res.Server = property(conn, "Provider Version"), property(conn, "DBMS Version")

	rsVar, err := oleutil.CallMethod(conn, "Execute", string(statement))
	if err != nil {
		return res, fmt.Errorf("execute: %w", err)
	}
	rs := rsVar.ToIDispatch()
	defer func() {
		oleutil.CallMethod(rs, "Close")
		rs.Release()
	}()
	res.FirstRow = time.Since(started).Seconds()
	res.Columns = columns(rs)

	var file *os.File
	var writer *bufio.Writer
	if out != "" {
		if file, err = os.Create(out); err != nil {
			return res, err
		}
		defer file.Close()
		writer = bufio.NewWriterSize(file, bufferSize)
	}
	var fetch, write time.Duration
	for {
		eof, err := oleutil.GetProperty(rs, "EOF")
		if err != nil {
			return res, fmt.Errorf("EOF: %w", err)
		}
		if eof.Val != 0 {
			break
		}
		at := time.Now()
		chunkVar, err := oleutil.CallMethod(rs, "GetString", adClipString, rowsAFetch, "\t", "\n", "")
		if err != nil {
			return res, fmt.Errorf("GetString: %w", err)
		}
		chunk := chunkVar.ToString()
		fetch += time.Since(at)
		if chunk == "" {
			break
		}
		res.OutBytes += int64(len(chunk))
		if writer != nil {
			at = time.Now()
			if _, err := writer.WriteString(chunk); err != nil {
				return res, err
			}
			write += time.Since(at)
		}
		res.Rows += int64(strings.Count(chunk, "\n"))
		if res.Rows%collectEvery == 0 {
			if writer != nil {
				writer.Flush()
			}
			runtime.GC()
			runtime.Gosched()
		}
		chunk = ""
		chunkVar.Clear()
	}
	if writer != nil {
		at := time.Now()
		if err := writer.Flush(); err != nil {
			return res, err
		}
		if err := file.Sync(); err != nil {
			return res, err
		}
		write += time.Since(at)
	}
	res.Fetch, res.Write, res.Total = fetch.Seconds(), write.Seconds(), time.Since(started).Seconds()
	written(res)
	return res, nil
}

// columns is the recordset's number of fields.
func columns(rs *ole.IDispatch) int {
	fieldsVar, err := oleutil.GetProperty(rs, "Fields")
	if err != nil {
		return 0
	}
	fields := fieldsVar.ToIDispatch()
	defer fields.Release()
	count, err := oleutil.GetProperty(fields, "Count")
	if err != nil {
		return 0
	}
	return int(count.Val)
}

// property is a property of the connection as text, or empty.
func property(conn *ole.IDispatch, name string) string {
	propsVar, err := oleutil.GetProperty(conn, "Properties")
	if err != nil {
		return ""
	}
	props := propsVar.ToIDispatch()
	defer props.Release()
	itemVar, err := oleutil.GetProperty(props, "Item", name)
	if err != nil {
		return ""
	}
	item := itemVar.ToIDispatch()
	defer item.Release()
	value, err := oleutil.GetProperty(item, "Value")
	if err != nil {
		return ""
	}
	return fmt.Sprint(value.Value())
}
