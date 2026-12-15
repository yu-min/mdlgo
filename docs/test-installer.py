import hashlib, os, pathlib, subprocess, tempfile, pwd, shutil, sys
rel=pathlib.Path(sys.argv[1]).resolve()  # run as root in a disposable Linux test environment
root=pathlib.Path(tempfile.mkdtemp(prefix='mdlgo-test-'))
try:
 fake=root/'fake';fake.mkdir(); u=fake/'uname'; u.write_text('#!/bin/sh\ncase "$1" in -s) echo "$TEST_OS";; -m) echo "$TEST_ARCH";; esac\n');u.chmod(0o755)
 sysctl=fake/'sysctl';sysctl.write_text('#!/bin/sh\necho "${TEST_ROSETTA:-0}"\n');sysctl.chmod(0o755)
 for os_,arch,rosetta,expected in [('Linux','x86_64','0','mdlgo-linux-amd64'),('Linux','aarch64','0','mdlgo-linux-arm64'),('Darwin','x86_64','0','mdlgo-darwin-amd64'),('Darwin','arm64','0','mdlgo-darwin-arm64'),('Darwin','x86_64','1','mdlgo-darwin-arm64'),('Linux','armv7l','0',None),('Linux','i686','0',None),('FreeBSD','amd64','0',None)]:
  p=subprocess.run(['sh',str(rel/'install.sh'),'--print-target'],env={**os.environ,'PATH':str(fake)+':'+os.environ['PATH'],'TEST_OS':os_,'TEST_ARCH':arch,'TEST_ROSETTA':rosetta},capture_output=True,text=True)
  assert (p.returncode==0 and p.stdout.strip()==expected) if expected else p.returncode!=0,(os_,arch,p)
  print('PASS detection',os_,arch,rosetta,expected or 'rejected')
 # Test actual installation as nobody under an isolated home, and no overwrite.
 root.chmod(0o755); home=root/'home';home.mkdir(); n=pwd.getpwnam('nobody');os.chown(home,n.pw_uid,n.pw_gid);home.chmod(0o700)
 def user_run(cmd):
  return subprocess.run(cmd, env={**os.environ,'HOME':str(home)},user=n.pw_uid,group=n.pw_gid,capture_output=True,text=True)
 p=user_run(['sh',str(rel/'install.sh')]); assert p.returncode==0,p;print('PASS actual Linux install:',p.stdout.strip().replace('\n',' | '))
 binary=home/'.local/bin/mdlgo';p=user_run([str(binary),'version']);assert p.stdout.strip()=='0.1.0-beta.1',p;print('PASS installed binary version')
 p=user_run(['sh',str(rel/'install.sh')]);assert p.returncode!=0 and 'already exists' in p.stderr,p;print('PASS existing binary not overwritten')
 # Exercise actual replacement with a synthetic distinct executable; never run it.
 original=binary.read_bytes(); old=hashlib.sha256(original).hexdigest()
 upgraded=root/'upgrade';upgraded.mkdir();shutil.copy(rel/'install.sh',upgraded)
 new=original+b'\x00synthetic upgrade'
 (upgraded/'mdlgo-linux-amd64').write_bytes(new)
 newhash=hashlib.sha256(new).hexdigest()
 (upgraded/'SHA256SUMS').write_text(newhash+'  mdlgo-linux-amd64\n')
 config=home/'.config';config.mkdir();os.chown(config,n.pw_uid,n.pw_gid)
 sentinel=config/'preserve';sentinel.write_text('untouched');os.chown(sentinel,n.pw_uid,n.pw_gid)
 def op(bundle,*args):return user_run(['sh',str(bundle/'install.sh'),*args])
 assert op(upgraded,'--upgrade','0'*64).returncode!=0 and binary.read_bytes()==original
 assert op(upgraded,'--upgrade',old).returncode==0
 assert binary.read_bytes()==new and (binary.parent/'.mdlgo-previous').read_bytes()==original
 assert op(upgraded,'--rollback',newhash).returncode!=0 and binary.read_bytes()==new
 assert op(rel,'--rollback',newhash).returncode==0 and binary.read_bytes()==original
 assert (binary.parent/'.mdlgo-previous').read_bytes()==new
 assert op(rel,'--uninstall','0'*64).returncode!=0 and binary.exists()
 assert op(rel,'--uninstall',old).returncode==0 and not binary.exists()
 assert sentinel.read_text()=='untouched'
 print('PASS upgrade, rollback, wrong hashes, uninstall and config preservation')
 # Refuse a same-named command elsewhere in PATH.
 clash=root/"clash";clash.mkdir();other=clash/"mdlgo";other.write_text("#!/bin/sh\nexit 0\n");other.chmod(0o755)
 p=subprocess.run(["sh",str(rel/"install.sh")],env={**os.environ,"HOME":str(home),"PATH":str(clash)+":"+os.environ["PATH"]},user=n.pw_uid,group=n.pw_gid,capture_output=True,text=True);assert p.returncode!=0 and "already resolves" in p.stderr and not binary.exists(),p;print("PASS PATH collision refused")
 # Tamper with a copied release binary; expected refusal and no installed file.
 bad=root/'bad';bad.mkdir();shutil.copy(rel/'install.sh',bad);shutil.copy(rel/'SHA256SUMS',bad);shutil.copy(rel/'mdlgo-linux-amd64',bad)
 with (bad/'mdlgo-linux-amd64').open('ab') as f:f.write(b'tamper')
 p=user_run(['sh',str(bad/'install.sh')]); assert p.returncode!=0 and 'mismatch' in p.stderr and not binary.exists(),p;print('PASS tampered binary rejected')
 p=subprocess.run(['sh',str(rel/'install.sh')],capture_output=True,text=True);assert p.returncode!=0 and 'root' in p.stderr,p;print('PASS root installation refused')
finally:shutil.rmtree(root)
