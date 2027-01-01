// Microsoft's .NET driver (ADOMD.NET) read through AdomdDataReader, for the
// measurement of ticket #573. A process does one thing:
//
//   read    one statement: open, ExecuteReader, GetValue on every cell of
//           every row, the values dropped; one line of JSON
//   values  every *.statement file of a directory: each cell's .NET type and
//           value, in a form that loses nothing, one line of JSON a cell
//   wire    one scenario, for the relay to record: what the driver sends
//
// It logs in as the account the process runs as, unless ADOMD_USER and
// ADOMD_PASSWORD are set and -credentials is given.
//
// With -provider oledb (ticket #578) the same three go through Microsoft's
// native provider, MSOLAP, by System.Data.OleDb: the connection string then
// names the provider (Provider=MSOLAP;Data Source=...;Initial Catalog=...).
using System;
using System.Collections.Generic;
using System.Data;
using System.Data.OleDb;
using System.Diagnostics;
using System.Globalization;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using Microsoft.AnalysisServices.AdomdClient;

static class Program
{
    static readonly CultureInfo Inv = CultureInfo.InvariantCulture;
    static bool OleDb;

    static IDbConnection Connect(string connection)
    {
        if (OleDb) return new OleDbConnection(connection);
        return new AdomdConnection(connection);
    }

    static string ServerVersion(IDbConnection c)
    {
        if (c is OleDbConnection o) return o.ServerVersion + " through " + o.Provider;
        return ((AdomdConnection)c).ServerVersion;
    }

    static int Main(string[] argv)
    {
        var a = new Dictionary<string, string>();
        for (int i = 1; i < argv.Length; i++)
        {
            if (!argv[i].StartsWith("-")) { Console.Error.WriteLine("adomdread: what is " + argv[i] + "?"); return 2; }
            string key = argv[i].TrimStart('-');
            if (i + 1 < argv.Length && !argv[i + 1].StartsWith("-")) a[key] = argv[++i]; else a[key] = "";
        }
        try
        {
            string connection = Get(a, "connection", "");
            OleDb = Get(a, "provider", "") == "oledb";
            if (a.ContainsKey("credentials"))
                connection += ";User ID=" + Environment.GetEnvironmentVariable("ADOMD_USER") + ";Password=" + Environment.GetEnvironmentVariable("ADOMD_PASSWORD");
            switch (argv.Length > 0 ? argv[0] : "")
            {
                case "read": return Read(connection, a);
                case "values": return Values(connection, a);
                case "wire": return Wire(connection, a);
            }
            Console.Error.WriteLine("adomdread: read, values or wire");
            return 2;
        }
        catch (Exception e)
        {
            Console.Error.WriteLine("adomdread: " + Describe(e));
            return 1;
        }
    }

    static string Get(Dictionary<string, string> a, string key, string otherwise)
    {
        return a.TryGetValue(key, out string v) ? v : otherwise;
    }

    // An exception and those inside it, by type and message: what the
    // driver says, not where in it.
    static string Describe(Exception e)
    {
        var b = new StringBuilder();
        for (; e != null; e = e.InnerException)
        {
            if (b.Length > 0) b.Append(" <- ");
            b.Append(e.GetType().FullName).Append(": ").Append(e.Message);
        }
        return b.ToString();
    }

    static string Account()
    {
        return Environment.UserDomainName + "\\" + Environment.UserName;
    }

    static string Driver()
    {
        Assembly asm = typeof(AdomdConnection).Assembly;
        string file = "";
        try { file = FileVersionInfo.GetVersionInfo(asm.Location).FileVersion; } catch { }
        return asm.GetName().Name + " " + asm.GetName().Version + " (file " + file + ")";
    }

    // ---- read

    sealed class Pass
    {
        public double Connect, Executed, FirstRead, Total, Close;
        public long Rows, NonNull;
        public int Columns;
        public SortedDictionary<string, long> Types = new SortedDictionary<string, long>(StringComparer.Ordinal);
        public string ServerVersion = "";
    }

