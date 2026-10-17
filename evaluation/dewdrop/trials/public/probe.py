#!/usr/bin/env python3
"""Identical real-runtime author projection; no acceptance-oracle code here."""
import json,subprocess,sys
from pathlib import Path
root=Path(__file__).resolve().parent;tools=json.loads((root/'tools.json').read_text())
if len(sys.argv)!=2:sys.exit('usage: python3 probe.py submission/catalog')
p=subprocess.run([tools['host'],'author',tools['catalog'],str((root/sys.argv[1]).resolve())],text=True,capture_output=True,timeout=60)
sys.stdout.write(p.stdout);sys.stderr.write(p.stderr);sys.exit(p.returncode)
