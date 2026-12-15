"""Linux integration test as nobody with synthetic credentials and a mock Claude.
Run as root in a disposable test environment. Requires Python pexpect for test only.
"""
import json, os, pathlib, pwd, shutil, subprocess, sys, tempfile, time
import pexpect
binary=pathlib.Path(sys.argv[1]).resolve()
root=pathlib.Path(tempfile.mkdtemp(prefix='mdlgo-e2e-',dir='/home'))
try:
 n=pwd.getpwnam('nobody'); os.chown(root,n.pw_uid,n.pw_gid); root.chmod(0o700)
 bin=root/'bin';bin.mkdir(mode=0o700);os.chown(bin,n.pw_uid,n.pw_gid);bin.chmod(0o700)
 assert bin.stat().st_mode & 0o777 == 0o700 and bin.stat().st_uid == n.pw_uid
 shutil.copy(binary,bin/'mdlgo'); (bin/'mdlgo').chmod(0o755)
 fake=bin/'claude'; fake.write_text('''#!/bin/sh
set -eu
if [ "${1:-}" = --version ]; then
 [ -z "${ANTHROPIC_AUTH_TOKEN:-}${ANTHROPIC_API_KEY:-}${CLAUDE_CODE_OAUTH_TOKEN:-}${OPENAI_API_KEY:-}" ]
 [ "${DISABLE_TELEMETRY:-}" = 1 ] && [ "${DISABLE_AUTOUPDATER:-}" = 1 ]
 printf '2.1.9 (Claude Code)\\n'
 exit 0
fi
[ "${DISABLE_TELEMETRY:-}" = 1 ] && [ "${CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC:-}" = 1 ]
[ -z "${OPENAI_API_KEY:-}" ] && [ -z "${CLAUDE_CODE_OAUTH_TOKEN:-}" ] && [ -z "${HTTP_PROXY:-}" ]
if [ -n "${ANTHROPIC_BASE_URL:-}" ]; then
 [ "$ANTHROPIC_BASE_URL" = https://ark.cn-beijing.volces.com/api/coding ]
 [ "$ANTHROPIC_AUTH_TOKEN" = synthetic-test-key ] && [ -z "${ANTHROPIC_API_KEY:-}" ]
 [ "$CLAUDE_CODE_SUBAGENT_MODEL" = "$ANTHROPIC_MODEL" ]
 case "$ANTHROPIC_MODEL" in *'[1m]') [ -n "$CLAUDE_CODE_AUTO_COMPACT_WINDOW" ];; esac
else
 [ -z "${ANTHROPIC_AUTH_TOKEN:-}" ] && [ -z "${ANTHROPIC_API_KEY:-}" ]
fi
printf 'CONTEXT=%s COMPACT=%s\\n' "${CLAUDE_CODE_MAX_CONTEXT_TOKENS:-unset}" "${CLAUDE_CODE_AUTO_COMPACT_WINDOW:-unset}"
printf 'MOCK OK model=%s privacy=1/1\\n' "${ANTHROPIC_MODEL:-native}"
''');fake.chmod(0o755)
 env={**os.environ,'HOME':str(root),'PATH':str(bin)+':/usr/bin:/bin','OPENAI_API_KEY':'other-fake','CLAUDE_CODE_OAUTH_TOKEN':'other-fake','HTTP_PROXY':'http://invalid','DISABLE_TELEMETRY':'0','CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC':'0','ANTHROPIC_AUTH_TOKEN':'wrong-fake','ANTHROPIC_API_KEY':'wrong-fake'}
 def plain(args):
  p=subprocess.run([str(bin/'mdlgo'),*args],user=n.pw_uid,group=n.pw_gid,cwd=root,env=env,capture_output=True,text=True);assert p.returncode==0,(args,p.stdout,p.stderr);return p.stdout
 def tty(args, exchanges, expected):
  def demote(): os.setgid(n.pw_gid);os.setuid(n.pw_uid)
  p=pexpect.spawn(str(bin/'mdlgo'),args,cwd=str(root),env=env,encoding='utf-8',timeout=10,preexec_fn=demote)
  try:
   captured=''
   for prompt,value in exchanges:
    p.expect_exact(prompt); captured+=p.before; p.sendline(value)
   p.expect_exact(expected);captured+=p.before;p.expect(pexpect.EOF);captured+=p.before;p.close();assert p.exitstatus==0,(args,p.exitstatus,captured)
   assert 'synthetic-test-key' not in captured and 'synthetic-passphrase' not in captured
   return captured
  finally:
   if p.isalive():p.terminate(force=True)
 env.pop('MDLGO_NO_UPDATE_CHECK',None); env['MDLGO_UPDATE_CHANNEL']='latest'
 # Completion is read-only, even before initialization.
 out=plain(['_complete','a']);assert 'add' in out.splitlines() and 'alias' in out.splitlines()
 assert not (root/'.config').exists() and not (root/'.local').exists()
 print('PASS completion on fresh home makes no directories')
 plain(['init'])
 # Seed only synthetic public observations; no real network needed for these CLI tests.
 def seed(source,models=None,events=None):
  f=root/'.config/mdlgo'/('lifecycle-'+source+'.json')
  f.write_text(json.dumps({'checked':int(time.time()),'success':int(time.time()),'failed':False,'models':models or {},'events':events or []}));os.chown(f,n.pw_uid,n.pw_gid);f.chmod(0o600)
 seed('ark-coding-catalog',{'deepseek-v4.1-flash':{'id':'deepseek-v4.1-flash','retirement':int(time.time())+86400,'replacement':'synthetic-new'}},[{'at':int(time.time()),'kind':'newly-listed','model':'synthetic-new','detail':'public catalog'}])
 seed('ark-coding-notices')
 seed('anthropic-model-status')
 cache=root/'.config/mdlgo/claude-update-latest.json'
 cache.write_text(json.dumps({'checked_at':int(time.time()),'version':'2.1.346'}));os.chown(cache,n.pw_uid,n.pw_gid);cache.chmod(0o600)
 tty(['add','ark-coding'], [('Type yes: ','yes'),('API Key: ','synthetic-test-key'),('New credential passphrase (12+ bytes): ','synthetic-passphrase'),('Confirm passphrase: ','synthetic-passphrase')],'Profile saved: ark-coding')
 print('PASS encrypted profile creation and hidden secret entry')
 record=(root/'.local/share/mdlgo/vault/ark-coding.enc').read_bytes(); assert b'synthetic-test-key' not in record; v=json.loads(record); assert v['version']==2 and v['kdf']=='argon2id' and v['memory_kib']==65536
 print('PASS Argon2id record v2')
 plain(['onboarding','fix','--yes'])
 print('PASS onboarding initialization')
 tty(['ark','flash'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=deepseek-v4.1-flash[1m] privacy=1/1')
 print('PASS shorthand, 1M compact, credentials and privacy environment')
 tty(['pick'],[('Provider: ','1'),('Model (0/q cancel): ','6'),('Context (0/q cancel): ','1'),('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=glm-5.4[1m] privacy=1/1')
 print('PASS numbered profile/model menu')
 plain(['model','set','ark','kimi']); plain(['use','ark'])
 tty(['run'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=kimi-k3.1-pro[1m] privacy=1/1')
 print('PASS saved default model and profile, same encrypted credential')
 assert 'MOCK OK model=native privacy=1/1' in plain(['official'])
 def capture(args, extra=None):
  return subprocess.run([str(bin/'mdlgo'),*args],user=n.pw_uid,group=n.pw_gid,cwd=root,env={**env,**(extra or {})},capture_output=True,text=True)
 p=capture(['official']);assert p.returncode==0 and 'Claude Code 2.1.9 -> 2.1.346' in p.stderr,p
 p=capture(['official','--no-update-check']);assert p.returncode==0 and '[update]' not in p.stderr,p
 p=capture(['official'],{'MDLGO_NO_UPDATE_CHECK':'1'});assert p.returncode==0 and '[update]' not in p.stderr,p
 print('PASS cached update hint, per-run and environment opt-out')
 p=capture(['ark','kimi-k3']);assert p.returncode!=0 and 'model removed' in p.stderr,p
 p=capture(['model','map','ark','haiku','doubao-embedding-vision']);assert p.returncode!=0 and 'embedding model' in p.stderr,p
 print('PASS removed model refused in launch and role mapping')
 print('PASS native launch privacy and no third-party credential')
 plain(['onboarding','restore','--yes']); assert 'hasCompletedOnboarding' not in json.loads((root/'.claude.json').read_text())
 print('PASS onboarding restore')
 assert 'ark-coding-catalog: last successful check' in plain(['models','status','ark'])
 assert 'newly-listed synthetic-new' in plain(['models','history','ark'])
 print('PASS lifecycle status and history with synthetic public cache')
 plain(['onboarding','fix','--yes'])
 # Use a saved affected model; check warning occurs before unlocking.
 plain(['model','set','ark','flash'])
 p=capture(['models','status','ark']);assert p.returncode==0 and 'scheduled retirement' in p.stdout,p
 print('PASS selected model scheduled retirement warning')
 assert 'catalog: context=1024K' in plain(['models','verify','ark','flash'])
 assert 'No inference performed' in plain(['models','verify','ark','flash'])
 print('PASS model evidence verification without credentials or inference')
 p=capture(['models','verify','ark','flash','--probe']);assert p.returncode!=0,p
 p=capture(['test','ark']);assert p.returncode!=0,p
 tty(['add','deepseek','--ephemeral'], [('Type yes: ','yes')], 'Profile saved: deepseek')
 p=capture(['models','verify','deepseek','--probe']);assert p.returncode!=0,p
 p=capture(['test','deepseek']);assert p.returncode!=0,p
 print('PASS removed inference commands rejected for subscription and API billing')
 # Verify launches never write Claude settings, hooks, or session histories.
 d=root/'.claude'; d.mkdir(exist_ok=True); os.chown(d,n.pw_uid,n.pw_gid); d.chmod(0o700)
 settings=d/'settings.json'; settings.write_text('{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"synthetic-existing-hook"}]}]}}'); os.chown(settings,n.pw_uid,n.pw_gid); settings.chmod(0o600)
 state=root/'.claude.json'; history=d/'history.jsonl'; history.write_text('synthetic existing session history\n'); os.chown(history,n.pw_uid,n.pw_gid); history.chmod(0o000)
 before={str(f.relative_to(root)):f.read_bytes() for f in [state,settings,history]}
 p=capture(['official','--no-model-check','--no-update-check']);assert p.returncode==0,p
 assert before=={str(f.relative_to(root)):f.read_bytes() for f in [state,settings,history]}
 assert sorted(x.name for x in d.iterdir())==['history.jsonl','settings.json'] and history.stat().st_mode & 0o777 == 0
 print('PASS normal launch leaves Claude files unchanged')
 assert 'retirement-within-1d' in plain(['models','history','ark'])
 print('PASS staged retirement notification persisted')
 p=capture(['official','--no-model-check']);assert p.returncode==0 and '[models]' not in p.stderr,p
 print('PASS per-launch lifecycle network opt-out')
 record_before=(root/'.local/share/mdlgo/vault/ark-coding.enc').read_bytes()
 plain(['alias','set','ark','daily','glm-5.4[1m]'])
 assert 'daily' in plain(['alias','list','ark'])
 assert plain(['_complete','ark','da']).strip()=='daily'
 assert 'daily' not in plain(['_complete','deepseek','da']).splitlines()
 assert (root/'.local/share/mdlgo/vault/ark-coding.enc').read_bytes()==record_before
 tty(['ark','daily','--no-update-check','--no-model-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=glm-5.4[1m] privacy=1/1')
 print('PASS custom alias launches correct model without rewriting credential')
 for args in [['alias','set','ark','flash','glm-5.4'],['alias','set','ark','bad','kimi-k3'],['alias','set','ark','chain','daily']]:assert capture(args).returncode!=0,args
 print('PASS alias collisions, retired IDs and alias chains refused')
 # Actually source Bash completion and call completion callback under ordinary user.
 bash=subprocess.run(['/bin/bash','-c','source <(mdlgo completion bash); COMP_WORDS=(mdlgo ark da); COMP_CWORD=2; _mdlgo_complete; printf "%s\\n" "${COMPREPLY[@]}"'],user=n.pw_uid,group=n.pw_gid,cwd=root,env=env,capture_output=True,text=True)
 assert bash.returncode==0 and bash.stdout.strip()=='daily',bash
 print('PASS Bash completion sourced and callback resolved custom alias')
 assert 'del' in plain(['_complete','d']).splitlines()
 assert 'del' in plain(['_complete','alias','d']).splitlines()
 assert 'del' in plain(['_complete','key','d']).splitlines()
 plain(['alias','del','ark','daily']);assert not plain(['_complete','ark','da']).strip()
 plain(['alias','set','ark','daily','glm-5.4[1m]'])
 plain(['alias','remove','ark','daily']);assert not plain(['_complete','ark','da']).strip()
 print('PASS alias removal updates completion')
 tty(['add'],[('Provider preset: ','2'),('Profile ID [glm-cn]: ','guided-glm'),('Model or alias [glm-5.4[1m]]: ',''),('Credential mode [1=encrypted Vault, 2=ephemeral; default 1]: ','2'),('Type yes: ','yes')],'Profile saved: guided-glm')
 assert not (root/'.local/share/mdlgo/vault/guided-glm.enc').exists()
 p=json.loads(plain(['show','guided-glm']));assert p['plan']=='coding' and p['endpoint']=='https://open.bigmodel.cn/api/anthropic' and p['compact']==512000
 print('PASS guided provider setup chooses exact preset and preserves default policy')
 # Alpha.11: session settings are not saved; preview never touches credentials.
 profile=root/'.config/mdlgo/profiles/ark-coding.json'; vault=root/'.local/share/mdlgo/vault/ark-coding.enc'
 plain(['model','set','ark','flash']); before=profile.read_bytes(); encrypted=vault.read_bytes()
 assert 'configured context=512000; auto-compact=256000' in plain(['context','preview','ark','512k','--compact','256k'])
 assert profile.read_bytes()==before and vault.read_bytes()==encrypted
 print('PASS offline context preview is not persisted')
 captured=tty(['ark','flash','--context','512k','--compact','256k','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=deepseek-v4.1-flash[1m] privacy=1/1')
 assert 'CONTEXT=512000 COMPACT=256000' in captured and profile.read_bytes()==before and vault.read_bytes()==encrypted
 print('PASS session context and independent compact emitted without changing profile/Vault')
 plain(['context','set','ark','256k','--compact','128k']); v=json.loads(profile.read_text());assert v['context']==256000 and v['compact']==128000 and v['context_mode']=='256k'
 captured=tty(['ark','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=deepseek-v4.1-flash[1m] privacy=1/1')
 assert 'CONTEXT=256000 COMPACT=128000' in captured and vault.read_bytes()==encrypted
 print('PASS persistent context setting survives next launch; ciphertext unchanged')
 plain(['context','set','ark','default']);v=json.loads(profile.read_text());assert v['model']=='deepseek-v4.1-flash' and not v.get('context') and not v.get('compact')
 captured=tty(['ark','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=deepseek-v4.1-flash privacy=1/1')
 assert 'CONTEXT=unset COMPACT=unset' in captured
 print('PASS default restores unsuffixed selection without forced context')
 for args in [['ark','mini','--context','512k'],['ark','flash','--context','128k','--compact','256k'],['official','--context','max'],['context','set','ark','999999999999m']]:
  p=capture(args);assert p.returncode!=0 and 'Vault passphrase' not in p.stderr and 'MOCK OK' not in p.stdout,(args,p)
 print('PASS invalid context rejected before launch/credential prompt')
 assert plain(['_complete','ark','flash','--context','5']).strip()=='512k'
 assert '512k' not in plain(['_complete','ark','mini','--context','']).splitlines()
 assert '1m' not in plain(['_complete','ark','mini','--context','']).splitlines()
 print('PASS model-aware context completion')
 # Select saved model, then default mode; keep profile bytes unchanged.
 before=profile.read_bytes();captured=tty(['pick'],[('Provider: ','1'),('Model (0/q cancel): ','1'),('Context (0/q cancel): ','4'),('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=deepseek-v4.1-flash privacy=1/1')
 assert 'CONTEXT=128000 COMPACT=128000' in captured and profile.read_bytes()==before and vault.read_bytes()==encrypted
 print('PASS interactive context selection affects session only')
 # Custom model lifecycle: isolated profile metadata, no credential changes.
 plain(['model','add','ark','synthetic-custom','--context','262144','--output','32768'])
 assert 'synthetic-custom' in plain(['model','list','ark'])
 assert plain(['_complete','ark','synthetic-c']).strip()=='synthetic-custom'
 assert 'synthetic-custom' not in plain(['_complete','guided-glm','synthetic-c']).splitlines()
 plain(['model','update','ark','synthetic-custom','--context','524288'])
 assert '524288' in plain(['model','list','ark'])
 assert 'version 1' in plain(['model','history','ark'])
 plain(['model','rollback','ark','1'])
 assert '262144' in plain(['model','list','ark'])
 assert vault.read_bytes()==encrypted
 tty(['ark','synthetic-custom','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=synthetic-custom privacy=1/1')
 plain(['model','del','ark','synthetic-custom'])
 assert 'synthetic-custom' not in plain(['model','list','ark'])
 assert 'synthetic-custom' not in plain(['_complete','ark','synthetic-c']).splitlines()
 assert vault.read_bytes()==encrypted
 for args in [['model','add','ark','kimi-k3'],['model','add','ark','bad[1m]'],['model','rollback','ark','9999']]:
  assert capture(args).returncode!=0,args
 print('PASS custom model CRUD, rollback, completion, launch and Vault isolation')
 # Saved dynamic execution: use exact Ark scope and the existing mock/Vault.
 model='synthetic-discovered'
 seed('ark-coding-catalog',{model:{'id':model,'status':'active','eligibility':'documented plan model; tier unverified','context_k':256,'output_k':32}})
 plain(['model','set','ark',model])
 plain(['context','set','ark','discovered'])
 stored=json.loads(profile.read_text())
 assert stored['context_mode']=='discovered' and not stored.get('context') and not stored.get('compact'),stored
 before=profile.read_bytes()
 captured=tty(['ark','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=synthetic-discovered privacy=1/1')
 assert 'CONTEXT=200000 COMPACT=148000' in captured and profile.read_bytes()==before
 seed('ark-coding-catalog',{model:{'id':model,'status':'active','eligibility':'documented plan model; tier unverified','context_k':128,'output_k':8}})
 captured=tty(['ark','--no-model-check','--no-update-check'],[('Vault passphrase: ','synthetic-passphrase')],'MOCK OK model=synthetic-discovered privacy=1/1')
 assert 'CONTEXT=128000 COMPACT=107000' in captured and profile.read_bytes()==before
 f=root/'.config/mdlgo/lifecycle-ark-coding-catalog.json'
 stale=json.loads(f.read_text());stale['success']=int(time.time())-86400;f.write_text(json.dumps(stale))
 failed=capture(['ark','--no-model-check','--no-update-check'])
 assert failed.returncode!=0 and 'dynamic context recommendation' in failed.stderr and 'Vault passphrase' not in failed.stderr,failed
 plain(['context','set','ark','reset'])
 assert not json.loads(profile.read_text()).get('context_mode')
 assert vault.read_bytes()==encrypted
 print('PASS saved discovery intent, recomputation, stale veto, reset and unchanged Vault')

finally: shutil.rmtree(root)
