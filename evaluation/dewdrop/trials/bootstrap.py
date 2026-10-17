#!/usr/bin/env python3
"""Recreate the frozen source lab; does not dispatch or score agents."""
import argparse,io,subprocess,tarfile
from pathlib import Path
ROOT=Path(__file__).resolve().parent
REV='5c401868334332eaa68dd871907d6abfec6cbee4'
ap=argparse.ArgumentParser();ap.add_argument('--tartan',type=Path,default=ROOT.parents[3]/'tartan');args=ap.parse_args()
target=ROOT/'.cache/tartan';target.mkdir(parents=True,exist_ok=True)
archive=subprocess.check_output(['git','-C',str(args.tartan),'archive',REV,'go.mod','go.sum','internal','api','catalog','docs/dewdrop','docs/dewdrop-catalog-contract.md'])
with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
 for member in tar.getmembers():
  if member.name.startswith('/') or '..' in Path(member.name).parts:raise SystemExit('unsafe archive member')
 tar.extractall(target)
for directory,package in [('internal/dewdrop/simulation','simulation'),('internal/dewdrop/simulation/thermal','thermal'),('internal/dewdrop/network/thermal','thermal')]:
 (target/directory/'trial_evidence.go').write_text('package '+package+'\nvar TrialMutationHits uint64\n')
subprocess.run(['go','build','-mod=mod','-o',str(ROOT/'.cache/trial-host'),'.'],cwd=ROOT/'host',check=True)
print('Frozen source lab built; this is not an agent trial or a new acceptance result.')