    static Pass OnePass(string connection, string statement)
    {
        var p = new Pass();
        var types = new Dictionary<Type, long>();
        var watch = Stopwatch.StartNew();
        IDbConnection conn = Connect(connection);
        conn.Open();
        p.Connect = watch.Elapsed.TotalSeconds;
        p.ServerVersion = ServerVersion(conn);
        IDbCommand command = conn.CreateCommand();
        command.CommandText = statement;
        command.CommandTimeout = 7200;
        IDataReader reader = command.ExecuteReader();
        p.Executed = watch.Elapsed.TotalSeconds;
        int n = reader.FieldCount;
        p.Columns = n;
        long nulls = 0;
        while (reader.Read())
        {
            if (p.Rows == 0) p.FirstRead = watch.Elapsed.TotalSeconds;
            p.Rows++;
            for (int i = 0; i < n; i++)
            {
                object v = reader.GetValue(i);
                if (v == null) { nulls++; continue; }
                Type t = v.GetType();
                types.TryGetValue(t, out long c);
                types[t] = c + 1;
            }
        }
        p.Total = watch.Elapsed.TotalSeconds;
        reader.Close();
        conn.Close();
        p.Close = watch.Elapsed.TotalSeconds - p.Total;
        foreach (var kv in types)
        {
            p.Types[kv.Key.FullName] = kv.Value;
            if (kv.Key != typeof(DBNull)) p.NonNull += kv.Value;
        }
        if (nulls > 0) p.Types["null"] = nulls;
        return p;
    }

    // The provider through ADO (ADODB over COM), as the older tools called
    // it, but with no text fetch: the recordset is taken in blocks of typed
    // values by GetRows, and every cell of every block is looked at. ADO
    // sends the statement once, where System.Data.OleDb sends MDX twice.
    static Pass AdoPass(string connection, string statement)
    {
        var p = new Pass();
        var types = new Dictionary<Type, long>();
        var watch = Stopwatch.StartNew();
        dynamic conn = Activator.CreateInstance(Type.GetTypeFromProgID("ADODB.Connection"));
        conn.CommandTimeout = 7200;
        conn.Open(connection);
        p.Connect = watch.Elapsed.TotalSeconds;
        p.ServerVersion = "through ADO " + (string)conn.Version;
        dynamic rs = conn.Execute(statement);
        p.Executed = watch.Elapsed.TotalSeconds;
        p.Columns = (int)rs.Fields.Count;
        long nulls = 0;
        while (!(bool)rs.EOF)
        {
            object[,] block = (object[,])rs.GetRows(25000);
            if (p.Rows == 0) p.FirstRead = watch.Elapsed.TotalSeconds;
            int columns = block.GetLength(0), rows = block.GetLength(1);
            p.Rows += rows;
            for (int r = 0; r < rows; r++)
            {
                for (int c = 0; c < columns; c++)
                {
                    object v = block[c, r];
                    if (v == null) { nulls++; continue; }
                    Type t = v.GetType();
                    types.TryGetValue(t, out long n);
                    types[t] = n + 1;
                }
            }
        }
        p.Total = watch.Elapsed.TotalSeconds;
        rs.Close();
        conn.Close();
        p.Close = watch.Elapsed.TotalSeconds - p.Total;
        foreach (var kv in types)
        {
            p.Types[kv.Key.FullName] = kv.Value;
            if (kv.Key != typeof(DBNull)) p.NonNull += kv.Value;
        }
        if (nulls > 0) p.Types["null"] = nulls;
        return p;
    }

    static int Read(string connection, Dictionary<string, string> a)
    {
        string statement = File.ReadAllText(a["statement"]);
        bool ado = Get(a, "provider", "") == "ado";
        Pass p = ado ? AdoPass(connection, statement) : OnePass(connection, statement);
        Process me = Process.GetCurrentProcess();
        double user = me.UserProcessorTime.TotalSeconds, kernel = me.PrivilegedProcessorTime.TotalSeconds;
        long peak = me.PeakWorkingSet64, commit = me.PeakPagedMemorySize64;
        // A second read in the same process, after the figures above are
        // taken: what the first paid for loading and compiling.
        Pass again = a.ContainsKey("again") ? OnePass(connection, statement) : null;

        var j = new Json();
        j.Str("reader", ado ? "msolap through ADO" : OleDb ? "msolap" : "adomd").Str("variant", Get(a, "variant", "")).Str("runtime", RuntimeInformation.FrameworkDescription)
            .Str("driver", Driver()).Str("os", RuntimeInformation.OSDescription).Str("account", Account())
            .Str("server_version", p.ServerVersion).Str("connection", Shown(Get(a, "connection", "")))
            .Num("rows", p.Rows).Num("columns", p.Columns).Num("non_null", p.NonNull)
            .Num("connect_s", p.Connect).Num("first_row_s", p.Executed).Num("first_read_s", p.FirstRead)
            .Num("total_s", p.Total).Num("close_s", p.Close)
            .Num("cpu_user_s", user).Num("cpu_kernel_s", kernel).Num("peak_working_set", peak).Num("peak_commit", commit)
            .Num("processors", Environment.ProcessorCount).Str("server_gc", System.Runtime.GCSettings.IsServerGC ? "server" : "workstation");
        var types = new StringBuilder();
        foreach (var kv in p.Types) types.Append(types.Length > 0 ? ", " : "").Append(kv.Key).Append(": ").Append(kv.Value.ToString(Inv));
        j.Str("types", types.ToString());
        if (again != null) j.Num("again_total_s", again.Total).Num("again_connect_s", again.Connect).Num("again_first_row_s", again.Executed).Num("again_rows", again.Rows);
        string line = j.ToString();
        if (a.ContainsKey("json")) File.WriteAllText(a["json"], line);
        Console.WriteLine(line);
        return 0;
    }

