# PROTOTYPE, throwaway, for issue #122. Runs the probe once per question, as the administrator or as the
# read-only account, and prints a table at the end. Arguments: the server mode (tabular or multidimensional),
# host:port of the instance, the database the read-only account has a role on and its ID, the one it has no role on and its ID.
param([string]$Mode, [string]$Addr, [string]$Db, [string]$DbId, [string]$NoRoleDb, [string]$NoRoleDbId)

$results = [ordered]@{}
New-Item -ItemType Directory -Force dump, tmp | Out-Null

# The account is chosen through the environment, so no password is ever on a command line.
function Probe($name, $who, [string[]]$a) {
  $env:SSAS_USER = if ($who -eq 'ro') { $env:SSAS_USER_RO } else { $env:SSAS_USER_ADMIN }
  $env:SSAS_PASSWORD = if ($who -eq 'ro') { $env:SSAS_PASSWORD_RO } else { $env:SSAS_PASSWORD_ADMIN }
  $all = @('-addr', $Addr) + $a
  if ($a -notcontains '-catalog') { $all += @('-catalog', $Db) }
  "::group::$name [$who]  ::  probe.exe $($all -join ' ')"
  $out = & ./probe.exe @all 2>&1 | ForEach-Object { "$_" }
  $code = $LASTEXITCODE
  $out
  "::endgroup::"
  $res = ($out | Select-String -Pattern 'RESULT (.*)$' | ForEach-Object { $_.Matches[0].Groups[1].Value }) -join '  ||  '
  if (-not $res) { $res = ($out | Select-String -Pattern 'VERDICT.*$' | Select-Object -Last 1).Matches.Value }
  $script:results["$name [$who]"] = "exit $code  $res"
  "$name [$who] -> exit $code  $res"
}

# The same statement as both accounts, then a comparison of what came back.
function Both($name, [string[]]$a) {
  Probe $name 'admin' ($a + @('-dump', "dump/$name-admin"))
  Probe $name 'ro'    ($a + @('-dump', "dump/$name-ro"))
  $x = [IO.File]::ReadAllText("dump/$name-admin.query1") -replace 'SessionId="[^"]*"', 'SessionId=""'
  $y = [IO.File]::ReadAllText("dump/$name-ro.query1") -replace 'SessionId="[^"]*"', 'SessionId=""'
  $sx = [regex]::Match($x, '(?s)<xsd:schema.*?</xsd:schema>').Value
  $sy = [regex]::Match($y, '(?s)<xsd:schema.*?</xsd:schema>').Value
  $fx = ([regex]::Matches($sx, 'sql:field="[^"]*"[^>]*') | ForEach-Object { $_.Value }) -join "`n"
  $fy = ([regex]::Matches($sy, 'sql:field="[^"]*"[^>]*') | ForEach-Object { $_.Value }) -join "`n"
  $line = "COMPARE $name : schema block present admin=$($sx.Length -gt 0) ro=$($sy.Length -gt 0); schema block identical=$($sx -ceq $sy) ($($sx.Length) and $($sy.Length) bytes); columns=$(([regex]::Matches($sx, 'sql:field=')).Count); whole response identical apart from the SessionId=$($x -ceq $y) ($($x.Length) and $($y.Length) bytes)"
  $line
  if ($sx -cne $sy) { "--- admin columns ---"; $fx; "--- ro columns ---"; $fy }
  $script:results["COMPARE $name"] = $line
}

# A file with the database ID filled in.
function Fill($path, $id) {
  $out = "tmp/$id-$(Split-Path $path -Leaf)"
  (Get-Content $path -Raw) -replace '__DB__', $id | Set-Content $out -NoNewline
  $out
}

# 1 and 4. Login, the seal, the doctor statement, a second statement on the same session, EndSession.
Probe 'doctor'              'ro' @('-queryfile', 'queries/doctor.dax')
Probe 'session-reuse-and-end' 'ro' @('-queryfile', 'queries/doctor.dax', '-queryfile2', 'queries/doctor.dax', '-endsession')
Probe 'session-reuse-and-end' 'admin' @('-queryfile', 'queries/doctor.dax', '-queryfile2', 'queries/doctor.dax', '-endsession')

# 2. The same statement as both accounts: is the schema block the same?
if ($Mode -eq 'tabular') {
  Both 'dax-typed'    @('-queryfile', 'queries/typed.dax', '-show', '9000')
  Both 'dax-table'    @('-queryfile', 'queries/table.dax', '-show', '9000')
  Both 'mdx-typed'    @('-queryfile', 'queries/tab-typed.mdx', '-show', '12000', '-tail', '3000')
  Both 'mdx-ids'      @('-queryfile', 'queries/tab-ids.mdx', '-show', '9000')
} else {
  Both 'mdx-basic'    @('-queryfile', 'queries/basic.mdx')
  Both 'mdx-typed'    @('-queryfile', 'queries/typed.mdx', '-show', '12000', '-tail', '6000')
  Both 'mdx-props'    @('-queryfile', 'queries/props.mdx', '-show', '9000', '-tail', '3000')
  Both 'mdx-hierarchy' @('-queryfile', 'queries/hierarchy.mdx', '-show', '9000')
  Both 'mdx-mixed'    @('-queryfile', 'queries/mixed.mdx', '-show', '9000')
  Both 'mdx-colsonly' @('-queryfile', 'queries/colsonly.mdx')
  Both 'dax-row'      @('-queryfile', 'queries/daxrow.dax')
  Both 'dax-table'    @('-queryfile', 'queries/daxtable.dax', '-show', '9000')
  Both 'dmv-cubes'    @('-queryfile', 'queries/dmv.mdx', '-show', '3000')
  # Two things a plain read role may not reach: drillthrough, and a dimension queried as a cube.
  Both 'mdx-drillthrough'   @('-queryfile', 'queries/md-drillthrough.mdx', '-show', '4000')
  Both 'mdx-dimension-cube' @('-queryfile', 'queries/md-dimension-cube.mdx', '-show', '4000')
}
# Compression still works for the read-only account.
Probe 'xpress'              'ro' @('-options', '10', '-queryfile', 'queries/doctor.dax', '-show', '2000')

