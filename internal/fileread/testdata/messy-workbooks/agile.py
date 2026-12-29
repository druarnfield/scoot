# /// script
# requires-python = ">=3.11"
# dependencies = ["msoffcrypto-tool==5.4.2"]
# ///
"""Lock the payroll workbook again the way Excel has since 2010 ("agile"
encryption). excelize opens such a file but writes only the older "standard"
kind. The password is made up, as in people.go.

    uv run agile.py [folder]

The encryption is salted, so other bytes come out each time: leave the
workbook as committed unless the payroll workbook itself changes.
"""
import io, pathlib, sys
import msoffcrypto
from msoffcrypto.format.ooxml import OOXMLFile

folder = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else pathlib.Path(__file__).parent / "workbooks")
name, password = "payroll-2026-10-protected", "Harbour-Lane-26"
opened = io.BytesIO()
with open(folder / f"{name}.xlsx", "rb") as f:
    office = msoffcrypto.OfficeFile(f)
    office.load_key(password=password)
    office.decrypt(opened)
with open(folder / f"{name}-agile.xlsx", "wb") as out:
    OOXMLFile(opened).encrypt(password, out)
(folder / f"{name}-agile.expected.csv").write_bytes((folder / f"{name}.expected.csv").read_bytes())
