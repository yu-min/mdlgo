#!/usr/bin/env python3
"""Dev-only source/build inventory and fail-closed production gate. Python stdlib only."""
import argparse, datetime, hashlib, json, os, pathlib, re, shutil, subprocess, sys, uuid
ROOT=pathlib.Path(__file__).resolve().parents[1]
POLICY=json.loads((ROOT/'tools/release-policy.json').read_text())
TARGETS=[('linux','amd64'),('linux','arm64'),('darwin','amd64'),('darwin','arm64')]

def run(args,env=None):
    return subprocess.check_output(args,cwd=ROOT,env=env,text=True)
def sha(p): return hashlib.sha256(p.read_bytes()).hexdigest()
def go_version(): return run(['go','version']).split()[2].removeprefix('go')
def ver(v):
    if not re.fullmatch(r'\d+\.\d+\.\d+',v): raise ValueError('non-release Go version')
    return tuple(map(int,v.split('.')))
def inventory(os_,arch):
    env={**os.environ,'GOOS':os_,'GOARCH':arch,'CGO_ENABLED':'0','GOTOOLCHAIN':'local'}
    out=run(['go','list','-mod=vendor','-deps','-f','{{if .Module}}{{.Module.Path}}\t{{.Module.Version}}{{else if .Standard}}std\t{{end}}','./'],env)
    modules={}
    for l in out.splitlines():
        if not l.strip(): continue
        path,_,version=l.partition('\t')
        if path in ('std','mdlgo.local/mdlgo'): continue
        if path in modules and modules[path]!=version: raise ValueError('conflicting module versions')
        modules[path]=version
    return modules

def toolchain_inventory(os_,arch):
    env={**os.environ,'GOOS':os_,'GOARCH':arch,'CGO_ENABLED':'0','GOTOOLCHAIN':'local'}
    paths=run(['go','list','-mod=vendor','-deps','-f','{{if .Standard}}{{.ImportPath}}{{end}}','./'],env).splitlines()
    goroot=pathlib.Path(run(['go','env','GOROOT']).strip())
    manifest=goroot/'src/vendor/modules.txt'
    modules={}
    if manifest.exists():
        for line in manifest.read_text().splitlines():
            if line.startswith('# '):
                fields=line.split()
                if len(fields)==3: modules[fields[1]]=fields[2]
    used={}
    for path in paths:
        if not path.startswith('vendor/'): continue
        match=[m for m in modules if path.startswith('vendor/'+m+'/')]
        if len(match)!=1: raise ValueError('unidentified toolchain vendor package: '+path)
        used[match[0]]=modules[match[0]]
    return used

def expected_modules(os_,arch):
    approved=POLICY['approved_modules']
    targets=POLICY.get('target_modules')
    if targets is None:
        return {p:x['version'] for p,x in approved.items()}
    names=targets[os_+'-'+arch]
    if len(names)!=len(set(names)) or any(n not in approved for n in names):
        raise ValueError('invalid target module policy')
    return {n:approved[n]['version'] for n in names}

