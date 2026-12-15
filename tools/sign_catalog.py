#!/usr/bin/env python3
"""Offline maintainer helper. Requires OpenSSL 3 and an existing Ed25519 private key.
Never generates a production signer or contacts a network. No key material is output.
"""
import argparse,base64,hashlib,json,pathlib,subprocess,tempfile
DOMAIN=b'mdlgo:model-metadata:v1\0'
PREFIX=bytes.fromhex('302a300506032b6570032100')
def main():
    p=argparse.ArgumentParser();p.add_argument('payload',type=pathlib.Path);p.add_argument('private_key',type=pathlib.Path);p.add_argument('output',type=pathlib.Path);a=p.parse_args()
    if a.output.exists() or a.output.is_symlink():raise SystemExit('Refusing to overwrite output')
    if a.payload.stat().st_size>1024*1024:raise SystemExit('Payload too large')
    b=a.payload.read_bytes();obj=json.loads(b)
    if obj.get('Schema')!=1 or not isinstance(obj.get('Sequence'),int) or obj['Sequence']<=1:raise SystemExit('Require schema 1 and sequence > 1')
    der=subprocess.check_output(['openssl','pkey','-in',str(a.private_key),'-pubout','-outform','DER'])
    if len(der)!=len(PREFIX)+32 or not der.startswith(PREFIX):raise SystemExit('Require an Ed25519 key')
    pub=der[len(PREFIX):]
    with tempfile.TemporaryDirectory() as tmp:
        msg=pathlib.Path(tmp)/'message';msg.write_bytes(DOMAIN+b)
        sig=subprocess.check_output(['openssl','pkeyutl','-sign','-rawin','-inkey',str(a.private_key),'-in',str(msg)])
    if len(sig)!=64:raise SystemExit('Unexpected signature size')
    enc=lambda x:base64.b64encode(x).decode('ascii')
    with a.output.open('x') as f:json.dump({'Payload':enc(b),'Signature':enc(sig),'PublicKey':enc(pub)},f,indent=2);f.write('\n')
    print('Signer SHA-256 fingerprint:',hashlib.sha256(pub).hexdigest())
    print('Verify with mdlgo models catalog verify FILE FINGERPRINT before distribution.')
if __name__=='__main__':main()
