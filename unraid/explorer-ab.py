"""Run from unraid/ in the isolated repo. No external services or installs."""
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess
import tempfile

os.environ.update(GOMAXPROCS='2', GOPROXY='off', PAIR_SYNTHETIC_AB='1')
source = Path('source/gateway').resolve()
with tempfile.TemporaryDirectory(dir=Path.cwd().parent) as work:
    dest = Path(work)
    with subprocess.Popen(['git','archive','96dfbcf:unraid/source/gateway'], cwd=dest.parent, stdout=subprocess.PIPE) as archive:
        subprocess.run(['tar','xf','-','-C',work], stdin=archive.stdout, check=True)
        assert archive.wait() == 0
    shutil.copy(source/'explorer_ab_test.go', dest)
    for label, cwd in [('A',dest), ('B',source)]:
        subprocess.run(['go','test','-c','-o',dest/label],cwd=cwd,check=True)
    for large in ('0','1'):
        os.environ['PAIR_AB_LARGE'] = large
        samples = {'A':[], 'B':[]}
        for label in 'ABBAABBAAB':
            out = subprocess.check_output([dest/label,'-test.run=^TestSyntheticAB$'],cwd=source,text=True)
            print(label, out.strip(), flush=True)
            if label == 'B':
                assert 'verified=400/400' in out
            values = re.search(r'rps=([\d.]+) p95_ms=([\d.]+) rss_KiB=(\d+) alloc_B_req=(\d+)',out)
            assert values is not None, out
            samples[label].append(list(map(float,values.groups())))
        a,b = ([statistics.median(v) for v in zip(*rows)] for rows in samples.values())
        print('A vs B medians',a,b,'loss_pct',100*(1-b[0]/a[0]),'added_p95_ms',b[1]-a[1],flush=True)
