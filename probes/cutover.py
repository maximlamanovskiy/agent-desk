import sys,os,subprocess,sqlite3,tempfile,hashlib,json,re
from pathlib import Path
src=(Path(__file__).resolve().parents[1]/'internal/composition/import_test.go').read_text()
binary=Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(dir='/private/tmp') as tmp:
    root=Path(tmp)
    env=dict(HOME=str(root),PATH=os.environ['PATH'])
    for n in ('Questions','Assignments'):
        db=sqlite3.connect(root/(n.lower()+'.sqlite3'))
        db.executescript(re.search('const old'+n+r'\s*=\s*`([^`]+)',src).group(1))
        db.close()
    def old():
        return {p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in root.glob('*.sqlite3')}
    def transfer(name):
        p=root/name
        r=subprocess.run([binary,'import',root],env=dict(env,AGENT_DESK_PROFILE=str(p)),capture_output=True,timeout=10)
        if r.returncode: return False
        return json.loads(r.stdout)
    before=old()
    assert transfer('first')['reports']==2 and before==old()
    assert not transfer('first')
    with sqlite3.connect(root/'questions.sqlite3') as db:
        db.execute("UPDATE drafts SET text='last change'")
    before=old()
    assert transfer('final')['drafts']==1 and before==old()
    with sqlite3.connect(root/'final/desk.sqlite3') as db:
        assert db.execute('select draft from q_questions').fetchone()[0]=='last change'
        db.execute("update q_questions set draft='new data'")
    assert not transfer('final') and before==old()
    print('OK snapshot, final change, source preserved, refused overwrite')