    // The connection string without a password.
    static string Shown(string connection)
    {
        int at = connection.IndexOf("Password=", StringComparison.OrdinalIgnoreCase);
        return at < 0 ? connection : connection.Substring(0, at) + "Password=...";
    }

    // ---- values

    static int Values(string connection, Dictionary<string, string> a)
    {
        string reading = Get(a, "reading", "adomd");
        int most = int.Parse(Get(a, "rows", "200"), Inv);
        using (var w = new StreamWriter(a["out"], false, new UTF8Encoding(false)))
        {
            string[] files = Directory.GetFiles(a["dir"], "*.statement");
            Array.Sort(files, StringComparer.Ordinal);
            foreach (string file in files)
            {
                string name = Path.GetFileNameWithoutExtension(file);
                // The database is the statement's own when a file beside it names one, else -catalog's.
                string database = File.Exists(Path.ChangeExtension(file, ".database")) ? File.ReadAllText(Path.ChangeExtension(file, ".database")).Trim() : Get(a, "catalog", "");
                string cs = database == "" ? connection : connection + (OleDb ? ";Initial Catalog=" : ";Catalog=") + database;
                IDbConnection conn = null;
                try
                {
                    conn = Connect(cs);
                    conn.Open();
                    IDbCommand command = conn.CreateCommand();
                    command.CommandText = File.ReadAllText(file);
                    IDataReader reader = command.ExecuteReader();
                    int n = reader.FieldCount;
                    long row = 0;
                    while (reader.Read())
                    {
                        if (row < most)
                        {
                            for (int i = 0; i < n; i++)
                            {
                                var j = new Json().Str("reading", reading).Str("statement", name).Num("row", row).Num("col", i).Str("name", reader.GetName(i));
                                try { j.Str("declared", reader.GetFieldType(i) == null ? "null" : reader.GetFieldType(i).FullName); }
                                catch (Exception e) { j.Str("declared", "exception: " + e.GetType().Name); }
                                try { Cell(j, reader.GetValue(i)); }
                                catch (Exception e) { j.Str("type", "exception").Str("value", Describe(e)).Str("key", "exception"); }
                                w.WriteLine(j.ToString());
                            }
                        }
                        row++;
                    }
                    reader.Close();
                    w.WriteLine(new Json().Str("reading", reading).Str("statement", name).Num("rows", row).Num("columns", n).ToString());
                    Console.WriteLine(name + ": " + row + " rows");
                }
                catch (Exception e)
                {
                    w.WriteLine(new Json().Str("reading", reading).Str("statement", name).Str("error", Describe(e)).ToString());
                    Console.WriteLine(name + ": " + Describe(e));
                }
                finally
                {
                    try { if (conn != null) conn.Close(); } catch { }
                }
            }
        }
        return 0;
    }

