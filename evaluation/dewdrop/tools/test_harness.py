#!/usr/bin/env python3
"""Regression tests for false passes reproduced during independent review."""
import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location('acceptance',ROOT/'run.py')
harness=importlib.util.module_from_spec(spec);spec.loader.exec_module(harness)


class AcceptanceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.snapshot=json.loads((ROOT/'fixtures/cases/real_catalog.json').read_text())
        cls.expected=json.loads((ROOT/'fixtures/expected/real_catalog.json').read_text())
        p=subprocess.run([sys.executable,str(ROOT/'lanes/prolog/run.py'),str(ROOT/'fixtures/cases/real_catalog.json')],capture_output=True,text=True,check=True,timeout=30)
        cls.report=json.loads(p.stdout)

    def compare(self,report):return harness.compare(report,self.expected,self.snapshot,'prolog')

    def test_real_report_passes(self):self.assertEqual(self.compare(self.report),[])

    def test_dropped_obligation_fails(self):
        r=copy.deepcopy(self.report);r['checks'].pop()
        self.assertTrue(any('checks missing' in e for e in self.compare(r)))

    def test_numeric_boolean_is_not_boolean(self):
        r=copy.deepcopy(self.report);r['answers']['partial_candidates'][0]['compatible']=1
        self.assertEqual(self.compare(r),['candidate verdicts must be boolean'])

    def test_arbitrary_concretization_fails(self):
        r=copy.deepcopy(self.report)
        next(c for c in r['answers']['partial_candidates'] if c['id']=='partial')['residual']='{pressure:250000}'
        self.assertTrue(any('residual not equivalent' in e for e in self.compare(r)))

    def test_empty_case_selection_fails(self):
        with tempfile.TemporaryDirectory() as td:
            for cases in (['typo_missing_case'],[]):
                p=subprocess.run([sys.executable,str(ROOT/'run.py'),'--output',td,'--lanes','cue','--cases',*cases],capture_output=True,text=True,timeout=5)
                self.assertNotEqual(p.returncode,0)
                self.assertNotIn('overall PASS',p.stdout)

    def test_missing_helper_expressions_fail(self):
        for data in ({},{'actual':'{pressure:250000}'},{'actual':' ','required':'int'}):
            p=subprocess.run([str(ROOT/'shared/cuecheck')],input=json.dumps(data),capture_output=True,text=True,timeout=5)
            self.assertNotEqual(p.returncode,0)
            self.assertEqual(p.stdout,'')


if __name__=='__main__':unittest.main()