def check():
    if not (ROOT/'LICENSE').is_file() or not (ROOT/'NOTICE').is_file(): raise ValueError('missing first-party license or notice')
    approved=POLICY['approved_modules']
    used=set()
    for os_,arch in TARGETS:
        mods=inventory(os_,arch)
        if mods!=expected_modules(os_,arch): raise ValueError(f'unapproved module set for {os_}/{arch}: {mods}')
        used.update(mods)
    if used!=set(approved): raise ValueError('approved application inventory differs from union of target dependencies')
    # Reject unknown vendor files and symbolic links, including outside module roots.
    vendor=ROOT/'vendor'
    expected={'modules.txt'} | {p+'/'+f for p,x in approved.items() for f in x['files']}
    paths=list(vendor.rglob('*'))
    if any(f.is_symlink() for f in paths): raise ValueError('vendor symbolic link rejected')
    actual={f.relative_to(vendor).as_posix() for f in paths if f.is_file()}
    if actual!=expected: raise ValueError('vendor file inventory/hash mismatch')
    if 'vendor_manifest_sha256' in POLICY and sha(vendor/'modules.txt')!=POLICY['vendor_manifest_sha256']:
        raise ValueError('vendor manifest hash mismatch')
    for p,x in approved.items():
        if x['license'] not in POLICY['approved_licenses']: raise ValueError('unapproved license')
        root=ROOT/'vendor'/p
        files={str(f.relative_to(root)):sha(f) for f in sorted(root.rglob('*')) if f.is_file()}
        if files!=x['files']: raise ValueError('vendor file inventory/hash mismatch')
        notice_dir=ROOT / x.get('notice_dir','licenses/golang-x-crypto')
        for name in ('LICENSE','PATENTS'):
            if sha(root/name)!=sha(notice_dir/name): raise ValueError('notice mismatch')
    if go_version()!=POLICY['reviewed_go_version']:
        raise ValueError('unreviewed Go toolchain version: '+go_version())
    goroot=pathlib.Path(run(['go','env','GOROOT']).strip())
    tool_approved=POLICY['approved_toolchain_vendored_modules']
    used_tools=set()
    for os_,arch in TARGETS:
        observed=toolchain_inventory(os_,arch)
        names=POLICY['target_toolchain_modules'][os_+'-'+arch]
        expected={n:tool_approved[n]['version'] for n in names}
        if observed!=expected:
            raise ValueError(f'unapproved toolchain inventory for {os_}/{arch}: {observed}')
        used_tools.update(observed)
        for mod,version in observed.items():
            item=tool_approved.get(mod)
            if not item or item['version']!=version or item['license'] not in POLICY['approved_licenses']: raise ValueError('unapproved toolchain vendor module/version: '+mod+' '+version)
            for n,h in item['notices'].items():
                if sha(goroot/'src/vendor'/mod/n)!=h or sha(ROOT/'licenses/go-vendor'/mod/n)!=h: raise ValueError('toolchain vendor notice mismatch: '+mod)
    if used_tools!=set(tool_approved): raise ValueError('toolchain inventory differs from approved union')
    for name in ('LICENSE','PATENTS'):
        expected=POLICY['go_notices'][name]
        if sha(goroot/name)!=expected or sha(ROOT/'licenses/go'/name)!=expected: raise ValueError('Go notice mismatch; refresh and review')
    print('PASS: approved modules on four targets, pinned vendor bytes, license and patent notices')

