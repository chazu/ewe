#!/usr/bin/env python3
"""Refresh read-only source capture; expected reports are intentionally separate."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import sys

ROOT=Path(__file__).resolve().parents[1]
ap=argparse.ArgumentParser();ap.add_argument('--tartan',type=Path,default=ROOT.parents[2]/'tartan');ap.add_argument('--output',type=Path,default=ROOT/'fixtures/source-capture.json');args=ap.parse_args()
tartan=args.tartan.resolve()
if not (tartan/'go.mod').is_file():raise SystemExit(f'Tartan checkout missing: {tartan}')
# The checked-in Go module uses a sibling checkout. Avoid modifying go.mod when
# the caller uses another location: a temporary modfile supplies the replacement.
import tempfile
with tempfile.TemporaryDirectory(prefix='dewdrop-export-module-') as td:
    mod=Path(td)/'go.mod';mod.write_text((ROOT/'tools/exporter/go.mod').read_text())
    sums=ROOT/'tools/exporter/go.sum'
    if sums.exists():(Path(td)/'go.sum').write_bytes(sums.read_bytes())
    subprocess.run(['go','mod','edit','-modfile='+str(mod),'-replace=github.com/chazu/tartan='+str(tartan)],cwd=ROOT/'tools/exporter',check=True)
    run=subprocess.run(['go','run','-mod=mod','-modfile='+str(mod),'.',str(tartan/'catalog')],cwd=ROOT/'tools/exporter',capture_output=True,text=True)
    if run.returncode:
        sys.stderr.write(run.stderr)
        raise SystemExit(run.returncode)
    data=json.loads(run.stdout)
args.output.parent.mkdir(parents=True,exist_ok=True)
args.output.write_text(json.dumps(data,sort_keys=True,separators=(',',':'))+'\n')
files=sorted(list((tartan/'catalog').rglob('*.yaml'))+list((tartan/'internal/dewdrop').rglob('*.go'))+[tartan/'go.mod',tartan/'go.sum'])
digest=hashlib.sha256()
for path in files:
    digest.update(str(path.relative_to(tartan)).encode()+b'\0'+path.read_bytes()+b'\0')
manifest={'tartan_revision':subprocess.check_output(['git','rev-parse','HEAD'],cwd=tartan,text=True).strip(),'tartan_worktree_status':subprocess.check_output(['git','status','--short'],cwd=tartan,text=True).strip(),'source_file_count':len(files),'catalog_dewdrop_go_tree_sha256':digest.hexdigest(),'capture_sha256':hashlib.sha256(args.output.read_bytes()).hexdigest(),'seed':42,'anatomy_unit_seed':12345,'trace_scope':'actual constructor-level Go bindings and electrical solver; settled samples, raw transients retained; not full ship time-step validation','command':'go run -mod=mod exporter TARTAN/catalog'}
args.output.with_suffix('.provenance.json').write_text(json.dumps(manifest,indent=2)+'\n')
print(f'Wrote {args.output}; expectations were NOT regenerated.')