    // One cell: its .NET type, its value for a reader, its raw form, and a
    // key that two readings of the same value share whatever their types
    // (the Go side of the comparison writes the same keys).
    static void Cell(Json j, object v)
    {
        if (v == null) { j.Str("type", "null").Str("key", "null"); return; }
        if (v is DBNull) { j.Str("type", "System.DBNull").Str("key", "null"); return; }
        j.Str("type", v.GetType().FullName);
        switch (v)
        {
            case double d:
                j.Str("value", d.ToString("R", Inv)).Str("raw", BitConverter.DoubleToInt64Bits(d).ToString("x16")).Str("key", "f:" + BitConverter.DoubleToInt64Bits(d).ToString("x16"));
                return;
            case float f:
                // The key is the single widened, which is exact.
                j.Str("value", f.ToString("R", Inv)).Str("raw", BitConverter.ToInt32(BitConverter.GetBytes(f), 0).ToString("x8")).Str("key", "f:" + BitConverter.DoubleToInt64Bits((double)f).ToString("x16"));
                return;
            case decimal m:
                int[] bits = decimal.GetBits(m);
                j.Str("value", m.ToString(Inv)).Str("raw", "scale " + ((bits[3] >> 16) & 0xff) + ", bits " + bits[2].ToString("x8") + bits[1].ToString("x8") + bits[0].ToString("x8") + (m < 0 ? ", negative" : "")).Str("key", "d:" + Normal(m.ToString(Inv)));
                return;
            case DateTime t:
                j.Str("value", t.ToString("yyyy-MM-ddTHH:mm:ss.fffffff", Inv)).Str("raw", "ticks " + t.Ticks.ToString(Inv) + ", kind " + t.Kind).Str("key", "t:" + t.Ticks.ToString(Inv));
                return;
            case bool b:
                j.Str("value", b ? "true" : "false").Str("key", b ? "b:true" : "b:false");
                return;
            case string s:
                j.Str("value", s.Length <= 200 ? s : s.Substring(0, 200) + "…").Str("raw", s.Length + " UTF-16 units" + (s.Length <= 40 ? ": " + Units(s) : "")).Str("key", "s:" + Sha(s));
                return;
        }
        if (v is Guid g)
        {
            j.Str("value", g.ToString("D")).Str("key", "g:" + g.ToString("D").ToLowerInvariant());
            return;
        }
        if (v is byte[] bytes)
        {
            var hex = new StringBuilder();
            foreach (byte x in bytes) hex.Append(x.ToString("x2"));
            j.Str("value", hex.Length <= 80 ? hex.ToString() : hex.ToString(0, 80) + "…").Str("raw", bytes.Length + " bytes").Str("key", "x:" + hex);
            return;
        }
        if (v is sbyte || v is byte || v is short || v is ushort || v is int || v is uint || v is long || v is ulong)
        {
            string n = Convert.ToString(v, Inv);
            j.Str("value", n).Str("key", "i:" + n);
            return;
        }
        j.Str("value", Convert.ToString(v, Inv)).Str("key", "o:" + Convert.ToString(v, Inv));
    }

    // A decimal's digits without a scale: 1.5000 and 1.5 are one number.
    static string Normal(string s)
    {
        if (s.IndexOf('.') >= 0) s = s.TrimEnd('0').TrimEnd('.');
        return s == "-0" || s == "" ? "0" : s;
    }

    static string Units(string s)
    {
        var b = new StringBuilder();
        foreach (char c in s) b.Append(((int)c).ToString("x4")).Append(' ');
        return b.ToString().TrimEnd();
    }

    // SHA-256 of the string's UTF-16 units, little-endian, its first 16 hex digits, and the length.
    static string Sha(string s)
    {
        using (var sha = SHA256.Create())
        {
            byte[] h = sha.ComputeHash(Encoding.Unicode.GetBytes(s));
            var b = new StringBuilder();
            for (int i = 0; i < 8; i++) b.Append(h[i].ToString("x2"));
            return s.Length + ":" + b;
        }
    }

    // ---- wire