def spdx(out):
    check(); out.mkdir(parents=True,exist_ok=True)
    gv=go_version(); version=re.search(r'const version = "([^"]+)"',(ROOT/'main.go').read_text())[1]
    for os_,arch in TARGETS:
        name=f'mdlgo-{version}-{os_}-{arch}'
        def pkg(id,n,v,lic,url,comment=''):
            return {'SPDXID':id,'name':n,'versionInfo':v,'downloadLocation':url,'filesAnalyzed':False,'licenseConcluded':lic,'licenseDeclared':lic,'copyrightText':'NOASSERTION','comment':comment}
        packages=[pkg('SPDXRef-Application','MDLGo',version,'Apache-2.0','NOASSERTION','First-party work; see root LICENSE and NOTICE. Third-party components have separate entries.'),pkg('SPDXRef-Go','Go standard library and runtime',gv,'BSD-3-Clause',f'https://go.dev/dl/','Statically linked standard library/runtime; source inventory, not binary analysis.')]
        app_ids=[]
        for i,(p,v) in enumerate(sorted(inventory(os_,arch).items())):
            ident='SPDXRef-AppModule'+str(i)
            item=POLICY['approved_modules'][p]
            packages.append(pkg(ident,p,v,item['license'],item.get('source_url','https://pkg.go.dev/'+p+'@'+v),'Application module; source/build dependency inventory. See pinned file hashes and provenance.'))
            app_ids.append(ident)
        tool_ids=[]
        for i,(p,v) in enumerate(sorted(toolchain_inventory(os_,arch).items())):
            ident='SPDXRef-GoVendor'+str(i)
            packages.append(pkg(ident,p+' (Go toolchain vendor)',v,POLICY['approved_toolchain_vendored_modules'][p]['license'],'NOASSERTION','Bundled by Go standard library; distinct from application vendor module.'))
            tool_ids.append(ident)
        doc={'spdxVersion':'SPDX-2.3','dataLicense':'CC0-1.0','SPDXID':'SPDXRef-DOCUMENT','name':name,'documentNamespace':'https://mdlgo.local/spdx/'+name+'/'+str(uuid.uuid4()),'creationInfo':{'created':datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ'),'creators':['Tool: MDLGo compliance inventory']},'packages':packages,'relationships':[{'spdxElementId':'SPDXRef-DOCUMENT','relationshipType':'DESCRIBES','relatedSpdxElement':'SPDXRef-Application'}]+[{'spdxElementId':'SPDXRef-Application','relationshipType':'DEPENDS_ON','relatedSpdxElement':ident} for ident in ['SPDXRef-Go']+app_ids]+[{'spdxElementId':'SPDXRef-Go','relationshipType':'DEPENDS_ON','relatedSpdxElement':ident} for ident in tool_ids]}
        (out/(os_+'-'+arch+'.spdx.json')).write_text(json.dumps(doc,indent=2)+'\n')
    print('PASS: generated four target-specific source/build dependency SPDX inventories')

def binary_metadata_matches(info,gv,os_,arch,expected):
    lines=info.splitlines()
    if not lines or lines[0].rsplit(' ',1)[-1]!='go'+gv: return False
    deps={}; settings={}
    for line in lines[1:]:
        fields=line.strip().split('\t')
        if fields[0]=='=>': return False
        if fields[0]=='dep':
            if len(fields)<3 or fields[1] in deps: return False
            deps[fields[1]]=fields[2]
        if fields[0]=='build' and len(fields)==2:
            key,sep,value=fields[1].partition('=')
            if sep:
                if key in settings: return False
                settings[key]=value
    return deps==expected and settings.get('GOOS')==os_ and settings.get('GOARCH')==arch

def gate(release):
    check()
    failures=[]
    if ver(go_version())<ver(POLICY['minimum_go_for_production']): failures.append('Go toolchain below reviewed production floor')
    scanner=shutil.which('govulncheck')
    if not scanner: failures.append('govulncheck unavailable; vulnerability status unknown')
    for os_,arch in TARGETS:
        binary=release/f'mdlgo-{os_}-{arch}'
        if not binary.is_file(): failures.append('missing '+binary.name);continue
        info=run(['go','version','-m',str(binary)])
        if not binary_metadata_matches(info,go_version(),os_,arch,expected_modules(os_,arch)):
            failures.append('binary metadata mismatch '+binary.name)
        if scanner:
            try:
                # Explicit public vulnerability DB; errors and findings both block.
                subprocess.run([scanner,'-mode=binary',str(binary)],cwd=ROOT,env={**os.environ,'GOVULNDB':'https://vuln.go.dev'},check=True,timeout=120)
            except (subprocess.SubprocessError,OSError) as e: failures.append('scan failed or findings: '+binary.name)
    if failures: raise ValueError('PRODUCTION BLOCKED: '+'; '.join(failures))
    print('PASS automated gate; release owner must separately review current patches, provenance, signatures and legal compliance.')

if __name__=='__main__':
    ap=argparse.ArgumentParser();ap.add_argument('command',choices=['check','sbom','gate']);ap.add_argument('--dir',type=pathlib.Path,default=ROOT/'sbom');a=ap.parse_args()
    try:
        if a.command=='check':check()
        elif a.command=='sbom':spdx(a.dir)
        else:gate(a.dir.resolve())
    except (ValueError,OSError,subprocess.SubprocessError) as e: print(str(e),file=sys.stderr);sys.exit(1)
