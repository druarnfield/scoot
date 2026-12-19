# PROTOTYPE, throwaway. Runs the probe once per question and prints a table at the end.
$results = [ordered]@{}
function Probe($name, [string[]]$a) {
  "::group::$name  ::  probe.exe $($a -join ' ')"
  & ./probe.exe @a 2>&1 | ForEach-Object { "$_" }
  $script:results[$name] = $LASTEXITCODE
  "::endgroup::"
  "$name -> exit $LASTEXITCODE"
}

# The gate: the unchanged login and seal, one MDX query flattened to a rowset, a second on the same session.
Probe 'mdx-basic'            @('-queryfile', 'queries/basic.mdx', '-queryfile2', 'queries/colsonly.mdx')
# What types does a flattened MDX result declare, and how are the values printed?
Probe 'mdx-typed'            @('-queryfile', 'queries/typed.mdx', '-show', '12000', '-tail', '6000')
# Member properties as columns: keys, values, names.
Probe 'mdx-props'            @('-queryfile', 'queries/props.mdx', '-show', '9000', '-tail', '3000')
# A user hierarchy on rows: one column per level, upper levels missing on shallow rows.
Probe 'mdx-hierarchy'        @('-queryfile', 'queries/hierarchy.mdx', '-show', '9000')
# No row axis, and an empty row axis.
Probe 'mdx-colsonly'         @('-queryfile', 'queries/colsonly.mdx')
Probe 'mdx-norows'           @('-queryfile', 'queries/norows.mdx')
# A large rowset: framing and throughput.
Probe 'mdx-big'              @('-queryfile', 'queries/big.mdx', '-show', '5000')
# Faults: a statement refused outright, and one cell that raises an error.
Probe 'mdx-bad'              @('-queryfile', 'queries/bad.mdx')
Probe 'mdx-cellerror'        @('-queryfile', 'queries/cellerror.mdx', '-show', '9000', '-tail', '4000')
Probe 'mdx-bad-then-reuse'   @('-queryfile', 'queries/bad.mdx', '-queryfile2', 'queries/basic.mdx', '-continue')
# The same query as a cellset, to see what the client would be refusing to parse.
Probe 'mdx-as-cellset'       @('-format', 'Multidimensional', '-queryfile', 'queries/basic.mdx', '-show', '9000', '-tail', '3000')
Probe 'cellerror-as-cellset'  @('-format', 'Multidimensional', '-queryfile', 'queries/cellerror.mdx', '-show', '200', '-tail', '3500')
# One column whose cells are a string, a double, an integer and a date.
Probe 'mdx-mixed'            @('-queryfile', 'queries/mixed.mdx', '-show', '9000')
# A schema rowset query, and DAX against a Multidimensional database.
Probe 'dmv'                  @('-queryfile', 'queries/dmv.mdx')
Probe 'dax-row'              @('-queryfile', 'queries/daxrow.dax')
Probe 'dax-table'            @('-queryfile', 'queries/daxtable.dax', '-show', '9000')
# Compression on an MDX result.
Probe 'mdx-xpress'           @('-options', '10', '-queryfile', 'queries/typed.mdx', '-show', '3000')
Probe 'mdx-big-xpress'       @('-options', '10', '-queryfile', 'queries/big.mdx', '-show', '1000')

"=== summary ==="
$results.GetEnumerator() | ForEach-Object { '{0,-24} exit {1}' -f $_.Key, $_.Value }
if ($results['mdx-basic'] -ne 0) { exit 1 }
exit 0
