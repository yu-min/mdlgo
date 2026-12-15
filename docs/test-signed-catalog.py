"""Linux CLI integration: synthetic Ed25519 signer, isolated home; no inference/network."""
import base64,hashlib,json,os,pathlib,pwd,shutil,subprocess,sys,tempfile
import pexpect
binary=pathlib.Path(sys.argv[1]).resolve(); src=pathlib.Path(__file__).resolve().parents[1]; n=pwd.getpwnam('nobody')
with tempfile.TemporaryDirectory(prefix='mdlgo-signed-',dir='/home') as tmp:
    root=pathlib.Path(tmp);root.chmod(0o755);home=root/'home';home.mkdir();os.chown(home,n.pw_uid,n.pw_gid);home.chmod(0o700)
    b=root/'mdlgo';shutil.copy(binary,b);b.chmod(0o755)
    env={**os.environ,'HOME':str(home),'MDLGO_NO_MODEL_CHECK':'1','MDLGO_NO_UPDATE_CHECK':'1'}
    def run(*args):return subprocess.run([str(b),*args],cwd=home,user=n.pw_uid,group=n.pw_gid,env=env,capture_output=True,text=True)
    def sign(seq,value,signer='a'):
        key=root/(signer+'.pem')
        if not key.exists():subprocess.run(['openssl','genpkey','-algorithm','ED25519','-out',str(key)],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL);key.chmod(0o600)
        row=next(x for x in json.load(open(src/'presets/model-catalog.json'))['ark-coding']['Models'] if x['ID']=='doubao-seed-2.0-mini');row.update(ContextK=value,ContextLabel=str(value)+'K')
        payload=root/(signer+str(seq)+'.json');payload.write_text(json.dumps({'Schema':1,'Sequence':seq,'Models':{'ark-coding':[row]}}));out=root/(signer+str(seq)+'.signed.json')
        subprocess.run([sys.executable,str(src/'tools/sign_catalog.py'),str(payload),str(key),str(out)],check=True,stdout=subprocess.DEVNULL);out.chmod(0o644)
        fp=hashlib.sha256(base64.b64decode(json.loads(out.read_text())['PublicKey'])).hexdigest();return str(out),fp
    a,fp=sign(2,512)
    assert run('models','catalog','verify',a,fp).returncode==0
    assert run('models','catalog','verify',a,'0'*64).returncode!=0
    print('PASS offline signature and out-of-band fingerprint')
    def demote():os.setgid(n.pw_gid);os.setuid(n.pw_uid)
    p=pexpect.spawn(str(b),['models','catalog','install',a,fp],cwd=str(home),env=env,encoding='utf-8',timeout=8,preexec_fn=demote)
    p.expect_exact('context 256K -> 512K');p.expect_exact('Type yes: ');p.sendline('yes');p.expect(pexpect.EOF);p.close();assert p.exitstatus==0
    out=run('models','ark');assert out.returncode==0 and '512K' in out.stdout
    assert not list((home/'.local/share/mdlgo/vault').glob('*.enc'))
    print('PASS diff, explicit confirmation and installed metadata display; no credential files')
    assert run('models','catalog','install',a,fp).returncode!=0
    print('PASS replay/rollback rejected')
    c,fp2=sign(3,768,'b');assert run('models','catalog','install',c,fp2).returncode!=0
    print('PASS signer change rejected')
    bad=root/'tamper.json';v=json.loads(pathlib.Path(a).read_text());data=bytearray(base64.b64decode(v['Payload']));data[-1]^=1;v['Payload']=base64.b64encode(data).decode();bad.write_text(json.dumps(v));bad.chmod(0o644)
    assert run('models','catalog','verify',str(bad),fp).returncode!=0
    print('PASS tampered signed payload rejected')

    d,fp3=sign(4,768)
    p=pexpect.spawn(str(b),['models','catalog','install',d,fp3],cwd=str(home),env=env,encoding='utf-8',timeout=8,preexec_fn=demote)
    p.expect_exact('Type yes: ');p.sendline('yes');p.expect(pexpect.EOF);p.close();assert p.exitstatus==0
    p=pexpect.spawn(str(b),['models','catalog','rollback','2'],cwd=str(home),env=env,encoding='utf-8',timeout=8,preexec_fn=demote)
    p.expect_exact('Type yes: ');p.sendline('yes');p.expect(pexpect.EOF);p.close();assert p.exitstatus==0
    history=run('models','catalog','history')
    assert history.returncode==0 and 'Active sequence: 2; highest accepted sequence: 4' in history.stdout
    assert '512K' in run('models','ark').stdout
    assert run('models','catalog','install',d,fp3).returncode!=0
    print('PASS explicit signed rollback, persisted high-water mark and replay rejection')