    static int Wire(string connection, Dictionary<string, string> a)
    {
        string scenario = a["scenario"];
        string statement = a.ContainsKey("statement") ? File.ReadAllText(a["statement"]) : "";
        Console.WriteLine("scenario " + scenario + " as " + Account() + " on " + RuntimeInformation.FrameworkDescription + ", " + Driver());
        var watch = Stopwatch.StartNew();
        Action<string> say = s => Console.WriteLine(watch.Elapsed.TotalSeconds.ToString("0.000", Inv) + " " + s);
        IDbConnection conn = Connect(connection);
        try
        {
            conn.Open();
            say("opened: server " + ServerVersion(conn));
            switch (scenario)
            {
                case "open-close":
                    break;
                case "close-keep":
                    // Close without ending the session.
                    ((AdomdConnection)conn).Close(false);
                    say("closed, session kept");
                    return 0;
                case "reader":
                case "reader-twice":
                    for (int k = 0; k < (scenario == "reader" ? 1 : 2); k++)
                    {
                        IDbCommand command = conn.CreateCommand();
                        command.CommandText = statement;
                        try
                        {
                            IDataReader reader = command.ExecuteReader();
                            say("ExecuteReader returned, " + reader.FieldCount + " columns");
                            long rows = 0;
                            while (reader.Read()) { rows++; for (int i = 0; i < reader.FieldCount; i++) reader.GetValue(i); }
                            say(rows + " rows read");
                            reader.Close();
                        }
                        catch (Exception e) { say("failed: " + Describe(e)); }
                    }
                    break;
                case "cellset":
                    {
                        AdomdCommand command = ((AdomdConnection)conn).CreateCommand();
                        command.CommandText = statement;
                        CellSet cells = command.ExecuteCellSet();
                        say("ExecuteCellSet returned, " + cells.Axes.Count + " axes, " + cells.Cells.Count + " cells");
                    }
                    break;
                case "nonquery":
                    {
                        IDbCommand command = conn.CreateCommand();
                        command.CommandText = statement;
                        try { say("ExecuteNonQuery returned " + command.ExecuteNonQuery()); }
                        catch (Exception e) { say("failed: " + Describe(e)); }
                    }
                    break;
                case "schema":
                    {
                        if (conn is OleDbConnection o)
                        {
                            DataTable tables = o.GetOleDbSchemaTable(OleDbSchemaGuid.Tables, null);
                            say("GetOleDbSchemaTable(Tables) returned " + tables.Rows.Count + " rows");
                            break;
                        }
                        DataSet cubes = ((AdomdConnection)conn).GetSchemaDataSet("MDSCHEMA_CUBES", null);
                        say("GetSchemaDataSet(MDSCHEMA_CUBES) returned " + cubes.Tables[0].Rows.Count + " rows");
                    }
                    break;
                case "timeout":
                    {
                        IDbCommand command = conn.CreateCommand();
                        command.CommandText = statement;
                        command.CommandTimeout = int.Parse(Get(a, "after", "2"), Inv);
                        try
                        {
                            IDataReader reader = command.ExecuteReader();
                            long rows = 0;
                            while (reader.Read()) rows++;
                            say(rows + " rows read: no timeout");
                        }
                        catch (Exception e) { say("failed: " + Describe(e)); }
                    }
                    break;
                case "cancel":
                    {
                        // Cancelled from a second thread, so many milliseconds after the statement is sent.
                        int after = int.Parse(Get(a, "after", "1000"), Inv);
                        IDbCommand command = conn.CreateCommand();
                        command.CommandText = statement;
                        var canceller = new Thread(() =>
                        {
                            Thread.Sleep(after);
                            say("Cancel called");
                            try { command.Cancel(); say("Cancel returned"); }
                            catch (Exception e) { say("Cancel failed: " + Describe(e)); }
                        });
                        canceller.Start();
                        long rows = 0;
                        try
                        {
                            say("ExecuteReader called");
                            IDataReader reader = command.ExecuteReader();
                            say("ExecuteReader returned");
                            while (reader.Read()) rows++;
                            say(rows + " rows read: the statement ended before the cancel");
                        }
                        catch (Exception e) { say("after " + rows + " rows: " + Describe(e)); }
                        canceller.Join();
                        say("connection is " + conn.State);
                    }
                    break;
                case "close-halfway":
                    {
                        IDbCommand command = conn.CreateCommand();
                        command.CommandText = statement;
                        IDataReader reader = command.ExecuteReader();
                        int rows = 0;
                        while (rows < 1000 && reader.Read()) rows++;
                        say(rows + " rows read, closing the reader");
                        reader.Close();
                        say("reader closed");
                    }
                    break;
                default:
                    Console.Error.WriteLine("adomdread: no scenario " + scenario);
                    return 2;
            }
        }
        catch (Exception e)
        {
            say("failed: " + Describe(e));
            return 1;
        }
        finally
        {
            try { if (conn.State != ConnectionState.Closed) { conn.Close(); say("closed"); } }
            catch (Exception e) { say("close failed: " + Describe(e)); }
        }
        return 0;
    }

    // ---- a line of JSON, written by hand: .NET Framework has no writer of its own.

    sealed class Json
    {
        readonly StringBuilder b = new StringBuilder("{");

        void Key(string k) { if (b.Length > 1) b.Append(','); b.Append('"').Append(k).Append("\":"); }

        public Json Str(string k, string v)
        {
            Key(k);
            b.Append('"');
            foreach (char c in v ?? "")
            {
                if (c == '"' || c == '\\') b.Append('\\').Append(c);
                else if (c < 0x20 || c == 0x7f) b.Append("\\u").Append(((int)c).ToString("x4"));
                else b.Append(c);
            }
            b.Append('"');
            return this;
        }

        public Json Num(string k, long v) { Key(k); b.Append(v.ToString(Inv)); return this; }
        public Json Num(string k, double v) { Key(k); b.Append(v.ToString("0.######", Inv)); return this; }
        public override string ToString() { return b.ToString() + "}"; }
    }
}
