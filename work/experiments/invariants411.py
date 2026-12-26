"""Add one test to Go's in-memory file list, keeping release sources untouched."""
from pathlib import Path
import json, subprocess, tempfile, sys
e=Path(__file__).resolve().parent
go=e.parent/'v411'
with tempfile.TemporaryDirectory() as loc:
 p=Path(loc)/'overlay.json'
 p.write_text(json.dumps({'Replace':{str(go/'invariants_test.go'):str(e/'invariants_test.go')}}))
 pattern='^TestCreditSaleRecheck$' if '--credit-only' in sys.argv else '^Test(IndependentPublicState|CreditSaleRecheck)$'
 r=subprocess.run(['go','test','-overlay',p,'-count=1','-run',pattern,'-v','.'],cwd=go)
 raise SystemExit(r.returncode)
