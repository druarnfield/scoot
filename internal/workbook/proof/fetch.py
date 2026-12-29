"""Fetch the public workbooks listed in files.tsv and check each against its SHA-256.

    python3 -I fetch.py DIR

DIR must be outside any git repository: the files are other people's and are
never committed. They are untrusted: open none of them in a program that runs
macros. A URL ending in #NAME is a zip holding NAME. A file already in DIR
with the right checksum is not fetched again. Exits 1 if any file is missing
or has changed, or if the list is empty.
"""
import concurrent.futures, hashlib, io, os, sys, urllib.request, zipfile

CAP = 64 << 20
here = os.path.dirname(os.path.abspath(__file__))
root = os.path.abspath(sys.argv[1])
d = root
while d != os.path.dirname(d):
    if os.path.exists(os.path.join(d, ".git")):
        sys.exit(f"{root} is inside the git repository {d}: choose a directory outside it")
    d = os.path.dirname(d)


def get(line):
    name, want, _size, _licence, _password, _decrypts_to, _source, url = line.rstrip("\n").split("\t")
    dst = os.path.join(root, name)
    if os.path.exists(dst) and hashlib.sha256(open(dst, "rb").read()).hexdigest() == want:
        return True, f"have     {name}"
    url, _, member = url.partition("#")
    try:
        q = urllib.request.Request(url.replace(" ", "%20"), headers={"User-Agent": "file-fetcher/1.0"})
        with urllib.request.urlopen(q, timeout=90) as f:
            data = f.read(CAP + 1)
        if len(data) > CAP:
            return False, f"TOO BIG  {name}"
        if member:
            z = zipfile.ZipFile(io.BytesIO(data))
            if z.getinfo(member).file_size > CAP:
                return False, f"TOO BIG  {name}"
            data = z.read(member)
    except Exception as e:
        return False, f"FAILED   {name}: {type(e).__name__}: {e}"
    got = hashlib.sha256(data).hexdigest()
    if got != want:
        return False, f"CHANGED  {name}: {len(data)} bytes, sha256 {got}"
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    with open(dst, "wb") as f:
        f.write(data)
    return True, f"fetched  {name}"


lines = [l for l in open(os.path.join(here, "files.tsv"), encoding="utf-8") if not l.startswith("#") and l.strip()]
with concurrent.futures.ThreadPoolExecutor(6) as ex:
    res = list(ex.map(get, lines))
for _, m in res:
    print(m)
bad = sum(not ok for ok, _ in res)
print(f"{len(res) - bad} of {len(res)} files present and matching")
sys.exit(bool(bad) or not res)
