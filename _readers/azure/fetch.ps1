# Prints one piece of a file, compressed and in base64, for a file to be read
# off a VM through `az vm run-command`, whose reply is short (#550). Looks
# only. Piece 0 also says how many pieces there are.
param([string]$Path, [string]$Piece = '0')
$raw = [IO.File]::ReadAllBytes($Path)
$packed = New-Object IO.MemoryStream
$gzip = New-Object IO.Compression.GZipStream $packed, ([IO.Compression.CompressionMode]::Compress)
$gzip.Write($raw, 0, $raw.Length)
$gzip.Close()
$text = [Convert]::ToBase64String($packed.ToArray())
$size = 3000
$pieces = [int][math]::Ceiling($text.Length / $size)
$start = [int]$Piece * $size
"PIECE $Piece OF $pieces"
$text.Substring($start, [math]::Min($size, $text.Length - $start))
