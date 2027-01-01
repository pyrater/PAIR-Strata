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
    with subprocess.Popen(['git','archive','467a0e0ef68e29ed41281e892f4c17718bc5a9b7:unraid/source/gateway'], cwd=dest.parent, stdout=subprocess.PIPE) as archive:
        subprocess.run(['tar','xf','-','-C',work], stdin=archive.stdout, check=True)
        assert archive.wait() == 0
    shutil.copy(source/'explorer_ab_test.go', dest)
    # Control 2.9.0 captures full bodies by default. Candidate explicitly opts in.
    for label, cwd in [('A',dest), ('B',source)]:
        subprocess.run(['go','test','-p','1','-c','-o',dest/label],cwd=cwd,check=True)
    failed = False
    orders = [('0','ABBAABBAAB'), ('1','ABBAABBAAB')]
    if os.getenv('PAIR_AB_LONG') == '1':
        orders = [('1','ABBAABBAAB'), ('1','BAABBAABBA')]
    for large, order in orders:
        print('order',order,flush=True)
        os.environ['PAIR_AB_LARGE'] = large
        samples = {'A':[], 'B':[]}
        for label in order:
            out = subprocess.check_output([dest/label,'-test.run=^TestSyntheticAB$'],cwd=source,text=True)
            print(label, out.strip(), flush=True)
            if 'verified=400/400' not in out:
                raise RuntimeError('capture incomplete: ' + label)
            values = re.search(r'rps=([\d.]+) p95_ms=([\d.]+) rss_KiB=(\d+) alloc_B_req=(\d+)',out)
            assert values is not None, out
            samples[label].append(list(map(float,values.groups())))
        a,b = ([statistics.median(v) for v in zip(*rows)] for rows in samples.values())
        print('A vs B medians',a,b,'loss_pct',100*(1-b[0]/a[0]),'added_p95_ms',b[1]-a[1],flush=True)
        failed |= b[0] <= .99*a[0] or b[1]-a[1] >= 5
    if failed:
        raise SystemExit('A/B gate missed')