# 7. What a non-administrator sees of the server.
Both 'dmv-catalogs'  @('-queryfile', 'queries/catalogs.dmv')
Both 'dmv-sessions'  @('-queryfile', 'queries/sessions.dmv', '-show', '3000')

# 5. A database with no role, next to one that does not exist.
Probe 'no-role-database'    'ro'    @('-catalog', $NoRoleDb, '-queryfile', 'queries/doctor.dax')
Probe 'unknown-database'    'ro'    @('-catalog', 'nosuchdb', '-queryfile', 'queries/doctor.dax')
Probe 'unknown-database'    'admin' @('-catalog', 'nosuchdb', '-queryfile', 'queries/doctor.dax')
# After that fault, on the same connection and with the session the fault named: the database the account can read.
Probe 'no-role-then-good'   'ro'    @('-catalog', $NoRoleDb, '-catalog2', $Db, '-queryfile', 'queries/doctor.dax', '-queryfile2', 'queries/doctor.dax', '-continue')

# 6. Statements and commands that would change something. The administrator runs the harmless ones
# afterwards, to show the request was well formed and what success looks like.
if ($Mode -eq 'tabular') {
  Probe 'session-member'    'ro'    @('-queryfile', 'queries/tab-session-member.mdx')
  Probe 'session-member'    'admin' @('-queryfile', 'queries/tab-session-member.mdx')
  Probe 'update-cube'       'ro'    @('-queryfile', 'queries/tab-update-cube.mdx')
  Probe 'update-cube'       'admin' @('-queryfile', 'queries/tab-update-cube.mdx')
  Probe 'tmsl-refresh'      'ro'    @('-queryfile', (Fill 'queries/tab-refresh.tmsl' $DbId))
  Probe 'tmsl-refresh'      'admin' @('-queryfile', (Fill 'queries/tab-refresh.tmsl' $DbId))
  Probe 'tmsl-create-role'  'ro'    @('-queryfile', (Fill 'queries/tab-create-role.tmsl' $DbId))
  Probe 'tmsl-create-role'  'admin' @('-queryfile', (Fill 'queries/tab-create-role.tmsl' $DbId))
  Probe 'tmsl-delete-db'    'ro'    @('-queryfile', (Fill 'queries/tab-delete-db.tmsl' $DbId))
  Probe 'tmsl-delete-norole-db' 'ro' @('-queryfile', (Fill 'queries/tab-delete-db.tmsl' $NoRoleDbId))
} else {
  Probe 'session-member'    'ro'    @('-queryfile', 'queries/md-session-member.mdx')
  Probe 'session-member'    'admin' @('-queryfile', 'queries/md-session-member.mdx')
  Probe 'session-cube'      'ro'    @('-queryfile', 'queries/md-session-cube.mdx')
  Probe 'session-cube'      'admin' @('-queryfile', 'queries/md-session-cube.mdx')
  Probe 'update-cube'       'ro'    @('-queryfile', 'queries/md-update-cube.mdx')
  Probe 'update-cube'       'admin' @('-queryfile', 'queries/md-update-cube.mdx')
  Probe 'xmla-create-role'  'ro'    @('-command', '-queryfile', (Fill 'commands/create-role.xml' $DbId))
  Probe 'xmla-create-role'  'admin' @('-command', '-queryfile', (Fill 'commands/create-role.xml' $DbId))
  Probe 'xmla-batch-create-role' 'ro'    @('-command', '-queryfile', (Fill 'commands/batch-create-role.xml' $DbId))
  Probe 'xmla-batch-create-role' 'admin' @('-command', '-queryfile', (Fill 'commands/batch-create-role.xml' $DbId))
  Probe 'xmla-process-clear' 'ro'   @('-command', '-queryfile', (Fill 'commands/process-clear.xml' $DbId))
}
Probe 'xmla-clearcache'       'ro'    @('-command', '-queryfile', (Fill 'commands/clearcache.xml' $DbId))
Probe 'xmla-clearcache'       'admin' @('-command', '-queryfile', (Fill 'commands/clearcache.xml' $DbId))
Probe 'xmla-batch-clearcache' 'ro'    @('-command', '-queryfile', (Fill 'commands/batch-clearcache.xml' $DbId))
Probe 'xmla-batch-clearcache' 'admin' @('-command', '-queryfile', (Fill 'commands/batch-clearcache.xml' $DbId))
Probe 'xmla-delete-db'        'ro'    @('-command', '-queryfile', (Fill 'commands/delete-db.xml' $DbId))
Probe 'xmla-delete-norole-db' 'ro'    @('-command', '-queryfile', (Fill 'commands/delete-db.xml' $NoRoleDbId))

# Did anything the read-only account sent take effect? Both databases should still be there and answer.
Probe 'after: catalogs'       'admin' @('-queryfile', 'queries/catalogs.dmv')
Probe 'after: doctor'         'ro'    @('-queryfile', 'queries/doctor.dax')
Probe 'after: no-role db'     'admin' @('-catalog', $NoRoleDb, '-queryfile', 'queries/doctor.dax')

"=== summary ($Mode) ==="
$results.GetEnumerator() | ForEach-Object { '{0,-32} {1}' -f $_.Key, $_.Value }
if (-not $results['doctor [ro]'].StartsWith('exit 0')) { exit 1 }
exit 0
