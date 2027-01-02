// Adomdread is one read of the SSAS read floor by Microsoft's .NET driver,
// ADOMD.NET (docs/maintainers/benchmarks.md): the statement on its standard
// input, through a data reader, every cell of every row taken to its value
// and dropped. It prints what the read took as a line of JSON, as the program
// read beside it does, and lands nothing.
//
//	adomdread -server HOST:PORT|HOST\INSTANCE -database NAME
//
// The driver logs in as the account the process runs as, so
// scripts/ssas-runner/floor-driver.ps1 starts it as the reader.
using System;
using System.Diagnostics;
using System.Globalization;
using System.Runtime.InteropServices;
using Microsoft.AnalysisServices.AdomdClient;

static class Program
{
    static int Main(string[] args)
    {
        if (args.Length != 4 || args[0] != "-server" || args[2] != "-database")
        {
            Console.Error.WriteLine("adomdread -server SERVER -database DATABASE, the statement on standard input");
            return 2;
        }
        try
        {
            string statement = Console.In.ReadToEnd();
            long rows = 0, cells = 0;
            int columns;

            // The clock runs as read's does: from opening the connection to
            // the last row.
            var clock = Stopwatch.StartNew();
            using var connection = new AdomdConnection("Data Source=" + args[1] + ";Catalog=" + args[3]);
            connection.Open();
            using AdomdCommand command = connection.CreateCommand();
            command.CommandText = statement;
            command.CommandTimeout = 30 * 60;
            AdomdDataReader reader = command.ExecuteReader();
            columns = reader.FieldCount;
            while (reader.Read())
            {
                rows++;
                for (int i = 0; i < columns; i++)
                {
                    if (reader.GetValue(i) != null) cells++;
                }
            }
            double seconds = clock.Elapsed.TotalSeconds;
            reader.Close();
            if (cells == 0) throw new InvalidOperationException("no cell of the reply held a value");

            long peak = Process.GetCurrentProcess().PeakWorkingSet64;
            string version = "ADOMD.NET " + typeof(AdomdConnection).Assembly.GetName().Version + " on " + RuntimeInformation.FrameworkDescription;
            Console.WriteLine(string.Format(CultureInfo.InvariantCulture,
                "{{\"rows\":{0},\"columns\":{1},\"seconds\":{2:0.000000},\"peak_memory\":{3},\"version\":\"{4}\"}}",
                rows, columns, seconds, peak, version));
            return 0;
        }
        catch (Exception e)
        {
            for (; e != null; e = e.InnerException) Console.Error.WriteLine("adomdread: " + e.GetType().Name + ": " + e.Message);
            return 1;
        }
    }
}
